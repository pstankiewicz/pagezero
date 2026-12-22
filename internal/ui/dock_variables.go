package ui

import (
	"image"

	"pagezero/internal/ide"
)

// The All variables panel puts the three answers to "what is the value of
// X?" in one scrolling list: the Locals of the function the stop is in, the
// Variables of the program (C globals, BASIC variables) and the Watch
// expressions. Each section has a heading row; a section with nothing to show
// has none, except Watch, which always has one so the way to add an
// expression is visible. The three tabs of their own stay.

// varLine is one row of the umbrella: a heading or a variable.
type varLine struct {
	heading string
	draw    func(pp *dockPainter, r image.Rectangle, row int)
	act     func() // Enter on the row
	del     func() // Delete on the row
}

// variableLines lists the rows of the umbrella for a snapshot.
func (s *state) variableLines(snap *ide.Snapshot) []varLine {
	var out []varLine
	head := func(text string) { out = append(out, varLine{heading: text}) }
	section := func(w ide.Want, text string) bool {
		if msg, bad := snap.Errs[w]; bad {
			head(s.tr.TF("dbg_vars_section_error", map[string]any{"Name": text, "Err": msg}))
			return false
		}
		return true
	}
	if len(snap.Locals) > 0 || snap.Errs[ide.WantLocals] != "" {
		name := s.tr.T("dbg_tab_locals")
		if section(ide.WantLocals, name) {
			head(name)
			for i := range snap.Locals {
				v := &snap.Locals[i]
				out = append(out, varLine{draw: func(pp *dockPainter, _ image.Rectangle, row int) {
					s.drawCVarRow(pp, row, v, tok().Accent)
				}})
			}
		}
	}
	vname := s.tr.T("dbg_tab_vars")
	switch {
	case snap.Vars != nil && len(snap.Vars.Vars) > 0:
		head(vname)
		for i := range snap.Vars.Vars {
			v := &snap.Vars.Vars[i]
			out = append(out, varLine{draw: func(pp *dockPainter, _ image.Rectangle, row int) { s.drawBasicVarRow(pp, row, v) }})
		}
	case len(snap.CVars) > 0:
		head(vname)
		for i := range snap.CVars {
			v := &snap.CVars[i]
			out = append(out, varLine{draw: func(pp *dockPainter, _ image.Rectangle, row int) {
				c := tok().Text
				if v.Local {
					c = tok().Accent
				}
				s.drawCVarRow(pp, row, v, c)
			}})
		}
	case snap.Errs[ide.WantVars] != "":
		section(ide.WantVars, vname)
	}
	wname := s.tr.T("dbg_tab_watch")
	head(wname)
	list := s.ctl.Watches.List()
	if len(list) == 0 {
		out = append(out, varLine{heading: s.tr.T("dbg_watch_empty_short")})
	}
	for i, text := range list {
		var wr ide.WatchRow
		if i < len(snap.Watches) && snap.Watches[i].Expr == text {
			wr = snap.Watches[i]
		}
		idx, text := i, text
		out = append(out, varLine{draw: func(pp *dockPainter, r image.Rectangle, row int) {
			s.drawWatchRow(pp, r, row, idx, text, wr)
		}, act: func() { s.askWatchExpr(idx, text) }, del: func() { s.removeWatch(idx) }})
	}
	return out
}

// layoutVariables draws the umbrella panel.
func (s *state) layoutVariables(pp *dockPainter, r image.Rectangle, snap *ide.Snapshot) {
	d := s.dbg
	lines := s.variableLines(snap)
	top := min(d.top[tabVariables], max(len(lines)-d.rows(), 0))
	d.top[tabVariables] = top
	d.freshStop(tabVariables, snap)
	d.clampSel(tabVariables, len(lines))
	for i := 0; i < d.rows() && top+i < len(lines); i++ {
		l := lines[top+i]
		pp.listRowDel(top+i, len(lines), image.Rect(0, i*d.rowH, r.Dx(), (i+1)*d.rowH), l.act, l.del)
		if l.draw != nil {
			l.draw(pp, r, i)
			continue
		}
		pp.cols(0, i, 0, l.heading, tok().TextSecondary)
	}
}
