package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"pagezero/internal/theme"
)

// listChrome is what the list panels (bookmarks, local history, references
// and snippets) show of the keyboard focus: a focus edge on the header while
// the panel has the keys, and a dimmer selection while it has not. The last
// drawn state is kept for the tests.
type listChrome struct {
	focused bool
	sel     color.NRGBA // the colour the selected row was last drawn in
}

// begin reads the focus of tag, paints the focus edge along the top of the
// panel (size is the panel, in its own coordinates) and returns the colour
// for the selected row.
func (c *listChrome) begin(gtx layout.Context, tag any, size image.Point) color.NRGBA {
	t := tok()
	c.focused = gtx.Focused(tag)
	c.sel = listSelection(t, c.focused)
	if c.focused {
		h := min(gtx.Dp(theme.FocusRing), size.Y)
		paint.FillShape(gtx.Ops, t.Focus, clip.Rect{Max: image.Pt(size.X, h)}.Op())
	}
	return c.sel
}

// listSelection is the selection colour of a list that has the keyboard (the
// theme's own) or has not (the same colour half way to the editor's
// background, so the row still shows what is selected).
func listSelection(t *theme.Theme, focused bool) color.NRGBA {
	sel := t.Editor.Selection
	if focused {
		return sel
	}
	bg := t.Editor.Background
	mix := func(a, b uint8) uint8 { return uint8((uint16(a) + uint16(b)) / 2) }
	return color.NRGBA{R: mix(sel.R, bg.R), G: mix(sel.G, bg.G), B: mix(sel.B, bg.B), A: 255}
}

// listRowSem describes a row of a list panel: a button named by the row's
// text, selected for the current row (the same as a row of the project tree).
func listRowSem(label string, selected bool) sem {
	return sem{role: roleButton, label: label, selected: selected}
}
