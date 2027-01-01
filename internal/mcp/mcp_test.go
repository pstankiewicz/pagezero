package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"pagezero/internal/build/builtin"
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
	"pagezero/internal/vice"
)

const (
	goodSrc = `* = $0801
start   lda #1
        sta $d020
        rts
; @test "stores one" call start expect a=1 mem[$d020]=1 cycles<=20
`
	tomlOne = "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/main.asm\"]\n"
)

func mkProject(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// fakeSession is an emulator that ends when told to.
type fakeSession struct {
	done chan struct{}
	once sync.Once
	out  string // what Output gives
	err  error  // what ExitErr gives (set before Stop)
}

func (s *fakeSession) Stop() error             { s.once.Do(func() { close(s.done) }); return nil }
func (s *fakeSession) Exited() <-chan struct{} { return s.done }
func (s *fakeSession) ExitErr() error          { return s.err }
func (s *fakeSession) Output() string          { return s.out }

// rig is a server on pipes with a fake emulator and a fake debugger.
type rig struct {
	t        *testing.T
	root     string
	srv      *Server
	in       *io.PipeWriter
	out      *bufio.Reader
	done     chan error
	next     int
	trusted  bool
	dbg      *idetest.Session
	sessions chan *fakeSession
	warps    []bool // the calls of SetWarp
	// drives are the calls of SetDrive8 (true: off); driveErr is what it
	// answers.
	drives   []bool
	driveErr error
	// cfgs are the configurations VICE was launched with, guarded by cfgMu;
	// output is what the fake emulator prints.
	cfgMu  sync.Mutex
	cfgs   []vice.Config
	typed  []string // see opts.typeGuest
	output string
	// attachErr makes the debugger attach fail, and exitErr is how the fake
	// emulator then ends (set before the run).
	attachErr, exitErr error
	// slow is how long a call may take before the test gives up (default 20 s).
	slow time.Duration
}

type opts struct {
	files     map[string]string
	untrusted bool
	// set changes the settings the server reads.
	set func(*settings.Settings)
	// idle is the server's idle timeout (zero: none).
	idle time.Duration
	// typeGuest gives the controller a TypeGuest that records what it was
	// asked to wait for and type in rig.typed ("ready|keys").
	typeGuest bool
}

func newRig(t *testing.T, o opts) *rig {
	t.Helper()
	if o.files == nil {
		o.files = map[string]string{"pagezero.toml": tomlOne, "src/main.asm": goodSrc}
	}
	root := mkProject(t, o.files)
	r := &rig{t: t, root: root, dbg: idetest.New(), sessions: make(chan *fakeSession, 4)}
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
	if o.set != nil {
		o.set(&set)
	}
	env := cli.Env{
		LoadSettings: func() (settings.Settings, error) { return set, nil },
		NewController: func(wake func()) *ide.Controller {
			deps := ide.Deps{
				LoadSettings: func() (settings.Settings, error) { return set, nil },
				SettingsPath: func() (string, error) { return "settings.toml", nil },
				Build:        build.Build,
				Compilers:    builtin.Compilers(),
				Launch: func(_ context.Context, cfg vice.Config, _ vice.Program) (ide.Session, error) {
					r.cfgMu.Lock()
					r.cfgs = append(r.cfgs, cfg)
					s := &fakeSession{done: make(chan struct{}), out: r.output, err: r.exitErr}
					r.cfgMu.Unlock()
					r.sessions <- s
					return s, nil
				},
				Attach: func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) {
					if r.attachErr != nil {
						return nil, r.attachErr
					}
					return r.dbg, nil
				},
				Shutdown: func() error { return nil },
				SetWarp:  func(_ context.Context, _ ide.Session, on bool) error { r.warps = append(r.warps, on); return nil },
				SetDrive8: func(_ context.Context, _ ide.Session, off bool) error {
					r.cfgMu.Lock()
					defer r.cfgMu.Unlock()
					r.drives = append(r.drives, off)
					return r.driveErr
				},
			}
			if o.typeGuest {
				deps.TypeGuest = func(_ context.Context, _ ide.Session, ready, keys string, _ time.Duration) error {
					r.cfgMu.Lock()
					r.typed = append(r.typed, ready+"|"+keys)
					r.cfgMu.Unlock()
					return nil
				}
			}
			return ide.NewController(deps, wake)
		},
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	r.in, r.out = inW, bufio.NewReader(outR)
	r.srv = NewServer(Config{Dir: root, Version: "test", Env: env, IdleTimeout: o.idle}, outW)
	r.done = make(chan error, 1)
	go func() {
		err := r.srv.Serve(context.Background(), inR)
		outW.Close()
		r.done <- err
	}()
	t.Cleanup(func() {
		inW.Close()
		select {
		case <-r.done:
		case <-time.After(5 * time.Second):
			t.Error("the server did not end")
		}
	})
	return r
}

type resp struct {
	ID     json.RawMessage `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

func (r *rig) sendRaw(line string) {
	r.t.Helper()
	if _, err := io.WriteString(r.in, line+"\n"); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) read() resp {
	r.t.Helper()
	ch := make(chan resp, 1)
	go func() {
		line, err := r.out.ReadBytes('\n')
		if err != nil {
			ch <- resp{}
			return
		}
		var x resp
		if err := json.Unmarshal(line, &x); err != nil {
			r.t.Errorf("bad output %q", line)
		}
		ch <- x
	}()
	select {
	case x := <-ch:
		return x
	case <-time.After(max(r.slow, 20*time.Second)):
		r.t.Fatal("no answer")
		return resp{}
	}
}

func (r *rig) call(method string, params any) resp {
	r.t.Helper()
	r.next++
	b, _ := json.Marshal(params)
	r.sendRaw(`{"jsonrpc":"2.0","id":` + itoa(r.next) + `,"method":"` + method + `","params":` + string(b) + `}`)
	return r.read()
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func (r *rig) init() {
	r.t.Helper()
	if x := r.call("initialize", map[string]any{"protocolVersion": "2025-06-18"}); x.Error != nil {
		r.t.Fatalf("initialize: %+v", x.Error)
	}
	r.sendRaw(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
}

// tool calls a tool and returns its result map.
func (r *rig) tool(name string, args any) (res map[string]any, isErr bool, text string) {
	r.t.Helper()
	x := r.call("tools/call", map[string]any{"name": name, "arguments": args})
	if x.Error != nil {
		r.t.Fatalf("%s: protocol error %+v", name, x.Error)
	}
	var m struct {
		Content           []struct{ Text string } `json:"content"`
		StructuredContent map[string]any          `json:"structuredContent"`
		IsError           bool                    `json:"isError"`
	}
	if err := json.Unmarshal(x.Result, &m); err != nil || len(m.Content) != 1 {
		r.t.Fatalf("%s: bad result %s", name, x.Result)
	}
	return m.StructuredContent, m.IsError, m.Content[0].Text
}

func (r *rig) ok(name string, args any) map[string]any {
	r.t.Helper()
	res, isErr, text := r.tool(name, args)
	if isErr {
		r.t.Fatalf("%s failed: %s", name, text)
	}
	return res
}

func TestLifecycle(t *testing.T) {
	r := newRig(t, opts{})
	if x := r.call("tools/list", map[string]any{}); x.Error == nil || x.Error.Code != codeNotInitialized {
		t.Fatalf("tools/list before initialize: %+v", x)
	}
	if x := r.call("ping", nil); x.Error != nil {
		t.Fatalf("ping: %+v", x.Error)
	}
	x := r.call("initialize", map[string]any{"protocolVersion": "1999-01-01"})
	var ini struct {
		ProtocolVersion string
		ServerInfo      struct{ Name, Version string }
		Capabilities    map[string]any
	}
	if err := json.Unmarshal(x.Result, &ini); err != nil || ini.ServerInfo.Name != "pagezero" || ini.ServerInfo.Version != "test" ||
		ini.ProtocolVersion != "2025-06-18" || ini.Capabilities["tools"] == nil {
		t.Fatalf("initialize: %s", x.Result)
	}
	r.sendRaw(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	x = r.call("tools/list", nil)
	var list struct {
		Tools []struct {
			Name        string
			InputSchema map[string]any
		}
	}
	if err := json.Unmarshal(x.Result, &list); err != nil || len(list.Tools) != len(allTools) {
		t.Fatalf("tools/list: %s", x.Result)
	}
	for _, tl := range list.Tools {
		if tl.InputSchema["type"] != "object" {
			t.Errorf("%s: no object schema", tl.Name)
		}
	}
	if x := r.call("nope/nothing", nil); x.Error == nil || x.Error.Code != codeMethodNotFound {
		t.Fatalf("unknown method: %+v", x)
	}
	if x := r.call("tools/call", map[string]any{"name": "rm_rf"}); x.Error == nil || x.Error.Code != codeInvalidParams {
		t.Fatalf("unknown tool: %+v", x)
	}
	if x := r.call("tools/call", map[string]any{}); x.Error == nil || x.Error.Code != codeInvalidParams {
		t.Fatalf("no tool name: %+v", x)
	}
}

func TestBadInput(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	cases := []struct {
		line string
		code int
	}{
		{`not json`, codeParse},
		{`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`, codeInvalidRequest},
		{`{"jsonrpc":"2.0","id":null,"method":"ping"}`, codeInvalidRequest},
		{`{"jsonrpc":"2.0","id":{"a":1},"method":"ping"}`, codeInvalidRequest},
		{`{"jsonrpc":"1.0","id":9,"method":"ping"}`, codeInvalidRequest},
		{`{"jsonrpc":"2.0","id":9}`, codeInvalidRequest},
		{`{"jsonrpc":"2.0","id":9,"method":"ping","params":[1]}`, codeInvalidParams},
		{`{"jsonrpc":"2.0","id":9,"method":"` + strings.Repeat("x", MaxMessage) + `"}`, codeInvalidRequest},
	}
	for _, c := range cases {
		r.sendRaw(c.line)
		x := r.read()
		if x.Error == nil || x.Error.Code != c.code {
			t.Errorf("%.60q: %+v, want code %d", c.line, x.Error, c.code)
		}
	}
	// still alive after all that
	if x := r.call("ping", nil); x.Error != nil {
		t.Fatalf("ping: %+v", x.Error)
	}
	// a notification gets no answer, a string id is echoed
	r.sendRaw(`{"jsonrpc":"2.0","method":"notifications/unknown"}`)
	r.sendRaw(`{"jsonrpc":"2.0","id":"abc","method":"ping"}`)
	if x := r.read(); string(x.ID) != `"abc"` {
		t.Fatalf("id %s", x.ID)
	}
	// bad tool arguments are a tool error the model can read
	_, isErr, text := r.tool("read_file", map[string]any{"path": "a", "bogus": 1})
	if !isErr || !strings.Contains(text, "Bad arguments") {
		t.Fatalf("bad arguments: %v %q", isErr, text)
	}
}

func TestProjectInfoWorksUntrusted(t *testing.T) {
	r := newRig(t, opts{untrusted: true})
	r.init()
	info := r.ok("project_info", nil)
	if info["trusted"] != false || info["name"] != "demo" || info["machine"] != "c64" || info["how_to_trust"] == nil {
		t.Fatalf("%v", info)
	}
	targets := info["targets"].([]any)
	if len(targets) != 1 || targets[0].(map[string]any)["name"] != "main" {
		t.Fatalf("%v", targets)
	}
	if pz, ok := info["pagezero"].(map[string]any); !ok || pz["version"] == nil {
		t.Errorf("no build information: %v", info["pagezero"])
	}
}

func TestUntrustedRefusesEverythingElse(t *testing.T) {
	r := newRig(t, opts{untrusted: true})
	r.init()
	calls := map[string]any{
		"list_files": nil, "read_file": map[string]any{"path": "src/main.asm"},
		"write_file": map[string]any{"path": "x.asm", "content": "x"},
		"build":      nil, "test": nil, "memory_doc": map[string]any{"address": "$d020"},
		"asm_info": map[string]any{"code": "nop"}, "run": nil, "stop": nil, "pause": nil, "resume": nil,
		"registers": nil, "read_memory": map[string]any{"address": 0, "length": 1},
		"write_memory":   map[string]any{"address": 0, "bytes": "00"},
		"set_breakpoint": map[string]any{"address": 1}, "clear_breakpoint": map[string]any{"address": 1},
		"step": nil, "wait_stop": nil, "screen": nil, "wait_for_screen": map[string]any{"text": "x"},
		"type": map[string]any{"text": "x"}, "listing": nil, "export_listing": nil, "game_test": nil, "basic_cost": nil, "profile": nil,
		"answer_keys": map[string]any{"keys": []string{"a"}},
		"basic_heap":  nil, "vice_log": nil, "type_in_check": nil, "drive": map[string]any{"drive8": "off"},
	}
	for _, tl := range allTools {
		if tl.open {
			continue
		}
		args, ok := calls[tl.name]
		if !ok {
			t.Fatalf("no untrusted case for %s", tl.name)
		}
		_, isErr, text := r.tool(tl.name, args)
		if !isErr || !strings.Contains(text, "not trusted") || !strings.Contains(text, "Trust Project Folder") {
			t.Errorf("%s: %v %q", tl.name, isErr, text)
		}
	}
	if _, err := os.Stat(filepath.Join(r.root, "x.asm")); err == nil {
		t.Fatal("an untrusted write happened")
	}
	if len(r.sessions) != 0 {
		t.Fatal("an untrusted run launched")
	}
}

func TestFiles(t *testing.T) {
	r := newRig(t, opts{files: map[string]string{
		"pagezero.toml": tomlOne, "src/main.asm": goodSrc, "crlf.asm": "a\r\nb\r\n", ".git/config": "x", "bin.dat": "a\x00b",
	}})
	r.init()
	ls := r.ok("list_files", nil)
	var paths []string
	for _, e := range ls["entries"].([]any) {
		paths = append(paths, e.(map[string]any)["path"].(string))
	}
	joined := strings.Join(paths, ",")
	if !strings.Contains(joined, "src/main.asm") || strings.Contains(joined, ".git") {
		t.Fatalf("list %v", paths)
	}
	if sub := r.ok("list_files", map[string]any{"dir": "src"}); len(sub["entries"].([]any)) != 1 {
		t.Fatalf("sub %v", sub)
	}
	rd := r.ok("read_file", map[string]any{"path": "src/main.asm"})
	if rd["content"] != goodSrc || rd["truncated"] != false {
		t.Fatalf("read %v", rd)
	}
	if rd := r.ok("read_file", map[string]any{"path": "src/main.asm", "max_bytes": 5}); rd["truncated"] != true || len(rd["content"].(string)) != 5 {
		t.Fatalf("cut %v", rd)
	}
	if _, isErr, text := r.tool("read_file", map[string]any{"path": "bin.dat"}); !isErr || !strings.Contains(text, "binary") {
		t.Fatalf("binary: %v %q", isErr, text)
	}
	if _, isErr, _ := r.tool("read_file", map[string]any{"path": "nope.asm"}); !isErr {
		t.Fatal("missing file read")
	}

	// write: new file with a new folder, atomic, no temp left
	w := r.ok("write_file", map[string]any{"path": "lib/new.asm", "content": "nop\n"})
	if w["created"] != true {
		t.Fatalf("%v", w)
	}
	if b, _ := os.ReadFile(filepath.Join(r.root, "lib", "new.asm")); string(b) != "nop\n" {
		t.Fatalf("content %q", b)
	}
	// CRLF stays
	r.ok("write_file", map[string]any{"path": "crlf.asm", "content": "x\ny\n"})
	if b, _ := os.ReadFile(filepath.Join(r.root, "crlf.asm")); string(b) != "x\r\ny\r\n" {
		t.Fatalf("crlf %q", b)
	}
	ents, _ := os.ReadDir(r.root)
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("temp file left: %s", e.Name())
		}
	}
	// refused kinds
	for _, p := range []string{"run.sh", "tool.EXE", "scripts/x.lua", "a.jar", ".git/hooks/pre-commit", ".GIT/x"} {
		if _, isErr, _ := r.tool("write_file", map[string]any{"path": p, "content": "x"}); !isErr {
			t.Errorf("write %s was allowed", p)
		}
	}
	if _, isErr, _ := r.tool("write_file", map[string]any{"path": "src", "content": "x"}); !isErr {
		t.Error("wrote over a folder")
	}
	if _, isErr, _ := r.tool("write_file", map[string]any{"path": "n.asm", "content": "a\x00"}); !isErr {
		t.Error("NUL accepted")
	}
	if _, isErr, _ := r.tool("write_file", map[string]any{"path": "big.asm", "content": strings.Repeat("a", maxWrite+1)}); !isErr {
		t.Error("huge write accepted")
	}
}

func TestPathEscapes(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := newRig(t, opts{})
	r.init()
	paths := []string{
		"../secret.txt", "../../etc/passwd", "src/../../x", "/etc/passwd", outside + "/secret.txt",
		`C:\Windows\win.ini`, "C:/Windows/win.ini", `..\secret.txt`, `\\server\share\x`, "src/./../../x", "", "a//b", "CON", "x:y",
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(outside, filepath.Join(r.root, "link")); err != nil {
			t.Skip("no symbolic links")
		}
		if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(r.root, "flink.txt")); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, "link/secret.txt", "flink.txt", "link/new.txt")
	}
	for _, p := range paths {
		for _, tn := range []string{"read_file", "write_file"} {
			args := map[string]any{"path": p}
			if tn == "write_file" {
				args["content"] = "pwned"
			}
			if _, isErr, _ := r.tool(tn, args); !isErr {
				t.Errorf("%s %q was allowed", tn, p)
			}
		}
	}
	if _, isErr, _ := r.tool("list_files", map[string]any{"dir": ".."}); !isErr {
		t.Error("list of the parent")
	}
	if runtime.GOOS != "windows" {
		if _, isErr, _ := r.tool("list_files", map[string]any{"dir": "link"}); !isErr {
			t.Error("list through a link")
		}
	}
	if b, _ := os.ReadFile(filepath.Join(outside, "secret.txt")); string(b) != "secret" {
		t.Fatalf("outside file changed: %q", b)
	}
	if _, err := os.Stat(filepath.Join(outside, "new.txt")); err == nil {
		t.Fatal("file created outside")
	}
}

func TestWriteProjectFileRules(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	bad := []string{
		tomlOne + "command = \"rm -rf /\"\n",
		"name = \"x\"\n[[targets]]\nname = \"main\"\nsources = [\"a.asm\"]\nexe = \"/bin/sh\"\n",
		"name = \"x\"\n[[targets]]\nname = \"main\"\nsources = [\"a.asm\"]\nprog8c = \"tools/evil.jar\"\n",
		"this is not toml [[",
		"name = \"x\"\n[[targets]]\nname = \"main\"\nsources = [\"../a.asm\"]\n",
	}
	for _, c := range bad {
		if _, isErr, text := r.tool("write_file", map[string]any{"path": "pagezero.toml", "content": c}); !isErr {
			t.Errorf("accepted %q: %s", c, text)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(r.root, "pagezero.toml")); string(b) != tomlOne {
		t.Fatalf("pagezero.toml changed: %q", b)
	}
	good := tomlOne + "default_profile = \"release\"\n"
	good = "default_profile = \"release\"\n" + tomlOne
	r.ok("write_file", map[string]any{"path": "pagezero.toml", "content": good})
	if b, _ := os.ReadFile(filepath.Join(r.root, "pagezero.toml")); string(b) != good {
		t.Fatalf("pagezero.toml not written: %q", b)
	}
}

func TestBuildAndTest(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	b := r.ok("build", nil)
	if b["ok"] != true || b["output"] != "build/main.prg" {
		t.Fatalf("build %v", b)
	}
	if _, err := os.Stat(filepath.Join(r.root, "build", "main.prg")); err != nil {
		t.Fatal(err)
	}
	tr := r.ok("test", nil)
	if tr["passed"].(float64) != 1 || tr["failed"].(float64) != 0 {
		t.Fatalf("test %v", tr)
	}
	if tr := r.ok("test", map[string]any{"pattern": "nomatch"}); len(tr["tests"].([]any)) != 0 {
		t.Fatalf("pattern %v", tr)
	}
	// a broken source: the problems come back as a list, not as a tool error
	r.ok("write_file", map[string]any{"path": "src/main.asm", "content": "* = $0801\n ldaa #1\n"})
	b = r.ok("build", map[string]any{"rebuild": true})
	probs, _ := b["problems"].([]any)
	if b["ok"] != false || len(probs) == 0 || probs[0].(map[string]any)["file"] != "src/main.asm" {
		t.Fatalf("broken build %v", b)
	}
	if _, isErr, _ := r.tool("build", map[string]any{"target": "nope"}); !isErr {
		t.Fatal("unknown target")
	}
}

func TestMemoryDocAndAsmInfo(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	for _, a := range []any{"$d020", "0xD020", 53280, "53280"} {
		m := r.ok("memory_doc", map[string]any{"address": a})
		if m["name"] != "EXTCOL" || m["hex"] != "$D020" {
			t.Fatalf("%v: %v", a, m)
		}
	}
	if _, isErr, _ := r.tool("memory_doc", map[string]any{"address": 70000}); !isErr {
		t.Fatal("address out of range")
	}
	if _, isErr, _ := r.tool("memory_doc", map[string]any{"address": true}); !isErr {
		t.Fatal("bool address")
	}
	a := r.ok("asm_info", map[string]any{"code": "lda #1\nsta $d020,x\nbne *"})
	if a["bytes"].(float64) != 7 || a["ok"] != true {
		t.Fatalf("%v", a)
	}
	items := a["items"].([]any)
	if items[1].(map[string]any)["cycles"] != "5" || items[2].(map[string]any)["cycles"] != "2+" || items[0].(map[string]any)["address"] != "$C000" {
		t.Fatalf("%v", items)
	}
	if _, isErr, text := r.tool("asm_info", map[string]any{"code": "ldaa #1"}); !isErr || !strings.Contains(text, "assemble") {
		t.Fatalf("%v %q", isErr, text)
	}
	_, isErr, text := r.tool("asm_info", map[string]any{"code": "lda #1\n@1 dex\nbne @1"})
	if !isErr || !strings.Contains(text, "line 2, column 1: error:") || !strings.Contains(text, "line 3, column 5: error:") ||
		!strings.Contains(text, "must start with a letter") {
		t.Fatalf("%v %q", isErr, text)
	}
	_, _, text = r.tool("asm_info", map[string]any{"code": "lda #1\n_1 dex\nbne @1", "dialect": "64tass"})
	if !strings.Contains(text, "starts with _") {
		t.Fatalf("%q", text)
	}
}

func TestDebugTools(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{})
	r.init()
	r.dbg.Mem[0x0400] = 0x41
	if _, isErr, text := r.tool("registers", nil); !isErr || !strings.Contains(text, "run first") {
		t.Fatalf("registers without session: %q", text)
	}
	bp := r.ok("set_breakpoint", map[string]any{"file": "src/main.asm", "line": 2})
	if bp["set"] != true {
		t.Fatalf("%v", bp)
	}
	r.ok("set_breakpoint", map[string]any{"file": "src/main.asm", "line": 2}) // twice: still one
	if n := r.ok("set_breakpoint", map[string]any{"address": "$c000"})["breakpoints"].(float64); n != 2 {
		t.Fatalf("breakpoints %v", n)
	}
	if n := r.ok("clear_breakpoint", map[string]any{"address": 49152})["breakpoints"].(float64); n != 1 {
		t.Fatalf("breakpoints %v", n)
	}
	for _, bad := range []map[string]any{{}, {"address": 1, "file": "a", "line": 1}, {"file": "../x", "line": 1}, {"file": `C:\x`, "line": 1}} {
		if _, isErr, _ := r.tool("set_breakpoint", bad); !isErr {
			t.Errorf("accepted %v", bad)
		}
	}

	run := r.ok("run", nil)
	if run["started"] != true || run["output"] != "build/main.prg" {
		t.Fatalf("run %v", run)
	}
	if _, isErr, text := r.tool("run", nil); !isErr || !strings.Contains(text, "already running") {
		t.Fatalf("second run: %q", text)
	}
	// the fake program runs; stop it at a breakpoint
	r.dbg.StopAt(0x0801, debugger.ReasonBreakpoint, "src/main.asm", 2)
	ws := r.ok("wait_stop", map[string]any{"timeout_seconds": 5})
	if ws["state"] != "stopped" || ws["timed_out"] != false || ws["line"].(float64) != 2 {
		t.Fatalf("wait_stop %v", ws)
	}
	reg := r.ok("registers", nil)
	if reg["pc_hex"] != "$0801" {
		t.Fatalf("registers %v", reg)
	}
	mem := r.ok("read_memory", map[string]any{"address": "$0400", "length": 2})
	if mem["hex"] != "4100" {
		t.Fatalf("memory %v", mem)
	}
	for _, bad := range []map[string]any{{"address": 0, "length": 0}, {"address": 0, "length": 4097}, {"address": 65535, "length": 2}} {
		if _, isErr, _ := r.tool("read_memory", bad); !isErr {
			t.Errorf("accepted %v", bad)
		}
	}
	go func() {
		for r.dbg.Count("StepOver") == 0 {
			time.Sleep(5 * time.Millisecond)
		}
		r.dbg.StopAt(0x0803, debugger.ReasonStep, "src/main.asm", 3)
	}()
	st := r.ok("step", map[string]any{"mode": "over"})
	if st["state"] != "stopped" || st["line"].(float64) != 3 {
		t.Fatalf("step %v", st)
	}
	if _, isErr, _ := r.tool("step", map[string]any{"mode": "sideways"}); !isErr {
		t.Fatal("bad step mode")
	}
	if rs := r.ok("resume", nil); rs["state"] == "stopped" {
		t.Fatalf("resume %v", rs)
	}
	if ws := r.ok("wait_stop", map[string]any{"timeout_seconds": 1}); ws["timed_out"] != true {
		t.Fatalf("running program: %v", ws)
	}
	// A live emulator, a running program: the refusal says to pause, not that
	// the emulator is gone.
	for _, tl := range []string{"read_memory", "registers"} {
		var args any
		if tl == "read_memory" {
			args = map[string]any{"address": "$0400", "length": 2}
		}
		_, isErr, text := r.tool(tl, args)
		if !isErr || !strings.Contains(text, "Call pause first") || strings.Contains(text, "run to start") || strings.Contains(text, "no emulator") {
			t.Fatalf("%s while running: %v %q", tl, isErr, text)
		}
	}
	if _, isErr, _ := r.tool("wait_stop", map[string]any{"timeout_seconds": 31}); !isErr {
		t.Fatal("timeout over 30 s")
	}
	go func() {
		for r.dbg.Count("Pause") == 0 {
			time.Sleep(5 * time.Millisecond)
		}
		r.dbg.StopAt(0x0805, debugger.ReasonPause, "src/main.asm", 4)
	}()
	if p := r.ok("pause", nil); p["state"] != "stopped" {
		t.Fatalf("pause %v", p)
	}
	if s := r.ok("stop", nil); s["stopped"] != true {
		t.Fatalf("stop %v", s)
	}
	em := <-r.sessions
	select {
	case <-em.Exited():
	case <-time.After(5 * time.Second):
		t.Fatal("the emulator was not stopped")
	}
	if s := r.ok("stop", nil); s["stopped"] != false {
		t.Fatalf("stop twice %v", s)
	}
}

func TestEndOfInputEndsTheEmulator(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{})
	r.init()
	r.ok("run", nil)
	em := <-r.sessions
	r.in.Close() // stdin EOF
	select {
	case err := <-r.done:
		if err != nil {
			t.Fatalf("Serve: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not end")
	}
	select {
	case <-em.Exited():
	default:
		t.Fatal("the emulator is still running")
	}
	r.done <- nil // for the cleanup
}

func TestCancelEndsAWait(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{})
	r.init()
	r.ok("run", nil)
	r.sendRaw(`{"jsonrpc":"2.0","id":900,"method":"tools/call","params":{"name":"wait_stop","arguments":{"timeout_seconds":30}}}`)
	time.Sleep(100 * time.Millisecond)
	r.sendRaw(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":900}}`)
	// the next request is answered quickly although the wait had 30 s
	start := time.Now()
	if x := r.call("ping", nil); x.Error != nil || time.Since(start) > 5*time.Second {
		t.Fatalf("ping %+v after %v", x, time.Since(start))
	}
}

// pause and stop skip the one-at-a-time slot: they answer while wait_stop
// holds it, and they end that wait.
func TestPauseAnswersWhileWaitStopWaits(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{})
	r.init()
	r.ok("run", nil)
	r.sendRaw(`{"jsonrpc":"2.0","id":900,"method":"tools/call","params":{"name":"wait_stop","arguments":{"timeout_seconds":30}}}`)
	time.Sleep(100 * time.Millisecond)
	go func() {
		for r.dbg.Count("Pause") == 0 {
			time.Sleep(5 * time.Millisecond)
		}
		r.dbg.StopAt(0x0805, debugger.ReasonPause, "src/main.asm", 4)
	}()
	start := time.Now()
	r.sendRaw(`{"jsonrpc":"2.0","id":901,"method":"tools/call","params":{"name":"pause","arguments":{}}}`)
	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		x := r.read()
		seen[string(x.ID)] = true
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("pause and wait_stop answered after %v", d)
	}
	if !seen["900"] || !seen["901"] {
		t.Fatalf("answers: %v", seen)
	}
}

func TestStdoutIsProtocolOnly(t *testing.T) {
	var buf bytes.Buffer
	srv := NewServer(Config{Dir: t.TempDir(), Env: cli.Env{LoadSettings: func() (settings.Settings, error) { return settings.Default(), nil }}}, &buf)
	in := strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}\n\n{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"ping\"}")
	if err := srv.Serve(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("output %q", buf.String())
	}
	for _, l := range lines {
		var v map[string]any
		if json.Unmarshal([]byte(l), &v) != nil || v["jsonrpc"] != "2.0" {
			t.Fatalf("not a message: %q", l)
		}
	}
}

func TestRunArguments(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8") // the texts follow the system language
	var out, errOut bytes.Buffer
	if code := Run([]string{"-x"}, strings.NewReader(""), &out, &errOut, "t"); code != cli.ExitUsage {
		t.Fatalf("code %d", code)
	}
	if code := Run([]string{t.TempDir()}, strings.NewReader(""), &out, &errOut, "t"); code != cli.ExitUsage || !strings.Contains(errOut.String(), "no pagezero.toml") {
		t.Fatalf("code %d %q", code, errOut.String())
	}
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne})
	if code := Run([]string{root}, strings.NewReader(""), &out, &errOut, "t"); code != cli.ExitOK || out.Len() != 0 {
		t.Fatalf("code %d, output %q", code, out.String())
	}
}

func TestEOFStillAnswersPendingCalls(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	for i := 1; i <= 3; i++ {
		r.sendRaw(`{"jsonrpc":"2.0","id":` + itoa(100+i) + `,"method":"tools/call","params":{"name":"build","arguments":{}}}`)
	}
	r.sendRaw(`{"jsonrpc":"2.0","id":200,"method":"tools/call","params":{"name":"test","arguments":{}}}`)
	r.in.Close() // stdin EOF at once
	seen := map[string]bool{}
	for i := 0; i < 4; i++ {
		x := r.read()
		if x.Error != nil || len(x.Result) == 0 {
			t.Fatalf("answer %d: %+v", i, x)
		}
		seen[string(x.ID)] = true
	}
	if len(seen) != 4 || !seen["101"] || !seen["200"] {
		t.Fatalf("answers %v", seen)
	}
	select {
	case <-r.done:
	case <-time.After(15 * time.Second):
		t.Fatal("the server did not end")
	}
	r.done <- nil
}

func TestUntrustedLookupsWork(t *testing.T) {
	r := newRig(t, opts{untrusted: true})
	r.init()
	_, isErr, text := r.tool("memory_doc", map[string]any{"address": "$d020"})
	if isErr || !strings.Contains(text, "D020") && !strings.Contains(strings.ToLower(text), "d020") {
		t.Errorf("memory_doc untrusted: %v %q", isErr, text)
	}
	if _, isErr, text := r.tool("asm_info", map[string]any{"code": "lda #1\nrts"}); isErr {
		t.Errorf("asm_info untrusted: %q", text)
	}
	// What reads the project or runs something is still refused.
	if _, isErr, text := r.tool("read_file", map[string]any{"path": "src/main.asm"}); !isErr || !strings.Contains(text, "not trusted") {
		t.Errorf("read_file untrusted: %v %q", isErr, text)
	}
}

func TestBadArgumentsNameTheArgument(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	for _, c := range []struct {
		tool string
		args any
		want string
	}{
		{"read_file", map[string]any{"path": 5}, `"path" must be a string (got a number)`},
		{"read_file", map[string]any{"path": "a", "max_bytes": "x"}, `"max_bytes" must be an integer (got a string)`},
		{"read_file", map[string]any{"nope": 1}, `there is no argument "nope"`},
	} {
		_, isErr, text := r.tool(c.tool, c.args)
		if !isErr || !strings.Contains(text, c.want) || strings.Contains(text, "Go struct") || strings.Contains(text, "json:") {
			t.Errorf("%s %v: %v %q", c.tool, c.args, isErr, text)
		}
	}
}

func TestResultsAreNotHTMLEscaped(t *testing.T) {
	r := newRig(t, opts{untrusted: true})
	r.init()
	r.sendRaw(`{"jsonrpc":"2.0","id":77,"method":"tools/call","params":{"name":"build","arguments":{}}}`)
	line, err := r.out.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(line, "\\u003e") || !strings.Contains(line, "File > Trust Project Folder") {
		t.Errorf("escaped output: %s", line)
	}
}

func TestTrustTextShowsTheEndOfALongPath(t *testing.T) {
	root := "/Users/someone/" + strings.Repeat("deep/", 60) + "myproject"
	text := trustText(root)
	if !strings.Contains(text, `/myproject"`) || strings.Contains(text, strings.Repeat("deep/", 60)) {
		t.Errorf("%q", text)
	}
	short := trustText("/tmp/proj")
	if !strings.Contains(short, `"/tmp/proj"`) {
		t.Errorf("%q", short)
	}
}

func TestRunMissingFolderAndHelp(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8") // the texts follow the system language
	var out, errOut bytes.Buffer
	missing := filepath.Join(t.TempDir(), "nonexist")
	if code := Run([]string{missing}, strings.NewReader(""), &out, &errOut, "t"); code != cli.ExitUsage ||
		!strings.Contains(errOut.String(), "does not exist") || strings.Contains(errOut.String(), "no pagezero.toml") {
		t.Errorf("missing: %d %q", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := Run([]string{"--help"}, strings.NewReader(""), &out, &errOut, "t"); code != cli.ExitOK ||
		out.String() != cli.ServerUsage("mcp")+"\n" || errOut.Len() != 0 {
		t.Errorf("help: %d %q %q", code, out.String(), errOut.String())
	}
}

func TestWriteFileKeepsHardLinkSymlinkAndMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links and permission bits")
	}
	r := newRig(t, opts{})
	r.init()
	a := filepath.Join(r.root, "a.asm")
	if err := os.WriteFile(a, []byte("old\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(a, filepath.Join(r.root, "hard.asm")); err != nil {
		t.Skip("no hard links:", err)
	}
	if err := os.Symlink("a.asm", filepath.Join(r.root, "soft.asm")); err != nil {
		t.Skip("no symlinks:", err)
	}
	r.ok("write_file", map[string]any{"path": "a.asm", "content": "new\n"})
	r.ok("write_file", map[string]any{"path": "soft.asm", "content": "newer\n"})
	for _, n := range []string{"a.asm", "hard.asm", "soft.asm"} {
		if b, _ := os.ReadFile(filepath.Join(r.root, n)); string(b) != "newer\n" {
			t.Errorf("%s = %q", n, b)
		}
	}
	if fi, _ := os.Lstat(filepath.Join(r.root, "soft.asm")); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the symlink was replaced")
	}
	if fi, _ := os.Stat(a); fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v", fi.Mode().Perm())
	}
}

func TestBreakpointCap(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	for i := 1; i <= maxBreakpoints; i++ {
		if _, isErr, text := r.tool("set_breakpoint", map[string]any{"file": "src/main.asm", "line": i}); isErr {
			t.Fatalf("breakpoint %d refused: %s", i, text)
		}
	}
	if _, isErr, text := r.tool("set_breakpoint", map[string]any{"file": "src/main.asm", "line": maxBreakpoints + 1}); !isErr || !strings.Contains(text, "Too many breakpoints") {
		t.Fatalf("over the cap: %v %q", isErr, text)
	}
	// setting an existing one and clearing still work at the cap
	if _, isErr, _ := r.tool("set_breakpoint", map[string]any{"file": "src/main.asm", "line": 1}); isErr {
		t.Fatal("an existing breakpoint was refused")
	}
	if _, isErr, _ := r.tool("clear_breakpoint", map[string]any{"file": "src/main.asm", "line": 1}); isErr {
		t.Fatal("clear refused")
	}
	if _, isErr, text := r.tool("set_breakpoint", map[string]any{"file": "src/main.asm", "line": maxBreakpoints + 1}); isErr {
		t.Fatalf("after a clear: %s", text)
	}
}
