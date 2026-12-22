package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
	"pagezero/internal/theme"
)

// tbIDs lists the IDs of the toolbar's buttons.
func tbIDs(s *state) []string {
	var out []string
	for _, it := range s.toolbarItems() {
		out = append(out, it.id)
	}
	return out
}

func tbItem(s *state, id string) (dbgItem, bool) {
	for _, it := range s.toolbarItems() {
		if it.id == id {
			return it, true
		}
	}
	return dbgItem{}, false
}

// projectWindow opens a project made of files in a window; main is the
// file shown.
func projectWindow(t *testing.T, files map[string]string, main string) *harness {
	t.Helper()
	root := writeProject(t, files)
	deps, _ := fakeDeps(t, true)
	h := newHarness(t, filepath.Join(root, filepath.FromSlash(main)), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	return h
}

// The toolbar's buttons follow the session: Run, Debug and Build at rest,
// dimmed with Stop while a build runs, and the debug group (and nothing
// else) in a debug session.
func TestToolbarStatesBySession(t *testing.T) {
	r := newUXBarRig(t, "en")
	s := r.s
	if !s.toolbarShown() {
		t.Fatal("no toolbar")
	}
	if got := strings.Join(tbIDs(s), ","); got != "run,debug,build" {
		t.Fatalf("at rest: %s", got)
	}
	for _, id := range []string{"run", "debug", "build"} {
		if it, _ := tbItem(s, id); !it.enabled {
			t.Errorf("%s is dimmed at rest", id)
		}
	}
	if it, _ := tbItem(s, "run"); it.cmd != ide.CmdRun || s.debugBarName(it) != s.cmdTitle(ide.CmdRun) {
		t.Errorf("Run: %+v", it)
	}

	r.setHold(make(chan struct{}))
	s.disp.Do(ide.CmdBuild)
	r.waitFor("building", func() bool { return s.ctl.Status().Kind == ide.KindBuilding })
	if got := strings.Join(tbIDs(s), ","); got != "run,debug,build,stop,restart" {
		t.Fatalf("building: %s", got)
	}
	for _, id := range []string{"run", "debug", "build"} {
		if it, _ := tbItem(s, id); it.enabled {
			t.Errorf("%s acts while building", id)
		}
	}
	close(r.holdCh())
	r.setHold(nil)
	r.waitFor("built", func() bool { return !s.ctl.Status().Busy })
	r.frame()
	if _, ok := tbItem(s, "stop"); ok {
		t.Error("Stop after the build")
	}

	r.startDebugging()
	r.fake.StopAt(0x0803, debugger.ReasonBreakpoint, "src/main.asm", 3)
	r.waitFor("stop", func() bool { return s.dbgStatus.Stopped() && s.dbg.have })
	ids := tbIDs(s)
	seen := map[string]int{}
	for _, id := range ids {
		seen[id]++
	}
	for _, id := range []string{"run", "debug"} {
		if seen[id] > 0 {
			t.Errorf("%s in a debug session: %v", id, ids)
		}
	}
	for _, id := range []string{"continue", "stop", "restart", "stepInto", "stepOver", "stepOut", "runToCursor", "build"} {
		if seen[id] != 1 {
			t.Errorf("%s shown %d times: %v", id, seen[id], ids)
		}
	}
	// One row of stepping buttons: each label is drawn once.
	count := map[string]int{}
	textSpy = func(txt string) { count[txt]++ }
	r.frame()
	textSpy = nil
	for _, l := range []string{"Step Into", "Step Over", "Step Out", "Run to Cursor"} {
		if count[l] != 1 {
			t.Errorf("%q drawn %d times", l, count[l])
		}
	}
	if _, ok := s.tbar.rects["dock"]; !ok {
		t.Error("no dock toggle in a debug session")
	}
	if s.statusFill() != tok().StatusDebug {
		t.Error("the status bar keeps its colour in a debug session")
	}
	s.disp.Do(ide.CmdStop)
	r.waitFor("ended", func() bool { return !s.dbgStatus.Active })
	r.frame()
	if s.statusFill() != tok().Chrome {
		t.Error("the status bar keeps the debug colour")
	}
}

// View > Show Toolbar hides the toolbar; a debug session shows it anyway.
func TestToolbarHiddenByViewMenu(t *testing.T) {
	r := newDebugRig(t)
	s := r.s
	if !s.itemChecked(menuItem{cmd: ide.CmdViewToolbar}) {
		t.Fatal("the menu item is not checked")
	}
	s.disp.Do(ide.CmdViewToolbar)
	r.frame()
	if s.toolbarShown() || len(s.tbar.rects) != 0 || s.itemChecked(menuItem{cmd: ide.CmdViewToolbar}) {
		t.Fatal("the toolbar is still shown")
	}
	r.startDebugging()
	r.stopAt(1)
	r.frame()
	if !s.toolbarShown() || s.tbar.rects["stepInto"].Empty() {
		t.Fatal("no debug buttons with the toolbar hidden")
	}
	s.disp.Do(ide.CmdViewToolbar)
	if !s.tbar.visible {
		t.Fatal("not shown again")
	}
}

// The selector names the machine and emulator and lists what the project
// can switch.
func TestTargetSelectorPerProject(t *testing.T) {
	h := newHarness(t, "", nil)
	if h.s.selectorText(selFull) != "No project" || h.s.targetMenuItems() != nil {
		t.Fatalf("no project: %q %v", h.s.selectorText(selFull), h.s.targetMenuItems())
	}
	if name, keys := h.s.selectorTip(); name != h.s.cmdTitle(ide.CmdToolsWindow) || keys != h.s.shortcut(ide.CmdToolsWindow) {
		t.Fatalf("tip %q %q", name, keys)
	}

	// A C64 project with one target: VICE or the Ultimate.
	c64 := projectWindow(t, map[string]string{"pagezero.toml": "[[targets]]\nname = \"main\"\nsources = [\"a.bas\"]\n", "a.bas": "10 print 1\n"}, "a.bas")
	s := c64.s
	if got := s.selectorText(selFull); got != "C64 · VICE" {
		t.Fatalf("selector %q", got)
	}
	labels := func(items []menuItem) string {
		var out []string
		for _, it := range items {
			switch {
			case it.sep:
				out = append(out, "-")
			case it.cmd != "":
				out = append(out, string(it.cmd))
			default:
				l := it.label
				if it.checked {
					l = "*" + l
				}
				out = append(out, l)
			}
		}
		return strings.Join(out, "|")
	}
	if got := labels(s.targetMenuItems()); got != "Machine|-|Run on|*VICE|Ultimate (network)|Built-in emulator|-|tools.window" {
		t.Fatalf("C64 menu %s", got)
	}
	for _, it := range s.targetMenuItems() {
		if strings.HasPrefix(it.label, "Ultimate") {
			it.act()
		}
	}
	if it, _ := tbItem(s, "run"); it.cmd != ide.CmdRunUltimate || s.selectorText(selFull) != "C64 · Ultimate" {
		t.Fatalf("Ultimate chosen: run %s, selector %q", it.cmd, s.selectorText(selFull))
	}

	// Two targets: the build target can be chosen.
	two := projectWindow(t, map[string]string{
		"pagezero.toml": "[[targets]]\nname = \"game\"\nsources = [\"a.bas\"]\n\n[[targets]]\nname = \"intro\"\nsources = [\"b.bas\"]\n",
		"a.bas":         "10 print 1\n", "b.bas": "10 print 2\n",
	}, "a.bas")
	s = two.s
	if got := labels(s.targetMenuItems()); !strings.HasPrefix(got, "Build target|*Automatic (from the open file)|game|intro|-|Machine|-|Run on|") {
		t.Fatalf("two targets: %s", got)
	}
	if s.buildTarget() != "game" {
		t.Fatalf("automatic target %q", s.buildTarget())
	}
	for _, it := range s.targetMenuItems() {
		if it.label == "intro" {
			it.act()
		}
	}
	if s.buildTarget() != "intro" {
		t.Fatalf("chosen target %q", s.buildTarget())
	}

	// A VIC-20 project offers the machine and its expansion.
	vic := projectWindow(t, map[string]string{"pagezero.toml": "machine = \"vic20\"\nexpansion = \"8k\"\n[[targets]]\nsources = [\"a.bas\"]\n", "a.bas": "10 print 1\n"}, "a.bas")
	s = vic.s
	if got := s.selectorText(selFull); got != "VIC-20 +8K · VICE" {
		t.Fatalf("VIC-20 selector %q", got)
	}
	if got := labels(s.targetMenuItems()); got != "Machine|RAM expansion|-|tools.window" {
		t.Fatalf("VIC-20 menu %s", got)
	}

	x16 := projectWindow(t, map[string]string{"pagezero.toml": "machine = \"x16\"\n[[targets]]\nsources = [\"a.bas\"]\n", "a.bas": "10 print 1\n"}, "a.bas")
	if got := x16.s.selectorText(selFull); got != "X16 · x16emu" {
		t.Fatalf("X16 selector %q", got)
	}
}

// The status bar's parts: the state, the problems (a click opens the
// panel), the memory of the build and the Git branch (a click opens the Git
// panel).
func TestStatusSegmentsAndClicks(t *testing.T) {
	r := newUXBarRig(t, "en")
	s := r.s
	if g := s.stateSeg(); g.text != "Ready" {
		t.Fatalf("state %q", g.text)
	}
	s.disp.Do(ide.CmdBuild)
	r.waitFor("built", func() bool { return s.ctl.Status().Kind == ide.KindBuilt })
	r.frame()
	if g := s.stateSeg(); !strings.HasPrefix(g.text, "Built in ") || g.icon == 0 {
		t.Fatalf("state %q", g.text)
	}
	m := s.sbar.mem
	if !m.ok || m.lo != 0x0801 || int(m.hi) != 0x0801+m.n-1 {
		t.Fatalf("memory %+v", m)
	}
	segs, _, _ := s.rightSegs()
	found := false
	for _, g := range segs {
		if g.id == "mem" {
			found = g.text == "$0801–$"+hex4(m.hi)+" · "+itoa(m.n)+" B"
		}
	}
	if !found {
		t.Fatalf("memory part %+v", segs)
	}
	// The build message is in the state and the memory: the middle is free.
	if !s.msgCovered(s.status) {
		t.Errorf("the middle repeats %q", s.status)
	}

	r.setFail(true)
	s.disp.Do(ide.CmdBuild)
	r.waitFor("failed", func() bool { return s.ctl.Status().Kind == ide.KindBuildFailed })
	r.setFail(false)
	r.frame()
	if g := s.stateSeg(); g.text != "Build failed" {
		t.Fatalf("state %q", g.text)
	}
	if g, ok := s.problemsSeg(); !ok || g.text != "2" || g.text2 != "1" {
		t.Fatalf("problems %+v", g)
	}
	s.toggleProblems() // the failed build opened it; close it
	r.frame()
	if s.panel.visible {
		t.Fatal("Problems still open")
	}
	pr := s.sbar.rects["problems"]
	if pr.Empty() {
		t.Fatal("no problems part")
	}
	c := pr.Min.Add(pr.Max).Div(2)
	r.click(c.X, c.Y)
	if !s.panel.visible {
		t.Fatal("a click on the problem counts did not open Problems")
	}

	// A Git branch, read from HEAD without running git.
	root := s.ws.Project.Root
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "HEAD"), []byte("ref: refs/heads/feature/ship\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.onFocus()
	r.frame()
	if s.sbar.branch != "feature/ship" {
		t.Fatalf("branch %q", s.sbar.branch)
	}
	br := s.sbar.rects["branch"]
	if br.Empty() {
		t.Fatal("no branch part")
	}
	c = br.Min.Add(br.Max).Div(2)
	r.click(c.X, c.Y)
	if !s.gp.visible {
		t.Fatal("a click on the branch did not open the Git panel")
	}
}

func TestParseHead(t *testing.T) {
	for in, want := range map[string]string{
		"ref: refs/heads/main\n":                      "main",
		"ref: refs/heads/feature/x\r\n":               "feature/x",
		"0123456789abcdef0123456789abcdef01234567\n":  "0123456",
		"ref: refs/heads/\n":                          "",
		"ref: refs/heads/a b\n":                       "",
		"ref: refs/heads/a\x01b\n":                    "",
		"ref: refs/heads/" + strings.Repeat("x", 101): "",
		"garbage": "",
		"":        "",
	} {
		if got := parseHead([]byte(in)); got != want {
			t.Errorf("parseHead(%q) = %q, want %q", in, got, want)
		}
	}
	// A worktree: .git is a file naming the repository's folder.
	dir := t.TempDir()
	gd := filepath.Join(dir, "gitdir")
	if err := os.MkdirAll(gd, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gd, "HEAD"), []byte("ref: refs/heads/wt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	proj := filepath.Join(dir, "proj")
	if err := os.MkdirAll(filepath.Join(proj, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, ".git"), []byte("gitdir: ../gitdir\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readBranch(filepath.Join(proj, "sub")); got != "wt" {
		t.Fatalf("worktree branch %q", got)
	}
}

// The bars keep their parts apart and inside the window at every width,
// in English and Polish, at rest and in a debug session.
func TestBarsNarrowWithoutOverlap(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		d := newDriveRig(t, lang)
		check := func(what string) {
			for _, w := range []int{1280, 800, 600, 420} {
				d.size = image.Pt(w, 600)
				d.frame()
				d.frame()
				for name, rects := range map[string]map[string]image.Rectangle{"toolbar": d.s.tbar.rects, "status": d.s.sbar.rects} {
					if len(rects) == 0 {
						t.Fatalf("%s %s %d: no %s parts", lang, what, w, name)
					}
					for ida, a := range rects {
						if a.Min.X < 0 || a.Max.X > w {
							t.Errorf("%s %s %d: %s %s %v leaves the window", lang, what, w, name, ida, a)
						}
						for idb, b := range rects {
							if ida < idb && a.Overlaps(b) {
								t.Errorf("%s %s %d: %s %s %v and %s %v overlap", lang, what, w, name, ida, a, idb, b)
							}
						}
					}
				}
				if _, ok := d.s.tbar.rects["sel"]; !ok {
					t.Errorf("%s %s %d: no selector", lang, what, w)
				}
			}
		}
		check("rest")
		d.startDebugging()
		d.stopComputer(2)
		d.stopDrive(1, 4)
		check("drive")
		if _, ok := d.s.tbar.rects["dock"]; !ok {
			t.Errorf("%s: no dock toggle at 420", lang)
		}
	}
}

// The spinner of a build asks for frames only while the build runs; an
// idle window asks for none.
func TestBuildSpinnerOnlyWhileBusy(t *testing.T) {
	r := newUXBarRig(t, "en")
	// The project's first work (the gutter's assembly, the explorer) ends.
	idle := func() bool {
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			r.frame()
			if _, ok := r.router.WakeupTime(); !ok {
				return true
			}
		}
		return false
	}
	idle()
	if at, ok := r.router.WakeupTime(); ok {
		t.Fatalf("a frame is due in an idle window in %v", time.Until(at))
	}
	r.setHold(make(chan struct{}))
	r.s.disp.Do(ide.CmdBuild)
	r.waitFor("building", func() bool { return r.s.ctl.Status().Kind == ide.KindBuilding })
	r.frame()
	if at, ok := r.router.WakeupTime(); !ok || at.IsZero() {
		t.Fatal("the spinner does not turn while building")
	}
	close(r.holdCh())
	r.setHold(nil)
	r.waitFor("built", func() bool { return !r.s.ctl.Status().Busy })
	if !idle() {
		t.Fatal("frames are still due 3 s after the build")
	}
}

// A debug stop's message has no key sentence: the keys are in the
// toolbar's tooltips.
func TestDebugMessageWithoutKeys(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	msg := r.s.describeDebug(r.s.dbgStatus)
	if strings.Contains(msg, "continues") || strings.Contains(msg, "steps") || !strings.HasPrefix(msg, "Reason: breakpoint") {
		t.Fatalf("message %q", msg)
	}
	if r.s.msgCovered(msg) {
		t.Fatal("the stop's message is left out")
	}
	if tip := r.s.debugBarTip(dbgItem{cmd: ide.CmdStepOver, label: "x", enabled: true}); !strings.HasSuffix(tip, r.s.shortcut(ide.CmdStepOver)) {
		t.Fatalf("Step Over tip %q", tip)
	}
}

// The debug colour of the status bar is a theme token in every theme (the
// theme package checks its contrast).
func TestStatusDebugToken(t *testing.T) {
	for _, th := range theme.All() {
		if !theme.StatusDebugReadable(th, th.StatusDebug) {
			t.Errorf("%s: text is not readable on the debug status bar", th.ID)
		}
	}
}

// The selector's machine menu: it shows the current machine and expansion,
// writes a change into pagezero.toml (comments kept), reloads the project
// and says which target Run builds.
func TestSelectorChangesMachine(t *testing.T) {
	const src = "# my project\nname = \"g\" # the name\nmachine = \"vic20\"\nexpansion = \"8k\"\n\n[[targets]]\nname = \"main\"\nsources = [\"a.bas\"]\n"
	h := projectWindow(t, map[string]string{"pagezero.toml": src, "a.bas": "10 print 1\n"}, "a.bas")
	s := h.s
	sub := func(label string) []menuItem {
		for _, it := range s.targetMenuItems() {
			if it.label == label && it.sub != nil {
				return it.sub()
			}
		}
		t.Fatalf("no %q submenu", label)
		return nil
	}
	checked := func(items []menuItem) string {
		for _, it := range items {
			if it.checked {
				return it.label
			}
		}
		return ""
	}
	if got := checked(sub("Machine")); got != "Commodore VIC-20" {
		t.Fatalf("machine %q", got)
	}
	var ids []string
	for _, it := range sub("Machine") {
		ids = append(ids, it.label)
	}
	if len(ids) < 6 {
		t.Fatalf("machines %v", ids)
	}
	if got := checked(sub("RAM expansion")); got != "+8k" {
		t.Fatalf("expansion %q", got)
	}
	if tip, _ := s.selectorTip(); !strings.Contains(tip, "Run builds: main") {
		t.Fatalf("tip %q", tip)
	}
	root := s.ws.Project.Root
	read := func() string {
		b, err := os.ReadFile(filepath.Join(root, "pagezero.toml"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	for _, it := range sub("RAM expansion") {
		if it.label == "+16k" {
			it.act()
		}
	}
	if got := read(); got != strings.Replace(src, `"8k"`, `"16k"`, 1) {
		t.Fatalf("file:\n%s", got)
	}
	if s.ws.Project.Expansion != "16k" || s.selectorText(selFull) != "VIC-20 +16K · VICE" {
		t.Fatalf("not reloaded: %q %q", s.ws.Project.Expansion, s.selectorText(selFull))
	}

	for _, it := range sub("Machine") {
		if it.label == "Commodore 128" || strings.Contains(it.label, "128") {
			it.act()
		}
	}
	want := strings.Replace(strings.Replace(src, `"vic20"`, `"c128"`, 1), "expansion = \"8k\"\n", "", 1)
	if got := read(); got != want {
		t.Fatalf("file:\n%s\nwant:\n%s", got, want)
	}
	if s.ws.Project.Machine != "c128" || !strings.Contains(s.status, "next Run builds again") {
		t.Fatalf("machine %q status %q", s.ws.Project.Machine, s.status)
	}
	for _, it := range s.targetMenuItems() {
		if it.label == "RAM expansion" {
			t.Fatal("expansion menu on a C128")
		}
	}

	// Refused: a form the edit does not handle leaves the file alone.
	bad := "machine = \"\"\"c128\"\"\"\n[[targets]]\nname = \"main\"\nsources = [\"a.bas\"]\n"
	if err := os.WriteFile(filepath.Join(root, "pagezero.toml"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	s.setMachine("plus4", "")
	if read() != bad || !strings.Contains(s.status, "by hand") {
		t.Fatalf("refusal: %q", s.status)
	}
}

// While a program runs, the plain toolbar has Stop, Restart and Apply
// Changes; the Run button names the Ultimate when it is on.
func TestToolbarRestartApplyAndUltimateLabel(t *testing.T) {
	r := newUXBarRig(t, "en")
	s := r.s
	s.tbar.ultimate = true
	if it, _ := tbItem(s, "run"); it.cmd != ide.CmdRunUltimate || it.label != s.tr.T("tb_run_ultimate") {
		t.Errorf("Run with the Ultimate on: %+v", it)
	}
	s.tbar.ultimate = false
	if it, _ := tbItem(s, "run"); it.label != s.tr.T("tb_run") {
		t.Errorf("Run label %q", it.label)
	}
}

// The Debug menu starts with Stop, Restart Program and Apply Changes, and
// a submenu with nothing enabled in it is greyed.
func TestDebugMenuTopGroupAndGreyedSubmenus(t *testing.T) {
	r := newUXBarRig(t, "en")
	s := r.s
	var items []menuItem
	for _, top := range s.menu.tops {
		if top.title == s.tr.T("menu_debug") {
			items = top.items()
		}
	}
	have := map[ide.Command]bool{}
	for _, it := range items[:8] {
		have[it.cmd] = true
	}
	for _, c := range []ide.Command{ide.CmdStop, ide.CmdRestartProgram, ide.CmdApplyChanges} {
		if !have[c] {
			t.Errorf("%s is not in the top group of the Debug menu", c)
		}
	}
	for _, it := range items {
		if it.sub != nil && it.label == s.tr.T("menu_debug_reverse") && s.enabledItem(it) {
			t.Error("Reverse is enabled without a session")
		}
	}
}

// While a game test is recorded the toolbar shows Stop Recording and Add
// assertion, even when the toolbar is hidden; the buttons run the commands.
func TestToolbarStopRecordingButton(t *testing.T) {
	r := newUXBarRig(t, "en")
	s := r.s
	if _, ok := tbItem(s, "stopRecording"); ok {
		t.Fatal("Stop Recording without a recording")
	}
	s.tbar.visible = false
	s.gt.rec = &gameRec{stop: make(chan struct{}), capture: make(chan struct{}, 1)}
	if !s.toolbarShown() {
		t.Fatal("toolbar hidden while recording")
	}
	it, ok := tbItem(s, "stopRecording")
	if !ok || !it.enabled || it.cmd != ide.CmdGameTestStop || it.label != "Stop Recording" {
		t.Fatalf("Stop Recording: %+v", it)
	}
	add, ok := tbItem(s, "addAssertion")
	if !ok || add.cmd != ide.CmdGameTestAddAssert {
		t.Fatalf("Add assertion: %+v", add)
	}
	add.act()
	select {
	case <-s.gt.rec.capture:
	default:
		t.Error("Add assertion did not ask for a capture")
	}
	it.act()
	select {
	case <-s.gt.rec.stop:
	default:
		t.Error("Stop Recording did not end the recording")
	}
	s.gt.rec = nil
	if _, ok := tbItem(s, "stopRecording"); ok {
		t.Error("button stays after the recording")
	}
}

// While a game test records, Run, Debug and Build are off with a reason, and
// a start by any other way is refused.
func TestRecordingBlocksRunDebugBuild(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.gt.rec = &gameRec{stop: make(chan struct{}), capture: make(chan struct{}, 1)}
	defer func() { s.gt.rec = nil }()
	for _, c := range []ide.Command{ide.CmdRun, ide.CmdDebug, ide.CmdBuild, ide.CmdRestartProgram} {
		if on, why := s.cmdState(c); on || why != whyRecording {
			t.Errorf("%s: on %v why %q", c, on, why)
		}
		if s.cmdDisabledReason(c) != s.tr.T("why_recording") {
			t.Errorf("%s: reason %q", c, s.cmdDisabledReason(c))
		}
	}
	for _, it := range s.toolbarItems() {
		if (it.id == "run" || it.id == "debug" || it.id == "build") && (it.enabled || it.why == "") {
			t.Errorf("button %s enabled %v why %q", it.id, it.enabled, it.why)
		}
	}
	s.startJob(jobRun)
	if s.status != s.tr.T("why_recording") {
		t.Errorf("status %q", s.status)
	}
}

// The other ways to start an emulator (run a graphics program, an encoder
// step, Restart Program) go through the same recording guard.
func TestRecordingBlocksOtherStarts(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.gt.rec = &gameRec{stop: make(chan struct{}), capture: make(chan struct{}, 1)}
	defer func() { s.gt.rec = nil }()
	for name, start := range map[string]func(){
		"graphics program": func() { s.runProgram("x.prg") },
		"encoder step":     func() { s.encRunStep("1") },
		"restart":          s.restartProgram,
	} {
		s.status = ""
		start()
		if s.status != s.tr.T("why_recording") {
			t.Errorf("%s: status %q", name, s.status)
		}
		if s.ctl.Status().Busy {
			t.Errorf("%s started a job while recording", name)
		}
	}
}

// The Run target chosen in the selector's menu is saved in the settings, and
// the chip and the menu show it (the built-in emulator beats the Ultimate).
func TestSelectorRunBuiltin(t *testing.T) {
	h := projectWindow(t, map[string]string{"pagezero.toml": "[[targets]]\nname = \"main\"\nsources = [\"a.bas\"]\n", "a.bas": "10 print 1\n"}, "a.bas")
	s := h.s
	s.cfg = &ide.UserConfig{Dir: t.TempDir()}
	choose := func(label string) {
		for _, it := range s.targetMenuItems() {
			if it.label == label {
				it.act()
				return
			}
		}
		t.Fatalf("no menu item %q", label)
	}
	choose("Built-in emulator")
	h.waitFor("built-in saved", func() bool { return s.userSettings().Emulator.RunBuiltin() })
	if got := s.selectorText(selFull); got != "C64 · Built-in" {
		t.Fatalf("selector %q", got)
	}
	if name, _ := s.selectorTip(); !strings.Contains(name, "built-in emulator") {
		t.Fatalf("tip %q", name)
	}
	choose("VICE")
	h.waitFor("VICE saved", func() bool { return !s.userSettings().Emulator.RunBuiltin() })
	if got := s.selectorText(selFull); got != "C64 · VICE" {
		t.Fatalf("selector %q", got)
	}
	h.waitFor("file written", func() bool {
		got, _, err := settings.Load(s.cfg.SettingsPath())
		return err == nil && !got.Emulator.RunBuiltin() && got.Emulator.RunTarget == settings.RunTargetVICE
	})
}
