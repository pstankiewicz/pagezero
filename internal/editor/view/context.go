package view

import "image"

// The context menu. The editor draws no menu of its own: a right click, and
// the command that stands for the context menu key (Shift+F10), make it
// report a ContextMenuEvent, and the owner opens whatever menu it likes at
// that place.

// ContextMenuEvent asks the owner to open a context menu for the text at
// Offset. At is the point to open it at, in the editor's own coordinates
// (the point of the click, or the bottom left of the caret for the keyboard).
type ContextMenuEvent struct {
	Offset int
	At     image.Point
}

// inSelection reports whether offset lies inside a non-empty selection.
func (e *Editor) inSelection(offset int) bool {
	for _, c := range e.carets {
		if c.lo() != c.hi() && offset >= c.lo() && offset <= c.hi() {
			return true
		}
	}
	return false
}

// pressContext handles a secondary-button press in the text area: the caret
// goes to the click unless it is inside a selection, and the owner is asked
// for a menu.
func (e *Editor) pressContext(pt image.Point) {
	off := e.offsetAt(pt)
	if !e.inSelection(off) {
		e.box = nil
		e.carets = append(e.carets[:0], cursor{anchor: off, head: off, pref: -1, prim: true})
		e.primary = 0
	}
	e.events = append(e.events, ContextMenuEvent{Offset: off, At: pt})
}

// CaretPoint returns the bottom left corner of the primary caret in the
// editor's coordinates. ok is false when the caret is not on screen.
func (e *Editor) CaretPoint() (pt image.Point, ok bool) {
	off := e.CaretOffset()
	line, _ := e.Buf.LineOf(off)
	row := e.visIndex(line) - e.visIndex(e.top)
	if row < 0 || row >= e.visLines {
		return image.Point{}, false
	}
	x := e.gutterW + int(e.colX(e.displayCol(off)))
	return image.Pt(min(max(x, e.gutterW), max(e.size.X-1, 0)), (row+1)*e.lineH), true
}

// RequestContextMenu reports a ContextMenuEvent at the caret, as the context
// menu key does. It does nothing when the caret is not on screen.
func (e *Editor) RequestContextMenu() {
	if pt, ok := e.CaretPoint(); ok {
		e.events = append(e.events, ContextMenuEvent{Offset: e.CaretOffset(), At: pt})
	}
}
