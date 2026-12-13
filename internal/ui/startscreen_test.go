package ui

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/extools"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// startHarness is a window with no folder, with the given config.
func startHarness(t *testing.T, opts Options) *harness {
	t.Helper()
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	opts.Tr = tr
	h := &harness{t: t, size: image.Pt(1100, 640)}
	h.s = newState(opts, func() {})
	return h
}

func TestStartScreenShowsAndGoes(t *testing.T) {
	h := startHarness(t, Options{})
	h.frame()
	h.frame()
	if !h.s.start.shown {
		t.Fatal("no start screen on a first start")
	}
	h.s.sess.RecentFolders = []string{filepath.Join(t.TempDir(), "one")}
	h.frame()
	if got := len(h.s.startRecent()); got != 1 {
		t.Fatalf("%d recent rows", got)
	}
	root := demoProject(t)
	h.s.openFolderPath(root)
	h.waitTree()
	h.frame()
	if h.s.start.shown || h.s.startScreenOn() {
		t.Fatal("the start screen stays after a folder opened")
	}
}

func TestStartScreenKeysAndActions(t *testing.T) {
	h := startHarness(t, Options{})
	h.frame()
	h.frame()
	h.press(key.NameDownArrow, 0)
	if h.s.start.sel != 1 {
		t.Fatalf("sel %d after Down", h.s.start.sel)
	}
	h.press(key.NameUpArrow, 0)
	h.press(key.NameUpArrow, 0)
	if h.s.start.sel != startActions-1 {
		t.Fatalf("sel %d, want the last action after wrapping", h.s.start.sel)
	}
	h.press(key.NameReturn, 0) // Tutorial
	if !h.s.tut.visible {
		t.Fatal("Enter on Tutorial did not open the tutorials")
	}
	h.s.tut.visible = false
	h.s.start.sel = 2
	h.press(key.NameReturn, 0)
	if !h.s.exw.open {
		t.Fatal("Enter on Try an Example did not open the examples")
	}
}

func TestStartScreenOpensRecent(t *testing.T) {
	h := startHarness(t, Options{})
	root := demoProject(t)
	h.s.sess.RecentFolders = []string{root}
	h.frame()
	h.s.startRun(startActions)
	h.waitTree()
	if h.s.exp.rootPath() != root {
		t.Fatalf("root %q", h.s.exp.rootPath())
	}
}

// The bar shows when the check finds no VICE, goes when one is found, and
// the Run that failed for want of VICE starts by itself then.
func TestViceBarAndResume(t *testing.T) {
	root := demoProject(t)
	var found atomic.Bool
	h := startHarness(t, Options{Config: &ide.UserConfig{Dir: t.TempDir()}, Path: root})
	h.s.xtInit()
	h.s.xt.check = func(_ context.Context, tl extools.Tool, _ extools.Env) extools.State {
		if tl.ID == viceToolID && found.Load() {
			return extools.State{Tool: tl, Status: extools.Found, Path: "/x/x64sc"}
		}
		return extools.State{Tool: tl, Status: extools.Missing}
	}
	h.waitLoaded()
	h.waitFor("the bar", func() bool { return h.s.viceBarShown() })

	h.s.xt.missing = viceToolID
	h.s.lastJob = jobRebuild
	h.s.viceRunFailed()
	if !h.s.vb.retry || h.s.vb.retryKind != jobRebuild {
		t.Fatalf("the Run does not wait: %+v", h.s.vb)
	}
	found.Store(true)
	h.s.openTools(viceToolID) // the window checks every tool again
	h.waitFor("the bar to go", func() bool { return !h.s.viceBarShown() })
	if h.s.vb.retry {
		t.Fatal("the Run still waits")
	}
	if h.s.lastJob != jobRebuild {
		t.Fatalf("the Run did not start again: last job %v", h.s.lastJob)
	}
}

func TestViceBarDismiss(t *testing.T) {
	h := startHarness(t, Options{Config: &ide.UserConfig{Dir: t.TempDir()}})
	h.s.xtInit()
	h.s.xt.check = func(_ context.Context, tl extools.Tool, _ extools.Env) extools.State {
		return extools.State{Tool: tl, Status: extools.Missing}
	}
	h.waitFor("the bar", func() bool { return h.s.viceBarShown() })
	h.s.vb.dismissed = true
	h.frame()
	if h.s.viceBarShown() {
		t.Fatal("dismissed bar is shown")
	}
	h.s.xt.missing = viceToolID
	h.s.viceRunFailed()
	if !h.s.viceBarShown() {
		t.Fatal("a failed Run does not bring the bar back")
	}
}

// A folder with sources and no pagezero.toml: Build offers to make it, and
// building goes on after it.
func TestFolderWithoutProjectOffersToml(t *testing.T) {
	root := filepath.Join(t.TempDir(), "plain")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.asm"), []byte("\t* = $0801\n\trts\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	if h.s.ws.Project != nil || !h.s.folderWithoutProject() {
		t.Fatal("expected a folder without a project")
	}
	if !h.s.cmdEnabled(ide.CmdBuild) {
		t.Fatal("Build is off in a folder that can get a project file")
	}
	h.s.startJob(jobBuild)
	m := h.s.modal
	if m == nil || !strings.Contains(m.msg, "main.asm") {
		t.Fatalf("no offer: %+v status %q", m, h.s.status)
	}
	if _, err := os.Stat(filepath.Join(root, "pagezero.toml")); err == nil {
		t.Fatal("the file was made before the answer")
	}
	m.btns[0].act()
	h.waitFor("the project", func() bool { return h.s.ws.Project != nil })
	b, err := os.ReadFile(filepath.Join(root, "pagezero.toml"))
	if err != nil || !strings.Contains(string(b), "main.asm") || strings.Contains(string(b), "exe") {
		t.Fatalf("file %q, %v", b, err)
	}
	h.waitFor("the build", func() bool { return h.s.lastJob == jobBuild && h.s.ctl.Status().Seq > 0 })
}

func TestFolderWithoutProjectNoSource(t *testing.T) {
	root := filepath.Join(t.TempDir(), "empty")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	h.s.startJob(jobBuild)
	if h.s.modal != nil || h.s.status != h.s.tr.T("noproj_no_source") {
		t.Fatalf("status %q", h.s.status)
	}
}

// Typing on the start screen goes into the empty document and the editor
// takes the place of the screen.
func TestStartScreenTypingOpensEditor(t *testing.T) {
	h := startHarness(t, Options{})
	h.frame()
	h.frame()
	h.typeText("x")
	if h.s.startScreenOn() || h.s.ed.Buf.Len() == 0 {
		t.Fatalf("start on %v, buffer %d", h.s.startScreenOn(), h.s.ed.Buf.Len())
	}
}

// The start screen has no tab strip; typing brings the editor and the strip.
func TestStartScreenHidesTabStrip(t *testing.T) {
	h := startHarness(t, Options{})
	h.frame()
	h.frame()
	g := h.s.fgroup()
	if g.bodyDy != 0 || len(g.rects) != 0 {
		t.Fatalf("tab strip under the start screen: body at %d, %d tabs", g.bodyDy, len(g.rects))
	}
	h.typeText("x")
	if g.bodyDy == 0 || len(g.rects) != 1 {
		t.Fatalf("no tab strip after typing: body at %d, %d tabs", g.bodyDy, len(g.rects))
	}
}

// The bar's buttons take the focus with Tab and Enter presses them.
func TestViceBarKeyboard(t *testing.T) {
	h := startHarness(t, Options{Config: &ide.UserConfig{Dir: t.TempDir()}})
	h.s.xtInit()
	h.s.xt.check = func(_ context.Context, tl extools.Tool, _ extools.Env) extools.State {
		return extools.State{Tool: tl, Status: extools.Missing}
	}
	h.waitFor("the bar", func() bool { return h.s.viceBarShown() })
	focused := func(b *btnState) bool { return h.router.Source().Focused(&b.tag) }
	// The window's Tab traversal moves the focus to any tag that has a
	// focus filter; the harness has no window, so it asks for the focus.
	focus := func(b *btnState) {
		h.router.Source().Execute(key.FocusCmd{Tag: &b.tag})
		h.frame()
		h.frame()
	}
	focus(&h.s.vb.open)
	if !focused(&h.s.vb.open) {
		t.Fatal("the Install or Locate button can not take the focus")
	}
	h.press(key.NameReturn, 0)
	if !h.s.xt.open {
		t.Fatal("Enter on the button did not open the Tools window")
	}
	h.s.closeTools()
	h.frame()
	h.frame()
	focus(&h.s.vb.x)
	if !focused(&h.s.vb.x) {
		t.Fatal("the hide button can not take the focus")
	}
	h.press(key.NameSpace, 0)
	if h.s.viceBarShown() {
		t.Fatal("Space on the hide button left the bar")
	}
}

// Closing the Tools window with VICE still missing cancels the waiting Run.
func TestViceBarCloseCancelsRun(t *testing.T) {
	h := startHarness(t, Options{Config: &ide.UserConfig{Dir: t.TempDir()}})
	h.s.xtInit()
	h.s.xt.check = func(_ context.Context, tl extools.Tool, _ extools.Env) extools.State {
		return extools.State{Tool: tl, Status: extools.Missing}
	}
	h.waitFor("the bar", func() bool { return h.s.viceBarShown() })
	h.s.xt.missing = viceToolID
	h.s.lastJob = jobRebuild
	h.s.viceRunFailed()
	h.s.openTools(viceToolID)
	h.s.closeTools()
	if h.s.vb.retry {
		t.Fatal("the Run still waits")
	}
	if h.s.status != h.s.tr.T("status_vice_run_cancelled") {
		t.Fatalf("status %q", h.s.status)
	}
}
