package ui

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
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
	txt = printable(txt)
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
	txt = printable(txt)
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

// textPosSpy, when set (tests only), sees every text drawText draws with
// its position (in the transform of the caller).
var textPosSpy func(string, image.Point)

// textClipSpy (tests) is told of every text drawn into a width it does not
// fit, so Gio would cut it with an ellipsis.
var textClipSpy func(string)

// drawDialogTitle draws the title of a dialog: one size, bold, in the text
// colour, so every window of the app names itself the same way.
func (s *state) drawDialogTitle(gtx layout.Context, p image.Point, txt string, maxW int) {
	s.drawRunFont(gtx, p, txt, unit.Sp(14), tok().Text, maxW, font.Font{Typeface: s.th.Face, Weight: font.Bold})
}

// drawText draws one line of text with its top left at p, clipped to maxW
// pixels wide (the whole text when maxW <= 0). It returns the width drawn.
func (s *state) drawText(gtx layout.Context, p image.Point, txt string, size unit.Sp, c color.NRGBA, maxW int) int {
	txt = printable(txt)
	if txt == "" {
		return 0
	}
	if textPosSpy != nil {
		textPosSpy(txt, p)
	}
	if textSpy != nil {
		textSpy(txt)
	}
	if textClipSpy != nil && maxW > 0 && s.textW(gtx, txt, size) > maxW {
		textClipSpy(txt)
	}
	lb := material.Label(s.th, size, txt)
	lb.Color, lb.MaxLines = c, 1
	g := gtx
	g.Constraints.Min = image.Point{}
	// The label's area is the box it is laid out in (the semantic tree takes
	// its bounds from it): keep that box the size of the line, not 1<<20 wide.
	box := image.Pt(maxW, s.lineBox(gtx, size))
	if maxW <= 0 {
		box.X = s.textW(gtx, txt, size) + 2
	}
	g.Constraints.Max = box
	defer op.Offset(p).Push(gtx.Ops).Pop()
	var w int
	defer clip.Rect{Max: box}.Push(gtx.Ops).Pop()
	w = lb.Layout(g).Size.X
	return w
}

// textH is the line height of the shell text in pixels.
func (s *state) textH(gtx layout.Context, size unit.Sp) int {
	return gtx.Sp(size) + gtx.Sp(size)/3
}

// lineBox is the height of the box a line of text is laid out in: room for
// the line and for glyphs that reach past it.
func (s *state) lineBox(gtx layout.Context, size unit.Sp) int {
	return gtx.Sp(size)*3/2 + 2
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

// splitter is a draggable bar between two panes. It is also a keyboard
// control: with the focus, the arrows along the axis move it (Shift for a
// bigger step), and Escape during a mouse drag puts the size back.
type splitter struct {
	tag     hit
	press   float32
	active  bool
	focus   bool   // the bar has the keyboard
	noKeys  bool   // the owner has its own keys for the bar (the SID panel)
	cancel  bool   // Escape was pressed: the drag in progress is cancelled
	undo    func() // puts the size back to what it was when the drag started
	started bool   // the drag began this frame: the owner records the size
}

// splitKeyDp and splitKeyBigDp are the steps of the arrow keys.
const (
	splitKeyDp    = 8
	splitKeyBigDp = 32
)

// drag registers the bar's pointer area at r, draws its focus mark and
// returns the distance in pixels the bar should move along the axis (x when
// vertical, else y), and whether the drag ended (a key press is a move that
// ends at once). A drag Escape cancelled calls undo and ends with no move.
// The owner sets undo when started is true.
func (sp *splitter) drag(gtx layout.Context, r image.Rectangle, vertical bool, label string) (delta int, ended bool) {
	cur := pointer.CursorRowResize
	if vertical {
		cur = pointer.CursorColResize
	}
	sp.started = false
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
			sp.active, sp.press, sp.started = true, pos(pe.Position), true
		case pointer.Drag:
			if sp.active {
				delta = int(pos(pe.Position) - sp.press)
			}
		case pointer.Release:
			if sp.active {
				sp.active = false
				ended = true
			}
		case pointer.Cancel:
			// A system cancel (focus loss, a gesture) is not a decision:
			// the size goes back like after Escape.
			sp.cancel = sp.cancel || sp.active
		}
	}
	if sp.cancel {
		sp.cancel = false
		if sp.active {
			sp.active = false
			if sp.undo != nil {
				sp.undo()
			}
			return 0, true
		}
	}
	if !sp.noKeys {
		next, prev := key.NameDownArrow, key.NameUpArrow
		if vertical {
			next, prev = key.NameRightArrow, key.NameLeftArrow
		}
		fs := []event.Filter{
			key.FocusFilter{Target: &sp.tag},
			key.Filter{Focus: &sp.tag, Name: next, Optional: key.ModShift},
			key.Filter{Focus: &sp.tag, Name: prev, Optional: key.ModShift},
		}
		for {
			ev, ok := gtx.Event(fs...)
			if !ok {
				break
			}
			switch e := ev.(type) {
			case key.FocusEvent:
				sp.focus = e.Focus
			case key.Event:
				if e.State != key.Press || e.Name != next && e.Name != prev {
					break
				}
				step := gtx.Dp(splitKeyDp)
				if e.Modifiers.Contain(key.ModShift) {
					step = gtx.Dp(splitKeyBigDp)
				}
				if e.Name == prev {
					step = -step
				}
				delta += step
				ended = true
			}
		}
		if sp.focus {
			// The ring: a 60 dp stretch of the bar in the accent colour.
			long := gtx.Dp(60)
			if vertical {
				c := (r.Min.Y + r.Max.Y) / 2
				fill(gtx, image.Rect(r.Min.X, c-long/2, r.Max.X, c+long/2), tok().Focus)
			} else {
				c := (r.Min.X + r.Max.X) / 2
				fill(gtx, image.Rect(c-long/2, r.Min.Y, c+long/2, r.Max.Y), tok().Focus)
			}
		}
	}
	return delta, ended
}

// activeSplitter is the bar being dragged with the mouse, or nil.
func (s *state) activeSplitter() *splitter {
	if s.exp.bar.active {
		return &s.exp.bar
	}
	if s.dbg != nil && s.dbg.bar.active {
		return &s.dbg.bar
	}
	if s.sid.bar.active {
		return &s.sid.bar
	}
	if s.grid.hbar.active {
		return &s.grid.hbar
	}
	for i := range s.grid.vbar {
		if s.grid.vbar[i].active {
			return &s.grid.vbar[i]
		}
	}
	return nil
}

// shownTabWidth is how many spaces a tab in a line of source shown in a list
// (a result row, a hover) takes.
const shownTabWidth = 4

// printable makes a line of source fit for drawing in the shell font, which has
// no glyph for control characters: a tab becomes shownTabWidth spaces and any
// other control character one space. It is applied by every text draw and
// measure, so the lists that show source lines share it. A line without them
// is returned as it is.
func printable(txt string) string {
	i := 0
	for i < len(txt) && txt[i] >= ' ' && txt[i] != 0x7f {
		i++
	}
	if i == len(txt) {
		return txt
	}
	var b strings.Builder
	b.Grow(len(txt) + 8)
	b.WriteString(txt[:i])
	for _, r := range txt[i:] {
		switch {
		case r == '\t':
			b.WriteString(strings.Repeat(" ", shownTabWidth))
		case r < ' ' || r == 0x7f || r >= 0x80 && r < 0xa0:
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
