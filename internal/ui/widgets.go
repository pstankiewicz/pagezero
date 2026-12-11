package ui

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"golang.org/x/image/math/fixed"

	"pagezero/internal/editor/view"
)

// The drawing helpers of the IDE shell. Everything is drawn by hand with
// pixel rectangles (like the debugger dock), so the shell looks the same on
// every OS and costs nothing while idle.

// hit is the tag of a pointer area.
type hit struct{ _ byte }

var (
	colHover   = color.NRGBA{R: 0x2c, G: 0x31, B: 0x3b, A: 0xff}
	colPopup   = color.NRGBA{R: 0x21, G: 0x25, B: 0x2b, A: 0xff}
	colBorder  = color.NRGBA{R: 0x3a, G: 0x3f, B: 0x4b, A: 0xff}
	colScrim   = color.NRGBA{A: 0x70}
	colTabIdle = color.NRGBA{R: 0x23, G: 0x27, B: 0x2e, A: 0xff}
	colFocus   = color.NRGBA{R: 0x61, G: 0xaf, B: 0xef, A: 0xff}
	colAccentB = color.NRGBA{R: 0x3d, G: 0x6a, B: 0xb8, A: 0xff}
)

// area registers a pointer area at r (window coordinates of the current
// transform) for the tag and returns the events of the kinds asked for.
// Positions are relative to r.Min. Call it where the area is to be drawn:
// later areas are on top.
func area(gtx layout.Context, tag *hit, r image.Rectangle, kinds pointer.Kind, cursor pointer.Cursor) []pointer.Event {
	return areaScroll(gtx, tag, r, kinds, cursor, false)
}

// areaX is area that also takes horizontal scrolling. Use it only where the
// area scrolls sideways itself: an area that takes it would swallow the
// swipe from a horizontally scrolling view behind it.
func areaX(gtx layout.Context, tag *hit, r image.Rectangle, kinds pointer.Kind, cursor pointer.Cursor) []pointer.Event {
	return areaScroll(gtx, tag, r, kinds, cursor, true)
}

func areaScroll(gtx layout.Context, tag *hit, r image.Rectangle, kinds pointer.Kind, cursor pointer.Cursor, horiz bool) []pointer.Event {
	evs := areaEvents(gtx, tag, kinds, horiz)
	areaOp(gtx, tag, r, cursor)
	return evs
}

// areaEvents returns the events of the kinds asked for that an area got
// since the last frame, without registering the area: a widget that must
// see the events of all its parts before it draws any of them calls it for
// each part, then areaOp. The positions are relative to the area's r.Min in
// the frame that registered it.
func areaEvents(gtx layout.Context, tag *hit, kinds pointer.Kind, horiz bool) []pointer.Event {
	var evs []pointer.Event
	f := pointer.Filter{Target: tag, Kinds: kinds, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}}
	if horiz {
		f.ScrollX = pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}
	}
	for {
		ev, ok := gtx.Event(f)
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok {
			evs = append(evs, pe)
		}
	}
	return evs
}

// areaOp registers the pointer area of a tag at r; see areaEvents.
func areaOp(gtx layout.Context, tag *hit, r image.Rectangle, cursor pointer.Cursor) {
	areaOpS(gtx, tag, r, cursor, sem{})
}

// fill paints a rectangle.
func fill(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.Rect(r).Op())
}

// outline paints a 1 px frame inside r.
func outline(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	fill(gtx, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), c)
	fill(gtx, image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), c)
	fill(gtx, image.Rect(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y), c)
	fill(gtx, image.Rect(r.Max.X-1, r.Min.Y, r.Max.X, r.Max.Y), c)
}

// btnLook is how a button of the shell is drawn. paintButton is the one
// place that turns it into colours, so the buttons of the toolbars and
// panels can be restyled together.
type btnLook int

const (
	btnNormal  btnLook = iota // a button that can be pressed
	btnOff                    // a button that cannot be pressed now
	btnPrimary                // the main action, or a toggle that is on
)

// buttonColors are the background, text and frame colours of a button.
func buttonColors(look btnLook, hover bool) (bg, fg, frame color.NRGBA) {
	switch look {
	case btnOff:
		return color.NRGBA{}, colDim, colHover
	case btnPrimary:
		bg, fg, frame = colAccentB, colText, colAccentB
	default:
		bg, fg, frame = colHover, colText, colBorder
	}
	if hover {
		frame = colFocus
	}
	return bg, fg, frame
}

// paintButton draws the box of a button at r (current transform) and
// returns the colour of its text and icon.
func paintButton(gtx layout.Context, r image.Rectangle, look btnLook, hover bool) color.NRGBA {
	bg, fg, frame := buttonColors(look, hover)
	if bg.A != 0 {
		fill(gtx, r, bg)
	}
	outline(gtx, r, frame)
	return fg
}

// textKey identifies a measured text.
type textKey struct {
	s    string
	size unit.Sp
	ppsp float32
	mono bool
}

// textW measures a text on one line, in pixels. Results are cached: a menu
// bar and a tree measure the same strings every frame.
func (s *state) textW(gtx layout.Context, txt string, size unit.Sp) int {
	k := textKey{txt, size, gtx.Metric.PxPerSp, false}
	if w, ok := s.wcache[k]; ok {
		return w
	}
	if s.wcache == nil || len(s.wcache) > 4000 {
		s.wcache = map[textKey]int{}
	}
	w := measureLine(gtx, s.th, txt, size)
	s.wcache[k] = w
	return w
}

// monoW measures a text on one line in the editor's monospaced font, in
// pixels (the dock's font). Its glyphs are not exactly a whole number of
// pixels wide, so a long text is wider than its length times the dock's
// character width.
func (s *state) monoW(gtx layout.Context, txt string, size unit.Sp) int {
	k := textKey{txt, size, gtx.Metric.PxPerSp, true}
	if w, ok := s.wcache[k]; ok {
		return w
	}
	if s.wcache == nil || len(s.wcache) > 4000 {
		s.wcache = map[textKey]int{}
	}
	w := measureLineFont(gtx, s.th, view.MonoFont, txt, size)
	s.wcache[k] = w
	return w
}

// measureLine returns the width material.Label gives txt on one line
// (MaxLines 1, no width limit): the logical bounds of its glyphs. It only
// shapes the text; laying out a label would also build the outline of every
// glyph, which measuring does not need.
func measureLine(gtx layout.Context, th *material.Theme, txt string, size unit.Sp) int {
	return measureLineFont(gtx, th, font.Font{Typeface: th.Face}, txt, size)
}

// measureLineFont is measureLine in the font f.
func measureLineFont(gtx layout.Context, th *material.Theme, f font.Font, txt string, size unit.Sp) int {
	sh := th.Shaper
	sh.LayoutString(text.Parameters{
		Font:     f,
		PxPerEm:  fixed.I(gtx.Sp(size)),
		MaxLines: 1,
		MaxWidth: 1 << 20,
		Locale:   gtx.Locale,
	}, txt)
	first, lines := true, 0
	minX, maxX := 0, 0
	for g, ok := sh.NextGlyph(); ok; g, ok = sh.NextGlyph() {
		// As widget.Label: the first line only, up to its paragraph end.
		if g.Flags&text.FlagLineBreak != 0 {
			lines++
		}
		l, r := g.X.Floor(), (g.X + g.Advance).Ceil()
		if first {
			first, minX, maxX = false, l, r
		} else {
			minX, maxX = min(minX, l), max(maxX, r)
		}
		if lines == 1 && g.Flags&text.FlagParagraphBreak != 0 {
			break
		}
	}
	return min(max(maxX-minX, 0), 1<<20)
}

// textSpy, when set (tests only), sees every text the window draws through
// drawText and the dock and SID painters.
var textSpy func(string)

// drawText draws one line of text with its top left at p, clipped to maxW
// pixels wide (the whole text when maxW <= 0). It returns the width drawn.
func (s *state) drawText(gtx layout.Context, p image.Point, txt string, size unit.Sp, c color.NRGBA, maxW int) int {
	if txt == "" {
		return 0
	}
	if textSpy != nil {
		textSpy(txt)
	}
	lb := material.Label(s.th, size, txt)
	lb.Color, lb.MaxLines = c, 1
	g := gtx
	g.Constraints.Min = image.Point{}
	if maxW > 0 {
		g.Constraints.Max = image.Pt(maxW, 1<<16)
	} else {
		g.Constraints.Max = image.Pt(1<<20, 1<<16)
	}
	defer op.Offset(p).Push(gtx.Ops).Pop()
	var w int
	if maxW > 0 {
		defer clip.Rect{Max: image.Pt(maxW, 1<<16)}.Push(gtx.Ops).Pop()
	}
	w = lb.Layout(g).Size.X
	return w
}

// textH is the line height of the shell text in pixels.
func (s *state) textH(gtx layout.Context, size unit.Sp) int {
	return gtx.Sp(size) + gtx.Sp(size)/3
}

// vcenter returns the y that centres a line of text in a row of height h.
func (s *state) vcenter(gtx layout.Context, size unit.Sp, h int) int {
	return max((h-s.textH(gtx, size))/2, 0)
}

// chevron draws a small triangle in the box r: pointing right, or down when
// open.
func chevron(gtx layout.Context, r image.Rectangle, open bool, c color.NRGBA) {
	cx, cy := float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2)
	u := float32(r.Dx()) / 4
	var p clip.Path
	p.Begin(gtx.Ops)
	if open {
		p.MoveTo(f32.Pt(cx-u, cy-u/2))
		p.LineTo(f32.Pt(cx+u, cy-u/2))
		p.LineTo(f32.Pt(cx, cy+u))
	} else {
		p.MoveTo(f32.Pt(cx-u/2, cy-u))
		p.LineTo(f32.Pt(cx+u, cy))
		p.LineTo(f32.Pt(cx-u/2, cy+u))
	}
	p.Close()
	paint.FillShape(gtx.Ops, c, clip.Outline{Path: p.End()}.Op())
}

// splitter is a draggable bar between two panes.
type splitter struct {
	tag    hit
	press  float32
	active bool
}

// drag draws nothing: it registers the bar's pointer area at r and returns
// the distance in pixels the bar should move along the axis (x when
// vertical, else y), and whether the drag ended.
func (sp *splitter) drag(gtx layout.Context, r image.Rectangle, vertical bool, label string) (delta int, ended bool) {
	cur := pointer.CursorRowResize
	if vertical {
		cur = pointer.CursorColResize
	}
	evs := areaS(gtx, &sp.tag, r, pointer.Press|pointer.Drag|pointer.Release|pointer.Cancel, cur, btnSem(label))
	pos := func(p f32.Point) float32 {
		if vertical {
			return p.X
		}
		return p.Y
	}
	for _, pe := range evs {
		switch pe.Kind {
		case pointer.Press:
			sp.active, sp.press = true, pos(pe.Position)
		case pointer.Drag:
			if sp.active {
				delta = int(pos(pe.Position) - sp.press)
			}
		case pointer.Release, pointer.Cancel:
			if sp.active {
				sp.active = false
				ended = true
			}
		}
	}
	return delta, ended
}
