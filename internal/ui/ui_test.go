package ui

import (
	"context"
	"image"
	"os"
	"pagezero/internal/problems"
	"pagezero/internal/toolchain"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
	"pagezero/internal/vice"
)

// harness runs the UI state in an input router without a window.
type harness struct {
	t      *testing.T
	s      *state
	router input.Router
	ops    op.Ops
	size   image.Point
	// scale is the pixels per dp (0: 1), for HiDPI screenshots; size is
	// in pixels.
	scale float32
	// flushSet is true once the cleanup that ends the settings writes is
	// registered.
	flushSet bool
}

// metric is the harness's scale as a Gio metric.
func (h *harness) metric() unit.Metric {
	if h.scale > 0 {
		return unit.Metric{PxPerDp: h.scale, PxPerSp: h.scale}
	}
	return unit.Metric{PxPerDp: 1, PxPerSp: 1}
}

func newHarness(t *testing.T, path string, deps *ide.Deps) *harness {
	t.Helper()
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, size: image.Pt(900, 500)}
	h.s = newState(Options{Tr: tr, Path: path, Deps: deps}, func() {})
	h.ensureFlush()
	h.frame()
	h.frame()
	h.waitLoaded()
	return h
}

// ensureFlush registers, once, the cleanup that ends every background job and
// settings write of the window. It runs before the TempDir of the test is
// removed (t.TempDir is called first, so its cleanup is registered earlier and
// runs later), whether or not a frame follows the last write.
func (h *harness) ensureFlush() {
	if h.flushSet || h.t == nil || h.s == nil {
		return
	}
	h.flushSet = true
	h.t.TempDir()
	s := h.s
	h.t.Cleanup(func() {
		s.settingsFlush(5 * time.Second)
		s.settleBg()
		s.histFlush(5 * time.Second)
		s.shutdown()
	})
}

func (h *harness) frame() {
	h.ensureFlush()
	h.ops.Reset()
	gtx := layout.Context{
		Ops:         &h.ops,
		Constraints: layout.Exact(h.size),
		Metric:      h.metric(),
		Now:         time.Now(),
		Source:      h.router.Source(),
	}
	h.s.layout(gtx)
	h.router.Frame(&h.ops)
}

func (h *harness) press(name key.Name, mods key.Modifiers) {
	h.router.Queue(key.Event{Name: name, Modifiers: mods, State: key.Press})
	h.frame()
	h.frame()
}

// waitFor runs frames until cond holds.
func (h *harness) waitFor(what string, cond func() bool) {
	h.t.Helper()
	// A wait that succeeds costs nothing; only a failing one waits this long.
	// The package runs about 1500 tests next to compile jobs, and the race
	// detector slows in-process work by an order of magnitude.
	h.waitForWithin(20*time.Second, what, cond)
}

// waitForWithin is waitFor with its own limit.
func (h *harness) waitForWithin(limit time.Duration, what string, cond func() bool) {
	h.t.Helper()
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		h.frame()
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	h.t.Fatalf("timed out after %v waiting for %q; status %q busy=%v root=%v goroutines=%d", limit, what, h.s.status, h.s.prgp.busy, h.s.exp.root, runtime.NumGoroutine())
}

// waitLoaded runs frames until the project the window was started with has
// been looked up and shown: that happens off the UI goroutine, so a fixed
// number of frames is not enough on a loaded machine. The explorer lists its
// root in yet another goroutine, so that listing is awaited too.
func (h *harness) waitLoaded() {
	h.t.Helper()
	h.waitFor("the project", func() bool {
		if !h.s.wsLoaded || (h.s.arg != "" && h.s.wsCh != nil) {
			return false
		}
		return h.s.exp.root == nil || h.s.exp.root.loaded
	})
}

func (h *harness) idle() bool { return !h.s.ctl.Status().Busy }

const (
	build = key.ModShortcut | key.ModShift
)

func writeProject(t *testing.T, files map[string]string) string {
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

func TestOpenProjectFolderBuildsAndShowsProblems(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nsources = [\"src/game.bas\"]\n",
		"src/game.bas":  "10 print 1\n20 goto 10\n15 print 2\n30 print \"{nope}\"\n",
		"src/other.bas": "10 end\n",
	})
	h := newHarness(t, root, nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	if got := h.s.doc.Name(); got != "game.bas" {
		t.Fatalf("opened %q, want the first source", got)
	}
	if title := h.s.windowTitle(); !strings.Contains(title, "game.bas") || !strings.Contains(title, "demo") {
		t.Fatalf("title %q lacks the file or the project name", title)
	}

	h.press("B", build)
	h.waitFor("build", h.idle)
	h.frame()
	if !strings.HasPrefix(h.s.status, "Build failed, errors: 2") {
		t.Fatalf("status %q", h.s.status)
	}
	if !h.s.panel.visible || h.s.probs.Len() != 2 {
		t.Fatalf("panel visible=%v, %d problems", h.s.panel.visible, h.s.probs.Len())
	}

	// The failed build put the caret on the first problem; F8 goes on to the
	// next one, Shift+F8 back (wrapping round).
	if line, _ := h.s.ed.Caret(); line != 2 {
		t.Fatalf("after the build: caret on line %d, want 2 (0-based)", line)
	}
	h.press(key.NameF8, 0)
	if line, _ := h.s.ed.Caret(); line != 3 {
		t.Fatalf("F8: caret on line %d, want 3", line)
	}
	h.press(key.NameF8, key.ModShift)
	if line, _ := h.s.ed.Caret(); line != 2 {
		t.Fatalf("Shift+F8: caret on line %d, want 2", line)
	}

	// Ctrl+Shift+M hides and shows the panel.
	h.press("M", build)
	if h.s.panel.visible {
		t.Fatal("panel still visible")
	}
	h.press("M", build)
	if !h.s.panel.visible {
		t.Fatal("panel not shown")
	}

	// Enter in the panel jumps to the selected problem; the caret is put
	// elsewhere first so the jump is visible.
	h.s.ed.SetCaret(0)
	h.press(key.NameUpArrow, 0)
	h.press(key.NameReturn, 0)
	if line, _ := h.s.ed.Caret(); line != 2 && line != 3 {
		t.Fatalf("Enter: caret on line %d", line)
	}

	// A click on the first row jumps there.
	h.s.ed.SetCaret(0)
	rows := h.s.panel.headerH + panelRows*h.s.panel.rowH
	y := h.size.Y - 24 - rows + h.s.panel.headerH + h.s.panel.rowH/2
	// A click selects the row; a double click jumps (ux-principles 6.3).
	for i := 0; i < 2; i++ {
		h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse, Position: f32.Pt(float32(h.s.mainOrg.X+100), float32(y))})
		h.frame()
		h.frame()
	}
	if line, _ := h.s.ed.Caret(); line != 2 {
		t.Fatalf("click: caret on line %d, want 2", line)
	}
}

func TestProblemInAnotherFileOpensIt(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nlanguage = \"sbasic\"\nsources = [\"main.sbas\"]\n",
		"main.sbas":     "include \"lib.sbas\"\nprint 1\n",
		"lib.sbas":      "print 2\ngoto nowhere\n",
	})
	h := newHarness(t, filepath.Join(root, "main.sbas"), nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded })
	h.press("B", build)
	h.waitFor("build", h.idle)
	h.frame()
	h.press(key.NameF8, 0)
	if h.s.doc.Name() != "lib.sbas" {
		t.Fatalf("F8 showed %q, want lib.sbas", h.s.doc.Name())
	}
	if line, _ := h.s.ed.Caret(); line != 1 {
		t.Fatalf("caret on line %d, want 1", line)
	}
	if len(h.s.docs) != 2 {
		t.Fatalf("%d documents open", len(h.s.docs))
	}
}

func TestImplicitProjectBuildSavesDirtyBuffer(t *testing.T) {
	root := writeProject(t, map[string]string{"hello.bas": "10 print 1\n"})
	file := filepath.Join(root, "hello.bas")
	h := newHarness(t, file, nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded })
	if title := h.s.windowTitle(); strings.Contains(title, "hello —") && strings.Count(title, "—") != 1 {
		t.Fatalf("an implicit project must not show a project name: %q", title)
	}
	h.s.ed.SetCaret(h.s.doc.Buf.Len())
	h.s.ed.InsertText("20 goto 10\n")
	if !h.s.doc.Buf.Modified() {
		t.Fatal("buffer not modified")
	}
	h.press("B", build)
	h.waitFor("build", h.idle)
	h.frame()
	if h.s.doc.Buf.Modified() {
		t.Fatal("the dirty buffer was not saved before the build")
	}
	if !strings.HasPrefix(h.s.status, "Built hello: ") || !strings.Contains(h.s.status, "load address $0801") {
		t.Fatalf("status %q", h.s.status)
	}
	prg, err := os.ReadFile(filepath.Join(root, "build", "hello.prg"))
	if err != nil || len(prg) < 10 {
		t.Fatalf("no output next to the file in build/: %v", err)
	}
	if h.s.panel.visible {
		t.Fatal("the panel must stay closed after a good build")
	}
}

func TestBuildWithoutProject(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(f, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, f, nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded })
	h.press("B", build)
	if !strings.HasPrefix(h.s.status, "Nothing to build") {
		t.Fatalf("status %q", h.s.status)
	}
	if h2 := newHarness(t, "", nil); true {
		h2.press("B", build)
		if !strings.HasPrefix(h2.s.status, "Nothing to build") {
			t.Fatalf("status %q", h2.s.status)
		}
	}
}

func TestBrokenProjectFileShowsProblem(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.bas\"]\nexe = \"/bin/sh\"\n",
		"a.bas":         "10 end\n",
	})
	h := newHarness(t, filepath.Join(root, "a.bas"), nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded })
	if !strings.HasPrefix(h.s.status, "Cannot load the project") || !h.s.panel.visible || h.s.probs.Len() == 0 {
		t.Fatalf("status %q, panel %v, %d problems", h.s.status, h.s.panel.visible, h.s.probs.Len())
	}
	if p := h.s.probs.At(0); p.File != "pagezero.toml" || !strings.Contains(p.Message, "settings") {
		t.Fatalf("problem %+v", p)
	}
}

// fakeSession is an emulator that ends when stopped.
type fakeSession struct {
	exited chan struct{}
	once   sync.Once
}

func (f *fakeSession) Stop() error             { f.once.Do(func() { close(f.exited) }); return nil }
func (f *fakeSession) Exited() <-chan struct{} { return f.exited }
func (f *fakeSession) ExitErr() error          { return nil }
func (f *fakeSession) Output() string          { return "" }

func fakeDeps(t *testing.T, viceSet bool) (*ide.Deps, *int) {
	t.Helper()
	deps := ide.DefaultDeps()
	exe := filepath.Join(t.TempDir(), "x64sc.exe")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	launches := new(int)
	deps.LoadSettings = func() (settings.Settings, error) {
		s := settings.Default()
		if viceSet {
			s.Vice["c64"] = exe
		} else {
			s.Vice["c64"] = filepath.Join(t.TempDir(), "nowhere", "x64sc")
		}
		return s, nil
	}
	deps.SettingsPath = func() (string, error) { return filepath.Join("cfg", "settings.toml"), nil }
	deps.Launch = func(context.Context, vice.Config, vice.Program) (ide.Session, error) {
		*launches++
		return &fakeSession{exited: make(chan struct{})}, nil
	}
	deps.Shutdown = func() error { return nil }
	// the fake session has no monitor: VICE starts the program itself
	deps.WatchBasic, deps.StartProgram = nil, nil
	return &deps, launches
}

func TestRunAndStop(t *testing.T) {
	root := writeProject(t, map[string]string{"hello.bas": "10 print 1\n"})
	deps, launches := fakeDeps(t, true)
	h := newHarness(t, filepath.Join(root, "hello.bas"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded })

	h.press(runKey())
	h.waitFor("running", func() bool { return strings.HasPrefix(h.s.status, "Running in VICE") })
	if *launches != 1 {
		t.Fatalf("%d launches", *launches)
	}
	h.press(key.NameF5, key.ModShift)
	h.waitFor("stopped", func() bool { return h.s.status == "Stopped" })
	h.press(key.NameF5, key.ModShift)
	if h.s.status != "Nothing is running" {
		t.Fatalf("status %q", h.s.status)
	}
}

func TestRunWithoutViceSendsToToolsWindow(t *testing.T) {
	root := writeProject(t, map[string]string{"hello.bas": "10 print 1\n"})
	deps, launches := fakeDeps(t, false)
	h := newHarness(t, filepath.Join(root, "hello.bas"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded })
	h.press(runKey())
	h.waitFor("message", func() bool { return strings.Contains(h.s.status, "VICE") })
	want := "The VICE emulator is not set up. Install or locate it in the Tools window (Tools > Tools and Emulators)."
	if h.s.status != want || *launches != 0 {
		t.Fatalf("status %q (launches %d), want %q", h.s.status, *launches, want)
	}
}

func TestPolishMessages(t *testing.T) {
	tr, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	s := &state{tr: tr}
	st := ide.Status{Kind: ide.KindNoVice, SettingsKey: "vice.c64", SettingsPath: "/x/settings.toml"}
	if got := s.describe(st); !strings.Contains(got, "Zainstaluj go lub wskaż w oknie Narzędzia (Narzędzia > Narzędzia i emulatory)") || strings.HasPrefix(got, "Ustaw") {
		t.Fatalf("got %q", got)
	}
}

// runKey is Build and Run in the default keymap: Ctrl+F5, and Cmd+R on a Mac,
// where macOS takes Ctrl+F5. runToCursorMods go with F10 for Run to Cursor.
func runKey() (key.Name, key.Modifiers) {
	if runtime.GOOS == "darwin" {
		return "R", key.ModCommand
	}
	return key.NameF5, key.ModCtrl
}

var runToCursorMods = map[bool]key.Modifiers{true: key.ModCommand, false: key.ModCtrl}[runtime.GOOS == "darwin"]

// The Problems panel has a "Tests only" toggle in its header.
func TestProblemsPanelTestsOnlyToggle(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.probs.Set([]problems.Problem{
		{File: "a.asm", Line: 1, Severity: toolchain.Error, Tool: "acme", Message: "bad"},
		{File: "a.asm", Line: 2, Severity: toolchain.Error, Tool: "6502 test", Message: "t"},
	})
	s.panel.visible = true
	h.frame()
	h.frame()
	rows := s.panel.headerH + panelRows*s.panel.rowH
	y := h.size.Y - 24 - rows + s.panel.headerH/2
	click := func() {
		h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse,
			Position: f32.Pt(float32(s.mainOrg.X+s.panel.filterX+10), float32(y))})
		h.frame()
		h.frame()
	}
	click()
	if !s.probs.Filtered() || s.probs.Len() != 1 || s.probs.At(0).Tool != "6502 test" {
		t.Fatalf("filtered %v len %d", s.probs.Filtered(), s.probs.Len())
	}
	click()
	if s.probs.Filtered() || s.probs.Len() != 2 {
		t.Fatalf("filter not cleared: len %d", s.probs.Len())
	}
}

// Resting the pointer on the "Tests only" toggle shows a tooltip with the
// command name, so the command can be found from the panel.
func TestProblemsToggleTooltip(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.probs.Set([]problems.Problem{{File: "a.asm", Line: 1, Severity: toolchain.Error, Tool: "acme", Message: "bad"}})
	s.panel.visible = true
	old := tipDelay
	tipDelay = 0
	defer func() { tipDelay = old }()
	var names []string
	tipSpy = func(name, keys string) { names = append(names, name) }
	defer func() { tipSpy = nil }()
	h.frame()
	h.frame()
	rows := s.panel.headerH + panelRows*s.panel.rowH
	y := h.size.Y - 24 - rows + s.panel.headerH/2
	h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse,
		Position: f32.Pt(float32(s.mainOrg.X+s.panel.filterX+10), float32(y))})
	h.frame()
	h.frame()
	found := false
	for _, n := range names {
		if n == s.cmdTitle(ide.CmdProblemsTestsOnly) {
			found = true
		}
	}
	if !found {
		t.Errorf("no tooltip for the toggle, saw %q", names)
	}
}

// quietAllocs is testing.AllocsPerRun that is not fooled by other goroutines.
// AllocsPerRun counts the mallocs of the whole process, so a background
// goroutine of an earlier test shows up as allocations of f. The code under
// test allocates on every run or never; noise is sporadic, so the lowest of a
// few measurements is the real figure.
func quietAllocs(runs int, f func()) float64 {
	best := testing.AllocsPerRun(runs, f)
	for i := 0; i < 9 && best > 0; i++ {
		time.Sleep(20 * time.Millisecond)
		best = min(best, testing.AllocsPerRun(runs, f))
	}
	return best
}
