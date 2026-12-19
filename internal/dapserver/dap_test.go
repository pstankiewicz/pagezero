package dapserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/cli"
	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/ide/idetest"
	"pagezero/internal/settings"
	"pagezero/internal/testenv"
	"pagezero/internal/vice"
)

func TestUserFoldersAreIsolated(t *testing.T) { testenv.RequireIsolated(t) }

const (
	goodSrc = `* = $0801
start   lda #1
        sta $d020
        rts
`
	tomlOne = "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/main.asm\"]\n"
)

// fakeSession is an emulator that ends when told to.
type fakeSession struct {
	done chan struct{}
	once sync.Once
}

func (s *fakeSession) Stop() error             { s.once.Do(func() { close(s.done) }); return nil }
func (s *fakeSession) Exited() <-chan struct{} { return s.done }
func (s *fakeSession) ExitErr() error          { return nil }
func (s *fakeSession) Output() string          { return "" }

type msg struct {
	Seq        int             `json:"seq"`
	Type       string          `json:"type"`
	Event      string          `json:"event"`
	Command    string          `json:"command"`
	RequestSeq int             `json:"request_seq"`
	Success    bool            `json:"success"`
	Message    string          `json:"message"`
	Body       json.RawMessage `json:"body"`
}

func (m msg) body(t *testing.T) map[string]any {
	t.Helper()
	var b map[string]any
	if len(m.Body) > 0 {
		if err := json.Unmarshal(m.Body, &b); err != nil {
			t.Fatalf("bad body %s", m.Body)
		}
	}
	return b
}

// rig is a server on pipes with a fake emulator and a fake debugger.
type rig struct {
	t        *testing.T
	root     string
	srv      *Server
	in       *io.PipeWriter
	msgs     chan msg
	events   []msg         // events seen while waiting for a response
	done     chan struct{} // closed when Serve returned; err is its result
	err      error
	next     int
	dbg      *idetest.Session
	emu      *fakeSession // the emulator of the run
	sessions chan *fakeSession
}

type opts struct {
	files     map[string]string
	untrusted bool
}

func newRig(t *testing.T, o opts) *rig {
	t.Helper()
	if o.files == nil {
		o.files = map[string]string{"pagezero.toml": tomlOne, "src/main.asm": goodSrc}
	}
	root := t.TempDir()
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	for name, body := range o.files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := &rig{t: t, root: root, dbg: idetest.New(), sessions: make(chan *fakeSession, 4), msgs: make(chan msg, 256)}
	set := settings.Default()
	if !o.untrusted {
		set.Trust.Folders = []string{root}
	}
	if runtime.GOOS != "windows" {
		exe := filepath.Join(t.TempDir(), "x64sc")
		if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		set.Vice = map[string]string{"c64": exe}
	}
	env := cli.Env{
		LoadSettings: func() (settings.Settings, error) { return set, nil },
		NewController: func(wake func()) *ide.Controller {
			deps := ide.Deps{
				LoadSettings: func() (settings.Settings, error) { return set, nil },
				SettingsPath: func() (string, error) { return "settings.toml", nil },
				Build:        build.Build,
				Launch: func(_ context.Context, _ vice.Config, _ vice.Program) (ide.Session, error) {
					s := &fakeSession{done: make(chan struct{})}
					r.sessions <- s
					return s, nil
				},
				Attach:   func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return r.dbg, nil },
				Shutdown: func() error { return nil },
			}
			return ide.NewController(deps, wake)
		},
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	r.in = inW
	r.srv = NewServer(Config{Dir: root, Version: "test", Env: env}, outW)
	r.done = make(chan struct{})
	go func() {
		r.err = r.srv.Serve(context.Background(), inR)
		outW.Close()
		close(r.done)
	}()
	go func() {
		br := bufio.NewReader(outR)
		for {
			b, err := readMessage(br)
			if err != nil {
				close(r.msgs)
				return
			}
			var m msg
			if json.Unmarshal(b, &m) != nil {
				t.Errorf("bad output %q", b)
			}
			r.msgs <- m
		}
	}()
	t.Cleanup(func() {
		inW.Close()
		select {
		case <-r.done:
		case <-time.After(10 * time.Second):
			buf := make([]byte, 1<<20)
			t.Error("the server did not end\n" + string(buf[:runtime.Stack(buf, true)]))
		}
	})
	return r
}

func frame(body string) string { return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body) }

func (r *rig) sendRaw(s string) {
	r.t.Helper()
	if _, err := io.WriteString(r.in, s); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) send(command string, args any) int {
	r.t.Helper()
	r.next++
	b, _ := json.Marshal(map[string]any{"seq": r.next, "type": "request", "command": command, "arguments": args})
	r.sendRaw(frame(string(b)))
	return r.next
}

func (r *rig) recv() msg {
	r.t.Helper()
	select {
	case m, ok := <-r.msgs:
		if !ok {
			r.t.Fatal("the server closed its output")
		}
		return m
	case <-time.After(20 * time.Second):
		r.t.Fatal("no message")
		return msg{}
	}
}

// call sends a request and returns its response; events that come first are
// kept for event.
func (r *rig) call(command string, args any) msg {
	r.t.Helper()
	seq := r.send(command, args)
	for {
		m := r.recv()
		if m.Type == "response" {
			if m.RequestSeq != seq || m.Command != command {
				r.t.Fatalf("response %+v for request %d %s", m, seq, command)
			}
			return m
		}
		r.events = append(r.events, m)
	}
}

func (r *rig) ok(command string, args any) map[string]any {
	r.t.Helper()
	m := r.call(command, args)
	if !m.Success {
		r.t.Fatalf("%s failed: %s", command, m.Message)
	}
	return m.body(r.t)
}

func (r *rig) fails(command string, args any) string {
	r.t.Helper()
	m := r.call(command, args)
	if m.Success {
		r.t.Fatalf("%s should fail, got %s", command, m.Body)
	}
	return m.Message
}

// event waits for an event of that name (events seen earlier count).
func (r *rig) event(name string) map[string]any {
	r.t.Helper()
	for i, e := range r.events {
		if e.Event == name {
			r.events = append(r.events[:i], r.events[i+1:]...)
			return e.body(r.t)
		}
	}
	for {
		m := r.recv()
		if m.Type == "event" && m.Event == name {
			return m.body(r.t)
		}
		if m.Type == "event" {
			r.events = append(r.events, m)
		}
	}
}

func (r *rig) init() {
	r.t.Helper()
	r.ok("initialize", map[string]any{"adapterID": "pagezero", "linesStartAt1": true})
}

func (r *rig) path(rel string) string { return filepath.Join(r.root, filepath.FromSlash(rel)) }

// start runs the whole start: initialize, launch, breakpoints given, and
// configurationDone; it returns when the build is done and the program runs.
func (r *rig) start(launch map[string]any, bps ...map[string]any) {
	r.t.Helper()
	r.init()
	r.ok("launch", launch)
	r.event("initialized")
	if len(bps) > 0 {
		r.ok("setBreakpoints", map[string]any{"source": map[string]any{"path": r.path("src/main.asm")}, "breakpoints": bps})
	}
	r.ok("configurationDone", nil)
	select {
	case r.emu = <-r.sessions:
	case <-time.After(20 * time.Second):
		r.t.Fatal("the emulator did not start")
	}
	// the build is done when the breakpoints are reported
	if len(bps) > 0 {
		r.event("breakpoint")
	}
	for i := 0; !r.srv.session().built.Load(); i++ {
		if i > 2000 {
			r.t.Fatal("the build did not end")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (r *rig) stopAt(pc uint16, reason debugger.Reason, line int) map[string]any {
	r.dbg.StopAt(pc, reason, "src/main.asm", line)
	return r.event("stopped")
}

func TestReadMessage(t *testing.T) {
	read := func(s string) ([]byte, error) { return readMessage(bufio.NewReader(strings.NewReader(s))) }
	if b, err := read(frame(`{"a":1}`)); err != nil || string(b) != `{"a":1}` {
		t.Fatalf("%q %v", b, err)
	}
	// LF only, other headers, any case
	if b, err := read("content-type: x\ncontent-length: 2\n\n{}"); err != nil || string(b) != "{}" {
		t.Fatalf("lf: %q %v", b, err)
	}
	// two messages in a row
	br := bufio.NewReader(strings.NewReader(frame("{}") + frame(`{"b":2}`)))
	if _, err := readMessage(br); err != nil {
		t.Fatal(err)
	}
	if b, err := readMessage(br); err != nil || string(b) != `{"b":2}` {
		t.Fatalf("second: %q %v", b, err)
	}
	if _, err := readMessage(br); err != io.EOF {
		t.Fatalf("end: %v", err)
	}
	for _, bad := range []string{"Content-Length: x\r\n\r\n", "Content-Length: -1\r\n\r\n", "X: y\r\n\r\n{}", "nocolon\r\n\r\n", "Content-Length: 10\r\n\r\nab", strings.Repeat("a", 2000) + "\n"} {
		if _, err := read(bad); err == nil || err == io.EOF {
			t.Errorf("%.30q: %v", bad, err)
		}
	}
	// a body over the cap is skipped and the next message still reads
	big := strings.Repeat("x", MaxMessage+1)
	br = bufio.NewReader(strings.NewReader(frame(big) + frame("{}")))
	if _, err := readMessage(br); err != errTooBig {
		t.Fatalf("big: %v", err)
	}
	if b, err := readMessage(br); err != nil || string(b) != "{}" {
		t.Fatalf("after big: %q %v", b, err)
	}
	// an absurd length ends the stream
	if _, err := read(fmt.Sprintf("Content-Length: %d\r\n\r\n", maxDrop+1)); err == nil || err == errTooBig {
		t.Fatalf("absurd: %v", err)
	}
}

func TestWriterFraming(t *testing.T) {
	var buf bytes.Buffer
	w := &writer{w: &buf}
	w.event("output", map[string]any{"output": "héllo\n"})
	w.respond(&request{Seq: 4, Command: "next"}, nil, nil)
	br := bufio.NewReader(&buf)
	var m msg
	b, err := readMessage(br)
	if err != nil || json.Unmarshal(b, &m) != nil || m.Seq != 1 || m.Event != "output" {
		t.Fatalf("%s %v", b, err)
	}
	if b, err = readMessage(br); err != nil || json.Unmarshal(b, &m) != nil || m.Seq != 2 || m.RequestSeq != 4 || !m.Success {
		t.Fatalf("%s %v", b, err)
	}
}

func TestInitialize(t *testing.T) {
	r := newRig(t, opts{})
	if m := r.fails("threads", nil); !strings.Contains(m, "initialize") {
		t.Fatalf("before initialize: %q", m)
	}
	caps := r.ok("initialize", map[string]any{"clientID": "test"})
	for _, k := range []string{
		"supportsConfigurationDoneRequest", "supportsConditionalBreakpoints", "supportsHitConditionalBreakpoints",
		"supportsLogPoints", "supportsSetVariable", "supportsReadMemoryRequest", "supportsWriteMemoryRequest",
		"supportsDisassembleRequest", "supportsInstructionBreakpoints", "supportsSteppingGranularity", "supportsTerminateRequest",
	} {
		if caps[k] != true {
			t.Errorf("capability %s: %v", k, caps[k])
		}
	}
	if caps["supportsStepBack"] == true {
		t.Error("step back is not reachable headless")
	}
	th := r.ok("threads", nil)["threads"].([]any)
	if len(th) != 1 || th[0].(map[string]any)["name"] != "6510" {
		t.Fatalf("threads %v", th)
	}
	if m := r.fails("nope", nil); !strings.Contains(m, "unsupported") {
		t.Fatalf("unknown: %q", m)
	}
	if m := r.fails("attach", nil); !strings.Contains(m, "launch") {
		t.Fatalf("attach: %q", m)
	}
	// bad framing content: not JSON
	r.sendRaw(frame("not json"))
	if m := r.recv(); m.Success || m.Type != "response" {
		t.Fatalf("not json: %+v", m)
	}
	// a body over the cap is refused and the server still works
	r.sendRaw(frame(strings.Repeat("x", MaxMessage+10)))
	if m := r.recv(); m.Success || !strings.Contains(m.Message, "longer") {
		t.Fatalf("big: %+v", m)
	}
	r.ok("threads", nil)
}

func TestLaunchUntrustedIsRefused(t *testing.T) {
	r := newRig(t, opts{untrusted: true})
	r.init()
	m := r.fails("launch", map[string]any{})
	if !strings.Contains(m, "File > Trust Project Folder") || !strings.Contains(m, "not trusted") {
		t.Fatalf("%q", m)
	}
	if m := r.fails("configurationDone", nil); !strings.Contains(m, "launch") {
		t.Fatalf("%q", m)
	}
	select {
	case <-r.sessions:
		t.Fatal("the emulator was started")
	default:
	}
}

func TestLaunchChecks(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	if m := r.fails("launch", map[string]any{"machine": "vic20"}); !strings.Contains(m, "machine") {
		t.Fatalf("machine: %q", m)
	}
	if m := r.fails("launch", map[string]any{"target": "nope"}); m == "" {
		t.Fatal("unknown target")
	}
	empty := t.TempDir()
	if m := r.fails("launch", map[string]any{"project": empty}); !strings.Contains(m, "pagezero.toml") {
		t.Fatalf("no project: %q", m)
	}
	if m := r.fails("setBreakpoints", map[string]any{"source": map[string]any{"path": r.path("src/main.asm")}}); !strings.Contains(m, "launch") {
		t.Fatalf("breakpoints before launch: %q", m)
	}
	r.ok("launch", map[string]any{"machine": "c64", "target": "main"})
	if m := r.fails("launch", map[string]any{}); !strings.Contains(m, "already") {
		t.Fatalf("second launch: %q", m)
	}
}

func TestBuildProblemsEndTheSession(t *testing.T) {
	r := newRig(t, opts{files: map[string]string{"pagezero.toml": tomlOne, "src/main.asm": "* = $0801\n lda #1,\n bogus\n"}})
	r.init()
	r.ok("launch", map[string]any{})
	r.ok("configurationDone", nil)
	var text strings.Builder
	exit := -1.0
	for {
		m := r.recv()
		if m.Type != "event" {
			continue
		}
		if m.Event == "output" {
			text.WriteString(m.body(t)["output"].(string))
		}
		if m.Event == "exited" {
			exit, _ = m.body(t)["exitCode"].(float64)
		}
		if m.Event == "terminated" {
			break
		}
	}
	if !strings.Contains(text.String(), "src/main.asm") {
		t.Fatalf("no problem reported: %q", text.String())
	}
	if exit != 1 {
		t.Fatalf("exitCode after a failed build = %v, want 1", exit)
	}
}

// A condition, hit condition or log message that cannot be had keeps the
// breakpoint unverified, with the reason, in the event after the build, and
// the breakpoint is not set.
func TestRefusedSettingsStayUnverified(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	r.ok("launch", map[string]any{})
	r.event("initialized")
	src := map[string]any{"path": r.path("src/main.asm")}
	r.ok("setBreakpoints", map[string]any{"source": src, "breakpoints": []any{
		map[string]any{"line": 2, "condition": "A $$ 1"},
		map[string]any{"line": 3, "hitCondition": "often"},
		map[string]any{"line": 4, "logMessage": "x={"},
	}})
	r.ok("configurationDone", nil)
	r.emu = <-r.sessions
	for _, want := range []string{"condition", "hit condition", "log"} {
		ev := r.event("breakpoint")["breakpoint"].(map[string]any)
		msg, _ := ev["message"].(string)
		if ev["verified"] != false || !strings.Contains(msg, want) {
			t.Fatalf("want a message with %q: %v", want, ev)
		}
	}
	for l := 2; l <= 4; l++ {
		if b, ok := r.srv.controller().Breakpoints.Get("src/main.asm", l); !ok || !b.Disabled {
			t.Errorf("line %d: %+v should be kept and not set", l, b)
		}
	}
}

// A breakpoint whose condition the debugger refused is repaired in the same
// session by sending a corrected condition: it is verified and it stops.
func TestRefusedConditionCanBeRepaired(t *testing.T) {
	r := newRig(t, opts{})
	r.start(map[string]any{}, map[string]any{"line": 2, "condition": "A $$ 1"})
	src := map[string]any{"path": r.path("src/main.asm")}
	bad := r.ok("setBreakpoints", map[string]any{"source": src, "breakpoints": []any{map[string]any{"line": 2, "condition": "A $$ 1"}}})
	if b := bad["breakpoints"].([]any)[0].(map[string]any); b["verified"] != false {
		t.Fatalf("a refused condition is unverified: %v", b)
	}
	good := r.ok("setBreakpoints", map[string]any{"source": src, "breakpoints": []any{map[string]any{"line": 2, "condition": "A == 2"}}})
	if b := good["breakpoints"].([]any)[0].(map[string]any); b["verified"] != true {
		t.Fatalf("the corrected condition is verified: %v", b)
	}
	r.waitCall(`AddBreakpoint src/main.asm:2 basic=false cond="A == 2"`, 1)
	if st := r.stopAt(0x0801, debugger.ReasonBreakpoint, 2); st["reason"] != "breakpoint" {
		t.Fatalf("stopped %v", st)
	}
}

// A working breakpoint edited into a setting the debugger refuses is taken
// out of the emulator: unverified with the reason, an event says so, it does
// not stop; the corrected setting makes it verified and active again.
func TestWorkingBreakpointEditedToRefusedSetting(t *testing.T) {
	r := newRig(t, opts{})
	r.start(map[string]any{}, map[string]any{"line": 2, "condition": "A == 2"})
	src := map[string]any{"path": r.path("src/main.asm")}
	set := func(cond string) map[string]any {
		res := r.ok("setBreakpoints", map[string]any{"source": src, "breakpoints": []any{map[string]any{"line": 2, "condition": cond}}})
		return res["breakpoints"].([]any)[0].(map[string]any)
	}
	// The point reaches the emulator after the build event; wait for it.
	waitPoints := func(n int) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for len(r.dbg.Points()) != n {
			if time.Now().After(deadline) {
				t.Fatalf("want %d points in the emulator: %+v", n, r.dbg.Points())
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	waitPoints(1)
	set("A $$ 1")
	// Earlier events may still be queued; take the one about the refusal.
	var ev map[string]any
	for {
		ev = r.event("breakpoint")["breakpoint"].(map[string]any)
		if ev["verified"] == false {
			break
		}
	}
	if ev["message"] == nil {
		t.Fatalf("event after the refusal: %v", ev)
	}
	waitPoints(0)
	if b := set("A == 3"); b["verified"] != true {
		t.Fatalf("the corrected condition is verified: %v", b)
	}
	r.waitCall(`AddBreakpoint src/main.asm:2 basic=false cond="A == 3"`, 1)
	if st := r.stopAt(0x0801, debugger.ReasonBreakpoint, 2); st["reason"] != "breakpoint" {
		t.Fatalf("stopped %v", st)
	}
}

func TestSessionFlow(t *testing.T) {
	r := newRig(t, opts{})
	r.dbg.SetRegs(debugger.Registers{A: 0x12, X: 3, Y: 4, SP: 0xF0, P: 0x24})
	r.start(map[string]any{}, map[string]any{"line": 2}, map[string]any{"line": 3, "condition": "A == 1", "hitCondition": "3"}, map[string]any{"line": 4, "logMessage": "a={A}"})

	// breakpoints in the store: conditions, hit counts and log messages map to the IDE's own
	ctl := r.srv.controller()
	b2, ok := ctl.Breakpoints.Get("src/main.asm", 3)
	if !ok || b2.Condition != "A == 1" || b2.Ignore != 2 {
		t.Fatalf("line 3: %+v %v", b2, ok)
	}
	if b4, _ := ctl.Breakpoints.Get("src/main.asm", 4); b4.Log != "a={A}" {
		t.Fatalf("line 4: %+v", b4)
	}

	st := r.stopAt(0x0801, debugger.ReasonBreakpoint, 2)
	if st["reason"] != "breakpoint" || st["threadId"].(float64) != 1 {
		t.Fatalf("stopped %v", st)
	}

	// call stack: the stop itself when the debugger has no frames
	stk := r.ok("stackTrace", map[string]any{"threadId": 1})
	frames := stk["stackFrames"].([]any)
	f0 := frames[0].(map[string]any)
	if f0["line"].(float64) != 2 || f0["source"].(map[string]any)["path"] != r.path("src/main.asm") || f0["name"] != "start" {
		t.Fatalf("frame %v", f0)
	}
	if f0["instructionPointerReference"] != "0x0801" {
		t.Fatalf("frame %v", f0)
	}

	// scopes and variables
	scopes := r.ok("scopes", map[string]any{"frameId": 1})["scopes"].([]any)
	if len(scopes) < 1 || scopes[0].(map[string]any)["name"] != "Registers" {
		t.Fatalf("scopes %v", scopes)
	}
	vars := r.ok("variables", map[string]any{"variablesReference": refRegisters})["variables"].([]any)
	got := map[string]string{}
	for _, v := range vars {
		m := v.(map[string]any)
		got[m["name"].(string)] = m["value"].(string)
	}
	if got["A"] != "$12 (18)" || got["X"] != "$03 (3)" || got["SP"] != "$F0 (240)" || got["PC"] != "$0801 (2049)" || got["FLAGS"] == "" {
		t.Fatalf("registers %v", got)
	}
	r.fails("variables", map[string]any{"variablesReference": 99})

	// evaluate: registers, labels, addresses; the hover context is strict
	ev := func(expr, ctxName string) (string, string) {
		m := r.call("evaluate", map[string]any{"expression": expr, "context": ctxName})
		if !m.Success {
			return "", m.Message
		}
		return m.body(t)["result"].(string), ""
	}
	if v, e := ev("a", "watch"); v != "$12 (18)" {
		t.Fatalf("a: %q %q", v, e)
	}
	r.dbg.Mem[0xD020] = 0x0E
	if v, e := ev("$d020", "repl"); v != "$0E (14)" {
		t.Fatalf("$d020: %q %q", v, e)
	}
	r.dbg.Mem[0x0801], r.dbg.Mem[0x0802] = 0x34, 0x12
	if v, e := ev("start,w", "watch"); v != "$1234 (4660)" {
		t.Fatalf("start,w: %q %q", v, e)
	}
	if _, e := ev("dec", "hover"); e == "" {
		t.Fatal("a bare word hovers as a number")
	}
	if _, e := ev("nosuchlabel", "watch"); e == "" {
		t.Fatal("unknown label")
	}

	// setVariable
	sv := r.ok("setVariable", map[string]any{"variablesReference": refRegisters, "name": "A", "value": "$7f"})
	if sv["value"] != "$7F (127)" {
		t.Fatalf("setVariable %v", sv)
	}
	r.waitCall("SetRegister A 127", 1)
	r.fails("setVariable", map[string]any{"variablesReference": refRegisters, "name": "A", "value": "$1234"})
	r.fails("setVariable", map[string]any{"variablesReference": refRegisters, "name": "Q", "value": "1"})

	// stepping: line and instruction granularity
	r.ok("next", map[string]any{"threadId": 1})
	r.waitCall("StepOver", 1)
	r.dbg.StopAt(0x0802, debugger.ReasonStep, "src/main.asm", 2)
	r.event("stopped")
	r.ok("stepIn", map[string]any{"threadId": 1, "granularity": "instruction"})
	r.waitCall("StepInto", 1)
	r.dbg.StopAt(0x0803, debugger.ReasonStep, "src/main.asm", 3)
	if st := r.event("stopped"); st["reason"] != "step" {
		t.Fatalf("step stop %v", st)
	}
	r.ok("next", map[string]any{"threadId": 1, "granularity": "instruction"})
	r.waitCall("StepOver", 2)
	r.dbg.StopAt(0x0806, debugger.ReasonStep, "src/main.asm", 4)
	r.event("stopped")
	r.ok("stepOut", map[string]any{"threadId": 1})
	r.waitCall("StepOut", 1)
	calls := strings.Join(r.dbg.Calls(), "|")
	for _, want := range []string{"StepOver", "StepInto", "StepOut"} {
		if !strings.Contains(calls, want) {
			t.Errorf("no %s in %s", want, calls)
		}
	}
	// running: inspection is refused, pause stops it
	r.waitRunning()
	r.fails("stackTrace", map[string]any{"threadId": 1})
	r.fails("readMemory", map[string]any{"memoryReference": "$0801", "count": 1})
	r.ok("pause", map[string]any{"threadId": 1})
	r.waitCall("Pause", 1)
	r.dbg.StopAt(0x0808, debugger.ReasonPause, "src/main.asm", 4)
	if st := r.event("stopped"); st["reason"] != "pause" {
		t.Fatalf("pause stop %v", st)
	}
	// BRK and JAM are exceptions
	r.ok("continue", map[string]any{"threadId": 1})
	r.waitCall("Continue", 1)
	r.dbg.StopAt(0x0900, debugger.ReasonJAM, "", 0)
	if st := r.event("stopped"); st["reason"] != "exception" || !strings.Contains(st["text"].(string), "$0900") {
		t.Fatalf("jam %v", st)
	}
	r.ok("continue", map[string]any{"threadId": 1})
	r.waitCall("Continue", 2)

	// terminate: VICE ends, then the client is told
	r.ok("terminate", nil)
	r.event("terminated")
	r.wantEmulatorEnded()
	r.ok("disconnect", nil)
	select {
	case <-r.done:
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not end after disconnect")
	}
}

func (r *rig) wantEmulatorEnded() {
	r.t.Helper()
	select {
	case <-r.emu.Exited():
	case <-time.After(10 * time.Second):
		r.t.Fatal("the emulator was not stopped")
	}
}

func TestMemoryDisassembleAndCaps(t *testing.T) {
	r := newRig(t, opts{})
	r.start(map[string]any{}, map[string]any{"line": 2})
	r.stopAt(0x0801, debugger.ReasonBreakpoint, 2)
	copy(r.dbg.Mem[0x0801:], []byte{0xA9, 0x01, 0x8D, 0x20, 0xD0, 0x60})
	for i := 0; i < 8; i++ {
		r.dbg.Mem[0xC000+i] = byte(i + 1)
	}

	rd := r.ok("readMemory", map[string]any{"memoryReference": "$C000", "offset": 2, "count": 4})
	data, _ := base64.StdEncoding.DecodeString(rd["data"].(string))
	if rd["address"] != "0xC002" || !bytes.Equal(data, []byte{3, 4, 5, 6}) {
		t.Fatalf("read %v %v", rd, data)
	}
	// a label is an address; 0x notation works
	if rd := r.ok("readMemory", map[string]any{"memoryReference": "start", "count": 2}); rd["address"] != "0x0801" {
		t.Fatalf("label %v", rd)
	}
	// capped at 4096 bytes
	rd = r.ok("readMemory", map[string]any{"memoryReference": "0x1000", "count": 100000})
	if data, _ := base64.StdEncoding.DecodeString(rd["data"].(string)); len(data) != MaxMemory {
		t.Fatalf("cap: %d bytes", len(data))
	}
	// the end of memory
	rd = r.ok("readMemory", map[string]any{"memoryReference": "0xFFFE", "count": 10})
	if data, _ := base64.StdEncoding.DecodeString(rd["data"].(string)); len(data) != 2 || rd["unreadableBytes"].(float64) != 8 {
		t.Fatalf("end: %v", rd)
	}
	r.fails("readMemory", map[string]any{"memoryReference": "nonsense!", "count": 1})
	r.fails("readMemory", map[string]any{"memoryReference": "0x10000", "count": 1})
	r.fails("readMemory", map[string]any{"memoryReference": "$C000", "offset": -0xD000, "count": 1})

	// write
	w := r.ok("writeMemory", map[string]any{"memoryReference": "$C100", "offset": 1, "data": base64.StdEncoding.EncodeToString([]byte{0xAA, 0xBB})})
	if w["bytesWritten"].(float64) != 2 || r.dbg.Mem[0xC101] != 0xAA || r.dbg.Mem[0xC102] != 0xBB {
		t.Fatalf("write %v %x", w, r.dbg.Mem[0xC100:0xC104])
	}
	big := base64.StdEncoding.EncodeToString(make([]byte, MaxMemory+1))
	if m := r.fails("writeMemory", map[string]any{"memoryReference": "$1000", "data": big}); !strings.Contains(m, "4096") {
		t.Fatalf("big write: %q", m)
	}
	ok4096 := base64.StdEncoding.EncodeToString(make([]byte, MaxMemory))
	r.ok("writeMemory", map[string]any{"memoryReference": "$1000", "data": ok4096})
	r.fails("writeMemory", map[string]any{"memoryReference": "$1000", "data": "***"})
	r.fails("writeMemory", map[string]any{"memoryReference": "$1000", "data": ""})
	r.fails("writeMemory", map[string]any{"memoryReference": "0xFFFF", "data": base64.StdEncoding.EncodeToString([]byte{1, 2})})

	// disassemble
	ds := r.ok("disassemble", map[string]any{"memoryReference": "0x0801", "instructionCount": 3})["instructions"].([]any)
	if len(ds) != 3 {
		t.Fatalf("disassemble: %v", ds)
	}
	i0 := ds[0].(map[string]any)
	if i0["address"] != "0x0801" || i0["instruction"] != "LDA #$01" || i0["instructionBytes"] != "A9 01" || i0["symbol"] != "start" || i0["line"].(float64) != 2 {
		t.Fatalf("first %v", i0)
	}
	if i1 := ds[1].(map[string]any); i1["address"] != "0x0803" || !strings.HasPrefix(i1["instruction"].(string), "STA") {
		t.Fatalf("second %v", i1)
	}
	// instructions before the address
	ds = r.ok("disassemble", map[string]any{"memoryReference": "0x0803", "instructionOffset": -1, "instructionCount": 2})["instructions"].([]any)
	if len(ds) != 2 || ds[0].(map[string]any)["address"] != "0x0801" || ds[1].(map[string]any)["address"] != "0x0803" {
		t.Fatalf("before: %v", ds)
	}
	// offset forward
	ds = r.ok("disassemble", map[string]any{"memoryReference": "0x0801", "instructionOffset": 1, "instructionCount": 1})["instructions"].([]any)
	if len(ds) != 1 || ds[0].(map[string]any)["address"] != "0x0803" {
		t.Fatalf("forward: %v", ds)
	}
	r.fails("disassemble", map[string]any{"memoryReference": "0x0801", "instructionCount": 100000})
	r.fails("disassemble", map[string]any{"memoryReference": "0x0801", "instructionCount": 0})
}

func TestBreakpointsByLine(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	r.ok("launch", map[string]any{})
	r.event("initialized")
	src := map[string]any{"path": r.path("src/main.asm")}
	ctl := r.srv.controller()

	// before the build they are not verified
	res := r.ok("setBreakpoints", map[string]any{"source": src, "breakpoints": []any{
		map[string]any{"line": 2}, map[string]any{"line": 3, "condition": "A == 1"},
		map[string]any{"line": 4, "hitCondition": ">= 5"}, map[string]any{"line": 5, "logMessage": "x={X:d}"},
	}})["breakpoints"].([]any)
	if len(res) != 4 {
		t.Fatalf("%v", res)
	}
	for _, b := range res {
		if b.(map[string]any)["verified"] != false {
			t.Errorf("verified before the build: %v", b)
		}
	}
	if b, _ := ctl.Breakpoints.Get("src/main.asm", 4); b.Ignore != 4 {
		t.Fatalf("line 4: %+v", b)
	}
	if b, _ := ctl.Breakpoints.Get("src/main.asm", 5); b.Log != "x={X:d}" {
		t.Fatalf("line 5: %+v", b)
	}
	// a replacing request drops the others
	r.ok("setBreakpoints", map[string]any{"source": src, "breakpoints": []any{map[string]any{"line": 3}}})
	if ctl.Breakpoints.Len() != 1 {
		t.Fatalf("%d breakpoints", ctl.Breakpoints.Len())
	}
	if b, _ := ctl.Breakpoints.Get("src/main.asm", 3); b.Condition != "" || b.Ignore != 0 {
		t.Fatalf("settings were not cleared: %+v", b)
	}
	// a condition VICE cannot take is reported, the breakpoint stays without it
	res = r.ok("setBreakpoints", map[string]any{"source": src, "breakpoints": []any{map[string]any{"line": 3, "condition": "A $$ 1"}}})["breakpoints"].([]any)
	if m := res[0].(map[string]any); m["verified"] != false || !strings.Contains(m["message"].(string), "condition") {
		t.Fatalf("bad condition: %v", m)
	}
	res = r.ok("setBreakpoints", map[string]any{"source": src, "breakpoints": []any{map[string]any{"line": 3, "hitCondition": "often"}}})["breakpoints"].([]any)
	if m := res[0].(map[string]any); m["verified"] != false || !strings.Contains(m["message"].(string), "hit condition") {
		t.Fatalf("bad hit condition: %v", m)
	}
	// the end of the list clears the file
	r.ok("setBreakpoints", map[string]any{"source": src, "breakpoints": []any{}})
	if ctl.Breakpoints.Len() != 0 {
		t.Fatalf("%d breakpoints", ctl.Breakpoints.Len())
	}

	// after the build: line 3 has code, line 40 has none
	r.ok("setBreakpoints", map[string]any{"source": src, "breakpoints": []any{map[string]any{"line": 3}}})
	r.ok("configurationDone", nil)
	r.emu = <-r.sessions
	ev := r.event("breakpoint")["breakpoint"].(map[string]any)
	if ev["verified"] != true || ev["line"].(float64) != 3 {
		t.Fatalf("breakpoint event %v", ev)
	}
	res = r.ok("setBreakpoints", map[string]any{"source": src, "breakpoints": []any{map[string]any{"line": 3}, map[string]any{"line": 40}}})["breakpoints"].([]any)
	if res[0].(map[string]any)["verified"] != true || res[1].(map[string]any)["verified"] != false {
		t.Fatalf("after the build: %v", res)
	}
}

func TestInstructionBreakpoints(t *testing.T) {
	r := newRig(t, opts{})
	r.start(map[string]any{})
	ctl := r.srv.controller()
	res := r.ok("setInstructionBreakpoints", map[string]any{"breakpoints": []any{
		map[string]any{"instructionReference": "0x0801", "condition": "A == 1"},
		map[string]any{"instructionReference": "start", "offset": 2, "hitCondition": "2"},
		map[string]any{"instructionReference": "bad address!"},
	}})["breakpoints"].([]any)
	if len(res) != 3 || res[0].(map[string]any)["verified"] != true || res[2].(map[string]any)["verified"] != false {
		t.Fatalf("%v", res)
	}
	if b, ok := ctl.Breakpoints.GetAddr(0x0801); !ok || b.Condition != "A == 1" {
		t.Fatalf("0801: %+v", b)
	}
	if b, ok := ctl.Breakpoints.GetAddr(0x0803); !ok || b.Ignore != 1 {
		t.Fatalf("0803: %+v", b)
	}
	r.ok("setInstructionBreakpoints", map[string]any{"breakpoints": []any{map[string]any{"instructionReference": "0x0803"}}})
	if _, ok := ctl.Breakpoints.GetAddr(0x0801); ok || ctl.Breakpoints.Len() != 1 {
		t.Fatalf("not replaced: %d", ctl.Breakpoints.Len())
	}
}

func TestSourcePathsStayInTheProject(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	r.ok("launch", map[string]any{})
	outside := filepath.Join(filepath.Dir(r.root), "other", "main.asm")
	for _, p := range []string{
		outside,
		filepath.Join(r.root, "..", "other", "main.asm"),
		filepath.Join(r.root, "src", "..", "..", "x.asm"),
		r.root, // the folder itself is not a file
		"", "relative/main.asm",
		`C:\proj\src\main.asm`, `\\server\share\main.asm`, "/etc/passwd",
		r.root + "/src/bad\x00.asm",
	} {
		m := r.fails("setBreakpoints", map[string]any{"source": map[string]any{"path": p}, "breakpoints": []any{map[string]any{"line": 1}}})
		if m == "" {
			t.Errorf("%q was accepted", p)
		}
	}
	if r.srv.controller().Breakpoints.Len() != 0 {
		t.Fatal("a breakpoint was set outside the project")
	}
	// inside is fine, also with a dot segment
	r.ok("setBreakpoints", map[string]any{"source": map[string]any{"path": r.root + string(filepath.Separator) + "src" + string(filepath.Separator) + "." + string(filepath.Separator) + "main.asm"}, "breakpoints": []any{map[string]any{"line": 2}}})
	if r.srv.controller().Breakpoints.Len() != 1 {
		t.Fatal("not set")
	}
}

func TestSourcePathHelper(t *testing.T) {
	root := filepath.Join(t.TempDir(), "proj")
	if rel, err := sourcePath(root, filepath.Join(root, "src", "a.asm")); err != nil || rel != "src/a.asm" {
		t.Fatalf("%q %v", rel, err)
	}
	if runtime.GOOS == "windows" {
		if rel, err := sourcePath(`C:\proj`, `C:\proj\src\a.asm`); err != nil || rel != "src/a.asm" {
			t.Fatalf("windows: %q %v", rel, err)
		}
		if rel, err := sourcePath(`C:\proj`, `c:\PROJ\src\a.asm`); err != nil || rel != "src/a.asm" {
			t.Fatalf("windows case: %q %v", rel, err)
		}
		if _, err := sourcePath(`C:\proj`, `D:\proj\src\a.asm`); err == nil {
			t.Fatal("another drive")
		}
	}
}

func TestParseHit(t *testing.T) {
	for in, want := range map[string]int{"": 0, "1": 0, "5": 4, "== 5": 4, ">= 3": 2, "> 5": 5, "=7": 6, "0": 0} {
		if got, err := parseHit(in); err != nil || got != want {
			t.Errorf("%q: %d %v, want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"x", "%2", "-1", "5 6", "99999999999"} {
		if _, err := parseHit(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestLogpointsAreOutput(t *testing.T) {
	r := newRig(t, opts{})
	r.start(map[string]any{})
	r.dbg.Log("hello from a logpoint")
	var got string
	deadline := time.After(10 * time.Second)
	for got == "" {
		select {
		case m := <-r.msgs:
			if m.Event == "output" && strings.Contains(string(m.Body), "logpoint") {
				got = m.body(t)["output"].(string)
			}
		case <-deadline:
			t.Fatal("no output")
		}
	}
	if got != "hello from a logpoint\n" {
		t.Fatalf("%q", got)
	}
}

func TestStopOnEntry(t *testing.T) {
	r := newRig(t, opts{})
	r.start(map[string]any{"stopOnEntry": true})
	deadline := time.Now().Add(10 * time.Second)
	for r.dbg.Count("Pause") == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if r.dbg.Count("Pause") != 1 {
		t.Fatalf("no pause: %v", r.dbg.Calls())
	}
	r.dbg.StopAt(0x0801, debugger.ReasonPause, "src/main.asm", 2)
	if st := r.event("stopped"); st["reason"] != "entry" {
		t.Fatalf("%v", st)
	}
}

func TestDisconnectEndsTheEmulator(t *testing.T) {
	r := newRig(t, opts{})
	r.start(map[string]any{})
	r.ok("disconnect", map[string]any{"terminateDebuggee": false})
	select {
	case <-r.done:
		if r.err != nil {
			t.Fatal(r.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not end")
	}
	r.wantEmulatorEnded()
}

func TestInputEndEndsTheEmulatorAfterAnswering(t *testing.T) {
	r := newRig(t, opts{})
	r.start(map[string]any{})
	// requests sent right before the end of the input are answered first
	r.send("threads", nil)
	r.send("threads", nil)
	r.in.Close()
	for i := 0; i < 2; i++ {
		if m := r.recv(); m.Type != "response" || !m.Success {
			t.Fatalf("answer %d: %+v", i, m)
		}
	}
	select {
	case <-r.done:
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not end")
	}
	r.wantEmulatorEnded()
}

func TestInputEndWhileBuilding(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	r.ok("launch", map[string]any{})
	r.ok("configurationDone", nil)
	r.in.Close()
	select {
	case <-r.done:
	case <-time.After(20 * time.Second):
		t.Fatal("the server did not end")
	}
	select {
	case s := <-r.sessions: // started before the end: it must be stopped
		select {
		case <-s.Exited():
		case <-time.After(10 * time.Second):
			t.Fatal("the emulator was left running")
		}
	default:
	}
}

func TestVICEEndsTheSession(t *testing.T) {
	r := newRig(t, opts{})
	r.start(map[string]any{})
	r.emu.Stop() // the user closes the VICE window
	if code := r.event("exited")["exitCode"]; code != 0.0 {
		t.Fatalf("exitCode after a normal end = %v, want 0", code)
	}
	r.event("terminated")
}

// waitCall waits until the fake debugger got n calls that start with prefix.
func (r *rig) waitCall(prefix string, n int) {
	r.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for r.dbg.Count(prefix) < n {
		if time.Now().After(deadline) {
			r.t.Fatalf("no %s (%d): %v", prefix, n, r.dbg.Calls())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// waitRunning waits until the debugger has taken the resume of the last step:
// it learns of it from the session's event queue, a moment after the call.
func (r *rig) waitRunning() {
	r.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if d := r.srv.debugOrNil(); d != nil && !d.Status().Stopped() {
			return
		}
		if time.Now().After(deadline) {
			r.t.Fatal("the debugger did not resume")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestGranularity(t *testing.T) {
	r := newRig(t, opts{})
	r.dbg.LineStep = true // a language with a line map: steps go by source line
	r.start(map[string]any{})
	r.stopAt(0x0801, debugger.ReasonBreakpoint, 2)
	r.ok("next", map[string]any{"threadId": 1})
	r.waitCall("StepLine over", 1)
	r.stopAt(0x0803, debugger.ReasonStep, 3)
	r.ok("next", map[string]any{"threadId": 1, "granularity": "instruction"})
	r.waitCall("StepOver", 1)
	r.stopAt(0x0806, debugger.ReasonStep, 4)
	r.ok("stepIn", map[string]any{"threadId": 1, "granularity": "statement"})
	r.waitCall("StepLine into", 1)
	if r.dbg.Count("StepInto") != 0 {
		t.Fatalf("%v", r.dbg.Calls())
	}
}
