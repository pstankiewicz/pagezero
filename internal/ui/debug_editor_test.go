package ui

import (
	"errors"
	"image"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/debugger"
	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/vice/binmon"
)

// menuCmds are the commands of items and, recursively, of their submenus.
func menuCmds(items []menuItem) map[ide.Command]bool {
	out := map[ide.Command]bool{}
	for _, it := range items {
		if it.cmd != "" {
			out[it.cmd] = true
		}
		if it.sub != nil {
			for c := range menuCmds(it.sub()) {
				out[c] = true
			}
		}
	}
	return out
}

func labelsOf(items []menuItem) map[string]menuItem {
	out := map[string]menuItem{}
	for _, it := range items {
		out[it.label] = it
	}
	return out
}

func TestDebugMenuHasAboutTwentyTopEntries(t *testing.T) {
	r := newDebugRig(t)
	var items []menuItem
	for _, top := range r.s.menu.tops {
		if top.title == r.s.tr.T("menu_debug") {
			items = top.items()
		}
	}
	n, subs := 0, 0
	for _, it := range items {
		if !it.sep {
			n++
		}
		if it.sub != nil {
			subs++
		}
	}
	have := menuCmds(items)
	if n < 15 || n > 24 || subs < 8 {
		t.Fatalf("%d top entries, %d submenus", n, subs)
	}
	// Every command that was in the flat menu is still there.
	for _, c := range []ide.Command{ide.CmdDebug, ide.CmdPause, ide.CmdStepOver, ide.CmdStepInto, ide.CmdStepOut,
		ide.CmdRunToCursor, ide.CmdStepFrame, ide.CmdRunToRaster, ide.CmdDebugSwitchTarget, ide.CmdStepBack, ide.CmdStepBackOver,
		ide.CmdRunBack, ide.CmdRewindList, ide.CmdStopOnBRK, ide.CmdStopOnIRQ, ide.CmdStopOnNMI, ide.CmdToggleBreakpoint,
		ide.CmdSnapshotSave, ide.CmdSnapshotRestore, ide.CmdSnapshotList, ide.CmdStopwatchReset, ide.CmdMeasureFunction,
		ide.CmdMeasureCancel, ide.CmdProfileStart, ide.CmdProfileStop, ide.CmdProfileSnapshot, ide.CmdProfileClear,
		ide.CmdProfileCopyCSV, ide.CmdTimelineCapture, ide.CmdTimelineCancel, ide.CmdTimelineClear, ide.CmdCaptureVICFrame,
		ide.CmdVICCopy, ide.CmdVICClear, ide.CmdCoverageStart, ide.CmdCoverageStop, ide.CmdCoverageClear} {
		if !have[c] {
			t.Errorf("%s is not in the Debug menu", c)
		}
	}
}

func TestEditorMenuDebugItemsAndCondition(t *testing.T) {
	r := newDebugRig(t)
	od := r.s.cur
	off := od.doc.Buf.LineStart(1)
	items := labelsOf(r.s.editorMenu(od, r.s.ed, off))
	for _, k := range []string{"dbg_ctx_run_to", "dbg_ctx_condition", "dbg_ctx_watch", "dbg_ctx_break_changed"} {
		if _, ok := items[r.s.tr.T(k)]; !ok {
			t.Fatalf("no %s item in %v", k, items)
		}
	}
	if !items[r.s.tr.T("dbg_ctx_run_to")].disabled || !items[r.s.tr.T("dbg_ctx_break_changed")].disabled {
		t.Fatal("Run to Here and Break When Changed must be off without a session")
	}
	// Edit Condition creates the breakpoint.
	items[r.s.tr.T("dbg_ctx_condition")].act()
	a := r.s.gfx.ask
	if a == nil || a.submit == nil {
		t.Fatal("no prompt")
	}
	a.submit("A == 5")
	if bp, ok := r.s.ctl.Breakpoints.Get("a.bas", 2); !ok || bp.Condition != "A == 5" {
		t.Fatalf("breakpoint %+v %v", bp, ok)
	}
	// Add to Watch uses the word at the caret.
	items = labelsOf(r.s.editorMenu(od, r.s.ed, off))
	if w := items[r.s.tr.T("dbg_ctx_watch")]; w.disabled {
		t.Fatal("Add to Watch is off over a word")
	}
	// The gutter menu: toggle, then the five about the line.
	g := r.s.gutterMenu(od, 1)
	if len(g) != 1+2+gutterDebugItems { // toggle, the two bookmark rows, the line rows
		t.Fatalf("gutter menu has %d items", len(g))
	}
	g[0].act()
	if _, ok := r.s.ctl.Breakpoints.Get("a.bas", 2); ok {
		t.Fatal("the gutter Toggle Breakpoint left the breakpoint")
	}
}

func TestRunToHereAndRegistersAtStop(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(2)
	r.waitFor("registers note", func() bool { r.frame(); return r.s.execDoc != nil && r.s.execDoc.ed.ExecNote != "" })
	if n := r.s.execDoc.ed.ExecNote; !strings.HasPrefix(n, "A=$") || !strings.Contains(n, "SP=$") {
		t.Fatalf("note %q", n)
	}
	items := labelsOf(r.s.gutterMenu(r.s.cur, 2))
	run := items[r.s.tr.T("dbg_ctx_run_to")]
	if run.disabled || run.act == nil {
		t.Fatal("Run to Here is off at a stop")
	}
	before := len(r.fake.Calls())
	run.act()
	waitFake(t, "run to", func() bool { return len(r.fake.Calls()) > before })
}

func TestDebugToolbarHasApplyChanges(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	found := false
	for _, it := range r.s.debugBarItems() {
		if it.cmd == ide.CmdApplyChanges {
			found = it.enabled
		}
	}
	if !found {
		t.Fatal("no enabled Apply Changes button on the debug bar")
	}
}

func TestStopValuesCachePerStop(t *testing.T) {
	var c stopValues
	if d, start := c.get(1, 0xD020); d != nil || !start {
		t.Fatal("the first get must start a read")
	}
	if d, start := c.get(1, 0xD020); d != nil || start {
		t.Fatal("a pending read must not start another")
	}
	c.put(1, 0xD020, []byte{0x0E, 0x01})
	d, start := c.get(1, 0xD020)
	if start || len(d) != 2 || d[0] != 0x0E {
		t.Fatalf("got %v %v", d, start)
	}
	if c.reads != 1 {
		t.Fatalf("%d reads", c.reads)
	}
	// A new stop forgets the values; a late read of the old one is dropped.
	if _, start := c.get(2, 0xD020); !start {
		t.Fatal("a new stop must read again")
	}
	c.put(1, 0xD020, []byte{9})
	if v, _ := c.peek(2, 0xD020); v != nil {
		t.Fatal("a read of an older stop was kept")
	}
	// A failed read is cached, so it is not repeated.
	c.put(2, 0xD020, nil)
	if d, start := c.get(2, 0xD020); start || d == nil {
		t.Fatal("a failed read was repeated")
	}
	for a := 0; a < 3*maxStopValues; a++ {
		c.get(2, uint16(a))
		c.put(2, uint16(a), []byte{1})
	}
	if len(c.vals) > maxStopValues {
		t.Fatalf("%d values cached", len(c.vals))
	}
}

func TestValueLine(t *testing.T) {
	r := newDebugRig(t)
	got := r.s.valueLine(hoverTarget{addr: 0xD020, name: "border"}, []byte{0x0E, 0x06})
	if !strings.Contains(got, "border ($D020)") || !strings.Contains(got, "byte $0E (14)") || !strings.Contains(got, "word $060E (1550)") {
		t.Fatalf("line %q", got)
	}
	if one := r.s.valueLine(hoverTarget{addr: 0xFFFF}, []byte{1}); !strings.Contains(one, "byte $01") || strings.Contains(one, "word") {
		t.Fatalf("line %q", one)
	}
	if r.s.valueLine(hoverTarget{}, nil) != "" {
		t.Fatal("a failed read has a line")
	}
}

func TestHoverReadsOncePerStop(t *testing.T) {
	r := newDebugRig(t)
	od := r.s.cur
	od.ed.SetText([]byte("10 poke 53280,1\n20 print 2\n"))
	r.startDebugging()
	r.stopAt(2)
	off := strings.Index(string(od.doc.Buf.Slice(0, od.doc.Buf.Len(), nil)), "53280") + 1
	if !r.s.addrAt(od, od.ed, off).ok {
		t.Skip("the memory scan does not know this BASIC text")
	}
	before := r.fake.Count("ReadMemory")
	for i := 0; i < 3; i++ {
		r.s.debugHover(od, od.ed, off)
		r.waitFor("value", func() bool { r.frame(); return od.ed.HoverShown() })
	}
	if n := r.fake.Count("ReadMemory") - before; n != 1 {
		t.Fatalf("%d monitor reads for three hovers", n)
	}
}

// A refresh of the same stop (a memory or register edit bumps the
// generation) does not move the editor; a new stop does.
func TestRefreshOfSameStopLeavesEditor(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(2)
	r.frame()
	r.s.ed.SetCaret(r.s.doc.Buf.LineStart(0))
	gen := r.s.dbgStatus.Gen
	r.s.ctl.Debug().WriteMemory(0xC000, []byte{1})
	r.waitFor("a new generation", func() bool { r.frame(); return r.s.dbgStatus.Gen != gen })
	r.waitFor("refreshed", func() bool { r.frame(); return r.s.dbg.snap.Gen == r.s.dbgStatus.Gen })
	if line, _ := r.s.ed.Caret(); line != 0 {
		t.Fatalf("a refresh of the same stop moved the caret to line %d", line)
	}
	r.stopAt(3)
	r.waitFor("the new stop shown", func() bool { r.frame(); line, _ := r.s.ed.Caret(); return line == 2 })
}

// Hovering an address in drive code while the Computer is the target says so
// and reads nothing from the computer's memory (B-N11).
func TestHoverInDriveCodeSaysTheComputerIsTheTarget(t *testing.T) {
	r := newDriveRig(t, "en")
	r.startDebugging()
	r.stopComputer(2)
	r.s.openPath(filepath.Join(r.s.ws.Project.Root, "src", "drive.asm"))
	r.frame()
	od := r.s.cur
	text := string(od.doc.Buf.Slice(0, od.doc.Buf.Len(), nil))
	off := strings.Index(text, "$0300") + 2
	if !r.s.addrAt(od, od.ed, off).ok {
		t.Skip("the memory scan does not know this address")
	}
	before := r.fake.Count("ReadMemory")
	r.s.debugHover(od, od.ed, off)
	if !od.ed.HoverShown() || !strings.Contains(od.ed.HoverText(), "drive's memory") {
		t.Fatalf("hover %q", od.ed.HoverText())
	}
	if r.fake.Count("ReadMemory") != before {
		t.Fatal("the computer's memory was read for a drive address")
	}
}

// Break When Changed works while the program runs: the point is set and the
// status says the program goes on and stops at the next write (B-N8).
func TestBreakWhenChangedWhileRunning(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(2)
	r.s.breakWhenChanged(0xD020)
	if !strings.Contains(r.s.status, "next write") && r.s.dbgStatus.State != debugger.Running {
		// Stopped: the plain message.
		if !strings.Contains(r.s.status, "D020") {
			t.Fatalf("status %q", r.s.status)
		}
	}
	r.s.ctl.Debug().Continue()
	r.waitFor("running", func() bool { r.frame(); return r.s.dbgStatus.State == debugger.Running })
	r.s.breakWhenChanged(0xD021)
	if !strings.Contains(r.s.status, "D021") || !strings.Contains(r.s.status, "next write") {
		t.Fatalf("status while running: %q", r.s.status)
	}
	waitFake(t, "watchpoint", func() bool { return r.fake.Count("AddWatchpoint") >= 2 })
}

func TestGutterMenuHasIgnoreAndLog(t *testing.T) {
	r := newDebugRig(t)
	items := labelsOf(r.s.gutterMenu(r.s.cur, 1))
	for _, k := range []string{"dbg_ctx_toggle_bp", "dbg_ctx_run_to", "dbg_ctx_debug_to", "dbg_ctx_condition", "dbg_ctx_ignore", "dbg_ctx_log"} {
		if _, ok := items[r.s.tr.T(k)]; !ok {
			t.Fatalf("no %s in the gutter menu: %v", k, items)
		}
	}
	// Ignore count: creates the breakpoint; garbage is refused and asked again.
	items[r.s.tr.T("dbg_ctx_ignore")].act()
	a := r.s.gfx.ask
	if a == nil || a.hint == "" || !a.allowEmpty {
		t.Fatalf("prompt %+v", a)
	}
	a.submit("lots")
	if _, ok := r.s.ctl.Breakpoints.Get("a.bas", 2); ok {
		t.Fatal("a bad ignore count created the breakpoint")
	}
	if r.s.gfx.ask == nil || !strings.Contains(r.s.status, "0 to 65535") {
		t.Fatalf("no second prompt or message: %q", r.s.status)
	}
	r.s.gfx.ask.submit("3")
	if bp, ok := r.s.ctl.Breakpoints.Get("a.bas", 2); !ok || bp.Ignore != 3 {
		t.Fatalf("breakpoint %+v %v", bp, ok)
	}
	// Log message: a bad template is refused, a good one makes a logpoint.
	items[r.s.tr.T("dbg_ctx_log")].act()
	r.s.gfx.ask.submit("{Q}")
	if bp, _ := r.s.ctl.Breakpoints.Get("a.bas", 2); bp.Log != "" {
		t.Fatalf("a bad template was set: %q", bp.Log)
	}
	r.s.gfx.ask.submit("x={X:d}")
	bp, _ := r.s.ctl.Breakpoints.Get("a.bas", 2)
	if bp.Log != "x={X:d}" {
		t.Fatalf("log %q", bp.Log)
	}
	r.s.refreshMarks()
	r.s.markSeq = 0
	r.s.refreshMarks()
	if m := r.s.mark(1); m != view.MarkLog {
		t.Fatalf("a logpoint shows mark %d, want the triangle", m)
	}
	// Clearing the message (an empty text) clears it.
	items[r.s.tr.T("dbg_ctx_log")].act()
	r.s.gfx.ask.submit("")
	if bp, _ := r.s.ctl.Breakpoints.Get("a.bas", 2); bp.Log != "" {
		t.Fatalf("log %q after clearing", bp.Log)
	}
}

func TestConditionPromptHintsAndValidates(t *testing.T) {
	r := newDebugRig(t)
	r.s.editCondition(r.s.cur, 2)
	a := r.s.gfx.ask
	if a == nil || !strings.Contains(a.hint, "A == $05") {
		t.Fatalf("no syntax hint with an example: %+v", a)
	}
	a.submit("A ?? 5")
	if _, ok := r.s.ctl.Breakpoints.Get("a.bas", 2); ok {
		t.Fatal("an invalid condition set a breakpoint")
	}
	if r.s.gfx.ask == nil || !strings.Contains(r.s.status, "not allowed") {
		t.Fatalf("status %q", r.s.status)
	}
	r.s.gfx.ask.submit("A == $05")
	if bp, ok := r.s.ctl.Breakpoints.Get("a.bas", 2); !ok || bp.Condition != "A == $05" {
		t.Fatalf("breakpoint %+v %v", bp, ok)
	}
}

// The locals of a stop are read once however often the pointer rests on a
// name, and an older stop's read is dropped.
func TestStopLocalsCache(t *testing.T) {
	var c stopLocals
	if _, done, start := c.get(1); done || !start {
		t.Fatal("first get must start a read")
	}
	if _, done, start := c.get(1); done || start {
		t.Fatal("a pending read must not start another")
	}
	c.put(1, []ide.CVarRow{{Name: "i", Local: true}})
	rows, done, start := c.get(1)
	if !done || start || len(rows) != 1 || c.reads != 1 {
		t.Fatalf("rows %v done %v start %v reads %d", rows, done, start, c.reads)
	}
	if _, done, start := c.get(2); done || !start {
		t.Fatal("a new stop reads again")
	}
	c.put(1, []ide.CVarRow{{Name: "old"}})
	if _, ok := c.peek(2); ok {
		t.Fatal("the read of an older stop was kept")
	}
}

// A local variable shows its place and value; one the debug information
// cannot place at this stop shows nothing.
func TestLocalLine(t *testing.T) {
	r := newDebugRig(t)
	rows := []ide.CVarRow{
		{Name: "count", Local: true, Addr: 0xC010, Data: []byte{5, 0}},
		{Name: "arg", Local: true, Reg: "A", Data: []byte{7}},
		{Name: "gone", Local: true, Unavailable: true, Gone: true},
		{Name: "global", Addr: 0xC020, Data: []byte{1}},
	}
	if got := r.s.localLine(rows, "count"); !strings.Contains(got, "count at $C010 = ") || !strings.Contains(got, "5") {
		t.Fatalf("count: %q", got)
	}
	if got := r.s.localLine(rows, "arg"); !strings.Contains(got, "at A = ") {
		t.Fatalf("arg: %q", got)
	}
	for _, n := range []string{"gone", "global", "nosuch"} {
		if got := r.s.localLine(rows, n); got != "" {
			t.Errorf("%s: %q", n, got)
		}
	}
	// no hover on a BASIC or assembler file
	if r.s.localHoverOK(r.s.cur) {
		t.Error("locals hover in a BASIC file")
	}
}

// The common errors of the condition and log message checks are said in the
// UI's language; an unknown form keeps the checker's text.
func TestCheckTextIsTranslated(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		r := newUXBarRig(t, lang)
		s := r.s
		for _, text := range []string{"A", "A == $20)", "A == \x01", strings.Repeat("A", 300) + "==1"} {
			_, err := binmon.ValidateCondition(text)
			if err == nil {
				t.Fatalf("%q is valid", text)
			}
			got := s.checkText(err)
			if strings.Contains(got, "a condition compares, as in") && lang == "pl" || strings.Contains(got, "unbalanced") || strings.Contains(got, "not allowed") && lang == "pl" {
				t.Errorf("%s: %q is English", lang, got)
			}
			if got == "" {
				t.Errorf("empty text for %q", text)
			}
		}
		for _, text := range []string{"{", "}", "{zz}", "{$12zz}", "{a:q}", "{$ffff:w}", "a\x01b"} {
			err := debugger.ValidateLogTemplate(text)
			if err == nil {
				continue
			}
			if _, ok := s.checkReason(strings.TrimPrefix(err.Error(), "debugger: ")); !ok {
				t.Errorf("%s: %q (%v) is not mapped", lang, text, err)
			}
		}
		if got := s.checkText(errors.New("something new")); got != "something new" {
			t.Errorf("unknown form: %q", got)
		}
	}
	r := newUXBarRig(t, "pl")
	_, err := binmon.ValidateCondition("A")
	if got := r.s.checkText(err); got != "warunek porównuje, jak w A == $20" {
		t.Errorf("pl: %q", got)
	}
}

// An empty value on a line without a breakpoint creates none.
func TestEditConditionEmptyCreatesNoBreakpoint(t *testing.T) {
	r := newDebugRig(t)
	r.s.editCondition(r.s.cur, 2)
	r.s.gfx.ask.submit("")
	if _, ok := r.s.ctl.Breakpoints.Get("a.bas", 2); ok {
		t.Fatal("an empty condition created a breakpoint")
	}
}

// The hint of the prompt wraps under the field: a narrow strip is taller than
// a wide one and nothing is cut off.
func TestAskHintWrapsInNarrowWindow(t *testing.T) {
	r := newDebugRig(t)
	r.s.editCondition(r.s.cur, 2)
	hint := r.s.gfx.ask.hint
	var ops op.Ops
	mk := func(w int) layout.Context {
		return layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(w, 100)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	}
	wide := r.s.askHintLayout(mk(2000), hint, false)
	narrow := r.s.askHintLayout(mk(300), hint, false)
	if narrow.Size.Y <= wide.Size.Y || narrow.Size.X > 300 {
		t.Fatalf("narrow %v wide %v", narrow.Size, wide.Size)
	}
}
