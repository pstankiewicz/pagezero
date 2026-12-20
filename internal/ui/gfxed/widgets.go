package gfxed

import (
	"image"
	"image/color"
	"pagezero/internal/theme"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

// Colours of the editor chrome.
// The chrome follows the active theme (package theme); the marks drawn
// over the C64 pixels keep their own colours, which read on any picture.
func colPanel() color.NRGBA  { return theme.Active().Raised }
func colButton() color.NRGBA { return theme.Active().Hover }
func colOn() color.NRGBA     { return theme.Active().AccentFill }
func colText() color.NRGBA   { return theme.Active().Text }
func colDim() color.NRGBA    { return theme.Active().TextSecondary }
func colBase() color.NRGBA   { return theme.Active().Base }
func colSunken() color.NRGBA { return theme.Active().Chrome }
func colBorder() color.NRGBA { return theme.Active().Border }

var (
	colGrid    = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x30}
	colCell    = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x70}
	colSelect  = color.NRGBA{R: 0xff, G: 0xff, B: 0x00, A: 0xff}
	colFrame   = color.NRGBA{R: 0x40, G: 0xe0, B: 0xff, A: 0xff}
	colConfl   = color.NRGBA{R: 0xff, G: 0x20, B: 0x20, A: 0x90}
	colConflLn = color.NRGBA{R: 0xff, G: 0x30, B: 0x30, A: 0xff}
	colRaster  = color.NRGBA{R: 0x40, G: 0xd0, B: 0xff, A: 0x90}
	colPreview = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x60}
)

// hit is the identity of a clickable or draggable area.
type hit struct{ _ byte }

// area registers a pointer area of the given size at the current offset and
// returns the pointer events it got since the last frame. Positions are
// relative to the area.
func (e *Editor) area(gtx layout.Context, id string, size image.Point, scroll bool) []pointer.Event {
	h := e.hits[id]
	if h == nil {
		h = new(hit)
		e.hits[id] = h
	}
	f := pointer.Filter{Target: h, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Move | pointer.Enter | pointer.Leave | pointer.Cancel}
	if scroll {
		f.Kinds |= pointer.Scroll
		f.ScrollY = pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}
		f.ScrollX = pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}
	}
	var out []pointer.Event
	for {
		ev, ok := gtx.Event(f)
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok {
			out = append(out, pe)
		}
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	e.addSem(gtx.Ops, id)
	event.Op(gtx.Ops, h)
	return out
}

func fill(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	if r.Empty() {
		return
	}
	paint.FillShape(gtx.Ops, c, clip.Rect(r).Op())
}

func outline(gtx layout.Context, r image.Rectangle, c color.NRGBA, w int) {
	fill(gtx, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+w), c)
	fill(gtx, image.Rect(r.Min.X, r.Max.Y-w, r.Max.X, r.Max.Y), c)
	fill(gtx, image.Rect(r.Min.X, r.Min.Y, r.Min.X+w, r.Max.Y), c)
	fill(gtx, image.Rect(r.Max.X-w, r.Min.Y, r.Max.X, r.Max.Y), c)
}

// text draws a single line of text with its top left corner at p.
func text(gtx layout.Context, th *material.Theme, s string, p image.Point, c color.NRGBA, size float32) {
	textW(gtx, th, s, p, c, size, 0)
}

// textSpy, when set (tests only), sees every text drawn.
var textSpy func(string)

// textW is text that is cut at maxW pixels (0: no limit), so it cannot run
// under the next panel.
func textW(gtx layout.Context, th *material.Theme, s string, p image.Point, c color.NRGBA, size float32, maxW int) {
	if textSpy != nil {
		textSpy(s)
	}
	defer op.Offset(p).Push(gtx.Ops).Pop()
	l := material.Label(th, unit.Sp(size), s)
	l.Color = c
	l.MaxLines = 1
	g := gtx
	g.Constraints.Min = image.Point{}
	if maxW > 0 {
		g.Constraints.Max.X = min(g.Constraints.Max.X, maxW)
	}
	l.Layout(g)
}

// affine scales the image space of a drawing by (sx, sy) and moves it to p.
func affine(p image.Point, sx, sy float32) op.TransformOp {
	return op.Affine(f32.Affine2D{}.Scale(f32.Pt(0, 0), f32.Pt(sx, sy)).Offset(f32.Pt(float32(p.X), float32(p.Y))))
}

// drawImage draws an image op at p, scaled by (sx, sy) with nearest
// neighbour.
func drawImage(gtx layout.Context, io paint.ImageOp, p image.Point, sx, sy float32) {
	defer affine(p, sx, sy).Push(gtx.Ops).Pop()
	sz := io.Size()
	defer clip.Rect{Max: sz}.Push(gtx.Ops).Pop()
	io.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

// itemPoint returns a point inside the button with the id, as drawn in the
// last frame.
func (e *Editor) itemPoint(id string) (image.Point, bool) {
	r, ok := e.rects[id]
	if !ok {
		return image.Point{}, false
	}
	return r.Min.Add(r.Size().Div(2)), true
}
