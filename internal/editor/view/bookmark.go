package view

import (
	"image"

	"gioui.org/layout"

	"pagezero/internal/ui/icons"
)

// inBookmarkCol says whether x (in the editor's coordinates) is in the
// bookmark column of the gutter.
func (e *Editor) inBookmarkCol(x int) bool {
	left := e.markW + e.bulbW
	return e.Bookmark != nil && x >= left && x < left+e.bmW
}

// drawBookmark paints the bookmark icon of a line in the bookmark column, at
// pixel row y.
func (e *Editor) drawBookmark(gtx layout.Context, y int) {
	w := e.bmW
	if w < 6 {
		return
	}
	size := min(w, e.lineH) - 2*max(w/8, 1)
	if size < 6 {
		return
	}
	x := e.markW + e.bulbW + (w-size)/2
	r := image.Rect(x, y+(e.lineH-size)/2, x+size, y+(e.lineH-size)/2+size)
	icons.DrawStroke(gtx.Ops, icons.Bookmark, r, e.Style.Bookmark, max(float32(size)/12, 1))
}
