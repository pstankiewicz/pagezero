package ui

import (
	"image"
	"os"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/profiler"
)

// basicLineAddr returns an address of the first source line of a.bas and the
// 1-based line number the debug information gives it.
func basicLineAddr(t *testing.T, r *debugRig) (uint16, int) {
	t.Helper()
	info := r.s.ctl.Debug().Info()
	if info == nil {
		t.Fatal("no debug information")
	}
	for _, lr := range info.LineRanges() {
		if lr.File == "a.bas" {
			return uint16(lr.Start), lr.Line
		}
	}
	t.Fatal("no line of a.bas")
	return 0, 0
}

func TestProfileCommandsNeedASession(t *testing.T) {
	r := newDebugRig(t)
	for _, c := range []ide.Command{ide.CmdProfileStart, ide.CmdProfileStop, ide.CmdTimelineCapture} {
		if r.s.cmdEnabled(c) {
			t.Errorf("%s is enabled without a session", c)
		}
	}
	r.s.disp.Do(ide.CmdProfileStart)
	if r.s.status != r.s.tutKeys(r.s.tr.T("status_profile_no_session")) {
		t.Fatalf("%q", r.s.status)
	}
	// The editor has no heat before anything was measured.
	if h := r.s.heatAt(r.s.cur, 0); h != 0 {
		t.Fatalf("heat %v", h)
	}
	if r.s.ed.Heat == nil {
		t.Fatal("the editor has no heat hook")
	}
}

func TestProfileHeatMapAndHottestList(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	addr, line := basicLineAddr(t, r)
	r.fake.Prof = &profiler.Profile{
		Total: 1000,
		Instrs: []profiler.InstrStat{
			{Addr: addr, Cycles: 900, Count: 30, Func: addr},
			{Addr: 0xFF48, Cycles: 100, Count: 10, Func: 0xFF48},
		},
	}
	if !r.s.cmdEnabled(ide.CmdProfileStart) {
		t.Fatal("profiler command disabled with a session")
	}
	r.s.disp.Do(ide.CmdProfileStart)
	// The session starts its own profiler run, so Mode can be counting while
	// the restart of this command is still in flight; Stop is ignored while busy.
	r.waitFor("counting", func() bool {
		return r.s.dbgStatus.Profile.Mode == ide.ProfileCounting && !r.s.dbgStatus.Profile.Busy
	})
	if h := r.s.heatAt(r.s.cur, line-1); h != 0 {
		t.Fatalf("heat before the result: %v", h)
	}
	r.s.disp.Do(ide.CmdProfileStop)
	r.waitFor("a result", func() bool { return r.s.dbgStatus.Profile.Analysis != nil })
	r.frame()
	if h := r.s.heatAt(r.s.cur, line-1); h != 1 {
		t.Fatalf("heat of the hot line %v", h)
	}
	if h := r.s.heatAt(r.s.cur, line+50); h != 0 {
		t.Fatalf("heat of a line without code %v", h)
	}
	r.frame() // draws the gutter with the heat

	// The tab lists the hottest routines; a click goes to the source.
	r.s.dbg.tab = tabProfile
	r.frame()
	d := r.s.dbg
	if len(d.zones) < 8 {
		t.Fatalf("%d zones", len(d.zones))
	}
	rows := sortedHot(r.s.dbgStatus.Profile.Analysis.Hot, sortCycles, true)
	if len(rows) != 2 || rows[0].Cycles != 900 || rows[1].Name != "$FF48" || rows[1].Project {
		t.Fatalf("%+v", rows)
	}
	asc := sortedHot(rows, sortCycles, false)
	byName := sortedHot(rows, sortName, false)
	if asc[0].Cycles != 100 || byName[0].Name != "$FF48" && byName[0].Name != rows[0].Name {
		t.Fatalf("%+v %+v", asc, byName)
	}

	// Copying as CSV, then dropping the result turns the heat off.
	r.s.disp.Do(ide.CmdProfileCopyCSV)
	r.s.disp.Do(ide.CmdProfileClear)
	r.waitFor("cleared", func() bool { return r.s.dbgStatus.Profile.Analysis == nil })
	r.frame()
	if h := r.s.heatAt(r.s.cur, line-1); h != 0 {
		t.Fatalf("heat after clearing %v", h)
	}
}

func TestProfileSortColumnsToggle(t *testing.T) {
	d := newDebugUI()
	if d.profSort != sortCycles || !d.profDesc {
		t.Fatalf("%v %v", d.profSort, d.profDesc)
	}
	d.sortBy(sortCycles)
	if d.profDesc {
		t.Fatal("the same column did not turn around")
	}
	d.sortBy(sortName)
	if d.profSort != sortName || d.profDesc {
		t.Fatalf("%v %v", d.profSort, d.profDesc)
	}
}

func TestTimelineTabChartAndHover(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	addr, _ := basicLineAddr(t, r)
	// Two frames of one routine, then an interrupt-like block of another
	// address on lines 100 to 119.
	var es []profiler.Entry
	clock := uint64(19656 * 5)
	for clock < 19656*7 {
		pc := addr
		if line := clock % 19656 / 63; line >= 100 && line < 120 {
			pc = 0xFF48
		}
		es = append(es, profiler.Entry{PC: pc, Clock: clock, Opcode: 0xEA})
		clock += 2
	}
	r.fake.Capture = debugger.HistoryCapture{Entries: es}
	r.s.disp.Do(ide.CmdTimelineCapture)
	r.waitFor("a timeline", func() bool { return r.s.dbgStatus.Timeline.Timeline != nil && !r.s.dbgStatus.Timeline.Busy })
	r.frame()
	tl := r.s.keep.tl
	if tl == nil || tl != r.s.dbgStatus.Timeline.Timeline {
		t.Fatal("the window did not take the timeline in")
	}
	if tl.Timing.Lines != 312 {
		t.Fatalf("timing %+v", tl.Timing)
	}
	d := r.s.dbg
	d.tab = tabTimeline
	r.frame()
	// The chart is the zone that starts on the second row of the dock; the
	// pointer over line 110 reads the KERNAL block.
	var chart image.Rectangle
	for _, z := range d.zones {
		if z.r.Dy() > d.rowH && z.r.Dx() > 300 {
			chart = z.r
		}
	}
	if chart.Empty() {
		t.Fatalf("no chart among %d zones", len(d.zones))
	}
	x := chart.Min.X + chart.Dx()*110/312 + 1
	d.mouse = image.Pt(x, chart.Min.Y+3)
	r.frame()
	if d.tlHoverLine < 108 || d.tlHoverLine > 111 {
		t.Fatalf("hover line %d", d.tlHoverLine)
	}
	if got := d.timelineFor(tl, r.s.keep.tlGen); len(got.spans) != 3 {
		t.Fatalf("spans %+v", got.spans)
	}
	text, ok := r.s.hoverText(tl, d.timelineFor(tl, r.s.keep.tlGen), 110)
	if !ok || !strings.Contains(text, "KERNAL") || !strings.Contains(text, "100-119") {
		t.Fatalf("%q", text)
	}
	d.mouse = image.Pt(-1, -1)
	r.frame()
	if d.tlHoverLine != -1 {
		t.Fatalf("hover line %d", d.tlHoverLine)
	}
	// Stepping through the frames, wrapping to "all".
	d.tlStep(1, len(tl.Frames))
	if d.tlFrame != 0 {
		t.Fatalf("frame %d", d.tlFrame)
	}
	d.tlStep(-1, len(tl.Frames))
	d.tlStep(-1, len(tl.Frames))
	if d.tlFrame != len(tl.Frames)-1 {
		t.Fatalf("frame %d", d.tlFrame)
	}
	r.frame()
}

// profiledSession runs a debug session of a.bas with a profile and a timeline
// and returns the hot line (1-based).
func profiledSession(t *testing.T, r *debugRig) int {
	t.Helper()
	r.startDebugging()
	r.stopAt(1)
	addr, line := basicLineAddr(t, r)
	r.fake.Prof = &profiler.Profile{Total: 1000, Instrs: []profiler.InstrStat{{Addr: addr, Cycles: 1000, Count: 10, Func: addr}}}
	var es []profiler.Entry
	for c := uint64(19656 * 5); c < 19656*7; c += 2 {
		es = append(es, profiler.Entry{PC: addr, Clock: c, Opcode: 0xEA})
	}
	r.fake.Capture = debugger.HistoryCapture{Entries: es}
	r.s.disp.Do(ide.CmdProfileStart)
	// The session starts its own profiler run, so Mode can be counting while
	// the restart of this command is still in flight; Stop is ignored while busy.
	r.waitFor("counting", func() bool {
		return r.s.dbgStatus.Profile.Mode == ide.ProfileCounting && !r.s.dbgStatus.Profile.Busy
	})
	r.s.disp.Do(ide.CmdProfileStop)
	r.waitFor("a result", func() bool { return r.s.dbgStatus.Profile.Analysis != nil })
	r.s.disp.Do(ide.CmdTimelineCapture)
	r.waitFor("a timeline", func() bool { return r.s.dbgStatus.Timeline.Timeline != nil && !r.s.dbgStatus.Timeline.Busy })
	r.frame()
	return line
}

func endSession(t *testing.T, r *debugRig) {
	t.Helper()
	r.s.disp.Do(ide.CmdStop)
	r.waitFor("the session to end", func() bool { r.frame(); return !r.s.dbgStatus.Active })
}

func TestResultsOutliveTheSession(t *testing.T) {
	r := newDebugRig(t)
	line := profiledSession(t, r)
	if r.s.fromEarlier(r.s.keep.aSess) {
		t.Fatal("a result of the running session is marked as an old one")
	}
	endSession(t, r)
	// The dock stays with the two profiler tabs, the heat map stays.
	if r.s.dbg == nil || !r.s.dbg.retained {
		t.Fatalf("dock %+v", r.s.dbg)
	}
	if !r.s.fromEarlier(r.s.keep.aSess) || r.s.keep.a == nil || r.s.keep.tl == nil {
		t.Fatalf("%+v", r.s.keep)
	}
	if h := r.s.heatAt(r.s.cur, line-1); h != 1 {
		t.Fatalf("heat after the session %v", h)
	}
	if r.s.cmdEnabled(ide.CmdProfileStart) || r.s.cmdEnabled(ide.CmdTimelineCapture) {
		t.Fatal("measuring enabled without a session")
	}
	if !r.s.cmdEnabled(ide.CmdProfileClear) || !r.s.cmdEnabled(ide.CmdProfileCopyCSV) || !r.s.cmdEnabled(ide.CmdTimelineClear) {
		t.Fatal("results cannot be cleared or copied")
	}
	for _, tab := range []dockTab{tabProfile, tabTimeline} {
		r.s.dbg.tab = tab
		r.frame()
	}
	if len(r.s.dbg.zones) == 0 {
		t.Fatal("the retained dock draws nothing clickable")
	}
	if r.s.dbgMessage() != r.s.tr.T("dbg_retained") {
		t.Fatalf("%q", r.s.dbgMessage())
	}
	// A new session keeps them as the last session's until a new profile starts.
	r.s.disp.Do(ide.CmdDebug)
	r.waitFor("a new session", func() bool { r.frame(); return r.s.dbgStatus.Active && r.s.dbg != nil && !r.s.dbg.retained })
	if r.s.keep.a == nil || !r.s.fromEarlier(r.s.keep.aSess) || r.s.heatAt(r.s.cur, line-1) != 1 {
		t.Fatal("the last result went with the new session")
	}
	r.s.disp.Do(ide.CmdProfileStart)
	if r.s.keep.a != nil || r.s.heatAt(r.s.cur, line-1) != 0 {
		t.Fatal("a new profile did not replace the old one")
	}
	endSession(t, r)
	// The timeline is still there; clearing it ends the retained dock.
	if r.s.dbg == nil || r.s.keep.tl == nil {
		t.Fatalf("dock %v keep %+v", r.s.dbg, r.s.keep)
	}
	r.s.disp.Do(ide.CmdTimelineClear)
	r.frame()
	if r.s.dbg != nil || r.s.keep.any() {
		t.Fatalf("dock %v keep %+v", r.s.dbg, r.s.keep)
	}
}

func TestClearingTheLastResultsEndsTheRetainedDock(t *testing.T) {
	r := newDebugRig(t)
	line := profiledSession(t, r)
	endSession(t, r)
	r.s.disp.Do(ide.CmdProfileClear)
	r.s.disp.Do(ide.CmdTimelineClear)
	r.frame()
	if r.s.dbg != nil {
		t.Fatal("the dock stayed with nothing to show")
	}
	if r.s.heatAt(r.s.cur, line-1) != 0 {
		t.Fatal("heat after clearing")
	}
}

func rebuild(t *testing.T, r *debugRig) {
	t.Helper()
	before := r.s.ctl.Status().Result
	r.s.disp.Do(ide.CmdBuild)
	r.waitFor("a build", func() bool {
		r.frame()
		st := r.s.ctl.Status()
		return !st.Busy && st.Result != nil && st.Result != before
	})
	r.frame()
}

func TestARebuildThatMovesTheCodeDropsTheHeat(t *testing.T) {
	r := newDebugRig(t)
	line := profiledSession(t, r)
	endSession(t, r)
	if h := r.s.heatAt(r.s.cur, line-1); h != 1 {
		t.Fatalf("heat %v", h)
	}
	// A build of the same program changes nothing.
	rebuild(t, r)
	if r.s.keep.aStale || r.s.keep.tlStale || r.s.heatAt(r.s.cur, line-1) != 1 {
		t.Fatalf("a rebuild of the same code marked the results stale: %+v", r.s.keep)
	}
	// A program with other lines moves the code.
	if err := os.WriteFile(r.s.cur.doc.Path, []byte("5 rem moved\n"+basicSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	rebuild(t, r)
	if !r.s.keep.aStale || !r.s.keep.tlStale {
		t.Fatalf("not stale: %+v", r.s.keep)
	}
	if h := r.s.heatAt(r.s.cur, line-1); h != 0 {
		t.Fatalf("heat of a stale result %v", h)
	}
	// The lists stay.
	if r.s.keep.a == nil || r.s.keep.tl == nil {
		t.Fatal("stale results were dropped")
	}
}

func TestCaptureFrameCommandFillsBothViews(t *testing.T) {
	r := newDebugRig(t)
	if r.s.cmdEnabled(ide.CmdCaptureFrame) {
		t.Fatal("Capture frame is enabled without a session")
	}
	r.startDebugging()
	r.stopAt(1)
	addr, _ := basicLineAddr(t, r)
	r.fake.VIC = vicSynthetic(addr)
	var es []profiler.Entry
	for clock := uint64(19656 * 5); clock < 19656*7; clock += 2 {
		es = append(es, profiler.Entry{PC: addr, Clock: clock, Opcode: 0xEA})
	}
	r.fake.Capture = debugger.HistoryCapture{Entries: es}
	r.s.disp.Do(ide.CmdCaptureFrame)
	if r.s.status != r.s.tr.T("status_capture_frame") {
		t.Fatalf("status %q", r.s.status)
	}
	r.waitFor("both captures", func() bool {
		st := r.s.dbgStatus
		return st.Timeline.Timeline != nil && st.VIC.Capture != nil && !st.Timeline.Busy && !st.VIC.Busy
	})
	if r.s.dbg.tab != tabTimeline && r.s.dbg.tab != tabVIC {
		t.Fatalf("tab %v", r.s.dbg.tab)
	}
}

func TestJoinNoteNeverStartsASentenceInLowerCase(t *testing.T) {
	for in, want := range map[string]string{
		"3940000 cycles counted.":            "3940000 cycles counted, from the last debug session",
		"35% of the code lines ran (3 of 8)": "35% of the code lines ran (3 of 8), from the last debug session",
	} {
		if got := joinNote(in, "from the last debug session"); got != want {
			t.Errorf("joinNote(%q) = %q, want %q", in, got, want)
		}
	}
}

// A routine name wider than the Profile table's name column ends with an
// ellipsis (B18-N3).
func TestProfileLongNameEndsWithEllipsis(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	addr, _ := basicLineAddr(t, r)
	r.fake.Prof = &profiler.Profile{Total: 1000, Instrs: []profiler.InstrStat{{Addr: addr, Cycles: 900, Count: 30, Func: addr}}}
	r.s.disp.Do(ide.CmdProfileStart)
	r.waitFor("counting", func() bool {
		return r.s.dbgStatus.Profile.Mode == ide.ProfileCounting && !r.s.dbgStatus.Profile.Busy
	})
	r.s.disp.Do(ide.CmdProfileStop)
	r.waitFor("a result", func() bool { return r.s.dbgStatus.Profile.Analysis != nil })
	long := "main_loop_with_a_rather_long_routine_name"
	r.s.dbgStatus.Profile.Analysis.Hot[0].Name = long
	r.s.dbg.tab = tabProfile
	r.frame()
	var drawn []string
	textSpy = func(x string) { drawn = append(drawn, x) }
	r.frame()
	textSpy = nil
	want := long[:24] + "…"
	if !slices.Contains(drawn, want) {
		t.Errorf("no %q among %q", want, drawn)
	}
}

// The Raster timeline has keys: Left and Right step the frame, Up and Down
// move a routine row, Enter opens it (the single click jump stays).
func TestTimelineKeys(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	addr, _ := basicLineAddr(t, r)
	var es []profiler.Entry
	for c := uint64(19656 * 5); c < 19656*7; c += 2 {
		es = append(es, profiler.Entry{PC: addr, Clock: c, Opcode: 0xEA})
	}
	r.fake.Capture = debugger.HistoryCapture{Entries: es}
	r.s.disp.Do(ide.CmdTimelineCapture)
	r.waitFor("a timeline", func() bool { return r.s.dbgStatus.Timeline.Timeline != nil && !r.s.dbgStatus.Timeline.Busy })
	d := r.s.dbg
	d.tab = tabTimeline
	r.frame()
	r.frame()
	// A real press on the dock (below the chart) gives it the keyboard.
	org := d.winOrg(r.s)
	var chart image.Rectangle
	for _, z := range d.zones {
		if z.r.Dy() > d.rowH && z.r.Dx() > 300 {
			chart = z.r
		}
	}
	if chart.Empty() {
		t.Fatal("no chart")
	}
	for _, k := range []pointer.Kind{pointer.Move, pointer.Press, pointer.Release} {
		r.router.Queue(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(float32(org.X+chart.Min.X+d.cw), float32(org.Y+chart.Max.Y+3))})
		r.frame()
	}
	r.press(key.NameRightArrow, 0)
	if d.tlFrame != 0 {
		t.Fatalf("Right: frame %d", d.tlFrame)
	}
	r.press(key.NameLeftArrow, 0)
	if d.tlFrame != profiler.Merged {
		t.Fatalf("Left: frame %d", d.tlFrame)
	}
	r.press(key.NameDownArrow, 0)
	if d.sel[tabTimeline] != 1 {
		t.Fatalf("Down: selected %d", d.sel[tabTimeline])
	}
	r.s.dbg.tab = tabTimeline
	r.press(key.NameReturn, 0)
	if d.tab == tabTimeline && d.memAddr == 0x0800 {
		t.Error("Enter opened nothing")
	}
	if tip := r.s.tr.T("tl_frame_prev_tip"); !strings.Contains(tip, "Left") {
		t.Errorf("tip %q", tip)
	}

	// Any frame change drops the selected row: the chevron buttons too.
	d.tab = tabTimeline
	d.sel[tabTimeline] = 1
	d.tlStep(1, len(r.s.keep.tl.Frames))
	r.frame()
	r.frame()
	if d.sel[tabTimeline] != 0 {
		t.Errorf("frame step by button kept row %d", d.sel[tabTimeline])
	}
	// Enter with nothing selected selects the first row and opens nothing.
	d.tab = tabTimeline
	r.press(key.NameReturn, 0)
	if d.sel[tabTimeline] != 1 {
		t.Errorf("Enter with no row: selected %d, want 1", d.sel[tabTimeline])
	}
	// Clear and a new capture start without a selection as well.
	r.s.timelineClear()
	r.frame()
	if d.sel[tabTimeline] != 0 {
		t.Errorf("Clear kept row %d", d.sel[tabTimeline])
	}
}
