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
	"gioui.org/unit"
	"gioui.org/widget/material"

	"pagezero/internal/editor/view"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// The help panel is a panel under the editor, like the problems panel: it
// shows the documentation of what the caret is on (F1, or "Memory cell" of
// the context menu) as prose in the UI's font, wrapped to its width, with
// tables of bits and code in monospace. While it is hidden nothing is
// computed and nothing is drawn.

// helpRows is how many text rows the panel shows.
const helpRows = 12

// maxHelpLines bounds what the panel keeps.
const maxHelpLines = 400

type helpUI struct {
	visible bool
	// follow says the panel shows the word at the caret (F1) and changes with
	// it; fOd, fOff and fVer are where the caret and the text were when it was
	// last looked up.
	follow   bool
	fOd      *openDoc
	fOff     int
	fVer     uint64
	title    string
	md       string
	lines    []encRow
	lineW    int     // the width, in pixels, the lines were wrapped for
	linePx   float32 // and the scale
	top      int
	closeReq bool
	focusReq bool

	rowH, cw int
	rowW     int // width of measureCols characters
	metric   unit.Metric
	closeBox image.Rectangle
	insBox   image.Rectangle
	insReq   bool
	example  string // paste-ready text of the page shown, "" when it has none
	// encQuery, when not empty, is what the Encyclopedia button searches
	// for: the page shown has related entries.
	encQuery string
	encBox   image.Rectangle
	encReq   bool
	// ring makes the two buttons stops of the keyboard: Tab walks them while
	// the panel has the keys, Enter and Space press the one that has it.
	ring                     dlgRing
	insHit, encHit, closeHit hit
	// cell is the address of the memory cell the panel documents, plus one
	// (0: the panel shows something else).
	cell int
}

// cellAddr is the address of the memory cell the visible panel documents.
func (h *helpUI) cellAddr() (addr int, ok bool) {
	if !h.visible || h.cell == 0 {
		return 0, false
	}
	return h.cell - 1, true
}

// showHelp opens the panel with a title and a text in the markdown subset of
// the hovers. It keeps the keyboard where it is.
func (s *state) showHelp(title, md string) {
	h := &s.help
	h.visible, h.title, h.md, h.lines, h.top = true, title, md, nil, 0
	h.follow = false
	h.example = ""
	h.encQuery = ""
	h.cell = 0
	s.touch()
}

// toggleHelp shows or hides the panel. Shown without anything to say it
// tells how to ask for help.
func (s *state) toggleHelp() {
	h := &s.help
	defer s.touch()
	if h.visible {
		h.visible = false
		s.focus = true
		return
	}
	if h.md == "" {
		h.title, h.md = s.tr.T("help_panel_title"), s.tutKeys(s.tr.T("help_panel_intro"))
	}
	h.visible, h.lines, h.follow = true, nil, false
	h.focusReq = true
}

func (h *helpUI) measure(gtx layout.Context, th *material.Theme) {
	if h.cw != 0 && h.metric == gtx.Metric {
		return
	}
	h.metric = gtx.Metric
	h.rowH = gtx.Dp(18)
	lb := material.Label(th, shellTextSp, strings.Repeat("M", measureCols))
	lb.Font = view.MonoFont
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	m := op.Record(gtx.Ops)
	dims := lb.Layout(g)
	m.Stop()
	h.cw = max((dims.Size.X+measureCols/2)/measureCols, 1)
	h.rowW = max(dims.Size.X, 1)
}

// measureCols is how many characters the width of the font is measured on:
// a single cell is rounded to whole pixels, which makes a long line overrun
// its panel.
const measureCols = 100

// colsIn is how many characters fit in w pixels.
func (h *helpUI) colsIn(w int) int {
	if h.rowW == 0 {
		return w / max(h.cw, 1)
	}
	return w * measureCols / h.rowW
}

func (h *helpUI) filters() []event.Filter {
	var rf []event.Filter
	if h.ring.n > 0 {
		rf = h.ring.filters(h)
	}
	return append(rf, []event.Filter{
		key.FocusFilter{Target: h},
		pointer.Filter{Target: h, Kinds: pointer.Press | pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
		key.Filter{Focus: h, Name: key.NameUpArrow},
		key.Filter{Focus: h, Name: key.NameDownArrow},
		key.Filter{Focus: h, Name: key.NamePageUp},
		key.Filter{Focus: h, Name: key.NamePageDown},
		key.Filter{Focus: h, Name: key.NameHome},
		key.Filter{Focus: h, Name: key.NameEnd},
		key.Filter{Focus: h, Name: key.NameEscape},
	}...)
}

func (h *helpUI) update(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(h.filters()...)
		if !ok {
			return
		}
		switch ev := ev.(type) {
		case key.Event:
			if ev.State != key.Press {
				continue
			}
			if ev.Name == key.NameTab && gtx.Focused(h) && h.ring.n > 0 {
				// Coming from the text of the panel, Tab goes to the first
				// button, Shift+Tab to the last.
				h.ring.cur = 0
				if !ev.Modifiers.Contain(key.ModShift) {
					h.ring.cur = h.ring.n - 1
				}
			}
			if h.ring.n > 0 && h.ring.handle(gtx, ev) {
				continue
			}
			switch ev.Name {
			case key.NameUpArrow:
				h.top--
			case key.NameDownArrow:
				h.top++
			case key.NamePageUp:
				h.top -= helpRows - 1
			case key.NamePageDown:
				h.top += helpRows - 1
			case key.NameHome:
				h.top = 0
			case key.NameEnd:
				h.top = len(h.lines)
			case key.NameEscape:
				h.closeReq = true
			}
		case pointer.Event:
			switch ev.Kind {
			case pointer.Press:
				gtx.Execute(key.FocusCmd{Tag: h})
			case pointer.Scroll:
				switch {
				case ev.Scroll.Y > 0:
					h.top += 3
				case ev.Scroll.Y < 0:
					h.top -= 3
				}
			}
		}
	}
}

// layoutHelp draws the panel.
func (s *state) layoutHelp(gtx layout.Context) layout.Dimensions {
	h := &s.help
	h.measure(gtx, s.th)
	if h.focusReq {
		h.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: h})
	}
	h.update(gtx)
	headH := h.rowH + gtx.Dp(2)
	size := image.Pt(gtx.Constraints.Max.X, headH+helpRows*h.rowH)
	pad := gtx.Dp(8)
	lineH := gtx.Dp(proseLineDp)
	rows := max((size.Y-headH-pad/2)/lineH, 1)
	tw := max(size.X-2*pad-gtx.Dp(4), gtx.Dp(120))
	if h.lines == nil || h.lineW != tw || h.linePx != gtx.Metric.PxPerSp {
		h.lines = s.mdRows(gtx, h.md, tw, maxHelpLines)
		h.lineW, h.linePx = tw, gtx.Metric.PxPerSp
	}
	h.top = min(max(h.top, 0), max(len(h.lines)-rows, 0))

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, tok().Base, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, tok().Chrome, clip.Rect{Max: image.Pt(size.X, headH)}.Op())
	panelSem(s.tr.T("a11y_panel_help"), s.tr.T("a11y_panel")).add(gtx.Ops)
	event.Op(gtx.Ops, h)

	text := func(x, y, w int, txt string, bold bool, c color.NRGBA) {
		lb := material.Label(s.th, proseSp, txt)
		lb.Color, lb.MaxLines = c, 1
		lb.Font = font.Font{Typeface: s.th.Face}
		if bold {
			lb.Font.Weight = font.Bold
		}
		g := gtx
		g.Constraints = layout.Exact(image.Pt(max(w, 1), h.rowH))
		defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(x), float32(y)))).Push(gtx.Ops).Pop()
		lb.Layout(g)
	}
	closeW := gtx.Dp(28)
	insW, encW := 0, 0
	h.insBox, h.encBox = image.Rectangle{}, image.Rectangle{}
	insLbl, encLbl := s.tr.T("help_insert_example"), s.tr.T("help_open_encyclopedia")
	if h.example != "" {
		insW = (len([]rune(insLbl)) + 2) * h.cw
	}
	if h.encQuery != "" {
		encW = (len([]rune(encLbl)) + 2) * h.cw
	}
	// The stops are drawn left to right, so Tab walks them in reading order.
	if h.encQuery != "" {
		h.encBox = image.Rect(size.X-closeW-insW-encW, 0, size.X-closeW-insW, headH)
		if s.ringBtn(gtx, &h.ring, &h.encHit, h.encBox.Inset(gtx.Dp(2)), btnSpec{label: encLbl, size: kit.Small, textSp: shellTextSp, noTip: true}) {
			h.encReq = true
		}
	}
	if h.example != "" {
		h.insBox = image.Rect(size.X-closeW-insW, 0, size.X-closeW, headH)
		if s.ringBtn(gtx, &h.ring, &h.insHit, h.insBox.Inset(gtx.Dp(2)), btnSpec{label: insLbl, variant: kit.Primary, size: kit.Small, textSp: shellTextSp, noTip: true}) {
			h.insReq = true
		}
	}
	// The close button is the last stop of the ring, with a tooltip and a name.
	h.closeBox = image.Rect(size.X-closeW, 0, size.X, headH)
	if s.ringBtn(gtx, &h.ring, &h.closeHit, h.closeBox.Inset(gtx.Dp(2)), btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("btn_close")}) {
		h.closeReq = true
	}
	h.ring.end(gtx)
	text(pad, 0, size.X-closeW-pad-insW-encW, h.title, true, tok().Text)
	for i := 0; i < rows && h.top+i < len(h.lines); i++ {
		s.drawProseRow(gtx, pad, headH+pad/4+i*lineH, tw, lineH, h.lines[h.top+i], tok().Text)
	}
	if len(h.lines) > rows {
		// A thin scroll mark at the right edge.
		track := size.Y - headH
		bar := max(track*rows/len(h.lines), gtx.Dp(8))
		y := headH + (track-bar)*h.top/max(len(h.lines)-rows, 1)
		paint.FillShape(gtx.Ops, tok().TextSecondary, clip.Rect{Min: image.Pt(size.X-gtx.Dp(3), y), Max: image.Pt(size.X, y+bar)}.Op())
	}
	return layout.Dimensions{Size: size}
}

// drawMono draws one line of the monospace text of the panels at (x, y),
// clipped to w pixels.
func (h *helpUI) drawMono(gtx layout.Context, s *state, x, y, w int, txt string, bold bool, c color.NRGBA) {
	lb := material.Label(s.th, shellTextSp, txt)
	lb.Color, lb.MaxLines = c, 1
	lb.Font = view.MonoFont
	if bold {
		lb.Font.Weight = font.Bold
	}
	g := gtx
	g.Constraints = layout.Exact(image.Pt(max(w, 1), h.rowH))
	defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(x), float32(y)))).Push(gtx.Ops).Pop()
	lb.Layout(g)
}

// afterHelp handles what the panel reported while it was laid out.
func (s *state) afterHelp(gtx layout.Context) {
	if s.help.insReq {
		s.help.insReq = false
		s.insertHelpExample()
		s.help.showExample()
		gtx.Execute(op.InvalidateCmd{})
	}
	if s.help.encReq {
		s.help.encReq = false
		s.openEncyclopedia(s.help.encQuery)
		gtx.Execute(op.InvalidateCmd{})
	}
	if s.help.closeReq {
		s.help.closeReq = false
		s.help.visible = false
		s.touch()
		s.focus = true
		gtx.Execute(op.InvalidateCmd{})
	}
}

// showExample scrolls the panel to the example of the page, so what was
// inserted is in view.
func (h *helpUI) showExample() {
	for i, r := range h.lines {
		if r.kind == encCode {
			h.top = max(i-1, 0)
			return
		}
	}
}
