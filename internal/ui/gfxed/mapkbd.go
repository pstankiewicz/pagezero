package gfxed

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"

	"pagezero/internal/gfx"
	"pagezero/internal/theme"
)

// The map of a tile/map project from the keyboard. The map is a stop of the
// ring (Tab reaches it) and the keys act on it while it has the keyboard, or
// after a click on it:
//
//	arrows              move the map cursor by one cell; the view follows
//	Shift+arrows        move it by a screen
//	Home, End           the first and the last cell of the map
//	Space               press with the map tool at the cursor, as the left
//	                    button does; held, the arrows paint or stretch the
//	                    shape; released, the stroke ends (one undo step)
//	Delete, Backspace   put 0 in the cell (in the selected cells)
//	[ ]  , .            the previous and next tile, character (as always)
//	Escape              ends a stroke (a shape is dropped)
//
// The paint code is the one the mouse uses (mapPressAt, paintMap,
// mapReleaseAt).

// onMapStop says the ring is on the map.
func (e *Editor) onMapStop() bool {
	return e.ring >= 0 && e.ring < len(e.ringList) && e.ringList[e.ring].kind == cMapStop
}

// mapActive says the keys of the map are in force: the map was clicked last,
// or the ring is on it.
func (e *Editor) mapActive() bool {
	return e.Kind == KindTiles && e.tm != nil && (e.ring < 0 && e.tiles.mapFocus || e.onMapStop())
}

// mapCursor is the map cursor, kept on the map (tests).
func (e *Editor) mapCursor() image.Point {
	t := &e.tiles
	mw, mh := e.tm.MapSize()
	t.curX, t.curY = min(max(t.curX, 0), mw-1), min(max(t.curY, 0), mh-1)
	return image.Pt(t.curX, t.curY)
}

// MapCursor is the cell the map cursor of the keyboard is on.
func (e *Editor) MapCursor() image.Point {
	if e.tm == nil {
		return image.Point{}
	}
	return e.mapCursor()
}

// mapStatus is the text of the status bar for the map cursor.
func (e *Editor) mapStatus() string {
	if !e.mapActive() {
		return ""
	}
	p := e.mapCursor()
	return e.tr.TF("gfx_cursor_map", map[string]any{"X": p.X, "Y": p.Y})
}

// moveMapCursor moves the cursor by (dx, dy) cells (clamped to the map) and
// scrolls the view the least that shows it; a stroke made with Space
// follows.
func (e *Editor) moveMapCursor(dx, dy int) {
	t := &e.tiles
	old := e.mapCursor()
	t.curX += dx
	t.curY += dy
	p := e.mapCursor()
	if vw := max(t.viewW, 1); p.X < t.mapX {
		t.mapX = p.X
	} else if p.X >= t.mapX+vw {
		t.mapX = p.X - vw + 1
	}
	if vh := max(t.viewH, 1); p.Y < t.mapY {
		t.mapY = p.Y
	} else if p.Y >= t.mapY+vh {
		t.mapY = p.Y - vh + 1
	}
	t.clamp(e.tm)
	e.rev++
	if t.kbdPaint && p != old {
		e.mapDragTo(p.X, p.Y)
	}
}

// mapArrow does an arrow, Home or End of the map.
func (e *Editor) mapArrow(ke key.Event) {
	t := &e.tiles
	n := 1
	if ke.Modifiers.Contain(key.ModShift) {
		n = 0
	}
	sx, sy := n, n
	if n == 0 {
		sx, sy = max(t.viewW, 1), max(t.viewH, 1)
	}
	switch ke.Name {
	case key.NameLeftArrow:
		e.moveMapCursor(-sx, 0)
	case key.NameRightArrow:
		e.moveMapCursor(sx, 0)
	case key.NameUpArrow:
		e.moveMapCursor(0, -sy)
	case key.NameDownArrow:
		e.moveMapCursor(0, sy)
	case key.NameHome:
		t.curX, t.curY = 0, 0
		e.moveMapCursor(0, 0)
	case key.NameEnd:
		mw, mh := e.tm.MapSize()
		t.curX, t.curY = mw-1, mh-1
		e.moveMapCursor(0, 0)
	}
}

// mapPressAt starts what the map tool does at a cell: a stroke, a flood or a
// shape that is dragged.
func (e *Editor) mapPressAt(x, y int) {
	t := &e.tiles
	switch t.mapTool {
	case MapPaint:
		e.strokeStart(2)
		e.paintMap(x, y)
	case MapFlood:
		e.FloodMap(x, y)
	default:
		t.painting = 3
		t.dragA, t.dragB = image.Pt(x, y), image.Pt(x, y)
	}
}

// mapDragTo goes on with the stroke or the shape at a cell.
func (e *Editor) mapDragTo(x, y int) {
	t := &e.tiles
	switch t.painting {
	case 2:
		e.paintMap(x, y)
	case 3:
		t.dragB = image.Pt(x, y)
	}
}

// mapReleaseAt ends the stroke or the shape at a cell.
func (e *Editor) mapReleaseAt(x, y int) {
	t := &e.tiles
	switch t.painting {
	case 2:
		e.strokeStop()
	case 3:
		t.painting = 0
		t.dragB = image.Pt(x, y)
		r := dragRect(t.dragA, t.dragB)
		if t.mapTool == MapSelect {
			t.mapSel = &r
		} else {
			e.FillMapRect(r)
		}
	}
}

// mapSpaceDown is Space going down on the map.
func (e *Editor) mapSpaceDown() {
	t := &e.tiles
	if t.kbdPaint || t.painting != 0 {
		return // the key repeats
	}
	p := e.mapCursor()
	t.kbdPaint = true
	e.mapPressAt(p.X, p.Y)
	e.rev++
}

// mapSpaceUp is Space coming up: the stroke ends at the cursor.
func (e *Editor) mapSpaceUp() {
	t := &e.tiles
	if !t.kbdPaint {
		return
	}
	t.kbdPaint = false
	p := e.mapCursor()
	e.mapReleaseAt(p.X, p.Y)
	e.rev++
}

// ClearMapCells puts 0 in the cells of r (Max exclusive) as one undo step.
func (e *Editor) ClearMapCells(r image.Rectangle) {
	gen := e.tm.Gen(gfx.PartMap)
	e.assign(func() error { return e.tm.FillMap(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), 0) })
	e.noteMapCells(r, gen)
}

// mapDelete is Delete on the map: it clears the selected cells, or the cell
// of the cursor.
func (e *Editor) mapDelete() {
	t := &e.tiles
	if t.painting != 0 {
		return
	}
	if t.mapSel != nil {
		e.ClearMapCells(*t.mapSel)
		return
	}
	p := e.mapCursor()
	e.ClearMapCells(image.Rect(p.X, p.Y, p.X+1, p.Y+1))
}

// drawMapCursor draws the map cursor (two rings, as the pixel cursor has)
// and the focus ring of the map while the map has the keyboard.
func (e *Editor) drawMapCursor(gtx layout.Context, mr image.Rectangle, cell func(x, y int) image.Rectangle) {
	if !gtx.Focused(e) || !e.mapActive() {
		return
	}
	t := theme.Active()
	outline(gtx, mr, t.Focus, max(gtx.Dp(theme.FocusRing), 1))
	p := e.mapCursor()
	pr := cell(p.X, p.Y)
	if pr.Empty() {
		return
	}
	outer, inner := cursorColours(t)
	outline(gtx, pr.Inset(-2), outer, 1)
	outline(gtx, pr.Inset(-1), inner, 1)
}

// addMapStop makes the map a stop of the ring.
func (e *Editor) addMapStop(gtx layout.Context, mr image.Rectangle) {
	c := ctl{id: "tmapstop", kind: cMapStop}
	e.grp = grpMapStop
	e.scrollTo = nil
	e.ringAdd(gtx, mr, &c, max(gtx.Dp(2), 1))
}
