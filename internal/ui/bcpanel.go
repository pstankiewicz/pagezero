package ui

import (
	"image"
	"sort"
	"strconv"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"pagezero/internal/basiccost"
	"pagezero/internal/ide"
	"pagezero/internal/syntax"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// The BASIC Profile panel is a result tab that lists the lines of the last
// BASIC line profile, hottest first: the BASIC line, its source line, the
// cycles (built-in emulator) or samples (VICE), the share and how often the
// line started. A click on a heading or S sorts; a click selects a row, a
// double click or Enter opens its source line. While it is hidden nothing is
// drawn and nothing runs.

// bcMaxRows bounds the rows the panel lists (a BASIC program has at most
// 64000 lines; the hot ones are at the top).
const bcMaxRows = 2000

// The columns that sort.
const (
	bcColLine = iota
	bcColWeight
	bcColShare
	bcColCount
	bcCols
)

// bcRow is a row of the panel: a BASIC line, or a SUB, PROC or FUNCTION.
type bcRow struct {
	line    int    // the BASIC line; 0 for a SUB
	name    string // the SUB's kind and name
	file    string // the source line, "" when not known
	src     int    // 1-based
	weight  uint64 // cycles or samples
	count   uint64 // starts, or a SUB's entries
	percent float64
}

type bcPanel struct {
	visible  bool
	rows     []bcRow
	built    *basiccost.Profile // the profile rows was made from
	builtSt  *basiccost.Static  // and the static cost that gave the sources
	bySub    bool               // rows are SUBs, not lines
	builtBy  bool
	sortCol  int
	asc      bool
	sel, top int
	vis      int
	focusReq bool
	closeReq bool
	// activated is the row to open, or -1.
	activated int
	clicks    rowClicks
	yOff      int

	rowH, headerH int
	closeBtn      btnState
	runBtn        btnState
	clearBtn      btnState
	subBtn        btnState
	colBtns       [bcCols]btnState
	chrome        listChrome
	colW          [bcCols]int // the column widths of the last frame, in pixels
	heads         [bcCols]string
}

// reset makes the rows again from the profile at the next frame.
func (p *bcPanel) reset() { p.built, p.sel, p.top = nil, 0, 0 }

func (p *bcPanel) hide() { p.visible, p.rows, p.built = false, nil, nil }

func (p *bcPanel) nrows() int {
	if p.vis <= 0 {
		return panelRows
	}
	return p.vis
}

func (p *bcPanel) move(d int) {
	if len(p.rows) == 0 {
		return
	}
	p.sel = min(max(p.sel+d, 0), len(p.rows)-1)
	p.reveal()
}

func (p *bcPanel) reveal() {
	if p.sel < p.top {
		p.top = p.sel
	}
	if p.sel >= p.top+p.nrows() {
		p.top = p.sel - p.nrows() + 1
	}
}

// sortBy sorts by a column: the same column again turns the order round.
func (p *bcPanel) sortBy(col int) {
	if p.sortCol == col {
		p.asc = !p.asc
	} else {
		p.sortCol, p.asc = col, col == bcColLine
	}
	p.built = nil
}

// build makes the rows of a profile in the panel's order: its lines, or
// with bySub the SUBs of st. src names the source line of a BASIC line.
func (p *bcPanel) build(prof *basiccost.Profile, st *basiccost.Static, src func(int) (string, int, bool)) {
	p.rows = p.rows[:0]
	if p.bySub {
		for _, ss := range st.SubStats(prof) {
			p.rows = append(p.rows, bcRow{name: ss.Kind + " " + ss.Name, file: ss.File, src: ss.Line, weight: ss.Cycles + ss.Samples,
				count: ss.Entries, percent: ss.Percent})
		}
	} else {
		for _, l := range prof.Stats {
			r := bcRow{line: l.Line, weight: prof.Weight(l), count: l.Count, percent: l.Percent}
			r.file, r.src, _ = src(l.Line)
			p.rows = append(p.rows, r)
		}
	}
	desc := !p.asc
	sort.SliceStable(p.rows, func(i, j int) bool {
		a, b := p.rows[i], p.rows[j]
		switch p.sortCol {
		case bcColWeight, bcColShare:
			if a.weight != b.weight {
				return a.weight < b.weight != desc
			}
		case bcColCount:
			if a.count != b.count {
				return a.count < b.count != desc
			}
		case bcColLine:
			if p.bySub {
				if a.file != b.file {
					return a.file < b.file != desc
				}
				return a.src < b.src != desc
			}
			return a.line < b.line != desc
		}
		if p.bySub {
			return a.name < b.name
		}
		return a.line < b.line
	})
	if len(p.rows) > bcMaxRows {
		p.rows = p.rows[:bcMaxRows]
	}
	p.built, p.builtSt, p.builtBy = prof, st, p.bySub
	p.sel = min(max(p.sel, 0), max(len(p.rows)-1, 0))
	p.reveal()
}

// bcPanelStatic is the static cost the panel takes the sources and the
// SUBs from: the shown BASIC file's, else the first open one with SUBs,
// else any.
func (s *state) bcPanelStatic() *basiccost.Static {
	if t := s.fgroup().cur(); t != nil && isBasicDoc(t.od) {
		if st, _ := s.bcStatic(t.od); st != nil {
			return st
		}
	}
	var first *basiccost.Static
	for _, od := range s.docs {
		if st, _ := s.bcStatic(od); st != nil {
			if len(st.Subs) > 0 {
				return st
			}
			if first == nil {
				first = st
			}
		}
	}
	return first
}

// showBasicProfilePanel opens the panel; focus moves the keyboard into it
// (a command opened it).
func (s *state) showBasicProfilePanel(focus bool) {
	p := &s.bc.panel
	p.visible, p.activated = true, -1
	if focus {
		s.revealResult(resBasicProf)
		p.focusReq = true
		s.closeMenus()
	} else {
		s.showResult(resBasicProf)
	}
}

func (s *state) toggleBasicProfilePanel() {
	if s.bc.panel.visible {
		s.bc.panel.hide()
		s.focus = true
		return
	}
	s.showBasicProfilePanel(true)
}

// bcPanelFrame runs what the panel asked for: opening a source line and
// closing. It runs before the layout, once per frame.
func (s *state) bcPanelFrame() {
	p := &s.bc.panel
	if !p.visible {
		return
	}
	if p.closeReq {
		p.closeReq = false
		p.hide()
		s.focus = true
		return
	}
	i := p.activated
	p.activated = -1
	if i < 0 || i >= len(p.rows) {
		return
	}
	r := p.rows[i]
	if r.file == "" {
		s.status = s.tr.TF("status_bc_no_source", map[string]any{"Line": r.line})
		return
	}
	s.openFileLine(r.file, r.src, 0)
	p.focusReq, s.focus = true, false // the list keeps the keyboard, for the next line
}

// bcSourceOf is the source line of a BASIC line: from the static cost of
// the shown BASIC file, else of any open one that has the line.
func (s *state) bcSourceOf(number int) (string, int, bool) {
	if t := s.fgroup().cur(); t != nil && isBasicDoc(t.od) {
		if st, _ := s.bcStatic(t.od); st != nil {
			if f, l, ok := st.SourceOf(number); ok {
				return f, l, true
			}
		}
	}
	for _, od := range s.docs {
		if st, _ := s.bcStatic(od); st != nil {
			if f, l, ok := st.SourceOf(number); ok {
				return f, l, true
			}
		}
	}
	return "", 0, false
}

func (p *bcPanel) filters() []event.Filter {
	fs := []event.Filter{
		key.FocusFilter{Target: p},
		pointer.Filter{Target: p, Kinds: pointer.Press | pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
	}
	for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd,
		key.NameReturn, key.NameEnter, key.NameEscape, "S", "P"} {
		fs = append(fs, key.Filter{Focus: p, Name: n})
	}
	return fs
}

// click is a primary click at y (panel coordinates): it selects the row; a
// double click opens it, as Enter does.
func (p *bcPanel) click(y int, now time.Time) {
	if row := (y-p.headerH)/p.rowH + p.top; y >= p.headerH && row >= 0 && row < len(p.rows) {
		p.sel = row
		if p.clicks.click(row, now) {
			p.activated = row
		}
	}
}

func (p *bcPanel) update(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(p.filters()...)
		if !ok {
			return
		}
		switch ev := ev.(type) {
		case key.Event:
			if ev.State != key.Press {
				continue
			}
			switch ev.Name {
			case key.NameUpArrow:
				p.move(-1)
			case key.NameDownArrow:
				p.move(1)
			case key.NamePageUp:
				p.move(-p.nrows())
			case key.NamePageDown:
				p.move(p.nrows())
			case key.NameHome:
				p.move(-len(p.rows))
			case key.NameEnd:
				p.move(len(p.rows))
			case key.NameReturn, key.NameEnter:
				p.activated = p.sel
			case key.NameEscape:
				p.closeReq = true
			case "S":
				// S steps through the sort columns, as a click on the next
				// heading does.
				p.sortBy((p.sortCol + 1) % bcCols)
			case "P":
				// P switches between the lines and the SUBs.
				p.bySub, p.built = !p.bySub, nil
			}
		case pointer.Event:
			switch ev.Kind {
			case pointer.Press:
				gtx.Execute(key.FocusCmd{Tag: p})
				if ev.Buttons == pointer.ButtonPrimary && p.rowH > 0 {
					p.click(ev.Position.Round().Y, gtx.Now)
				}
			case pointer.Scroll:
				switch {
				case ev.Scroll.Y > 0:
					p.top += 3
				case ev.Scroll.Y < 0:
					p.top -= 3
				}
			}
		}
	}
}

// bcSummary is the header text of the panel.
func (s *state) bcSummary() string {
	u := &s.bc
	switch u.mode {
	case bcBuiltin:
		return s.tr.T("bc_panel_running_builtin")
	case bcVICE:
		return s.tr.T("bc_panel_running_vice")
	}
	p := u.prof
	if p == nil {
		return s.tr.T("bc_panel_title")
	}
	if p.Approximate {
		return s.tr.TF("bc_panel_vice", map[string]any{"Samples": s.plural("bc_samples", int(p.Total)), "Lines": s.plural("bc_lines", len(p.Stats))})
	}
	return s.tr.TF("bc_panel_builtin", map[string]any{"Cycles": s.plural("cycles", int(min(p.Total, 1<<62))), "Lines": s.plural("bc_lines", len(p.Stats))})
}

// layoutBasicProfile draws the panel.
func (s *state) layoutBasicProfile(gtx layout.Context) layout.Dimensions {
	u := &s.bc
	p := &u.panel
	pst := s.bcPanelStatic()
	if u.prof != nil && (p.built != u.prof || p.builtSt != pst || p.builtBy != p.bySub) {
		p.build(u.prof, pst, s.bcSourceOf)
	} else if u.prof == nil {
		p.rows = nil
	}
	p.rowH = gtx.Dp(20)
	p.headerH = 2*p.rowH + gtx.Dp(2)
	p.vis = min(max((gtx.Constraints.Max.Y-p.headerH)/p.rowH, 1), panelRows)
	size := image.Pt(gtx.Constraints.Max.X, p.headerH+p.vis*p.rowH)
	if p.focusReq {
		p.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: p})
	}
	p.update(gtx)
	// The wheel scrolls the list and may leave the selected row out of view;
	// only a move by key (or a rebuild) reveals it.
	p.top = min(max(p.top, 0), max(len(p.rows)-p.vis, 0))

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	st := tok().Editor
	paint.FillShape(gtx.Ops, st.Background, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, st.Gutter, clip.Rect{Max: image.Pt(size.X, p.headerH)}.Op())
	panelSem(s.tr.T("panel_name_basic_profile"), s.tr.T("a11y_panel")).add(gtx.Ops)
	event.Op(gtx.Ops, p)
	selColor := p.chrome.begin(gtx, p, size)
	const sp = unit.Sp(12)
	ty := (p.rowH - s.textH(gtx, sp)) / 2

	// The first header row: what was measured, Start or Stop, Clear, close.
	pad := gtx.Dp(8)
	bw := p.rowH - gtx.Dp(2)
	x := size.X - gtx.Dp(4)
	if s.ownClose() {
		x -= bw
		if s.btn(gtx, &p.closeBtn, image.Rect(x, gtx.Dp(1), x+bw, gtx.Dp(1)+bw), btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("bc_panel_close")}) {
			p.closeReq = true
		}
		x -= gtx.Dp(4)
	}
	x -= bw
	clearOn, _ := s.cmdState(ide.CmdBasicProfileClear)
	clearTip := s.cmdTitle(ide.CmdBasicProfileClear)
	if !clearOn {
		clearTip = s.basicCostReason(ide.CmdBasicProfileClear)
	}
	if s.btn(gtx, &p.clearBtn, image.Rect(x, gtx.Dp(1), x+bw, gtx.Dp(1)+bw), btnSpec{icon: icons.Trash2, variant: kit.Ghost, size: kit.Small, off: !clearOn,
		tip: clearTip, cmd: ide.CmdBasicProfileClear}) {
		s.runCommand(ide.CmdBasicProfileClear)
	}
	x -= gtx.Dp(4)
	// Lines or SUBs.
	subLabel := s.tr.T("bc_panel_by_sub")
	if p.bySub {
		subLabel = s.tr.T("bc_panel_by_line")
	}
	hasSubs := pst != nil && len(pst.Subs) > 0
	subTip := s.tr.T("bc_panel_sub_tip")
	if p.bySub {
		subTip = s.tr.T("bc_panel_line_tip")
	} else if !hasSubs {
		subTip = s.tr.T("bc_panel_no_subs")
	}
	sw := s.textW(gtx, subLabel, sp) + gtx.Dp(16)
	x -= sw
	if s.btn(gtx, &p.subBtn, image.Rect(x, gtx.Dp(1), x+sw, gtx.Dp(1)+bw), btnSpec{label: subLabel, variant: kit.Ghost, size: kit.Small,
		off: !hasSubs && !p.bySub, on: p.bySub, tip: subTip}) {
		p.bySub, p.built = !p.bySub, nil
	}
	x -= gtx.Dp(4)
	runCmd, runIcon := ide.CmdBasicProfileStart, icons.Play
	if u.mode != bcIdle {
		runCmd, runIcon = ide.CmdBasicProfileStop, icons.Square
	}
	runOn, _ := s.cmdState(runCmd)
	runLabel := s.tr.T("bc_panel_start")
	if runCmd == ide.CmdBasicProfileStop {
		runLabel = s.tr.T("bc_panel_stop")
	}
	runTip := s.cmdTitle(runCmd)
	if !runOn {
		runTip = s.basicCostReason(runCmd)
	}
	rw := s.textW(gtx, runLabel, sp) + gtx.Dp(30)
	x -= rw
	if s.btn(gtx, &p.runBtn, image.Rect(x, gtx.Dp(1), x+rw, gtx.Dp(1)+bw), btnSpec{label: runLabel, icon: runIcon, variant: kit.Secondary, size: kit.Small,
		off: !runOn, tip: runTip, cmd: runCmd}) {
		s.runCommand(runCmd)
	}
	sum := s.bcSummary()
	if p.bySub {
		sum = s.tr.TF("bc_panel_subs_summary", map[string]any{"Summary": sum})
	}
	s.drawText(gtx, image.Pt(pad, ty), s.ellipsizeW(gtx, sum, sp, x-2*pad), sp, st.Kinds[syntax.Plain], x-2*pad)
	semOnly(gtx, image.Rect(pad, 0, max(x-pad, pad+1), p.rowH), sem{label: sum})

	// The column headings; a click sorts.
	approx := u.prof != nil && u.prof.Approximate || u.prof == nil && u.mode == bcVICE
	weightHead := s.tr.T("bc_col_cycles")
	if approx {
		weightHead = s.tr.T("bc_col_samples")
	}
	heads := [bcCols]string{s.tr.T("bc_col_line"), weightHead, s.tr.T("bc_col_share"), s.tr.T("bc_col_starts")}
	colW := [bcCols]int{gtx.Dp(64), gtx.Dp(110), gtx.Dp(64), gtx.Dp(80)}
	if p.bySub {
		heads[bcColLine], heads[bcColCount] = s.tr.T("bc_col_sub"), s.tr.T("bc_col_entries")
		colW[bcColLine] = gtx.Dp(160)
	}
	// A heading with the sort arrow must fit its column, in any language.
	for c := range bcCols {
		colW[c] = max(colW[c], s.btnW(gtx, btnSpec{label: heads[c] + " \u25BC", variant: kit.Ghost, size: kit.Small}))
	}
	p.colW, p.heads = colW, heads
	srcX := pad + colW[bcColLine]
	srcW := max(size.X-srcX-colW[bcColWeight]-colW[bcColShare]-colW[bcColCount]-2*pad, gtx.Dp(60))
	colX := [bcCols]int{pad, srcX + srcW, srcX + srcW + colW[bcColWeight], srcX + srcW + colW[bcColWeight] + colW[bcColShare]}
	hy := p.rowH
	for c := range bcCols {
		if c == bcColCount && approx {
			continue // sampling does not count line starts
		}
		r := image.Rect(colX[c], hy, colX[c]+colW[c], hy+p.rowH)
		label := heads[c]
		if c == p.sortCol {
			if p.asc {
				label += " \u25B2"
			} else {
				label += " \u25BC"
			}
		}
		if s.btn(gtx, &p.colBtns[c], r, btnSpec{label: label, variant: kit.Ghost, size: kit.Small, left: c == bcColLine,
			tip: s.tr.TF("bc_sort_tip", map[string]any{"Column": heads[c]})}) {
			p.sortBy(c)
		}
	}
	s.drawText(gtx, image.Pt(srcX+gtx.Dp(6), hy+ty), s.tr.T("bc_col_source"), sp, st.GutterText, srcW)

	if len(p.rows) == 0 {
		// Empty: what fills the list, and the command that does.
		text := s.tr.T("bc_panel_empty")
		if u.mode != bcIdle {
			text = s.tr.T("bc_panel_measuring")
		} else if u.prof != nil && p.bySub {
			text = s.tr.T("bc_panel_no_subs")
		} else if u.prof != nil {
			text = s.tr.T("bc_panel_no_lines")
		}
		if textSpy != nil {
			textSpy(text)
		}
		s.drawText(gtx, image.Pt(pad, p.headerH+ty), s.ellipsizeW(gtx, text, sp, size.X-2*pad), sp, st.Kinds[syntax.Plain], size.X-2*pad)
		semOnly(gtx, image.Rect(0, p.headerH, size.X, p.headerH+p.rowH), sem{label: text})
		return layout.Dimensions{Size: size}
	}

	right := func(c int, y int, txt string) {
		w := s.textW(gtx, txt, sp)
		s.drawText(gtx, image.Pt(colX[c]+colW[c]-gtx.Dp(6)-w, y+ty), txt, sp, st.Kinds[syntax.Number], colW[c])
	}
	for i := 0; i < p.vis && p.top+i < len(p.rows); i++ {
		idx := p.top + i
		r := p.rows[idx]
		y := p.headerH + i*p.rowH
		if idx == p.sel {
			paint.FillShape(gtx.Ops, selColor, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(size.X, y+p.rowH)}.Op())
		}
		num := r.name
		if !p.bySub {
			num = strconv.Itoa(r.line)
		}
		src := s.tr.T("bc_no_source")
		if r.file != "" {
			src = r.file + ":" + strconv.Itoa(r.src)
		}
		weight := r.weight
		pct := s.decimal(r.percent, 1) + " %"
		semOnly(gtx, image.Rect(0, y, size.X, y+p.rowH), listRowSem(s.tr.TF("bc_row_sem", map[string]any{"Line": num, "Source": src, "Pct": pct}), idx == p.sel))
		s.drawText(gtx, image.Pt(pad+gtx.Dp(6), y+ty), s.ellipsizeW(gtx, num, sp, colW[bcColLine]-gtx.Dp(8)), sp, st.Kinds[syntax.Label], colW[bcColLine])
		s.drawText(gtx, image.Pt(srcX+gtx.Dp(6), y+ty), s.ellipsizeW(gtx, src, sp, srcW-gtx.Dp(12)), sp, st.Kinds[syntax.Plain], srcW)
		right(bcColWeight, y, strconv.FormatUint(weight, 10))
		right(bcColShare, y, pct)
		if !approx {
			right(bcColCount, y, strconv.FormatUint(r.count, 10))
		}
	}
	return layout.Dimensions{Size: size}
}
