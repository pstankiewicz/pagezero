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
	"gioui.org/io/semantic"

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
	h.press(key.NameEscape, 0) // the panel has the keyboard; Escape closes it
	if h.s.tut.visible {
		t.Fatal("Escape did not close the tutorials")
	}
	h.s.start.sel = 3
	h.press(key.NameReturn, 0)
	if !h.s.exw.open {
		t.Fatal("Enter on Try an Example did not open the examples")
	}
}

// The screen has an Open File button next to Open Folder, and the buttons
// of the commands that have keys know them (they are drawn at the right end).
func TestStartScreenOpenFileAndKeyHints(t *testing.T) {
	h := startHarness(t, Options{})
	var opened int
	h.s.disp.On(ide.CmdFileOpen, func() { opened++ })
	h.frame()
	h.frame()
	h.s.startRun(2)
	if opened != 1 {
		t.Fatalf("Open File ran %d times", opened)
	}
	for _, c := range []ide.Command{ide.CmdFileNewProject, ide.CmdFileOpenFolder, ide.CmdFileOpen} {
		if h.s.shortcut(c) == "" {
			t.Errorf("%s has no key to show", c)
		}
	}
	if got := h.s.tr.T("start_open_file"); got != "Open File…" {
		t.Errorf("label %q", got)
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
	if !h.s.xt.retry.on || h.s.xt.retry.kind != jobRebuild {
		t.Fatalf("the Run does not wait: %+v", h.s.xt.retry)
	}
	found.Store(true)
	h.s.openTools(viceToolID) // the window checks every tool again
	h.waitFor("the bar to go", func() bool { return !h.s.viceBarShown() })
	if h.s.xt.retry.on {
		t.Fatal("the Run still waits")
	}
	if h.s.lastJob != jobRebuild {
		t.Fatalf("the Run did not start again: last job %v", h.s.lastJob)
	}
	// The restarted job builds in the background and writes into the
	// project; let it finish so nothing writes while TempDir is removed.
	h.waitFor("the restarted build", func() bool {
		st := h.s.ctl.Status()
		return st.Seq > 0 && !st.Busy
	})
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
	// Let the build finish, so nothing writes into build/ while TempDir is
	// removed.
	h.waitFor("the build", func() bool {
		st := h.s.ctl.Status()
		return h.s.lastJob == jobBuild && st.Seq > 0 && !st.Busy
	})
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

// Typing on the start screen does not turn it into an Untitled editor, and
// it does not write into the hidden document.
func TestStartScreenTypingIsIgnored(t *testing.T) {
	h := startHarness(t, Options{})
	h.frame()
	h.frame()
	h.typeText("x")
	if !h.s.startScreenOn() || h.s.ed.Buf.Len() != 0 {
		t.Fatalf("start on %v, buffer %d", h.s.startScreenOn(), h.s.ed.Buf.Len())
	}
	h.frame()
	if h.s.toastByKey("start_typed") == nil {
		t.Error("typing on the start screen shows no hint")
	}
}

// Space does not run the selected action while the user is typing; after an
// arrow key it does.
func TestStartScreenSpaceWhileTyping(t *testing.T) {
	h := startHarness(t, Options{})
	h.frame()
	h.frame()
	h.s.start.sel = 4 // Tutorial
	h.typeText("hello")
	h.press(key.NameSpace, 0)
	h.typeText(" ")
	if h.s.tut.visible {
		t.Fatal("Space while typing ran the action")
	}
	h.press(key.NameDownArrow, 0)
	h.press(key.NameUpArrow, 0)
	h.press(key.NameSpace, 0)
	if !h.s.tut.visible {
		t.Fatal("Space after an arrow did not run the action")
	}
}

func TestMissingRecentFolderIsDropped(t *testing.T) {
	h := startHarness(t, Options{})
	root := demoProject(t)
	gone := filepath.Join(t.TempDir(), "gone")
	h.s.sess.RecentFolders = []string{gone, root}
	h.s.openFolderPath(gone)
	if len(h.s.sess.RecentFolders) != 1 || h.s.sess.RecentFolders[0] != root {
		t.Fatalf("recent %v", h.s.sess.RecentFolders)
	}
	if !strings.Contains(h.s.status, h.s.tr.T("folder_missing")) {
		t.Fatalf("status %q", h.s.status)
	}
}

// A folder whose drive or share is missing (its parent is gone too) stays in
// the recent list and the message says it is not available.
func TestUnavailableRecentFolderStays(t *testing.T) {
	h := startHarness(t, Options{})
	gone := filepath.Join(t.TempDir(), "nodrive", "proj")
	h.s.sess.RecentFolders = []string{gone}
	h.s.openFolderPath(gone)
	if len(h.s.sess.RecentFolders) != 1 {
		t.Fatalf("recent %v", h.s.sess.RecentFolders)
	}
	if !strings.Contains(h.s.status, h.s.tr.T("folder_unavailable")) {
		t.Fatalf("status %q", h.s.status)
	}
}

// No instruction for the command line in the status bar, and no hint toast
// over the start screen.
func TestStartScreenQuiet(t *testing.T) {
	h := startHarness(t, Options{})
	h.frame()
	h.frame()
	if strings.Contains(h.s.status, "pagezero") {
		t.Errorf("status %q", h.s.status)
	}
	h.s.hintToast()
	if h.s.toastByKey("hint") != nil {
		t.Error("hint toast over the start screen")
	}
}

// The explorer without a folder offers Open Folder and New Project.
func TestExplorerEmptyOffersNewProject(t *testing.T) {
	h := startHarness(t, Options{})
	h.frame()
	h.frame()
	n := 0
	for _, nd := range h.semNodes() {
		if nd.Desc.Class == semantic.Button && nd.Desc.Label == h.s.cmdTitle(ide.CmdFileNewProject) && nd.Desc.Bounds.Max.X < h.size.X/2 {
			n++
		}
	}
	if n == 0 {
		t.Error("no New Project button in the empty explorer")
	}
}

// The start screen has no tab strip; New File brings the editor and the strip.
func TestStartScreenHidesTabStrip(t *testing.T) {
	h := startHarness(t, Options{})
	h.frame()
	h.frame()
	g := h.s.fgroup()
	if g.bodyDy != 0 || len(g.rects) != 0 {
		t.Fatalf("tab strip under the start screen: body at %d, %d tabs", g.bodyDy, len(g.rects))
	}
	h.s.runCommand(ide.CmdFileNew)
	h.frame()
	h.frame()
	if h.s.startScreenOn() || g.bodyDy == 0 || len(g.rects) == 0 {
		t.Fatalf("no tab strip after New File: start %v, body at %d, %d tabs", h.s.startScreenOn(), g.bodyDy, len(g.rects))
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
	if h.s.xt.retry.on {
		t.Fatal("the Run still waits")
	}
	if h.s.status != h.s.tr.T("status_vice_run_cancelled") {
		t.Fatalf("status %q", h.s.status)
	}
}
