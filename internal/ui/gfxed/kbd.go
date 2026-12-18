package gfxed

import (
	"image"
	"image/color"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"pagezero/internal/theme"
)

// Drawing from the keyboard. While the canvas has the keyboard (the ring is
// on the canvas) a pixel cursor shows where a key would draw:
//
//	arrows              move the cursor by one logical pixel
//	Shift+arrows        move it by one 8x8 cell
//	Home, End           first and last pixel of the row
//	PageUp, PageDown    first and last pixel of the column
//	Space               press at the cursor, as the left button does; released,
//	                    the stroke ends. The pencil clears a pixel that already
//	                    has the colour (a toggle). Arrows while Space is held
//	                    drag, so the pencil draws a line and the shape tools
//	                    stretch their shape. One Space stroke is one undo step.
//	Delete, Backspace   clear the pixel to the background (with a selection:
//	                    clear the selection, as before)
//
// The paint code is the one the mouse uses (pressAt, dragTo, release).

// cursorColours are the two rings of the pixel cursor: the theme's focus
// colour outside, and black or white (whichever contrasts with it) inside it.
// The rings sit outside the pixel, so the pixel's own colour stays visible.
func cursorColours(t *theme.Theme) (outer, inner color.NRGBA) {
	outer = t.Focus
	black, white := color.NRGBA{A: 0xff}, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	if theme.Contrast(outer, black) >= theme.Contrast(outer, white) {
		return outer, black
	}
	return outer, white
}

// cellSize is the size of a character cell in logical pixels of the canvas.
func (e *Editor) cellSize() (w, h int) {
	pw := max(e.canvas().PixelW(), 1)
	if e.Kind == KindScreen {
		return 8, 8
	}
	return max(8/pw, 1), 8
}

// clampCursor keeps the cursor on the canvas and returns it.
func (e *Editor) clampCursor() image.Point {
	cw, ch := e.canvas().Size()
	e.pc = image.Pt(min(max(e.pc.X, 0), max(cw-1, 0)), min(max(e.pc.Y, 0), max(ch-1, 0)))
	return e.pc
}

// CursorStatus is the text of the status bar for the pixel cursor: where it
// is. It is empty while the cursor is not shown.
func (e *Editor) CursorStatus() string {
	if e.Kind == KindTiles && e.mapActive() {
		return e.mapStatus()
	}
	if !e.pcShown {
		return ""
	}
	p := e.clampCursor()
	cw, chh := e.cellSize()
	if e.Kind == KindScreen {
		return e.tr.TF("gfx_cursor_char", map[string]any{"X": p.X, "Y": p.Y})
	}
	return e.tr.TF("gfx_cursor_at", map[string]any{"X": p.X, "Y": p.Y, "CX": p.X / cw, "CY": p.Y / chh})
}

// Cursor is the pixel cursor (tests).
func (e *Editor) Cursor() image.Point { return e.clampCursor() }

// canvasKeys says whether the arrow keys, Space and Delete are the canvas's:
// not while a control of the ring has the keys, and not in the map of a tile
// project that was clicked last (its arrows scroll the map).
func (e *Editor) canvasKeys() bool {
	if e.ring >= 0 {
		return false
	}
	return !(e.Kind == KindTiles && e.tiles.mapFocus)
}

// canvasKey does a key of the pixel cursor; it tells whether it used it.
func (e *Editor) canvasKey(gtx layout.Context, ke key.Event) bool {
	if !e.canvasKeys() {
		return false
	}
	cw, ch := e.canvas().Size()
	cx, cy := e.cellSize()
	step := 1
	if ke.Modifiers.Contain(key.ModShift) {
		step = 0
	}
	dx, dy := 0, 0
	to := e.clampCursor()
	switch ke.Name {
	case key.NameLeftArrow, key.NameRightArrow:
		dx = 1
		if step == 0 {
			dx = cx
		}
		if ke.Name == key.NameLeftArrow {
			dx = -dx
		}
	case key.NameUpArrow, key.NameDownArrow:
		dy = 1
		if step == 0 {
			dy = cy
		}
		if ke.Name == key.NameUpArrow {
			dy = -dy
		}
	case key.NameHome:
		to.X = 0
	case key.NameEnd:
		to.X = cw - 1
	case key.NamePageUp:
		to.Y = 0
	case key.NamePageDown:
		to.Y = ch - 1
	case key.NameSpace:
		e.kbdPress()
		gtx.Execute(op.InvalidateCmd{})
		return true
	case key.NameDeleteBackward, key.NameDeleteForward:
		if e.sel != nil || e.drawing {
			return false
		}
		e.clearPixel(e.clampCursor())
		gtx.Execute(op.InvalidateCmd{})
		return true
	default:
		return false
	}
	to.X += dx
	to.Y += dy
	e.moveCursor(to)
	gtx.Execute(op.InvalidateCmd{})
	return true
}

// moveCursor puts the cursor on p (kept on the canvas); with Space held the
// stroke follows it.
func (e *Editor) moveCursor(p image.Point) {
	old := e.pc
	e.pc = p
	e.clampCursor()
	e.pcReveal = true
	if e.kbdStroke && e.drawing && e.pc != old {
		e.dragTo(e.pc)
	}
}

// kbdPress is Space going down: the press of the left button at the cursor.
// The pencil takes the paper (the background) instead when the pixel has the
// colour already.
func (e *Editor) kbdPress() {
	if e.spaceDown || e.drawing {
		return // the key repeats
	}
	pt := e.clampCursor()
	e.spaceDown = true
	secondary := false
	if e.tool == ToolPencil && !e.previewOnly() {
		secondary = e.canvas().At(pt.X, pt.Y) == e.inkValue()
	}
	e.pressAt(pt, secondary)
	e.kbdStroke = e.drawing
}

// kbdRelease is Space coming up: the stroke or the shape ends at the cursor.
func (e *Editor) kbdRelease() {
	e.spaceDown = false
	if e.kbdStroke && e.drawing {
		e.release(e.clampCursor())
	}
	e.kbdStroke = false
}

// kbdCancel ends the stroke of the keyboard when the keys are lost (focus
// moves away, Escape): a pencil stroke is kept, a shape is dropped.
func (e *Editor) kbdCancel() {
	if e.kbdStroke && e.drawing {
		if e.tool == ToolPencil {
			e.release(e.clampCursor())
		} else {
			e.drawing = false
		}
	}
	e.spaceDown, e.kbdStroke = false, false
}

// cancelStroke is Escape in the middle of a stroke, made with the mouse or
// with Space: a pencil stroke is kept up to where it is (as one undo step), a
// shape or a selection being dragged is dropped. The release that follows
// does nothing, and Space held down does not start another stroke.
func (e *Editor) cancelStroke() {
	if e.drawing {
		if e.tool == ToolPencil {
			e.release(e.clampCursor())
		} else {
			e.drawing = false
		}
	}
	e.kbdStroke = false
	if t := &e.tiles; e.Kind == KindTiles {
		switch t.painting {
		case 1, 2:
			e.strokeStop()
		case 3:
			t.painting = 0
		}
		t.kbdPaint = false
	}
}

// clearPixel gives one pixel the background, as one undo step.
func (e *Editor) clearPixel(p image.Point) {
	e.conflict, e.msg = nil, ""
	if e.previewOnly() {
		e.msg = e.tr.T("gfx_fli_preview_only")
		return
	}
	e.button = 1
	e.canvas().Begin()
	e.depth0 = e.h.UndoDepth()
	e.pencil(p, p)
	e.canvas().End()
	if e.h.UndoDepth() != e.depth0 {
		e.commit()
	}
}

// revealCursor scrolls the view so that the cursor is in it.
func (e *Editor) revealCursor(r image.Rectangle, z, uw, uh int) {
	if !e.pcReveal {
		return
	}
	e.pcReveal = false
	p := e.clampCursor()
	cu, cv := uw*z, uh*z
	if x0 := p.X * cu; x0 < e.panX {
		e.panX = x0
	} else if x1 := (p.X + 1) * cu; x1 > e.panX+r.Dx() {
		e.panX = x1 - r.Dx()
	}
	if y0 := p.Y * cv; y0 < e.panY {
		e.panY = y0
	} else if y1 := (p.Y + 1) * cv; y1 > e.panY+r.Dy() {
		e.panY = y1 - r.Dy()
	}
}

// drawCursor draws the pixel cursor and the focus ring of the canvas when
// the canvas has the keyboard.
func (e *Editor) drawCursor(gtx layout.Context, r image.Rectangle, px, py func(int) int) {
	e.pcShown = false
	if !gtx.Focused(e) || e.ring >= 0 {
		return
	}
	e.pcShown = true
	t := theme.Active()
	outline(gtx, r, t.Focus, max(gtx.Dp(theme.FocusRing), 1))
	if e.Kind == KindTiles && e.tiles.mapFocus {
		return
	}
	p := e.clampCursor()
	pr := image.Rect(px(p.X), py(p.Y), px(p.X+1), py(p.Y+1))
	outer, inner := cursorColours(t)
	outline(gtx, pr.Inset(-2), outer, 1)
	outline(gtx, pr.Inset(-1), inner, 1)
}
