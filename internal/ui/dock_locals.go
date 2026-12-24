package ui

import (
	"fmt"
	"image"
	"image/color"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/ui/icons"
)

// layoutLocals shows the locals and parameters of the function the program
// stopped in, read at every stop from the places the debug information gives.
func (s *state) layoutLocals(pp *dockPainter, r image.Rectangle, snap *ide.Snapshot) {
	d := s.dbg
	rows := snap.Locals
	if len(rows) == 0 {
		s.layoutEmpty(pp, r, icons.List, s.tr.T("dbg_locals_none"), emptyBtn{})
		return
	}
	top := min(d.top[tabLocals], max(len(rows)-d.rows(), 0))
	d.top[tabLocals] = top
	d.freshStop(tabLocals, snap)
	d.clampSel(tabLocals, len(rows))
	for i := 0; i < d.rows() && top+i < len(rows); i++ {
		pp.listRow(top+i, len(rows), image.Rect(0, i*d.rowH, r.Dx(), (i+1)*d.rowH), nil)
		s.drawCVarRow(pp, i, &rows[top+i], tok().Accent)
	}
}

// drawCVarRow draws a C variable (name, place, value) in a row of the dock.
func (s *state) drawCVarRow(pp *dockPainter, i int, v *ide.CVarRow, nameCol color.NRGBA) {
	signed, long := s.tr.T("dbg_value_signed"), s.tr.T("dbg_value_long")
	s.dockCell(pp, i, 0, 14, v.Name, nameCol)
	if v.Unavailable {
		text := s.tr.T("dbg_var_in_reg")
		if v.Gone {
			text = s.tr.T("dbg_var_gone")
		}
		pp.cols(0, i, 15, "  --", tok().TextSecondary)
		pp.cols(0, i, 22, text, tok().TextSecondary)
		return
	}
	where := fmt.Sprintf("$%04X", v.Addr)
	if v.Reg != "" {
		where = fmt.Sprintf("%6.6s", v.Reg) // registers or a constant, not an address
	}
	pp.cols(0, i, 15, where, tok().TextSecondary)
	pp.cols(0, i, 22, debugger.FormatValueWords(v.Data, signed, long), tok().Text)
}

// dockCell draws text in a cell of cols characters at column col of row: a
// text that does not fit ends in an ellipsis, and the tooltip and the
// accessible name have all of it.
func (s *state) dockCell(pp *dockPainter, row, col, cols int, text string, c color.NRGBA) {
	d := s.dbg
	x, y := col*d.cw, row*d.rowH
	pp.text(x, y, cols*d.cw, text, c)
	if len([]rune(text)) > cols {
		tr := image.Rect(x, y, x+cols*d.cw, y+d.rowH).Add(pp.org)
		s.dockTip(pp, tr, d.mouse.In(tr), text)
		semOnly(pp.gtx, tr, sem{label: text})
	}
}
