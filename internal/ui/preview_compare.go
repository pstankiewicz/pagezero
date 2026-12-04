package ui

import (
	"errors"
	"image"
	"image/color"
	"strconv"

	"gioui.org/layout"

	"pagezero/internal/editor/view"
	"pagezero/internal/preview"
	"pagezero/internal/syntax"
	"pagezero/internal/toolchain"
)

// Columns of the comparison table, in characters.
const (
	cmpNameW = 20
	cmpCellW = 25
)

// layoutCompare draws the table of the compilers in place of the listing:
// the function names down the side, one column per compiler with its size
// and cycles. The cycles count every instruction once, so they compare the
// compilers and are not a timing.
func (s *state) layoutCompare(gtx layout.Context, size image.Point, text func(x, y, w int, txt string, c color.NRGBA, mono bool)) {
	p := &s.prev
	st := view.DefaultStyle
	dim, plain, errc := st.GutterText, st.Kinds[syntax.Plain], st.Kinds[syntax.Error]
	pad := gtx.Dp(8)
	col := func(c int) int { return pad + c*p.cw }
	if !p.cmpHave {
		return
	}
	tab := p.cmpOut.Table
	// Header, second line: the compilers.
	text(col(0), p.rowH, (cmpNameW-1)*p.cw, s.tr.T("preview_cmp_function"), dim, true)
	for i, k := range tab.Kinds {
		name, c := string(k), plain
		if err := tab.Failed[k]; err != nil {
			c = errc
			switch {
			case errors.Is(err, preview.ErrNoTool):
				name += " (" + s.tr.T("preview_cmp_not_set_up") + ")"
			case errors.Is(err, toolchain.ErrTimeout):
				name += " (" + s.tr.T("preview_cmp_timeout") + ")"
			default:
				name += " (" + s.tr.T("preview_cmp_failed") + ")"
			}
		}
		text(col(cmpNameW+i*cmpCellW), p.rowH, (cmpCellW-1)*p.cw, name, c, true)
	}
	cell := func(c preview.Cell) string {
		if !c.Present {
			return "–"
		}
		cy := strconv.Itoa(c.MinCycles)
		if c.MaxCycles != c.MinCycles {
			cy += "–" + strconv.Itoa(c.MaxCycles)
		}
		return s.tr.TF("preview_cmp_cell", map[string]any{"Bytes": c.Bytes, "Cycles": cy})
	}
	n := len(tab.Rows) + 1 // and the total
	for k := 0; k < previewRows && p.top+k < n; k++ {
		i := p.top + k
		y := p.headerH + k*p.rowH
		var name string
		var cells []preview.Cell
		nc := plain
		if i < len(tab.Rows) {
			name, cells = tab.Rows[i].Name, tab.Rows[i].Cells
		} else {
			name, cells, nc = s.tr.T("preview_cmp_total"), tab.Totals, dim
		}
		text(col(0), y, (cmpNameW-1)*p.cw, name, nc, true)
		for j, c := range cells {
			text(col(cmpNameW+j*cmpCellW), y, (cmpCellW-1)*p.cw, cell(c), plain, true)
		}
	}
}
