package gfxed

import (
	"image"
	"image/color"
	"pagezero/internal/theme"
	"pagezero/internal/ui/kit"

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
	defer op.Offset(p).Push(gtx.Ops).Pop()
	l := material.Label(th, unit.Sp(size), s)
	l.Color = c
	l.MaxLines = 1
	g := gtx
	g.Constraints.Min = image.Point{}
	l.Layout(g)
}

// item is one button of a row.
type item struct {
	id     string
	label  string
	on     bool
	w      int // width in dp; 0 for the width of the label
	act    func()
	swatch int // 1+C64 colour for a colour swatch button, 0 for a text button
	ring   int // 0 none, 1 ink, 2 paper
	right  func()
}

// itemWidth is the width of a text button in pixels.
func itemWidth(gtx layout.Context, it item) int {
	if it.w > 0 {
		return gtx.Dp(unit.Dp(it.w))
	}
	return gtx.Dp(unit.Dp(len([]rune(it.label))*7 + 14))
}

// row lays buttons out from x at y; it returns the x after the last one.
func (e *Editor) row(gtx layout.Context, th *material.Theme, x, y, h int, items []item) int {
	gap := gtx.Dp(3)
	for _, it := range items {
		w := itemWidth(gtx, it)
		r := image.Rect(x, y, x+w, y+h)
		if r.Max.X > gtx.Constraints.Max.X {
			break
		}
		e.drawItem(gtx, th, r, it)
		x += w + gap
	}
	return x
}

func (e *Editor) drawItem(gtx layout.Context, th *material.Theme, r image.Rectangle, it item) {
	if e.rects == nil {
		e.rects = map[string]image.Rectangle{}
	}
	e.rects[it.id] = r
	st := op.Offset(r.Min).Push(gtx.Ops)
	evs := e.area(gtx, it.id, r.Size(), false)
	st.Pop()
	if e.btnHover == nil {
		e.btnHover = map[string]bool{}
	}
	for _, ev := range evs {
		switch ev.Kind {
		case pointer.Enter, pointer.Move:
			e.btnHover[it.id] = true
		case pointer.Leave, pointer.Cancel:
			delete(e.btnHover, it.id)
		}
		if ev.Kind != pointer.Press {
			continue
		}
		switch {
		case ev.Buttons.Contain(pointer.ButtonSecondary) && it.right != nil:
			it.right()
			gtx.Execute(op.InvalidateCmd{})
		case it.act != nil:
			it.act()
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	if it.swatch > 0 {
		fill(gtx, r, e.rgb(it.swatch-1))
		switch it.ring {
		case 1:
			outline(gtx, r, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, 2)
			outline(gtx, r.Inset(2), color.NRGBA{A: 255}, 1)
		case 2:
			outline(gtx, r, color.NRGBA{R: 200, G: 200, B: 200, A: 255}, 1)
		}
		return
	}
	l := kit.Look{Variant: kit.Secondary, Size: kit.Small, On: it.on, Hover: e.btnHover[it.id]}
	if it.on {
		l.Variant = kit.Toggle
	}
	fg := kit.PaintButton(gtx.Ops, gtx, r, l)
	text(gtx, th, it.label, image.Pt(r.Min.X+gtx.Dp(6), r.Min.Y+(r.Dy()-gtx.Dp(14))/2), fg, 12)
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
