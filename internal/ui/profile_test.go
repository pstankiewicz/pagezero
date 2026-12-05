package ui

import (
	"image"
	"strings"
	"testing"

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
	if r.s.status != r.s.tr.T("status_profile_no_session") {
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
	r.waitFor("counting", func() bool { return r.s.dbgStatus.Profile.Mode == ide.ProfileCounting })
	if h := r.s.heatAt(r.s.cur, line-1); h != 0 {
		t.Fatalf("heat before the result: %v", h)
	}
	r.s.disp.Do(ide.CmdProfileStop)
	r.waitFor("a result", func() bool { return r.s.dbgStatus.Profile.Analysis != nil })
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
	tl := r.s.dbgStatus.Timeline.Timeline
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
	if got := d.timelineFor(tl, r.s.dbgStatus.Timeline.Gen); len(got.spans) != 3 {
		t.Fatalf("spans %+v", got.spans)
	}
	text, ok := r.s.hoverText(tl, d.timelineFor(tl, r.s.dbgStatus.Timeline.Gen), 110)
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
