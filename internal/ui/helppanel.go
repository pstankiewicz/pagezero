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
	"pagezero/internal/langedit"
)

// The help panel is a panel under the editor, like the problems panel: it
// shows the documentation of what the caret is on (F1, or "Memory cell" of
// the context menu) as text in a monospace font, wrapped to its width. While
// it is hidden nothing is computed and nothing is drawn.

// helpRows is how many text rows the panel shows.
const helpRows = 12

// maxHelpLines bounds what the panel keeps.
const maxHelpLines = 400

type helpUI struct {
	visible  bool
	title    string
	md       string
	lines    []langedit.HoverLine
	lineCols int // the width, in columns, the lines were wrapped for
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
	h.example = ""
	h.encQuery = ""
	h.cell = 0
}

// toggleHelp shows or hides the panel. Shown without anything to say it
// tells how to ask for help.
func (s *state) toggleHelp() {
	h := &s.help
	if h.visible {
		h.visible = false
		s.focus = true
		return
	}
	if h.md == "" {
		h.title, h.md = s.tr.T("help_panel_title"), s.tr.T("help_panel_intro")
	}
	h.visible, h.lines = true, nil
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
	return []event.Filter{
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
	}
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
				if ev.Buttons == pointer.ButtonPrimary && ev.Position.Round().In(h.closeBox) {
					h.closeReq = true
				}
				if ev.Buttons == pointer.ButtonPrimary && h.example != "" && ev.Position.Round().In(h.insBox) {
					h.insReq = true
				}
				if ev.Buttons == pointer.ButtonPrimary && h.encQuery != "" && ev.Position.Round().In(h.encBox) {
					h.encReq = true
				}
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
	cols := max(h.colsIn(size.X-2*pad), 20)
	if h.lines == nil || h.lineCols != cols {
		h.lines = langedit.Hover{Markdown: h.md}.WrappedLines(cols, maxHelpLines)
		h.lineCols = cols
	}
	h.top = min(max(h.top, 0), max(len(h.lines)-helpRows, 0))

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, tok().Base, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, tok().Chrome, clip.Rect{Max: image.Pt(size.X, headH)}.Op())
	panelSem(s.tr.T("a11y_panel_help"), s.tr.T("a11y_panel")).add(gtx.Ops)
	event.Op(gtx.Ops, h)

	text := func(x, y, w int, txt string, bold bool, c color.NRGBA) {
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
	closeW := gtx.Dp(28)
	insW := 0
	if h.example != "" {
		lbl := s.tr.T("help_insert_example")
		insW = (len([]rune(lbl)) + 2) * h.cw
		h.insBox = image.Rect(size.X-closeW-insW, 0, size.X-closeW, headH)
		paint.FillShape(gtx.Ops, tok().Selection, clip.Rect{Min: h.insBox.Min, Max: h.insBox.Max}.Op())
		text(h.insBox.Min.X+h.cw, 0, insW, lbl, false, tok().Accent)
	} else {
		h.insBox = image.Rectangle{}
	}
	encW := 0
	if h.encQuery != "" {
		lbl := s.tr.T("help_open_encyclopedia")
		encW = (len([]rune(lbl)) + 2) * h.cw
		h.encBox = image.Rect(size.X-closeW-insW-encW, 0, size.X-closeW-insW, headH)
		paint.FillShape(gtx.Ops, tok().Hover, clip.Rect{Min: h.encBox.Min, Max: h.encBox.Max}.Op())
		text(h.encBox.Min.X+h.cw, 0, encW, lbl, false, tok().Accent)
	} else {
		h.encBox = image.Rectangle{}
	}
	text(pad, 0, size.X-closeW-pad-insW-encW, h.title, true, tok().Text)
	h.closeBox = image.Rect(size.X-closeW, 0, size.X, headH)
	text(size.X-closeW+gtx.Dp(6), 0, closeW, "x", false, tok().TextSecondary)
	for i := 0; i < helpRows && h.top+i < len(h.lines); i++ {
		l := h.lines[h.top+i]
		c := tok().Text
		if len(l.Text) > 0 && l.Text[0] == '>' {
			c = tok().Accent
		}
		text(pad, headH+i*h.rowH, size.X-2*pad, l.Text, l.Bold, c)
	}
	if len(h.lines) > helpRows {
		// A thin scroll mark at the right edge.
		track := size.Y - headH
		bar := max(track*helpRows/len(h.lines), gtx.Dp(8))
		y := headH + (track-bar)*h.top/max(len(h.lines)-helpRows, 1)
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
		s.focus = true
		gtx.Execute(op.InvalidateCmd{})
	}
}
