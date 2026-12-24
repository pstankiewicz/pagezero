package ui

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"pagezero/internal/c64/basicvars"
	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/ui/icons"
	"pagezero/internal/vice/binmon"
)

// ---- I/O registers ----

func (s *state) layoutIO(pp *dockPainter, r image.Rectangle, snap *ide.Snapshot) {
	d := s.dbg
	total := 0
	for _, c := range snap.IO {
		total += 1 + len(c.Chip.Regs)
		for i := range c.Chip.Regs {
			if d.ioOpen[c.Chip.Regs[i].Addr] {
				total += len(c.Chip.Regs[i].Fields)
			}
		}
	}
	top := min(d.top[tabIO], max(total-d.rows(), 0))
	d.top[tabIO] = top
	d.clampSel(tabIO, total)
	n := 0
	// draw calls f for the rows in view; act is Enter or Space on the row.
	draw := func(act func(), f func(row int)) {
		if n >= top && n < top+d.rows() {
			row := n - top
			pp.listRow(n, total, image.Rect(0, row*d.rowH, r.Dx(), (row+1)*d.rowH), act)
			f(row)
		}
		n++
	}
	for _, c := range snap.IO {
		chip := c.Chip
		draw(nil, func(row int) {
			pp.cols(0, row, 0, fmt.Sprintf("%s  $%04X-$%04X", chip.Name, chip.Base, chip.Last), tok().Accent)
		})
		for i := range chip.Regs {
			reg := &chip.Regs[i]
			var v byte
			if i < len(c.Data) {
				v = c.Data[i]
			}
			open := d.ioOpen[reg.Addr]
			addr := reg.Addr
			draw(func() { d.ioOpen[addr] = !d.ioOpen[addr] }, func(row int) {
				y := row * d.rowH
				mark := "+"
				if open {
					mark = "-"
				}
				pp.cols(0, row, 0, mark, tok().TextSecondary)
				pp.cols(0, row, 2, fmt.Sprintf("$%04X", reg.Addr), tok().TextSecondary)
				pp.cols(0, row, 8, fmt.Sprintf("%-8s", reg.Name), tok().Symbol)
				pp.cols(0, row, 17, fmt.Sprintf("$%02X", v), tok().Text)
				if !open {
					var b strings.Builder
					for _, fv := range reg.Decode(v) {
						if b.Len() > 0 {
							b.WriteString("  ")
						}
						b.WriteString(fv.Field.Name + "=" + fv.Text)
					}
					pp.cols(0, row, 22, b.String(), tok().TextSecondary)
				}
				pp.zone(image.Rect(0, y, r.Dx(), y+d.rowH), func() { d.ioOpen[addr] = !d.ioOpen[addr] })
			})
			if !open {
				continue
			}
			for _, fv := range reg.Decode(v) {
				draw(nil, func(row int) {
					pp.cols(0, row, 4, fmt.Sprintf("%-6s %-12s = %s", fv.Field.Bits(), fv.Field.Name, fv.Text), tok().Text)
				})
			}
		}
	}
}

// ---- screen ----

func (s *state) layoutScreen(pp *dockPainter, r image.Rectangle, snap *ide.Snapshot) {
	d := s.dbg
	if snap.Screen == nil {
		return
	}
	g := pp.gtx
	g.Constraints = layout.Exact(r.Size())
	func() {
		defer op.Offset(pp.org).Push(g.Ops).Pop()
		widget.Image{Src: d.screenOp, Fit: widget.Contain, Position: layout.NW}.Layout(g)
	}()
	if snap.NoCharROM {
		pp.text(r.Dx()/2, 0, r.Dx()/2, s.tr.T("dbg_no_charrom"), tok().Error)
	}
}

// ---- variables ----

func (s *state) layoutVars(pp *dockPainter, r image.Rectangle, snap *ide.Snapshot) {
	d := s.dbg
	if snap.Vars != nil {
		vars := snap.Vars.Vars
		if len(vars) == 0 {
			s.layoutEmpty(pp, r, icons.List, s.tr.T("dbg_vars_none"), emptyBtn{})
			return
		}
		top := min(d.top[tabVars], max(len(vars)-d.rows(), 0))
		d.top[tabVars] = top
		d.freshStop(tabVars, snap)
		d.clampSel(tabVars, len(vars))
		for i := 0; i < d.rows() && top+i < len(vars); i++ {
			pp.listRow(top+i, len(vars), image.Rect(0, i*d.rowH, r.Dx(), (i+1)*d.rowH), nil)
			s.drawBasicVarRow(pp, i, &vars[top+i])
		}
		return
	}
	if len(snap.CVars) > 0 {
		s.layoutCVars(pp, r, snap)
		return
	}
	// Machine code: the symbols around PC.
	if len(snap.Syms) == 0 {
		s.layoutEmpty(pp, r, icons.List, s.tr.T("dbg_vars_none"), emptyBtn{})
		return
	}
	fresh := snap.Stop != nil && snap.Stop.Seq != d.selSeq[tabVars]
	d.freshStop(tabVars, snap)
	if fresh {
		// A new stop shows the symbol PC is in, also in a short dock.
		for i, sym := range snap.Syms {
			if sym.Current && i >= d.rows() {
				d.top[tabVars] = i - d.rows()/2
			}
		}
	}
	top := min(max(d.top[tabVars], 0), max(len(snap.Syms)-d.rows(), 0))
	d.top[tabVars] = top
	d.clampSel(tabVars, len(snap.Syms))
	for i := 0; i < d.rows() && top+i < len(snap.Syms); i++ {
		sym := snap.Syms[top+i]
		addr := sym.Addr
		row := image.Rect(0, i*d.rowH, r.Dx(), (i+1)*d.rowH)
		pp.listRow(top+i, len(snap.Syms), row, func() { s.gotoDisasm(addr) })
		c := tok().Text
		off := ""
		if sym.Current {
			c = tok().Changed
		}
		if sym.Offset > 0 {
			off = fmt.Sprintf(" +%d", sym.Offset)
		}
		pp.cols(0, i, 0, fmt.Sprintf("$%04X", sym.Addr), tok().TextSecondary)
		pp.cols(0, i, 7, sym.Name+off, c)
		pp.zone(row, func() { s.gotoDisasm(addr) })
	}
}

// drawBasicVarRow draws a BASIC variable (name, kind, value) in a row.
func (s *state) drawBasicVarRow(pp *dockPainter, i int, v *basicvars.Var) {
	s.dockCell(pp, i, 0, 12, v.Label(), tok().Symbol)
	pp.cols(0, i, 13, fmt.Sprintf("%-8s", v.Kind.String()), tok().TextSecondary)
	txt := v.Text(false)
	c := tok().Text
	if v.Note != "" {
		txt, c = v.Note, tok().Error
	}
	pp.cols(0, i, 22, txt, c)
}

// layoutCVars shows the C variables with their values as the plugin's pane
// does (numbers for 1 and 2 bytes, bytes and text for more).
func (s *state) layoutCVars(pp *dockPainter, r image.Rectangle, snap *ide.Snapshot) {
	d := s.dbg
	rows := snap.CVars
	top := min(d.top[tabVars], max(len(rows)-d.rows(), 0))
	d.top[tabVars] = top
	d.freshStop(tabVars, snap)
	d.clampSel(tabVars, len(rows))
	for i := 0; i < d.rows() && top+i < len(rows); i++ {
		pp.listRow(top+i, len(rows), image.Rect(0, i*d.rowH, r.Dx(), (i+1)*d.rowH), nil)
		v := &rows[top+i]
		c := tok().Text
		if v.Local {
			c = tok().Accent
		}
		s.drawCVarRow(pp, i, v, c)
	}
}

// ---- breakpoints and watchpoints ----

func (s *state) layoutPoints(pp *dockPainter, r image.Rectangle, snap *ide.Snapshot) {
	d := s.dbg
	bps := s.ctl.Breakpoints.List()
	var watches []debugger.Point
	for _, p := range snap.Points {
		if p.Kind == debugger.PointWatch || p.Kind == debugger.PointBasicVar {
			watches = append(watches, p)
		}
	}
	var logs []string
	if dbg := s.ctl.Debug(); dbg != nil {
		logs = dbg.Logs()
	}
	total := len(bps) + len(watches)
	if len(logs) > 0 {
		total += 1 + len(logs)
	}
	top := min(d.top[tabPoints], max(total-d.rows(), 0))
	d.top[tabPoints] = top
	d.clampSel(tabPoints, total)
	n := 0
	// draw calls f for the rows in view; the row is the selectable one of the
	// list (act: Enter, Space; del: Delete).
	draw := func(act, del func(), f func(row int)) {
		if n >= top && n < top+d.rows() {
			row := n - top
			pp.listRowDel(n, total, image.Rect(0, row*d.rowH, r.Dx(), (row+1)*d.rowH), act, del)
			f(row)
		}
		n++
	}
	const (
		cLoc  = 4
		cCond = 27
		cSkip = 46
		cLog  = 54
		cDel  = 71
	)
	cell := func(row, col, w int, act func()) {
		x := col * d.cw
		pp.zone(image.Rect(x, row*d.rowH, x+w*d.cw, (row+1)*d.rowH), act)
	}
	// fit draws text in the w character cells at col of a row; a text that
	// does not fit ends in an ellipsis (by measured width) and shows in full
	// in a tooltip and for a screen reader.
	fit := func(row, col, w int, text string, c color.NRGBA) {
		pp.text(col*d.cw, row*d.rowH, w*d.cw, text, c)
		if len([]rune(text)) > w {
			cr := image.Rect(col*d.cw, row*d.rowH, (col+w)*d.cw, (row+1)*d.rowH).Add(pp.org)
			s.dockTip(pp, cr, d.mouse.In(cr), text)
			semOnly(pp.gtx, cr, sem{label: text})
		}
	}
	opt := func(v string) string {
		if v == "" {
			return "-"
		}
		return v
	}

	for _, bp := range bps {
		toggle := func() { s.updateBreakpoint(bp, func(b *ide.Breakpoint) { b.Disabled = !b.Disabled }) }
		remove := func() {
			s.ctl.Breakpoints.Remove(bp.File, bp.Line)
			s.ctl.BreakpointsChanged()
		}
		draw(toggle, remove, func(row int) {
			pp.check(row, 0, !bp.Disabled)
			cell(row, 0, 3, toggle)
			locC := tok().Text
			if !bp.Resolved {
				locC = tok().TextSecondary
			}
			if bp.Err != "" {
				locC = tok().Error
			}
			loc := fmt.Sprintf("%s:%d", bp.File, bp.Line)
			if a, ok := bp.Address(); ok {
				loc = fmt.Sprintf("$%04X", a)
			}
			if r := []rune(loc); len(r) > 22 {
				loc = "…" + string(r[len(r)-21:])
			}
			if bp.Unit != 0 {
				// A breakpoint in a drive's CPU: "[8]" in front.
				loc = "[" + strconv.Itoa(bp.Unit) + "]" + loc
				if len([]rune(loc)) > 22 {
					loc = string([]rune(loc)[:21]) + "…"
				}
			}
			fit(row, cLoc, cCond-cLoc-1, loc, locC)
			file, line := bp.File, bp.Line
			cell(row, cLoc, 22, func() {
				if file != "" {
					s.showSource(file, line)
				}
			})
			fit(row, cCond, cSkip-cCond-1, s.tr.T("dbg_lbl_cond")+" "+opt(bp.Condition), tok().Text)
			cell(row, cCond, 18, func() {
				s.askBreakpointText(bp, "dbg_prompt_cond", bp.Condition, func(b *ide.Breakpoint, t string) { b.Condition = t })
			})
			pp.cols(0, row, cSkip, s.tr.T("dbg_lbl_ignore")+" "+strconv.Itoa(bp.Ignore), tok().Text)
			cell(row, cSkip, 7, func() {
				s.askBreakpointText(bp, "dbg_prompt_ignore", strconv.Itoa(bp.Ignore), func(b *ide.Breakpoint, t string) {
					if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil && n >= 0 && n <= 0xFFFF {
						b.Ignore = n
					}
				})
			})
			logText := s.tr.T("dbg_lbl_log") + " " + opt(bp.Log)
			logC := tok().Text
			if bp.Err != "" {
				logText, logC = s.pointErrText(bp.Err), tok().Error
			}
			fit(row, cLog, cDel-cLog-1, logText, logC)
			cell(row, cLog, 16, func() {
				s.askBreakpointText(bp, "dbg_prompt_log", bp.Log, func(b *ide.Breakpoint, t string) { b.Log = t })
			})
			pp.cols(0, row, cDel, s.tr.T("dbg_btn_delete"), tok().TextSecondary)
			cell(row, cDel, 6, remove)
		})
	}
	for _, w := range watches {
		id, on := w.ID, w.Enabled
		toggle := func() {
			if dbg := s.ctl.Debug(); dbg != nil {
				dbg.SetPointEnabled(id, !on)
			}
		}
		remove := func() {
			if dbg := s.ctl.Debug(); dbg != nil {
				dbg.RemovePoint(id)
			}
		}
		draw(toggle, remove, func(row int) {
			pp.check(row, 0, w.Enabled)
			cell(row, 0, 3, toggle)
			rng := fmt.Sprintf("$%04X", w.Start)
			if w.End != w.Start {
				rng += fmt.Sprintf("-$%04X", w.End)
			}
			locText := accessText(w.Mode) + " " + rng
			if w.Kind == debugger.PointBasicVar {
				locText = "var " + w.Var
				if w.End >= w.Start && w.Start != 0 {
					locText += fmt.Sprintf(" $%04X", w.Start)
				}
			}
			fit(row, cLoc, cCond-cLoc-1, locText, tok().Text)
			fit(row, cCond, cSkip-cCond-1, s.tr.T("dbg_lbl_cond")+" "+opt(w.Condition), tok().Text)
			cond := w.Condition
			cell(row, cCond, 18, func() {
				s.dbg.ask(s.tr.T("dbg_prompt_cond"), cond, func(t string) {
					if dbg := s.ctl.Debug(); dbg != nil {
						dbg.SetWatchCondition(id, strings.TrimSpace(t))
					}
				})
			})
			pp.cols(0, row, cSkip, s.tr.T("dbg_lbl_ignore")+" "+strconv.Itoa(w.Ignore), tok().Text)
			ign := w.Ignore
			cell(row, cSkip, 7, func() {
				s.dbg.ask(s.tr.T("dbg_prompt_ignore"), strconv.Itoa(ign), func(t string) {
					if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil && n >= 0 && n <= 0xFFFF {
						if dbg := s.ctl.Debug(); dbg != nil {
							dbg.SetWatchIgnore(id, n)
						}
					}
				})
			})
			pp.cols(0, row, cLog, s.tr.TF("dbg_lbl_hits", map[string]any{"N": w.Hits}), tok().TextSecondary)
			pp.cols(0, row, cDel, s.tr.T("dbg_btn_delete"), tok().TextSecondary)
			cell(row, cDel, 6, remove)
		})
	}
	if len(logs) > 0 {
		draw(nil, nil, func(row int) { pp.cols(0, row, 0, s.tr.T("dbg_log_title"), tok().Accent) })
		for _, l := range logs {
			draw(nil, nil, func(row int) { pp.cols(0, row, 2, l, tok().Text) })
		}
	}
}

// pointsEmpty reports whether the Breakpoints panel has nothing to list:
// no breakpoints, no watchpoints in the last snapshot, no log lines.
func (s *state) pointsEmpty() bool {
	if s.ctl.Breakpoints.Len() > 0 {
		return false
	}
	if d := s.dbg; d != nil && d.have && d.watchpoints() > 0 {
		return false
	}
	if dbg := s.ctl.Debug(); dbg != nil && len(dbg.Logs()) > 0 {
		return false
	}
	return true
}

func accessText(m binmon.CPUOp) string {
	b := []byte("---")
	if m&binmon.OpLoad != 0 {
		b[0] = 'r'
	}
	if m&binmon.OpStore != 0 {
		b[1] = 'w'
	}
	if m&binmon.OpExec != 0 {
		b[2] = 'x'
	}
	return string(b)
}

// updateBreakpoint changes a breakpoint and tells the session.
func (s *state) updateBreakpoint(bp ide.Breakpoint, f func(*ide.Breakpoint)) {
	s.ctl.Breakpoints.Update(bp.File, bp.Line, f)
	s.ctl.BreakpointsChanged()
}

// askBreakpointText opens the prompt for one field of a breakpoint.
func (s *state) askBreakpointText(bp ide.Breakpoint, label, cur string, set func(*ide.Breakpoint, string)) {
	var text string
	switch label {
	case "dbg_prompt_cond":
		text = s.tr.T("dbg_prompt_cond")
	case "dbg_prompt_ignore":
		text = s.tr.T("dbg_prompt_ignore")
	default:
		text = s.tr.T("dbg_prompt_log")
	}
	s.dbg.ask(text, cur, func(t string) {
		t = strings.TrimSpace(t)
		// A condition or a log message that cannot work is reported, not set.
		var err error
		switch label {
		case "dbg_prompt_cond":
			t, err = binmon.ValidateCondition(t)
		case "dbg_prompt_log":
			err = debugger.ValidateLogTemplate(t)
		}
		if err != nil {
			s.dbg.note = s.tr.TF("status_bp_invalid", map[string]any{"Err": s.checkText(err)})
			return
		}
		s.dbg.note = ""
		s.updateBreakpoint(bp, func(b *ide.Breakpoint) { set(b, t) })
	})
}

func (s *state) askWatch() {
	s.dbg.ask(s.tr.T("dbg_prompt_watch"), "", func(t string) {
		dbg := s.ctl.Debug()
		if dbg == nil || strings.TrimSpace(t) == "" {
			return
		}
		if err := dbg.AddWatch(t); err != nil {
			s.dbg.note = s.tr.TF("dbg_err_value", map[string]any{"Text": s.errText(err)})
			return
		}
		s.dbg.note = ""
	})
}
