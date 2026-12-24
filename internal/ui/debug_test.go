package ui

import (
	"context"
	"image"
	"pagezero/internal/heat"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/debugger"
	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/ide/idetest"
)

const basicSrc = "10 print 1\n20 print 2\n30 goto 20\n"

// debugRig is a project in the window with a fake emulator and debugger.
type debugRig struct {
	*harness
	fake *idetest.Session
}

func newDebugRig(t *testing.T) *debugRig {
	t.Helper()
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.bas\"]\n",
		"a.bas":         basicSrc,
	})
	deps, _ := fakeDeps(t, true)
	fake := idetest.New()
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return fake, nil }
	h := newHarness(t, filepath.Join(root, "a.bas"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.s.plainBasicDock = true
	return &debugRig{harness: h, fake: fake}
}

func (r *debugRig) bpLines() []int {
	var out []int
	for _, b := range r.s.ctl.Breakpoints.List() {
		out = append(out, b.Line)
	}
	return out
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (r *debugRig) startDebugging() {
	r.t.Helper()
	r.press(key.NameF5, 0)
	r.waitFor("debug session", func() bool { return r.s.dbg != nil && !r.s.ctl.Status().Busy })
}

func (r *debugRig) stopAt(line int) {
	r.t.Helper()
	r.fake.StopAt(0xA7D8, debugger.ReasonBreakpoint, "a.bas", line)
	r.waitFor("stop", func() bool {
		return r.s.dbgStatus.Stopped() && r.s.dbg.have && r.s.dbg.snap.Gen == r.s.dbgStatus.Gen
	})
}

func TestF9AndGutterToggleBreakpoints(t *testing.T) {
	r := newDebugRig(t)
	r.s.ed.SetCaret(r.s.doc.Buf.LineStart(1))
	r.press(key.NameF9, 0)
	if got := r.bpLines(); !sameInts(got, []int{2}) {
		t.Fatalf("after F9: %v", got)
	}
	if m := r.s.mark(1); m == 0 {
		t.Fatal("no mark drawn for the breakpoint line")
	}
	r.press(key.NameF9, 0)
	if got := r.bpLines(); len(got) != 0 {
		t.Fatalf("second F9 left %v", got)
	}

	// A click in the breakpoint column of line 3 (the lines are 20 px, the
	// breadcrumb bar is 24).
	r.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse, Position: f32.Pt(float32(r.s.mainOrg.X+3), float32(r.s.mainOrg.Y+26+crumbBarDp+50))})
	r.frame()
	r.frame()
	if got := r.bpLines(); !sameInts(got, []int{3}) {
		t.Fatalf("after gutter click: %v", got)
	}
	if line, _ := r.s.ed.Caret(); line != 1 {
		t.Fatalf("the click in the gutter moved the caret to line %d", line)
	}
}

func TestBreakpointsMoveWithEdits(t *testing.T) {
	r := newDebugRig(t)
	r.s.ctl.ToggleBreakpoint("a.bas", 3)
	// Enter at the start of line 2 pushes line 3 down.
	r.s.ed.SetCaret(r.s.doc.Buf.LineStart(1))
	r.press(key.NameReturn, 0)
	if got := r.bpLines(); !sameInts(got, []int{4}) {
		t.Fatalf("after Enter: %v", got)
	}
	// Undo brings it back.
	r.press("Z", key.ModShortcut)
	if got := r.bpLines(); !sameInts(got, []int{3}) {
		t.Fatalf("after undo: %v", got)
	}
	// Deleting the line with the breakpoint drops it.
	r.s.ed.SetCaret(r.s.doc.Buf.LineEnd(1))
	r.press(key.NameDeleteForward, 0) // joins line 3 to line 2
	if got := r.bpLines(); len(got) != 0 {
		t.Fatalf("after joining the line away: %v", got)
	}
}

func TestDebugStopShowsLineAndPanelsReadOnlyWhenVisible(t *testing.T) {
	r := newDebugRig(t)
	r.s.ctl.ToggleBreakpoint("a.bas", 2)
	r.startDebugging()
	if r.s.dbg.hidden || r.s.dbgStatus.Stopped() {
		t.Fatal("the dock should be shown and the program running")
	}
	if !strings.HasPrefix(r.s.status, "Debugging: running") {
		t.Fatalf("status %q", r.s.status)
	}
	// While running nothing is read from VICE.
	before := len(r.fake.Calls())
	r.frame()
	r.frame()
	if n := len(r.fake.Calls()); n != before {
		t.Fatalf("frames while running made %d calls", n-before)
	}

	r.stopAt(2)
	if r.s.execDoc == nil || r.s.execDoc.ed.Exec != 2 {
		t.Fatal("the stop line is not marked")
	}
	if !strings.Contains(r.s.status, "Reason: breakpoint a.bas:2") {
		t.Fatalf("status %q", r.s.status)
	}
	// The call stack tab is the first: the stack is read, memory is not.
	waitFake(t, "CallStack", func() bool { return r.fake.Count("CallStack") > 0 })
	if r.fake.Count("ReadMemory") != 0 {
		t.Fatalf("memory was read for a tab that is not shown: %v", r.fake.Calls())
	}
	r.s.selectTab(tabMemory)
	waitFake(t, "memory read", func() bool { return r.fake.Count("ReadMemory") > 0 })

	// A hidden dock reads nothing at the next stop.
	r.s.toggleDock()
	reads := len(r.fake.Calls())
	r.fake.StopAt(0xA7D8, debugger.ReasonStep, "a.bas", 3)
	gen := r.s.dbgStatus.Gen
	r.waitFor("second stop", func() bool { return r.s.dbgStatus.Gen > gen })
	r.frame()
	time.Sleep(20 * time.Millisecond)
	r.frame()
	if n := len(r.fake.Calls()); n != reads {
		t.Fatalf("a hidden dock made %d calls: %v", n-reads, r.fake.Calls()[reads:])
	}
	if r.s.execDoc.ed.Exec != 3 {
		t.Fatalf("stop line %d, want 3", r.s.execDoc.ed.Exec)
	}

	// Stopping the session removes the dock and the marker.
	r.press(key.NameF5, key.ModShift)
	r.waitFor("session end", func() bool { return r.s.dbg == nil })
	if r.s.execDoc != nil || r.s.ed.Exec != 0 {
		t.Fatal("the stop line is still marked")
	}
}

func waitFake(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestStepKeysReachTheSession(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	keys := []struct {
		name key.Name
		mods key.Modifiers
		call string
	}{
		{key.NameF10, 0, "BasicStep"},
		{key.NameF11, 0, "BasicStep"},
		{key.NameF11, key.ModShift, "BasicStep"},
	}
	for i, k := range keys {
		r.press(k.name, k.mods)
		want := i + 1
		waitFake(t, k.call, func() bool { return r.fake.Count(k.call) >= want })
		r.stopAt(1 + i%2) // a new stop, so the next key finds the program stopped
	}
	// F5 while stopped continues; F6 pauses.
	r.press(key.NameF5, 0)
	waitFake(t, "Continue", func() bool { return r.fake.Count("Continue") == 1 })
	r.waitFor("running", func() bool { return !r.s.dbgStatus.Stopped() })
	r.press(key.NameF6, 0)
	waitFake(t, "Pause", func() bool { return r.fake.Count("Pause") == 1 })
	// F5 while running does nothing.
	r.press(key.NameF5, 0)
	time.Sleep(20 * time.Millisecond)
	if r.fake.Count("Continue") != 1 {
		t.Fatal("F5 on a running program sent Continue")
	}
	// Run to cursor.
	r.stopAt(1)
	r.s.ed.SetCaret(r.s.doc.Buf.LineStart(2))
	r.press(key.NameF10, runToCursorMods)
	waitFake(t, "run to cursor", func() bool { return r.fake.Count("AddBreakpoint a.bas:3") > 0 && r.fake.Count("Continue") == 2 })
}

func TestRegisterEditSendsSetRegister(t *testing.T) {
	r := newDebugRig(t)
	r.fake.SetRegs(debugger.Registers{A: 1, X: 2, Y: 3, SP: 0xF8, P: 0x24})
	r.startDebugging()
	r.stopAt(1)
	r.frame()

	// Click on the row of A in the registers pane: the prompt opens.
	d := r.s.dbg
	dockTop := r.size.Y - 24 - d.dockHeight()
	var pos image.Point
	found := false
	for _, z := range d.zones {
		if z.kind == zReg && z.arg == 2 { // the A cell (PC and SP come first)
			pos, found = z.r.Min.Add(image.Pt(5, 5)), true
		}
	}
	if !found {
		t.Fatalf("no zone for the A register among %d zones", len(d.zones))
	}
	r.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse, Position: f32.Pt(float32(pos.X+r.s.mainOrg.X), float32(pos.Y+dockTop))})
	r.frame()
	r.frame()
	if !d.prompt.active || !strings.Contains(d.prompt.label, "A") {
		t.Fatalf("prompt not opened: %+v", d.prompt)
	}
	if got := d.prompt.ed.Text(); got != "$01" {
		t.Fatalf("prompt starts with %q", got)
	}
	d.prompt.commit("$2a")
	waitFake(t, "SetRegister", func() bool { return r.fake.Count("SetRegister A 42") == 1 })

	// A value that does not fit is refused without calling VICE.
	r.s.editRegister("A", 0xFF, "$01")
	d.prompt.commit("$1ff")
	if r.fake.Count("SetRegister A 511") != 0 || d.note == "" {
		t.Fatalf("a 9-bit value reached VICE or was not reported: note %q", d.note)
	}
}

func TestMemoryEditSendsWriteMemory(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	r.s.dbg.memAddr = 0x0801
	r.s.selectTab(tabMemory)
	r.waitFor("memory", func() bool { return r.s.dbg.have && len(r.s.dbg.snap.Mem.Data) > 0 })

	r.s.askMemByte(0x0802, r.s.dbg.snap.Mem)
	r.s.dbg.prompt.commit("ea 60")
	waitFake(t, "WriteMemory", func() bool { return r.fake.Count("WriteMemory cpu 0802 ea 60") == 1 })

	// The address prompt takes $hex, and moves the view.
	if !r.s.gotoMemAddr("$c000") || r.s.dbg.memAddr != 0xC000 {
		t.Fatalf("address %04x", r.s.dbg.memAddr)
	}
	r.waitFor("read at the new address", func() bool { return r.fake.Count("ReadMemory cpu c000") > 0 })
	// Garbage is reported, not sent.
	r.s.askMemByte(0x0802, r.s.dbg.snap.Mem)
	r.s.dbg.prompt.commit("zz")
	if r.s.dbg.note == "" {
		t.Fatal("bad hex was accepted")
	}
}

func TestBreakpointRowEditsReachTheSession(t *testing.T) {
	r := newDebugRig(t)
	r.s.ctl.ToggleBreakpoint("a.bas", 2)
	r.startDebugging()
	r.stopAt(1)
	r.s.selectTab(tabPoints)
	r.frame()
	bp, _ := r.s.ctl.Breakpoints.Get("a.bas", 2)
	r.s.askBreakpointText(bp, "dbg_prompt_cond", "", func(b *ide.Breakpoint, t string) { b.Condition = t })
	r.s.dbg.prompt.commit("A == 1")
	waitFake(t, "condition", func() bool { return r.fake.Count("SetPointCondition") == 1 })
	if m := r.s.mark(1); m == 0 {
		t.Fatal("mark lost")
	}
	r.s.refreshMarks()
	r.s.markSeq = 0
	r.s.refreshMarks()
	if m := r.s.mark(1); m != view.MarkCond {
		t.Fatalf("a conditional breakpoint shows mark %d, want the diamond", m)
	}
	// A watchpoint is added from the prompt.
	r.s.askWatch()
	r.s.dbg.prompt.commit("w $d020")
	waitFake(t, "watchpoint", func() bool { return r.fake.Count("AddWatchpoint d020+1") == 1 })
}

func TestDebugToHereFromColdStart(t *testing.T) {
	r := newDebugRig(t)
	items := labelsOf(r.s.gutterMenu(r.s.cur, 1))
	dt := items[r.s.tr.T("dbg_ctx_debug_to")]
	if dt.disabled || dt.act == nil {
		t.Fatal("Debug to Here is off without a session")
	}
	if ok, _ := r.s.cmdState(ide.CmdDebugToCursor); !ok {
		t.Fatal("the palette command is off without a session")
	}
	dt.act()
	if !sameInts(r.bpLines(), []int{2}) {
		t.Fatalf("breakpoints %v, want the one-shot on line 2", r.bpLines())
	}
	r.waitFor("debug session", func() bool { return r.s.dbg != nil && !r.s.ctl.Status().Busy })
	r.stopAt(2)
	r.waitFor("one-shot removed", func() bool { r.frame(); return len(r.bpLines()) == 0 && r.s.oneShot == nil })
	// With a session the item is off.
	if !labelsOf(r.s.gutterMenu(r.s.cur, 1))[r.s.tr.T("dbg_ctx_debug_to")].disabled {
		t.Fatal("Debug to Here is on during a session")
	}
	if ok, _ := r.s.cmdState(ide.CmdDebugToCursor); ok {
		t.Fatal("the palette command is on during a session")
	}
}

func TestDebugToHereKeepsABreakpointTheUserSet(t *testing.T) {
	r := newDebugRig(t)
	r.s.ctl.ToggleBreakpoint("a.bas", 2)
	r.s.debugToHere(r.s.cur, 2)
	r.waitFor("debug session", func() bool { return r.s.dbg != nil && !r.s.ctl.Status().Busy })
	r.stopAt(2)
	r.frame()
	if !sameInts(r.bpLines(), []int{2}) {
		t.Fatalf("breakpoints %v: the user's breakpoint was taken away", r.bpLines())
	}
}

func TestDebugToHereRemovedWhenTheProgramStopsElsewhere(t *testing.T) {
	r := newDebugRig(t)
	r.s.debugToHere(r.s.cur, 3)
	r.waitFor("debug session", func() bool { return r.s.dbg != nil && !r.s.ctl.Status().Busy })
	r.stopAt(1) // another line: the one-shot is not kept for later
	r.waitFor("one-shot removed", func() bool { r.frame(); return r.s.oneShot == nil && len(r.bpLines()) == 0 })
}

func TestMemoryByteMenuAddsWatchAndBreakpoint(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	items := labelsOf(r.s.memByteMenu(0xD020))
	w := items[r.s.tr.T("dbg_ctx_watch")]
	b := items[r.s.tr.T("dbg_ctx_break_changed")]
	if w.act == nil || b.act == nil || b.disabled {
		t.Fatalf("items %+v", items)
	}
	w.act()
	if l := r.s.ctl.Watches.List(); len(l) != 1 || l[0] != "b($D020)" {
		t.Fatalf("watches %v", l)
	}
	b.act()
	waitFake(t, "write watchpoint", func() bool { return r.fake.Count("AddWatchpoint d020+1") == 1 })
}

func TestMemoryCellsHaveAContextMenuZone(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	r.s.selectTab(tabMemory)
	r.waitFor("memory", func() bool { r.frame(); return len(r.s.dbg.snap.Mem.Data) > 0 })
	n := 0
	for _, z := range r.s.dbg.zones {
		if z.menu != nil {
			n++
		}
	}
	if n < 16 {
		t.Fatalf("%d zones with a menu", n)
	}
}

func TestWatchTabObeysLivePreview(t *testing.T) {
	r := newDebugRig(t)
	r.s.cfg = &ide.UserConfig{Dir: t.TempDir()}
	r.startDebugging()
	r.stopAt(1)
	if err := r.s.ctl.Watches.Add("b($0400)"); err != nil {
		t.Fatal(err)
	}
	r.s.selectTab(tabWatch)
	r.frame()
	if r.s.liveOn() {
		t.Fatal("live reads while the program is stopped")
	}
	// Running with the live preview off: no reads, a hint and a button.
	r.press(key.NameF5, 0)
	r.waitFor("running", func() bool { r.frame(); return r.s.dbgStatus.State == debugger.Running })
	n0 := r.fake.Count("ReadMemory cpu 0400")
	r.runFrames(500 * time.Millisecond)
	if r.s.liveOn() || r.s.liveRate() != 0 {
		t.Fatalf("live with the preview off: on %v rate %d", r.s.liveOn(), r.s.liveRate())
	}
	if got := r.fake.Count("ReadMemory cpu 0400") - n0; got != 0 {
		t.Fatalf("%d watch reads with the live preview off", got)
	}
	if !hasZone(r.s.dbg, zEmpty, int(actLivePreview)) {
		t.Fatal("no live preview button on the Watch tab while running")
	}
	// The button turns the setting on: reads start at once.
	r.s.runDockAct(actLivePreview)
	if !r.s.userSettings().Debug.LivePreview {
		t.Fatalf("the button did not turn the live preview on: cfg %v status %q", r.s.cfg != nil, r.s.status)
	}
	r.frame()
	if !r.s.liveOn() || r.s.liveRate() <= 0 || r.s.liveRate() > 25 {
		t.Fatalf("liveOn %v rate %d", r.s.liveOn(), r.s.liveRate())
	}
	waitFake(t, "live watch read", func() bool { r.frame(); return r.fake.Count("ReadMemory cpu 0400") > n0 })
	// Another tab: no reads.
	r.s.selectTab(tabStack)
	r.frame()
	if r.s.liveOn() {
		t.Fatal("live reads for a tab without a live view")
	}
	// Turning it off again stops the reads at once, no goroutine is left.
	r.s.selectTab(tabWatch)
	r.s.disp.Do(ide.CmdLivePreview)
	r.runFrames(200 * time.Millisecond) // lets a read in flight end
	if r.s.liveOn() {
		t.Fatal("still live after turning the preview off")
	}
	n1 := r.fake.Count("ReadMemory cpu 0400")
	r.runFrames(500 * time.Millisecond)
	if got := r.fake.Count("ReadMemory cpu 0400") - n1; got != 0 {
		t.Fatalf("%d watch reads after turning the preview off", got)
	}
	// Without any watch the Watch tab is not live either.
	r.s.ctl.Watches.Remove(0)
	r.frame()
}

// The Watch section of the All scope reads live like the Watch tab, and only
// while it is shown and there are watches.
func TestVariablesAllScopeWatchIsLive(t *testing.T) {
	r := newDebugRig(t)
	r.s.cfg = &ide.UserConfig{Dir: t.TempDir()}
	r.startDebugging()
	r.stopAt(1)
	r.s.selectTab(tabVariables)
	r.frame()
	if r.s.liveTab() {
		t.Fatal("All scope without watches is live")
	}
	if err := r.s.ctl.Watches.Add("b($0400)"); err != nil {
		t.Fatal(err)
	}
	if !r.s.liveTab() {
		t.Fatal("All scope with a watch is not live")
	}
	r.s.selectTab(tabLocals)
	if r.s.liveTab() {
		t.Fatal("Locals scope is live")
	}
	r.s.selectTab(tabVariables)
	r.press(key.NameF5, 0)
	r.waitFor("running", func() bool { r.frame(); return r.s.dbgStatus.State == debugger.Running })
	n0 := r.fake.Count("ReadMemory cpu 0400")
	r.s.runDockAct(actLivePreview)
	r.frame()
	waitFake(t, "live watch read in All", func() bool { r.frame(); return r.fake.Count("ReadMemory cpu 0400") > n0 })
	r.s.selectTab(tabStack)
	r.frame()
	if r.s.liveOn() {
		t.Fatal("live reads for a tab without a live view")
	}
}

// Memory and Screen, the tabs the setting is named for, explain that the live
// values are off while the program runs and offer the button, like Watch.
func TestMemoryAndScreenTabsOfferLivePreviewWhenOff(t *testing.T) {
	r := newDebugRig(t)
	r.s.cfg = &ide.UserConfig{Dir: t.TempDir()}
	r.startDebugging()
	r.stopAt(1)
	r.press(key.NameF5, 0)
	r.waitFor("running", func() bool { r.frame(); return r.s.dbgStatus.State == debugger.Running })
	for _, tab := range []dockTab{tabMemory, tabScreen} {
		r.s.selectTab(tab)
		r.frame()
		if r.s.liveRate() != 0 {
			t.Fatal("live preview is on by default")
		}
		if !hasZone(r.s.dbg, zEmpty, int(actLivePreview)) {
			t.Fatalf("tab %d: no live preview button while running", tab)
		}
	}
	r.s.runDockAct(actLivePreview)
	r.frame()
	if r.s.liveRate() <= 0 || hasZone(r.s.dbg, zEmpty, int(actLivePreview)) {
		t.Fatalf("rate %d after the button", r.s.liveRate())
	}
}

// Debug to Here on a line without code says so, and the status of the build
// and the session that follows does not replace the message.
func TestDebugToHereNoCodeMessageSurvives(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"main.asm\"]\n",
		"main.asm":      "*=$0900\n; a comment line, no code\nstart lda #1\n rts\n",
	})
	deps, _ := fakeDeps(t, true)
	fake := idetest.New()
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return fake, nil }
	h := newHarness(t, filepath.Join(root, "main.asm"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	s := h.s
	s.debugToHere(s.cur, 2)
	if s.oneShot == nil {
		t.Fatalf("Debug to Here did not start: %q", s.status)
	}
	want := s.tr.TF("status_debug_to_nocode", map[string]any{"Line": 2})
	// The message is on the status bar for the frame that sees the session
	// start: a later status change (a stop, the program running) replaces it,
	// as it should. Look after every single frame; a waitFor that runs one
	// frame itself and one more in its condition can miss it on a loaded
	// machine when a status change lands between the two.
	deadline := time.Now().Add(30 * time.Second)
	for s.status != want {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for the no-code message; status %q", s.status)
		}
		h.frame()
		time.Sleep(time.Millisecond)
	}
	for range 5 {
		h.frame()
	}
	if s.oneShotNote != "" {
		t.Fatalf("note not consumed: %q", s.oneShotNote)
	}
}

// The heat map's changes layer follows the live preview like the live tabs:
// off, it reads nothing while the program runs and says so.
func TestHeatChangesLayerObeysLivePreview(t *testing.T) {
	r := newDebugRig(t)
	r.s.cfg = &ide.UserConfig{Dir: t.TempDir()}
	r.startDebugging()
	r.stopAt(1)
	r.s.selectTab(tabHeat)
	r.s.dbg.hg.heatMode = heat.ModeChanges
	r.frame()
	r.press(key.NameF5, 0)
	r.waitFor("running", func() bool { r.frame(); return r.s.dbgStatus.State == debugger.Running })
	r.runFrames(200 * time.Millisecond)
	n0 := r.fake.Count("ReadMemory")
	r.runFrames(800 * time.Millisecond)
	if got := r.fake.Count("ReadMemory") - n0; got != 0 {
		t.Fatalf("%d reads by the changes layer with the live preview off", got)
	}
	if !hasZone(r.s.dbg, zEmpty, int(actLivePreview)) {
		t.Fatal("no live preview button on the Heat tab")
	}
	r.s.runDockAct(actLivePreview)
	waitFake(t, "changes read", func() bool { r.frame(); return r.fake.Count("ReadMemory") > n0 })
}
