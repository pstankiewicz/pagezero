package ui

import (
	"fmt"
	"image"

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
	top := min(d.top[tabLocals], max(len(rows)-dockRows, 0))
	d.top[tabLocals] = top
	signed, long := s.tr.T("dbg_value_signed"), s.tr.T("dbg_value_long")
	for i := 0; i < dockRows && top+i < len(rows); i++ {
		v := &rows[top+i]
		pp.cols(0, i, 0, fmt.Sprintf("%-14.14s", v.Name), tok().Accent)
		if v.Unavailable {
			text := s.tr.T("dbg_var_in_reg")
			if v.Gone {
				text = s.tr.T("dbg_var_gone")
			}
			pp.cols(0, i, 15, "  --", tok().TextSecondary)
			pp.cols(0, i, 22, text, tok().TextSecondary)
			continue
		}
		where := fmt.Sprintf("$%04X", v.Addr)
		if v.Reg != "" {
			where = fmt.Sprintf("%6.6s", v.Reg)
		}
		pp.cols(0, i, 15, where, tok().TextSecondary)
		pp.cols(0, i, 22, debugger.FormatValueWords(v.Data, signed, long), tok().Text)
	}
}
