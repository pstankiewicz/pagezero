package ui

import (
	"bytes"
	"image"
	"image/color"
	"io"
	"pagezero/internal/theme"
	"sort"
	"strconv"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"

	"pagezero/internal/debuginfo"
	"pagezero/internal/ide"
	"pagezero/internal/memmap"
	"pagezero/internal/music"
	"pagezero/internal/profiler"
	"pagezero/internal/ui/icons"
)

// The profiler and the raster timeline in the window: the commands, the heat
// map in the editor and the two tabs of the debug dock. All the measuring is
// in package profiler and ide; this file draws what they found. Nothing runs
// until the user starts it, and drawing reads nothing from VICE.

func (s *state) registerProfileCommands() {
	s.disp.On(ide.CmdProfileStart, s.withProfiler(s.profileStart))
	s.disp.On(ide.CmdProfileStop, s.withProfiler((*ide.Debug).ProfileStop))
	s.disp.On(ide.CmdProfileSnapshot, s.withProfiler((*ide.Debug).ProfileSnapshot))
	s.disp.On(ide.CmdProfileClear, s.profileClear)
	s.disp.On(ide.CmdProfileCopyCSV, s.copyProfileCSV)
	s.disp.On(ide.CmdTimelineCapture, s.withProfiler(s.timelineCapture))
	s.disp.On(ide.CmdTimelineCancel, s.withProfiler(func(d *ide.Debug) { d.CancelTimeline() }))
	s.disp.On(ide.CmdTimelineClear, s.timelineClear)
	s.disp.On(ide.CmdCaptureFrame, s.captureFrame)
	s.registerAnimCapture()
	s.registerCoverageCommands()
	s.registerVICCommands()
}

// withProfiler runs a profiler command on the debug session and shows the
// matching tab; without a session it says so.
func (s *state) withProfiler(f func(*ide.Debug)) func() {
	return func() {
		d := s.ctl.Debug()
		if d == nil {
			s.status = s.tutKeys(s.tr.T("status_profile_no_session"))
			return
		}
		f(d)
	}
}

// profileStart and timelineCapture tell the session where the music player is
// (the music segments of the memory map and the project's tunes) and start.
func (s *state) profileStart(d *ide.Debug) {
	s.setPlayers(d)
	s.keep.a = nil // a new profile replaces the last one
	d.ProfileStart()
}

func (s *state) timelineCapture(d *ide.Debug) {
	s.setPlayers(d)
	d.TimelineCapture()
}

// captureFrame records the raster timeline and the VIC-II writes of a frame
// (the second only on a machine with a VIC-II) and keeps the dock on one of
// the two views, so that the result shows where the capture was asked.
func (s *state) captureFrame() {
	d := s.ctl.Debug()
	if d == nil {
		s.status = s.tutKeys(s.tr.T("status_profile_no_session"))
		return
	}
	s.setPlayers(d)
	d.CaptureFrame()
	s.status = s.tr.T("status_capture_frame")
	if s.dbg != nil && !s.dbg.hidden && !s.dbg.retained && s.dbg.tab != tabVIC && s.dbg.tab != tabTimeline {
		s.selectTab(tabTimeline)
	}
}

// heatAt is the heat of a 0-based line of a document: 0 unless a profile is
// shown and has cycles on the line.
func (s *state) heatAt(od *openDoc, line int) float32 {
	if s.bc.prof != nil && isBasicDoc(od) {
		// The BASIC line profile (basiccost.go) colours the lines that
		// became BASIC lines; the other lines (the asm blocks of a .sbas
		// file) keep the routine profiler's heat, if there is any.
		if h := s.basicHeat(od, line); h > 0 {
			return h
		}
	}
	a := s.keep.a
	if a == nil || a.MaxLine == 0 || s.keep.aStale {
		return 0 // no result, or the code has moved since: the lines would be wrong
	}
	rel := s.relPath(od)
	if rel == "" {
		return 0
	}
	return a.HeatAt(rel, line+1)
}

func (s *state) copyProfileCSV() {
	a := s.keep.a
	if a == nil {
		s.status = s.tr.T("status_profile_none")
		return
	}
	var b bytes.Buffer
	if err := profiler.WriteCSV(&b, a); err != nil || s.gtx.Ops == nil {
		return
	}
	s.gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(b.String()))})
	s.status = s.tr.T("status_profile_csv_copied")
}

// setPlayers gives the session the player ranges and the tunes.
func (s *state) setPlayers(d *ide.Debug) {
	d.SetPlayerRanges(s.musicRanges(d))
	d.SetTunes(s.musicTunes(d))
}

// musicTunes are the tunes of the project: the [[music]] entries, and the
// tune segments of the memory map that no entry covers (a tune a source
// includes by its file). Time in their memory is attributed to them.
func (s *state) musicTunes(d *ide.Debug) []profiler.Tune {
	var out []profiler.Tune
	if p := s.ws.Project; p != nil {
		var infos []*music.Info
		var names []string
		for i, e := range p.Music {
			if i >= maxDeclaredTunes {
				break
			}
			abs, err := p.Resolve(e.File)
			if err != nil {
				continue
			}
			in, err := music.Read(abs)
			if err != nil {
				continue
			}
			infos, names = append(infos, in), append(names, e.Name)
		}
		for _, t := range music.PlayerTunes(infos, names) {
			out = append(out, profiler.Tune{Name: t.Name, Start: t.Range.Start, End: t.Range.End, Init: t.Init, Play: t.Play})
		}
	}
	if info := debugInfo(d); info != nil {
		for _, seg := range memmap.Build(memmap.Input{Info: info}).Segments {
			if seg.Kind != memmap.KindMusic || !seg.Tune || seg.End <= seg.Start {
				continue
			}
			dup := false
			for _, t := range out {
				if t.Start == seg.Start && t.End == seg.End {
					dup = true
					break
				}
			}
			if !dup {
				out = append(out, profiler.Tune{Name: seg.Name, Start: seg.Start, End: seg.End, Init: seg.Init, Play: seg.Play})
			}
		}
	}
	return out
}

// musicRanges are the addresses of the music segments of the project's
// memory map: code there is the player.
func (s *state) musicRanges(d *ide.Debug) []profiler.AddrRange {
	info := d.Info()
	if info == nil {
		return nil
	}
	m := memmap.Build(memmap.Input{Info: info})
	var out []profiler.AddrRange
	for _, seg := range m.Segments {
		if seg.Kind == memmap.KindMusic {
			out = append(out, profiler.AddrRange{Start: seg.Start, End: seg.End})
		}
	}
	return out
}

// ---- sorting ----

type profSort int

const (
	sortCycles profSort = iota
	sortName
	sortCalls
	sortAddr
)

func sortedHot(hot []profiler.Hot, by profSort, desc bool) []profiler.Hot {
	out := append([]profiler.Hot(nil), hot...)
	less := func(i, j int) bool {
		a, b := out[i], out[j]
		switch by {
		case sortName:
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		case sortCalls:
			if a.Calls != b.Calls {
				return a.Calls < b.Calls
			}
		case sortAddr:
			return a.Addr < b.Addr
		default:
			if a.Cycles != b.Cycles {
				return a.Cycles < b.Cycles
			}
		}
		return a.Addr < b.Addr
	}
	sort.SliceStable(out, func(i, j int) bool {
		if desc {
			return less(j, i)
		}
		return less(i, j)
	})
	return out
}

// sortBy changes the order of the hottest list: the same column again turns
// it around. The hot columns start with the biggest first.
func (d *debugUI) sortBy(c profSort) {
	d.sel[tabProfile] = 0 // the rows change places
	if d.profSort == c {
		d.profDesc = !d.profDesc
		return
	}
	d.profSort = c
	d.profDesc = c == sortCycles || c == sortCalls
}

// ---- the hottest routines ----

func (s *state) layoutProfile(pp *dockPainter, r image.Rectangle) {
	d := s.dbg
	dbg := s.ctl.Debug() // nil when the session has ended; the last result is still shown
	ps := s.dbgStatus.Profile
	a := s.keep.a
	live := dbg != nil
	idle := ps.Mode == ide.ProfileIdle
	call := func(f func(*ide.Debug)) func() {
		return func() {
			if dbg != nil {
				f(dbg)
			}
		}
	}
	// One toggle: on while the profiler counts (it does from the start of the
	// session); clicking it stops and shows the result, clicking it again
	// starts a new count. Reset clears the counts and goes on counting.
	// A coverage run counts with the same profiler run: stopping or
	// restarting it would spoil the coverage, so both wait for its end
	// (audit 48, A48-P3).
	cs := s.dbgStatus.Coverage
	covRun := live && (cs.Mode == ide.CoverageRunning || cs.Busy)
	prof := dockBtn{label: s.tr.T("prof_btn_profile"), icon: icons.Gauge, cmd: ide.CmdProfileStop, on: !idle, enabled: live && !ps.Busy && (idle || !covRun), tip: s.tr.T("prof_toggle_tip")}
	prof.act = func() {
		if dbg == nil {
			return
		}
		if idle {
			s.profileStart(dbg)
		} else {
			dbg.ProfileStop()
		}
	}
	if !prof.enabled {
		prof.tip = s.profOffTip(live, ps.Busy, true)
		if prof.tip == "" && covRun {
			prof.tip = s.tr.T("prof_off_coverage")
		}
	}
	// off gives the reason a disabled button is off (its tooltip).
	off := func(icon icons.Icon, label string, cmd ide.Command, enabled bool, reason string, act func()) dockBtn {
		return s.kitBtn(icon, label, cmd, enabled, reason, act)
	}
	countingReason := s.profOffTip(live, ps.Busy, ps.Mode == ide.ProfileCounting)
	nodata := s.tr.T("prof_off_nodata")
	resetReason := countingReason
	if resetReason == "" && covRun {
		resetReason = s.tr.T("prof_off_coverage")
	}
	btns := []dockBtn{
		prof,
		off(icons.RotateCcw, s.tr.T("prof_btn_reset"), ide.CmdProfileStart, live && ps.Mode == ide.ProfileCounting && !ps.Busy && !covRun, resetReason, func() { s.profileStart(dbg) }),
		off(icons.Eye, s.tr.T("prof_btn_snapshot"), ide.CmdProfileSnapshot, live && ps.Mode == ide.ProfileCounting && !ps.Busy, countingReason, call((*ide.Debug).ProfileSnapshot)),
		off(icons.Eraser, s.tr.T("prof_btn_clear"), ide.CmdProfileClear, a != nil, nodata, s.profileClear),
		off(icons.Copy, s.tr.T("prof_btn_csv"), ide.CmdProfileCopyCSV, a != nil, nodata, s.copyProfileCSV),
	}
	status, c, tip := "", tok().TextSecondary, ""
	switch {
	case ps.Err != "":
		status, c = s.tr.TF("prof_error", map[string]any{"Err": s.toolErrSentence(ps.ErrKey, ps.Err)}), tok().Error
		tip = s.toolErrTip(ps.ErrKey, ps.Err)
	case ps.Busy:
		status = s.tr.T("prof_busy")
	case ps.Mode == ide.ProfileCounting:
		status, c = s.tr.T("prof_mode_counting"), tok().Changed
	case ps.Mode == ide.ProfileSampling:
		status, c = s.tr.TF("prof_mode_sampling", map[string]any{"N": ps.Windows}), tok().Changed
	case a != nil:
		data := map[string]any{"Cycles": a.Total, "N": a.Windows}
		if a.Sampled {
			status = s.tr.TF("prof_total_sampled", data)
		} else {
			status = s.tr.TF("prof_total", data)
		}
		switch {
		case s.keep.aStale:
			status, c = joinNote(status, s.tr.T("prof_stale")), tok().Error
		case s.fromEarlier(s.keep.aSess):
			status = joinNote(status, s.tr.T("prof_prior"))
		}
	}
	if status == "" {
		// No other text: say why the buttons are off, visibly and without hover.
		status = countingReason
		if a == nil && !live {
			status = s.tr.T("prof_off_nosession")
		}
	}
	// The buttons wrap onto further rows in a narrow dock, the status follows
	// the last one (on a row of its own when it does not fit). Without a result
	// a status wider than the dock wraps on rows of its own.
	nrows := 1
	if a == nil && s.monoW(pp.gtx, status, pp.size) > r.Dx() {
		nrows = s.buttonRow(pp, r.Dx(), btns, "", c)
		n := s.hint(pp, nrows, r.Dx(), status, c)
		s.errTip(pp, image.Rect(0, nrows*d.rowH, r.Dx(), (nrows+n)*d.rowH), status, tip)
		nrows += n
	} else {
		nrows = s.buttonRowTip(pp, r.Dx(), btns, status, c, tip)
	}
	extra := nrows - 1

	if a == nil {
		// The hint wraps on rows of its own, so it is whole in a narrow dock.
		s.hint(pp, nrows, r.Dx(), s.tr.T("prof_none"), tok().TextSecondary)
		return
	}
	pp = pp.at(image.Pt(0, extra*d.rowH)) // the rest of the tab moves below the buttons
	// Column headers; a click sorts.
	// The numbers are right aligned: end is the column after the last character.
	heads := []struct {
		col, end int // end 0: left aligned, starting at col
		text     string
		sort     profSort
		arrow    bool
	}{{0, 0, s.tr.T("prof_head_name"), sortName, true}, {27, 37, s.tr.T("prof_head_cycles"), sortCycles, true}, {38, 45, s.tr.T("prof_head_pct"), sortCycles, false},
		{46, 55, s.tr.T("prof_head_calls"), sortCalls, true}, {57, 0, s.tr.T("prof_head_where"), sortAddr, true}}
	for _, h := range heads {
		t := h.text
		if h.sort == d.profSort && h.arrow {
			if d.profDesc {
				t += " v"
			} else {
				t += " ^"
			}
		}
		from, to := h.col, h.col+max(len([]rune(t)), 10)
		if h.end > 0 {
			from, to = h.end-len([]rune(t)), h.end
		}
		pp.cols(0, 1, from, t, tok().Accent)
		sc := h.sort
		pp.zone(image.Rect(from*d.cw, d.rowH, to*d.cw, 2*d.rowH), func() { d.sortBy(sc) })
	}
	s.profileLegend(pp, r.Dx())
	rows := sortedHot(a.Hot, d.profSort, d.profDesc)
	visible := max(d.rows()-2-extra, 1)
	top := min(d.top[tabProfile], max(len(rows)-visible, 0))
	d.top[tabProfile] = top
	for i := 0; i < visible && top+i < len(rows); i++ {
		h := rows[top+i]
		row := i + 2
		rr := image.Rect(0, row*d.rowH, r.Dx(), (row+1)*d.rowH)
		if h.HasLine {
			file, line := h.File, h.Line
			pp.listRow(top+i, len(rows), rr, func() { s.showSource(file, line) })
		} else {
			addr := h.Addr
			pp.listRow(top+i, len(rows), rr, func() { s.gotoDisasm(addr) })
		}
		name := h.Name
		nc := tok().Text
		switch {
		case h.Player:
			nc = tok().Symbol
			name += " (" + s.tr.T("prof_player") + ")"
			if h.Tune != "" && h.Tune != h.Name {
				name = h.Name + " (" + h.Tune + ")"
			}
		case !h.Project:
			nc = tok().TextSecondary
		}
		s.cutName(pp, row, 0, name, 25, nc)
		right := func(end int, t string, c color.NRGBA) { pp.cols(0, row, end-len(t), t, c) }
		right(37, strconv.FormatUint(h.Cycles, 10), tok().Text)
		right(45, strconv.FormatFloat(h.Percent, 'f', 1, 64)+"%", tok().Text)
		if h.Project {
			right(55, strconv.FormatUint(h.Calls, 10), tok().TextSecondary)
		}
		if h.HasLine {
			pp.cols(0, row, 57, h.File+":"+strconv.Itoa(h.Line), tok().TextSecondary)
		}
	}
}

// profileLegend draws the colour scale of the editor's heat map at the right
// end of the header row: "cold", a bar from the cold to the hot colour,
// "hot". It is left out when the dock is too narrow for it.
func (s *state) profileLegend(pp *dockPainter, width int) {
	d := s.dbg
	cold, hot := s.tr.T("prof_legend_cold"), s.tr.T("prof_legend_hot")
	const barCols = 10
	cols := len([]rune(cold)) + 1 + barCols + 1 + len([]rune(hot))
	x := width - (cols+2)*d.cw // two columns of margin: "hot" must not touch the edge
	if x < 70*d.cw {           // the column headings end near column 67
		return
	}
	pp.cols(0, 1, x/d.cw, cold, tok().TextSecondary)
	bx := x + (len([]rune(cold))+1)*d.cw
	const steps = 20
	st := tok().Editor
	for i := range steps {
		h := float32(i) / (steps - 1)
		mix := func(a, b uint8) uint8 { return uint8(float32(a) + (float32(b)-float32(a))*h + 0.5) }
		c := color.NRGBA{R: mix(st.HeatCold.R, st.HeatHot.R), G: mix(st.HeatCold.G, st.HeatHot.G), B: mix(st.HeatCold.B, st.HeatHot.B), A: 0xff}
		x0, x1 := bx+barCols*d.cw*i/steps, bx+barCols*d.cw*(i+1)/steps
		pp.fill(image.Rect(x0, d.rowH+d.rowH/4, x1, 2*d.rowH-d.rowH/4), c)
	}
	pp.cols(0, 1, (bx+barCols*d.cw)/d.cw+1, hot, tok().TextSecondary)
}

// cutName draws a routine name in n character cells at a column of a row.
// A longer name ends with an ellipsis and shows in full in a tooltip.
func (s *state) cutName(pp *dockPainter, row, col int, name string, n int, c color.NRGBA) {
	r := []rune(name)
	if len(r) <= n {
		pp.cols(0, row, col, name, c)
		return
	}
	pp.cols(0, row, col, string(r[:n-1])+"…", c)
	d := s.dbg
	cell := image.Rect(col*d.cw, row*d.rowH, (col+n)*d.cw, (row+1)*d.rowH).Add(pp.org)
	s.dockTip(pp, cell, d.mouse.In(cell), name)
}

func clipRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// ---- the raster timeline ----

// routineColors() colour the routines of the chart; the music player always gets
// the player colour and code outside the project is grey.
func routineColors() [8]color.NRGBA {
	h := &tok().Hue
	return [8]color.NRGBA{h.Blue, h.Green, h.Yellow, h.Purple, h.Cyan, h.Orange, h.Red, tok().TextSecondary}
}

func colPlayer() color.NRGBA  { return theme.Mix(tok().Hue.Purple, tok().Hue.Red, 0.5) }
func colOutside() color.NRGBA { return tok().TextDisabled }

func routineColor(r profiler.Routine, idx int) color.NRGBA {
	switch {
	case r.Player:
		return colPlayer()
	case !r.Project:
		return colOutside()
	}
	return routineColors()[idx%len(routineColors())]
}

// timelineView caches what the chart needs for one timeline and frame.
type timelineView struct {
	tl    *profiler.Timeline
	gen   uint64
	frame int
	spans []profiler.Span
	stats []profiler.RoutineStat
}

func (d *debugUI) timelineFor(tl *profiler.Timeline, gen uint64) *timelineView {
	frames := len(tl.Frames)
	if d.tlFrame >= frames {
		d.tlFrame = profiler.Merged
	}
	v := d.tlView
	if v != nil && v.tl == tl && v.gen == gen && v.frame == d.tlFrame {
		return v
	}
	v = &timelineView{tl: tl, gen: gen, frame: d.tlFrame, spans: tl.Spans(d.tlFrame), stats: tl.Stats(d.tlFrame)}
	// A selected row belongs to one list of routines: another frame, a new
	// capture or a clear starts without a selection.
	d.sel[tabTimeline], d.top[tabTimeline] = 0, 0
	d.tlView = v
	return v
}

func (s *state) layoutTimeline(pp *dockPainter, r image.Rectangle) {
	d := s.dbg
	dbg := s.ctl.Debug() // nil when the session has ended; the last result is still shown
	ts := s.dbgStatus.Timeline
	live := dbg != nil
	capReason := s.captureOffReason(live, ts.Busy || s.dbgStatus.VIC.Busy)
	other := ""
	if s.dbgStatus.VIC.Busy {
		other = s.tr.T("off_other_running_vic")
	}
	col := s.kitButton(pp, 0, 0, s.kitBtn(icons.Camera, s.tr.T("tl_btn_capture"), ide.CmdTimelineCapture, capReason == "", capReason, s.captureFrame))
	col = s.kitButton(pp, 0, col, s.kitBtn(icons.Square, s.tr.T("tl_btn_cancel"), ide.CmdTimelineCancel, live && ts.Busy, s.cancelOffReason(live, other), func() { dbg.CancelTimeline() }))
	tl := s.keep.tl
	col = s.kitButton(pp, 0, col, s.kitBtn(icons.Eraser, s.tr.T("prof_btn_clear"), ide.CmdTimelineClear, tl != nil, s.tr.T("tl_off_nodata"), s.timelineClear))
	if tl != nil {
		col = s.iconButton(pp, 0, col, icons.ChevronLeft, s.tr.T("tl_frame_prev_tip"), true, func() { d.tlStep(-1, len(tl.Frames)) })
		col = s.iconButton(pp, 0, col, icons.ChevronRight, s.tr.T("tl_frame_next_tip"), true, func() { d.tlStep(1, len(tl.Frames)) })
	}
	switch {
	case ts.Err != "":
		s.errCols(pp, 0, 0, col+1, s.tr.TF("tl_error", map[string]any{"Err": s.toolErrSentence(ts.ErrKey, ts.Err)}), tok().Error, s.toolErrTip(ts.ErrKey, ts.Err))
	case ts.Busy:
		pp.cols(0, 0, col+1, s.tr.TF("tl_busy", map[string]any{"Done": ts.Done, "Total": ts.Total}), tok().Changed)
	case tl != nil:
		label := s.tr.T("tl_frame_merged")
		if d.tlFrame >= 0 && d.tlFrame < len(tl.Frames) {
			label = s.tr.TF("tl_frame_n", map[string]any{"N": d.tlFrame + 1, "Total": len(tl.Frames)})
		}
		if !tl.Calibrated {
			label += "  " + s.tr.T("tl_estimated")
		}
		switch {
		case s.keep.tlStale:
			label += "  " + s.tr.T("tl_stale")
		case s.fromEarlier(s.keep.tlSess):
			label += "  " + s.tr.T("tl_prior")
		}
		pp.cols(0, 0, col+1, label, tok().TextSecondary)
	default:
		// No other text: say why Capture may be off, visibly and without hover.
		pp.cols(0, 0, col+1, capReason, tok().TextSecondary)
	}
	if tl == nil {
		s.hint(pp, 1, r.Dx(), s.tr.T("tl_none"), tok().TextSecondary)
		return
	}
	v := d.timelineFor(tl, s.keep.tlGen)

	// The chart: one column of pixels per raster line, rows 1 to 3.
	lines := tl.Timing.Lines
	x0 := d.cw
	w := max(r.Dx()-2*d.cw, lines)
	chart := image.Rect(x0, d.rowH+2, x0+w, 4*d.rowH-2)
	pp.fill(chart, tok().Chrome)
	px := func(line int) int { return x0 + line*w/lines }
	for _, sp := range v.spans {
		rt := tl.Routines[sp.Routine]
		rect := image.Rect(px(sp.First), chart.Min.Y, max(px(sp.Last+1), px(sp.First)+1), chart.Max.Y)
		pp.fill(rect, routineColor(rt, sp.Routine))
	}
	// A tick and a number every 50 lines.
	for l := 0; l < lines; l += 50 {
		pp.fill(image.Rect(px(l), chart.Max.Y, px(l)+1, chart.Max.Y+d.rowH/4), tok().TextSecondary)
		pp.cols(0, 4, px(l)/d.cw, strconv.Itoa(l), tok().TextSecondary)
	}
	// Hover: the line under the pointer.
	hover := s.tr.T("tl_hover_idle")
	hc := tok().TextSecondary
	abs := chart.Add(pp.org)
	if d.mouse.In(abs) {
		line := min((d.mouse.X-abs.Min.X)*lines/w, lines-1)
		if h, ok := s.hoverText(tl, v, line); ok {
			hover, hc = h, tok().Text
			pp.fill(image.Rect(px(line), chart.Min.Y, px(line)+1, chart.Max.Y), tok().Text)
		}
		d.tlHoverLine = line
	} else {
		d.tlHoverLine = -1
	}
	pp.text(x0, 5*d.rowH, r.Dx()-x0, hover, hc)
	// A click on the chart goes to the source of the routine on that line.
	pp.zone(chart, func() {
		if line := d.tlHoverLine; line >= 0 {
			if sh := tl.LineShares(d.tlFrame, line); len(sh) > 0 {
				s.showRoutine(tl.Routines[sh[0].Routine])
			}
		}
	})

	// The routines, most time first.
	if cyc, ln, ok := tl.PlayerTime(d.tlFrame); ok {
		pp.cols(0, 6, 0, s.tr.TF("tl_player_time", map[string]any{"Lines": strconv.FormatFloat(ln, 'f', 1, 64), "Cycles": int(cyc + 0.5)}), colPlayer())
	} else {
		pp.cols(0, 6, 0, s.tr.T("tl_head"), tok().Accent)
	}
	visible := d.rows() - 7
	d.tlRows = visible
	top := min(d.top[tabTimeline], max(len(v.stats)-visible, 0))
	d.top[tabTimeline] = top
	for i := 0; i < visible && top+i < len(v.stats); i++ {
		st := v.stats[top+i]
		row := 7 + i
		rr := image.Rect(0, row*d.rowH, r.Dx(), (row+1)*d.rowH)
		if d.sel[tabTimeline] == top+i+1 {
			pp.fill(rr, tok().Selection)
			pp.lit = rr
		}
		pp.fill(image.Rect(x0, row*d.rowH+3, x0+d.cw, (row+1)*d.rowH-3), routineColor(st.Routine, st.Index))
		s.cutName(pp, row, 3, st.Name, 24, tok().Text)
		pp.cols(0, row, 29, strconv.FormatFloat(st.Lines, 'f', 1, 64)+" "+s.tr.T("tl_col_lines"), tok().Text)
		pp.cols(0, row, 44, strconv.Itoa(int(st.Cycles+0.5))+" "+s.tr.T("tl_col_cycles"), tok().TextSecondary)
		pp.cols(0, row, 62, strconv.Itoa(st.First)+"-"+strconv.Itoa(st.Last), tok().TextSecondary)
		if st.HasLine {
			pp.cols(0, row, 72, st.File+":"+strconv.Itoa(st.Line), tok().TextSecondary)
		}
		rt := st.Routine
		pp.zone(rr, func() { d.sel[tabTimeline] = top + i + 1; s.showRoutine(rt) })
	}
}

// timelineKey is a key of the Raster timeline: Up and Down move the selected
// routine, Enter opens its source (or its bytes), Left and Right step the
// frame. It says whether it took the key.
func (s *state) timelineKey(n key.Name) bool {
	d := s.dbg
	tl := s.keep.tl
	if tl == nil {
		return false
	}
	switch n {
	case key.NameLeftArrow:
		d.tlStep(-1, len(tl.Frames))
	case key.NameRightArrow:
		d.tlStep(1, len(tl.Frames))
	case key.NameUpArrow, key.NameDownArrow:
		v := d.timelineFor(tl, s.keep.tlGen)
		if len(v.stats) == 0 {
			return true
		}
		sel := d.sel[tabTimeline] - 1
		switch {
		case sel < 0 || sel >= len(v.stats):
			sel = d.top[tabTimeline]
		case n == key.NameUpArrow:
			sel = max(sel-1, 0)
		default:
			sel = min(sel+1, len(v.stats)-1)
		}
		d.sel[tabTimeline] = sel + 1
		if sel < d.top[tabTimeline] {
			d.top[tabTimeline] = sel
		} else if d.tlRows > 0 && sel >= d.top[tabTimeline]+d.tlRows {
			d.top[tabTimeline] = sel - d.tlRows + 1
		}
	case key.NameReturn, key.NameEnter:
		v := d.timelineFor(tl, s.keep.tlGen)
		if sel := d.sel[tabTimeline] - 1; sel >= 0 && sel < len(v.stats) {
			s.showRoutine(v.stats[sel].Routine)
		} else if len(v.stats) > 0 {
			// Nothing selected: Enter selects the first row; the next Enter opens it.
			d.sel[tabTimeline] = min(d.top[tabTimeline], len(v.stats)-1) + 1
		}
	default:
		return false
	}
	return true
}

func (d *debugUI) tlStep(delta, frames int) {
	n := d.tlFrame + delta
	switch {
	case n < profiler.Merged:
		n = frames - 1
	case n >= frames:
		n = profiler.Merged
	}
	d.tlFrame = n
}

// hoverText describes the routine on a raster line and the lines of its span.
func (s *state) hoverText(tl *profiler.Timeline, v *timelineView, line int) (string, bool) {
	sh := tl.LineShares(v.frame, line)
	if len(sh) == 0 {
		return "", false
	}
	rt := tl.Routines[sh[0].Routine]
	first, last := line, line
	for _, sp := range v.spans {
		if sp.Routine == sh[0].Routine && line >= sp.First && line <= sp.Last {
			first, last = sp.First, sp.Last
		}
	}
	return s.tr.TF("tl_hover", map[string]any{"Line": line, "Name": rt.Name, "First": first, "Last": last, "Cycles": sh[0].Cycles}), true
}

// showRoutine opens the source of a routine, or its bytes when it has none.
func (s *state) showRoutine(r profiler.Routine) {
	if r.HasLine {
		s.showSource(r.File, r.Line)
		return
	}
	s.gotoDisasm(r.Addr)
}

// debugInfo is the debug information of a session; nil without one.
func debugInfo(d *ide.Debug) *debuginfo.Info {
	if d == nil {
		return nil
	}
	return d.Info()
}

// joinNote adds a note ("from the last debug session") to a total line: after
// a comma, never after a full stop, so the note does not start a sentence in
// lower case.
func joinNote(status, note string) string {
	return strings.TrimSuffix(status, ".") + ", " + note
}

// profOffTip is the reason a profiler button is off: no session, a busy
// profiler, or (counting false) a profiler that is not counting.
func (s *state) profOffTip(live, busy, counting bool) string {
	switch {
	case !live:
		return s.tr.T("prof_off_nosession")
	case busy:
		return s.tr.T("prof_busy")
	case !counting:
		return s.tr.T("prof_off_notcounting")
	}
	return ""
}
