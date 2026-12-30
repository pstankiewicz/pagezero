package mcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
)

// Feedback 57: a breakpoint on a SUB line moves to the first line with code.
func TestBreakpointOnSubLine(t *testing.T) {
	r := newRig(t, opts{files: subsFiles()})
	r.init()
	// before any build nothing is known: the breakpoint is kept as given
	got := r.ok("set_breakpoint", map[string]any{"file": "src/subs.sbas", "line": 6})
	if got["set"] != true || got["location"] != "src/subs.sbas:6" {
		t.Fatalf("no build: %v", got)
	}
	r.ok("clear_breakpoint", map[string]any{"file": "src/subs.sbas", "line": 6})
	run := r.ok("run", map[string]any{"target": "subs"})
	if run["started"] != true {
		t.Fatalf("run %v", run)
	}
	// line 6 is "sub inner()": no code; line 7 is its first statement
	got = r.ok("set_breakpoint", map[string]any{"file": "src/subs.sbas", "line": 6})
	if got["set"] != true || got["line"].(float64) != 7 || got["requested_line"].(float64) != 6 || !strings.Contains(got["warning"].(string), "next line with code") {
		t.Fatalf("moved: %v", got)
	}
	if got["location"] != "src/subs.sbas:7" {
		t.Errorf("location %v", got["location"])
	}
	if _, ok := r.srv.controller().Breakpoints.Get("src/subs.sbas", 6); ok {
		t.Error("a breakpoint stayed on the SUB line")
	}
	// setting it again changes nothing; clearing by the SUB line removes it
	again := r.ok("set_breakpoint", map[string]any{"file": "src/subs.sbas", "line": 6})
	if again["breakpoints"].(float64) != 1 {
		t.Errorf("again %v", again)
	}
	cl := r.ok("clear_breakpoint", map[string]any{"file": "src/subs.sbas", "line": 6})
	if cl["set"] != false || cl["breakpoints"].(float64) != 0 {
		t.Errorf("clear %v", cl)
	}
	// a line with code is kept as given
	if g := r.ok("set_breakpoint", map[string]any{"file": "src/subs.sbas", "line": 2}); g["requested_line"] != nil || g["location"] != "src/subs.sbas:2" {
		t.Errorf("code line %v", g)
	}
	// past the end of the file: nothing to move to, so it is set as given
	// with a warning, never refused
	g := r.ok("set_breakpoint", map[string]any{"file": "src/subs.sbas", "line": 40})
	if g["set"] != true || g["location"] != "src/subs.sbas:40" || !strings.Contains(g["warning"].(string), "may never stop") {
		t.Errorf("past the end: %v", g)
	}
}

// A SUB without a statement: nothing in the same SUB, so it is set as given
// with a warning, and the search never leaves the SUB.
func TestBreakpointScanStopsAtEndSub(t *testing.T) {
	src := "print 1\nend\nsub empty()\nend sub\nsub next1()\n  print 2\nend sub\n"
	f := costFiles(map[string]string{"src/e.sbas": src})
	f["pagezero.toml"] += "[[targets]]\nname = \"e\"\nsources = [\"src/e.sbas\"]\n"
	r := newRig(t, opts{files: f})
	r.init()
	r.ok("run", map[string]any{"target": "e"})
	g := r.ok("set_breakpoint", map[string]any{"file": "src/e.sbas", "line": 3})
	if g["set"] != true || g["location"] != "src/e.sbas:3" || !strings.Contains(g["warning"].(string), "no line after it in the same SUB") {
		t.Fatalf("empty sub: %v", g)
	}
}

// R73-B1: a file the last build did not contain, or that changed after it, is
// not checked: the line is set as given, with no note, and never refused.
func TestBreakpointUnknownFileOrStaleBuild(t *testing.T) {
	r := newRig(t, opts{files: subsFiles()})
	r.init()
	r.ok("run", map[string]any{"target": "subs"})
	for _, c := range []struct {
		file string
		line int
	}{{"src/main.asm", 2}, {"src/game.bas", 1}} {
		g := r.ok("set_breakpoint", map[string]any{"file": c.file, "line": c.line})
		if g["set"] != true || g["warning"] != nil || g["requested_line"] != nil || g["line"] != nil {
			t.Errorf("%s:%d: %v", c.file, c.line, g)
		}
		r.ok("clear_breakpoint", map[string]any{"file": c.file, "line": c.line})
	}
	// edit after the build: three statements at the top; the old layout must
	// not decide
	abs := filepath.Join(r.root, "src/subs.sbas")
	if err := os.WriteFile(abs, []byte("a = 1\nb = 2\nc = 3\n"+subsSbas), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(abs, future, future); err != nil {
		t.Fatal(err)
	}
	for _, line := range []int{13, 9, 10} {
		g := r.ok("set_breakpoint", map[string]any{"file": "src/subs.sbas", "line": line})
		if g["set"] != true || g["warning"] != nil || g["requested_line"] != nil || g["location"] != fmt.Sprintf("src/subs.sbas:%d", line) {
			t.Errorf("edited line %d: %v", line, g)
		}
	}
}

// R73-B1: only a .sbas line moves; a line without code in assembler or BASIC
// is set as given, with a warning.
func TestBreakpointNoCodeOutsideSbas(t *testing.T) {
	r := newRig(t, opts{files: subsFiles()})
	r.init()
	r.ok("run", map[string]any{"target": "asm"})
	// goodSrc line 1 may be a comment or directive; find a line without code
	b := &r.srv.controller().Breakpoints
	file, line := "src/main.asm", 0
	for l := 1; l <= 40; l++ {
		if known, has := b.LineCode(file, l); known && !has {
			line = l
			break
		}
	}
	if line == 0 {
		t.Skip("no line without code in the asm fixture")
	}
	g := r.ok("set_breakpoint", map[string]any{"file": file, "line": line})
	if g["set"] != true || g["requested_line"] != nil || g["location"] != fmt.Sprintf("%s:%d", file, line) || !strings.Contains(fmt.Sprint(g["warning"]), "may never stop") {
		t.Errorf("asm line %d: %v", line, g)
	}
}

// A breakpoint set before the build that has no code is reported by run.
func TestRunReportsUnresolvedBreakpoints(t *testing.T) {
	r := newRig(t, opts{files: subsFiles()})
	r.init()
	r.ok("set_breakpoint", map[string]any{"file": "src/subs.sbas", "line": 6})
	run := r.ok("run", map[string]any{"target": "subs"})
	u, _ := run["unresolved_breakpoints"].([]any)
	if len(u) != 1 || u[0] != "src/subs.sbas:6" || run["breakpoint_warning"] == nil {
		t.Fatalf("run %v", run)
	}
}

// Feedback 58: the first call that finds the emulator gone says why.
func TestGoneReasonAfterExit(t *testing.T) {
	r := newRig(t, opts{})
	r.output = "x64sc: something broke\nlast words\n"
	r.init()
	r.ok("run", nil)
	s := <-r.sessions
	s.Stop() // the emulator ends by itself as far as the server knows
	time.Sleep(300 * time.Millisecond)
	_, isErr, text := r.tool("registers", nil)
	if !isErr || !strings.Contains(text, "The emulator has ended") || !strings.Contains(text, "last words") {
		t.Fatalf("%v %q", isErr, text)
	}
}

func TestGoneReasonIdle(t *testing.T) {
	old := idleCheck
	idleCheck = 10 * time.Millisecond
	t.Cleanup(func() { idleCheck = old })
	r := newRig(t, opts{idle: 200 * time.Millisecond})
	r.output = "vice says hi\n"
	r.init()
	r.ok("run", nil)
	s := <-r.sessions
	waitEnded(t, s, "idle")
	time.Sleep(100 * time.Millisecond)
	_, isErr, text := r.tool("registers", nil)
	if !isErr || !strings.Contains(text, "idle timeout") || !strings.Contains(text, "vice says hi") {
		t.Fatalf("%v %q", isErr, text)
	}
	// a new run forgets it
	r.ok("run", nil)
	if n := r.srv.goneNote(r.srv.controller()); n != "" {
		t.Errorf("note after a new run: %q", n)
	}
}

// A call resets the idle timer at its start and at its end: a long wait does
// not count as idle.
func TestIdleDefersWhileCallRuns(t *testing.T) {
	old := idleCheck
	idleCheck = 10 * time.Millisecond
	t.Cleanup(func() { idleCheck = old })
	r := newRig(t, opts{idle: 200 * time.Millisecond})
	r.init()
	r.ok("run", nil)
	s := <-r.sessions
	r.srv.touch()
	if got := r.ok("wait_stop", map[string]any{"timeout_seconds": 1}); got == nil {
		t.Fatal("no result")
	}
	select {
	case <-s.done:
		t.Fatal("closed during a call")
	default:
	}
}

// Feedback 59: {stop} presses RUN/STOP through the KERNAL's STOP check.
func TestTypeStopKey(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := liveRig(t)
	r.dbg.Mem[keyBufLen] = 10
	ctx := context.Background()
	fin := make(chan struct{})
	go func() {
		defer close(fin)
		for { // the program reaches its STOP check once the hook is in
			if _, ok := r.srv.controller().Breakpoints.GetAddr(hookStop); ok {
				break
			}
			time.Sleep(2 * time.Millisecond)
		}
		r.dbg.StopAt(hookStop, debugger.ReasonBreakpoint, "", 0)
	}()
	got := r.ok("type", map[string]any{"text": "{stop}{return}"})
	<-fin
	if got["stop_pressed"].(float64) != 1 || got["typed"].(float64) != 1 || got["left"].(float64) != 0 {
		t.Fatalf("%v", got)
	}
	v, _ := r.dbg.ReadMemory(ctx, debugger.BankRAM, 0x91, 1)
	if v.Data[0] != 0x7F {
		t.Errorf("$91 = %02x", v.Data[0])
	}
	if b := r.dbg.MemBytes(keyBuf, 1); b[0] != 0x0d {
		t.Errorf("buffer % x", b)
	}
	if _, ok := r.srv.controller().Breakpoints.GetAddr(hookStop); ok {
		t.Error("the STOP hook stayed")
	}
}

// The program never checks STOP: the key is not pressed, and the tool says so.
func TestTypeStopKeyNotChecked(t *testing.T) {
	old := stopKeyWait
	stopKeyWait = 150 * time.Millisecond
	t.Cleanup(func() { stopKeyWait = old })
	r := liveRig(t)
	got := r.ok("type", map[string]any{"text": "a{stop}b"})
	if got["stop_pressed"].(float64) != 0 || !strings.Contains(got["message"].(string), "was not pressed") {
		t.Fatalf("%v", got)
	}
	if _, ok := r.srv.controller().Breakpoints.GetAddr(hookStop); ok {
		t.Error("the STOP hook stayed")
	}
}

func TestSplitStop(t *testing.T) {
	for _, c := range []struct {
		in    string
		parts []string
	}{
		{"abc", []string{"abc"}},
		{"{stop}", []string{"", ""}},
		{"a{STOP}{return}b{ stop }", []string{"a", "{return}b", ""}},
		{"{3 down}{stop", []string{"{3 down}{stop"}},
	} {
		parts, n := splitStop(c.in)
		if strings.Join(parts, "|") != strings.Join(c.parts, "|") || n != len(c.parts)-1 {
			t.Errorf("%q: %q %d", c.in, parts, n)
		}
	}
}

// The program can stop at the STOP hook the moment it is in: the baseline stop
// must have been read before, else that stop looks old and the key is lost.
func TestTypeStopKeyStopRightAfterHook(t *testing.T) {
	r := liveRig(t)
	r.dbg.Mem[keyBufLen] = 10
	stopKeyHooked = func() {
		r.dbg.StopAt(hookStop, debugger.ReasonBreakpoint, "", 0)
		d := r.srv.controller().Debug()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) { // the status catches up
			if st := d.Status(); st.Stopped() && st.Stop != nil && st.Stop.PC == hookStop {
				return
			}
			time.Sleep(time.Millisecond)
		}
	}
	t.Cleanup(func() { stopKeyHooked = nil })
	got := r.ok("type", map[string]any{"text": "{stop}{return}"})
	if got["stop_pressed"].(float64) != 1 || got["typed"].(float64) != 1 {
		t.Fatalf("%v", got)
	}
}
