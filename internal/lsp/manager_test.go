package lsp

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type testMgr struct {
	*Manager
	t       *testing.T
	launces atomic.Int32
	wakes   atomic.Int32
}

// newMgr makes a Manager that runs the test binary as a fake server with the
// given behaviours.
func newMgr(t *testing.T, modes string, tweak func(*Config)) *testMgr {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PZ_FAKE_LSP", modes)
	t.Setenv("GORACE", "atexit_sleep_ms=0") // the race runtime sleeps 1 s at exit by default
	t.Setenv("PZ_FAKE_MARK", filepath.Join(dir, "mark"))
	tm := &testMgr{t: t}
	cfg := Config{
		Dir:            filepath.Join(dir, "cache"),
		Debounce:       10 * time.Millisecond,
		RequestTimeout: 500 * time.Millisecond,
		Backoff:        10 * time.Millisecond,
		MaxBackoff:     50 * time.Millisecond,
		Idle:           time.Hour,
		Wake:           func() { tm.wakes.Add(1) },
		Toolchain: func(path string) (Toolchain, bool) {
			return Toolchain{Kind: CC65, CC65Home: "/opt/cc65/share/cc65", IncludeDirs: []string{"/proj/inc"}}, true
		},
		Launch: func() (Server, error) {
			tm.launces.Add(1)
			p, err := StartProc(os.Args[0], nil, "")
			if err != nil {
				return nil, err
			}
			return p, nil
		},
	}
	if tweak != nil {
		tweak(&cfg)
	}
	tm.Manager = NewManager(cfg)
	t.Cleanup(tm.Manager.Shutdown)
	return tm
}

func (tm *testMgr) waitFor(what string, cond func() bool) {
	tm.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			tm.t.Fatalf("timed out waiting for %s (status %+v)", what, tm.Status())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (tm *testMgr) waitState(s State) {
	tm.t.Helper()
	tm.waitFor("state", func() bool { return tm.Status().State == s })
}

func (tm *testMgr) complete(path string, off int) ([]Item, error) {
	tm.t.Helper()
	type res struct {
		items []Item
		err   error
	}
	ch := make(chan res, 1)
	if err := tm.Complete(path, off, func(i []Item, err error) { ch <- res{i, err} }); err != nil {
		return nil, err
	}
	select {
	case r := <-ch:
		return r.items, r.err
	case <-time.After(10 * time.Second):
		tm.t.Fatal("completion did not finish")
	}
	return nil, nil
}

func cpath(t *testing.T, name string) string {
	return filepath.Join(t.TempDir(), name)
}

func TestManagerDiagnosticsAndSync(t *testing.T) {
	tm := newMgr(t, "ok", nil)
	path := cpath(t, "main.c")
	// Multibyte text before the error, and CRLF line breaks.
	text := "int é = 1; // 😀\r\nint BAD;\r\n"
	if !tm.Open(path, text) {
		t.Fatal("Open refused")
	}
	tm.waitState(StateReady)
	tm.waitFor("first diagnostics", func() bool { return len(tm.Diagnostics(path)) == 1 })
	d := tm.Diagnostics(path)[0]
	if d.Line != 2 || d.Col != 5 || d.EndLine != 2 || d.EndCol != 8 || d.Severity != SevError || d.Message != "bad word" || d.Code != "E1" {
		t.Fatalf("diagnostic %+v", d)
	}
	// An edit before the error on the same line as a multibyte char: the
	// byte column of the error moves by the inserted bytes.
	text = "int é = 1; // 😀😀\r\nint BAD;\r\nint BAD2;\r\n"
	tm.SetText(path, text)
	tm.waitFor("second diagnostics", func() bool { return len(tm.Diagnostics(path)) == 2 })
	ds := tm.Diagnostics(path)
	if ds[1].Line != 3 || ds[1].Col != 5 {
		t.Fatalf("diagnostics %+v", ds)
	}
	// Edit on a line with multibyte text before the error.
	text = "int é = 1; // 😀😀\r\nint 漢字 BAD;\r\n"
	tm.SetText(path, text)
	tm.waitFor("third diagnostics", func() bool {
		ds := tm.Diagnostics(path)
		return len(ds) == 1 && ds[0].Line == 2
	})
	if d := tm.Diagnostics(path)[0]; d.Col != len("int 漢字 ")+1 {
		t.Fatalf("byte column %d, want %d", d.Col, len("int 漢字 ")+1)
	}
	// The server's mirror (built from incremental changes only) equals ours:
	// the fake echoes its copy of the text in the completion detail.
	items, err := tm.complete(path, len("int é = 1; // 😀😀\r\nint "))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Label != "puts" || items[1].Label != "printf" {
		t.Fatalf("items %+v", items)
	}
	if items[1].Detail != text {
		t.Fatalf("server text %q, want %q", items[1].Detail, text)
	}
	if items[0].Insert != "puts(str)" || items[0].Start != -1 {
		t.Fatalf("snippet item %+v", items[0])
	}
	if items[1].Insert != "printf" || items[1].Start != len("int é = 1; // 😀😀\r\nint ") || items[1].End != items[1].Start {
		t.Fatalf("edit item %+v", items[1])
	}
	// The cache folder, not the project, holds the compile commands.
	data, err := os.ReadFile(filepath.Join(tm.cfg.Dir, "compile_commands.json"))
	if err != nil || !strings.Contains(string(data), "main.c") || !strings.Contains(string(data), "-I/proj/inc") {
		t.Fatalf("compile_commands.json: %v %s", err, data)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "compile_commands.json")); err == nil {
		t.Fatal("a file was written into the project folder")
	}
}

func TestManagerNothingRunsUntilOpen(t *testing.T) {
	tm := newMgr(t, "ok", nil)
	time.Sleep(50 * time.Millisecond)
	if tm.launces.Load() != 0 || tm.Status().State != StateIdle {
		t.Fatalf("launched %d, status %+v", tm.launces.Load(), tm.Status())
	}
	tm.SetText("/nowhere.c", "x")
	tm.Close("/nowhere.c")
	if err := tm.Complete("/nowhere.c", 0, func([]Item, error) {}); err != ErrNotReady {
		t.Fatalf("Complete on nothing: %v", err)
	}
}

func TestManagerCrashRestartsAndReplays(t *testing.T) {
	tm := newMgr(t, "ok,crash", nil)
	path := cpath(t, "a.c")
	tm.Open(path, "int BAD;\n")
	tm.waitFor("restart", func() bool { return tm.launces.Load() >= 2 })
	tm.waitState(StateReady)
	tm.waitFor("diagnostics after the restart", func() bool { return len(tm.Diagnostics(path)) == 1 })
	// The crash message reached the status at some point; it said why.
	if tm.launces.Load() != 2 {
		t.Fatalf("launches = %d", tm.launces.Load())
	}
	tm.SetText(path, "int BAD; int BAD;\n")
	tm.waitFor("edit after the restart", func() bool { return len(tm.Diagnostics(path)) == 2 })
}

func TestManagerCrashMessage(t *testing.T) {
	tm := newMgr(t, "ok,crash", func(c *Config) { c.Backoff = 300 * time.Millisecond; c.MaxBackoff = time.Second })
	tm.Open(cpath(t, "a.c"), "int x;\n")
	tm.waitState(StateRestarting)
	d := tm.Status().Detail
	if !strings.Contains(d, "boom: fake crash") || !strings.Contains(d, "exit status 3") {
		t.Fatalf("detail %q", d)
	}
	tm.waitState(StateReady)
}

func TestManagerGarbageAndOversizeRestart(t *testing.T) {
	for _, mode := range []string{"garbage", "oversize"} {
		tm := newMgr(t, "ok,"+mode, nil)
		path := cpath(t, "a.c")
		tm.Open(path, "int BAD;\n")
		tm.waitFor(mode+" restart", func() bool { return tm.launces.Load() >= 2 })
		tm.waitFor(mode+" diagnostics", func() bool { return len(tm.Diagnostics(path)) == 1 })
		tm.Shutdown()
	}
}

func TestManagerGivesUp(t *testing.T) {
	tm := newMgr(t, "ok", func(c *Config) {
		c.MaxFailures = 3
		c.Launch = func() (Server, error) { return nil, os.ErrNotExist }
	})
	path := cpath(t, "a.c")
	tm.Open(path, "x")
	tm.waitState(StateFailed)
	if d := tm.Status().Detail; !strings.Contains(d, "cannot start") {
		t.Fatalf("detail %q", d)
	}
	// Closing the last file forgets the failure; a new file tries again.
	tm.Close(path)
	tm.waitState(StateIdle)
}

func TestManagerInitializeHangRestarts(t *testing.T) {
	tm := newMgr(t, "silent", func(c *Config) { c.RequestTimeout = 100 * time.Millisecond; c.MaxFailures = 2 })
	tm.Open(cpath(t, "a.c"), "x")
	tm.waitState(StateFailed)
	if d := tm.Status().Detail; !strings.Contains(d, "initialize failed") {
		t.Fatalf("detail %q", d)
	}
	if tm.launces.Load() != 2 {
		t.Fatalf("launches = %d", tm.launces.Load())
	}
}

func TestManagerHangingServerIsRestarted(t *testing.T) {
	tm := newMgr(t, "hang", func(c *Config) { c.RequestTimeout = 100 * time.Millisecond })
	path := cpath(t, "a.c")
	tm.Open(path, "int BAD;\n")
	tm.waitState(StateReady)
	for range 2 {
		if _, err := tm.complete(path, 0); err == nil {
			t.Fatal("completion answered")
		}
	}
	tm.waitFor("restart after two timeouts", func() bool { return tm.launces.Load() >= 2 })
}

func TestManagerStopsWhenIdle(t *testing.T) {
	tm := newMgr(t, "ok", func(c *Config) { c.Idle = 80 * time.Millisecond })
	path := cpath(t, "a.c")
	tm.Open(path, "int BAD;\n")
	tm.waitState(StateReady)
	tm.Close(path)
	tm.waitState(StateIdle)
	// A new file starts a new server.
	tm.Open(path, "int BAD;\n")
	tm.waitState(StateReady)
	if tm.launces.Load() != 2 {
		t.Fatalf("launches = %d", tm.launces.Load())
	}
	// Reopening before the idle time ends keeps the same server.
	tm.Close(path)
	tm.Open(path, "int BAD;\n")
	time.Sleep(200 * time.Millisecond)
	if tm.Status().State != StateReady || tm.launces.Load() != 2 {
		t.Fatalf("status %+v, launches %d", tm.Status(), tm.launces.Load())
	}
}

func TestManagerOpenLimits(t *testing.T) {
	tm := newMgr(t, "ok", nil)
	if tm.Open(cpath(t, "big.c"), strings.Repeat("x", MaxDocBytes+1)) {
		t.Fatal("a huge file was accepted")
	}
	if tm.launces.Load() != 0 {
		t.Fatal("a refused file started the server")
	}
}

func TestManagerShutdownIsPolite(t *testing.T) {
	tm := newMgr(t, "ok", nil)
	tm.Open(cpath(t, "a.c"), "x")
	tm.waitState(StateReady)
	start := time.Now()
	tm.Shutdown()
	if time.Since(start) > 3*time.Second {
		t.Fatal("Shutdown was slow")
	}
	if tm.Open(cpath(t, "b.c"), "x") {
		t.Fatal("Open after Shutdown")
	}
}

func TestStripSnippet(t *testing.T) {
	cases := map[string]string{
		"puts(${1:str})$0":     "puts(str)",
		"a$1b":                 "ab",
		`cost \$5 \} \\`:       `cost $5 } \`,
		"f(${1:a}, ${2:b})":    "f(a, b)",
		"${3}x":                "x",
		"plain":                "plain",
		"${1:${2:x}}":          "x",
		"unterminated ${1:abc": "unterminated abc",
	}
	for in, want := range cases {
		if got := StripSnippet(in); got != want {
			t.Errorf("StripSnippet(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseCompletionShapes(t *testing.T) {
	idx := NewLineIndex("x")
	if got := parseCompletion(nil, idx); got != nil {
		t.Fatal(got)
	}
	if got := parseCompletion([]byte(`null`), idx); got != nil {
		t.Fatal(got)
	}
	if got := parseCompletion([]byte(`"junk"`), idx); got != nil {
		t.Fatal(got)
	}
	got := parseCompletion([]byte(`[{"label":"a"},{"label":""},{"label":5},{"label":"b","sortText":"0"}]`), idx)
	if len(got) != 2 || got[0].Label != "a" || got[1].Label != "b" {
		t.Fatalf("%+v", got)
	}
	var big strings.Builder
	big.WriteString("[")
	for i := range 1000 {
		if i > 0 {
			big.WriteString(",")
		}
		big.WriteString(`{"label":"x"}`)
	}
	big.WriteString("]")
	if got := parseCompletion([]byte(big.String()), idx); len(got) != maxItems {
		t.Fatalf("%d items", len(got))
	}
}

// C47-P5: the diagnostics of a server that is restarting, failed or gone are
// dropped and DiagSeq grows, so the squiggles and the Problems rows go away.
func TestManagerDropsDiagnosticsWhenServerIsGone(t *testing.T) {
	for _, st := range []State{StateRestarting, StateFailed, StateIdle} {
		tm := newMgr(t, "ok", nil)
		path := cpath(t, "a.c")
		tm.Open(path, "int BAD;\n")
		tm.waitFor("diagnostics", func() bool { return len(tm.Diagnostics(path)) == 1 })
		seq := tm.DiagSeq()
		tm.mu.Lock()
		tm.setStatusWhy(st, ReasonStopped, "x")
		tm.mu.Unlock()
		if n := len(tm.Diagnostics(path)); n != 0 {
			t.Errorf("state %v: %d diagnostics kept", st, n)
		}
		if tm.DiagSeq() == seq {
			t.Errorf("state %v: DiagSeq did not grow", st)
		}
	}
}

// C47-P3: the status carries a short reason code next to the raw detail.
func TestManagerReasonCodes(t *testing.T) {
	tm := newMgr(t, "ok,crash", func(c *Config) { c.Backoff = 300 * time.Millisecond; c.MaxBackoff = time.Second })
	tm.Open(cpath(t, "a.c"), "int x;\n")
	tm.waitState(StateRestarting)
	if r := tm.Status().Reason; r != ReasonStopped {
		t.Fatalf("crash reason %q", r)
	}
	tm.waitState(StateReady)
	if r := tm.Status().Reason; r != ReasonNone {
		t.Fatalf("ready reason %q", r)
	}
	tm2 := newMgr(t, "ok", func(c *Config) {
		c.MaxFailures = 2
		c.Launch = func() (Server, error) { return nil, os.ErrNotExist }
	})
	tm2.Open(cpath(t, "a.c"), "x")
	tm2.waitState(StateFailed)
	if r := tm2.Status().Reason; r != ReasonCannotRun {
		t.Fatalf("start reason %q", r)
	}
	tm3 := newMgr(t, "silent", func(c *Config) { c.RequestTimeout = 100 * time.Millisecond; c.MaxFailures = 2 })
	tm3.Open(cpath(t, "a.c"), "x")
	tm3.waitState(StateFailed)
	if r := tm3.Status().Reason; r != ReasonNoAnswer && r != ReasonInitFailed {
		t.Fatalf("silent reason %q", r)
	}
}
