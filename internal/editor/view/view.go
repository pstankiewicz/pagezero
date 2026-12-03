// Package view is the Gio widget of the PageZero code editor.
//
// It draws only the visible lines, on a fixed monospace grid, and never
// animates: the caret does not blink, so an idle editor draws no frames.
package view

import (
	"image"
	"image/color"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/math/fixed"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/syntax"
)

// MonoFont is the font of the editor.
var MonoFont = font.Font{Typeface: "Go Mono"}

// MonoFaces returns the font faces the editor needs in the shaper.
func MonoFaces() []font.FontFace {
	faces, err := opentype.ParseCollection(gomono.TTF)
	if err != nil {
		panic(err) // the font is embedded; this cannot fail at run time
	}
	return faces
}

// Style holds the colours of the editor.
type Style struct {
	Background, Gutter, GutterText, CurrentLine, Selection, Caret color.NRGBA
	// Breakpoint is the colour of breakpoint marks, Exec of the line the
	// debugger stopped on.
	Breakpoint, Exec color.NRGBA
	Kinds            [syntax.NumKinds]color.NRGBA
}

// DefaultStyle is a dark theme.
var DefaultStyle = func() Style {
	s := Style{
		Background:  rgb(0x1d1f26),
		Gutter:      rgb(0x1a1c22),
		GutterText:  rgb(0x5c6370),
		CurrentLine: rgb(0x252830),
		Selection:   rgb(0x3a4a6b),
		Caret:       rgb(0xe5c07b),
		Breakpoint:  rgb(0xe06c75),
		Exec:        rgb(0x3b4a2e),
	}
	s.Kinds = [syntax.NumKinds]color.NRGBA{
		syntax.Plain:       rgb(0xc8ccd4),
		syntax.Keyword:     rgb(0xc678dd),
		syntax.Opcode:      rgb(0x61afef),
		syntax.Directive:   rgb(0xd19a66),
		syntax.Label:       rgb(0xe5c07b),
		syntax.Number:      rgb(0xd19a66),
		syntax.String:      rgb(0x98c379),
		syntax.ControlCode: rgb(0x56b6c2),
		syntax.Comment:     rgb(0x6a737d),
		syntax.Operator:    rgb(0xabb2bf),
		syntax.LineNumber:  rgb(0x7f848e),
		syntax.Data:        rgb(0xb5cea8),
		syntax.Error:       rgb(0xe06c75),
	}
	return s
}()

func rgb(c uint32) color.NRGBA {
	return color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 0xff}
}

// Editor is the state of one editor view on a buffer.
type Editor struct {
	Buf      *buffer.Buffer
	HL       *syntax.Highlighter // nil for plain text
	Shaper   *text.Shaper
	Style    Style
	TextSize unit.Sp
	TabWidth int

	// Marks, when set, adds a column to the gutter for breakpoint marks and
	// says what to draw for a 0-based line. A click in the column is
	// reported as a GutterClick event.
	Marks func(line int) Mark
	// Exec is the 1-based line the debugger stopped on; 0 for none.
	Exec int

	caret, anchor int // byte offsets; the selection is between them
	prefCol       int // display column kept by up/down moves, -1 for none
	top, left     int // first visible line and display column
	scrollAcc     int // pixels of scrolling not yet turned into lines

	// Set by the last layout.
	lineH, gutterW, markW, visLines, visCols int
	advance                                  fixed.Int26_6
	metricsFor                               unit.Metric
	size                                     image.Point
	focused, dragging                        bool
	reveal                                   bool // scroll to the caret at the next layout

	events []any

	// Scratch buffers reused every frame.
	line   []byte
	disp   []byte
	dispOf []int
	colOf  []int
	toks   []syntax.Token
}

// New returns an editor for buf. hl may be nil.
func New(buf *buffer.Buffer, hl *syntax.Highlighter, shaper *text.Shaper) *Editor {
	return &Editor{
		Buf: buf, HL: hl, Shaper: shaper,
		Style: DefaultStyle, TextSize: 14, TabWidth: 8, prefCol: -1,
	}
}

// Caret returns the caret position as line and byte column.
func (e *Editor) Caret() (line, col int) { return e.Buf.LineOf(e.caret) }

// CaretOffset returns the caret position as a byte offset.
func (e *Editor) CaretOffset() int { return e.caret }

// SetCaret moves the caret to offset and clears the selection.
func (e *Editor) SetCaret(offset int) {
	e.caret = min(max(offset, 0), e.Buf.Len())
	e.anchor = e.caret
	e.prefCol = -1
	e.ensureVisible()
	// Before the first layout the size is unknown: scroll then.
	e.reveal = e.visLines <= 0
}

// Selection returns the selected range, start <= end.
func (e *Editor) Selection() (start, end int) {
	return min(e.caret, e.anchor), max(e.caret, e.anchor)
}

// metrics measures the font once per change of scale.
func (e *Editor) metrics(gtx layout.Context) {
	if e.advance != 0 && gtx.Metric == e.metricsFor {
		return
	}
	e.metricsFor = gtx.Metric
	e.lineH = gtx.Sp(e.TextSize * 1.45)
	e.Shaper.LayoutString(text.Parameters{
		Font:     MonoFont,
		PxPerEm:  fixed.I(gtx.Sp(e.TextSize)),
		MaxWidth: 1 << 20,
		MaxLines: 1,
	}, "M")
	if g, ok := e.Shaper.NextGlyph(); ok {
		e.advance = g.Advance
	}
	if e.advance <= 0 {
		e.advance = fixed.I(gtx.Sp(e.TextSize) * 6 / 10)
	}
}

// colX returns the x position of a display column, relative to the text
// area, as a float so long runs stay on the grid.
func (e *Editor) colX(col int) float32 {
	return float32(col-e.left) * float32(e.advance) / 64
}

// layoutLine turns line into display text: tabs become spaces, bytes that
// are not valid UTF-8 become U+FFFD and control bytes become a middle dot.
// It fills dispOf (byte offset in line → byte offset in disp) and colOf
// (byte offset in line → display column), both of length len(line)+1.
func (e *Editor) layoutLine(line []byte) {
	e.disp, e.dispOf, e.colOf = e.disp[:0], e.dispOf[:0], e.colOf[:0]
	col := 0
	for i := 0; i < len(line); {
		r, n := utf8.DecodeRune(line[i:])
		for k := 0; k < n; k++ {
			e.dispOf = append(e.dispOf, len(e.disp))
			e.colOf = append(e.colOf, col)
		}
		switch {
		case r == '\t':
			w := e.TabWidth - col%e.TabWidth
			for k := 0; k < w; k++ {
				e.disp = append(e.disp, ' ')
			}
			col += w
		case r == utf8.RuneError && n == 1:
			e.disp = utf8.AppendRune(e.disp, utf8.RuneError)
			col++
		case r < 0x20 || r == 0x7f:
			e.disp = utf8.AppendRune(e.disp, '·')
			col++
		default:
			e.disp = append(e.disp, line[i:i+n]...)
			col++
		}
		i += n
	}
	e.dispOf = append(e.dispOf, len(e.disp))
	e.colOf = append(e.colOf, col)
}

// offsetAtCol returns the byte offset in line closest to display column
// col. layoutLine must have run for the line.
func (e *Editor) offsetAtCol(col int) int {
	best := 0
	for i, c := range e.colOf {
		if i > 0 && e.colOf[i-1] == c {
			continue // inside a multi-byte rune
		}
		if c > col {
			break
		}
		best = i
	}
	return best
}

// lineCol returns the display column of offset.
func (e *Editor) displayCol(offset int) int {
	line, col := e.Buf.LineOf(offset)
	e.line = e.Buf.Line(line, e.line[:0])
	e.layoutLine(e.line)
	return e.colOf[min(col, len(e.colOf)-1)]
}

// ensureVisible scrolls so the caret is on screen.
func (e *Editor) ensureVisible() {
	if e.visLines <= 0 {
		return
	}
	line, _ := e.Buf.LineOf(e.caret)
	if line < e.top {
		e.top = line
	}
	if line >= e.top+e.visLines {
		e.top = line - e.visLines + 1
	}
	col := e.displayCol(e.caret)
	if col < e.left {
		e.left = max(col-4, 0)
	}
	if e.visCols > 8 && col >= e.left+e.visCols-1 {
		e.left = col - e.visCols + 8
	}
}

func (e *Editor) clampTop() {
	e.top = min(max(e.top, 0), max(e.Buf.Lines()-1, 0))
}

// Layout handles input and draws the editor in the given constraints.
func (e *Editor) Layout(gtx layout.Context) layout.Dimensions {
	e.metrics(gtx)
	e.size = gtx.Constraints.Max
	digits := len(itoa(e.Buf.Lines()))
	e.markW = 0
	if e.Marks != nil {
		e.markW = e.lineH
	}
	e.gutterW = e.markW + (digits+2)*int(e.advance)/64 + gtx.Dp(8)
	e.visLines = max(e.size.Y/e.lineH, 1)
	e.visCols = max((e.size.X-e.gutterW)*64/int(e.advance), 1)

	if e.reveal {
		e.reveal = false
		e.ensureVisible()
	}
	e.update(gtx)
	e.clampTop()

	defer clip.Rect{Max: e.size}.Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, e.Style.Background, clip.Rect{Max: e.size}.Op())
	// Input area: the whole widget.
	e.registerInput(gtx)

	var mats [syntax.NumKinds]op.CallOp
	for k := range mats {
		mats[k] = material(gtx, e.Style.Kinds[k])
	}
	gutterMat := material(gtx, e.Style.GutterText)
	paint.FillShape(gtx.Ops, e.Style.Gutter, clip.Rect{Max: image.Pt(e.gutterW, e.size.Y)}.Op())

	caretLine, _ := e.Buf.LineOf(e.caret)
	selStart, selEnd := e.Selection()
	lines := e.Buf.Lines()
	label := widget.Label{MaxLines: 1}
	tgtx := gtx
	tgtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, e.lineH)}

	for i := 0; i <= e.visLines && e.top+i < lines; i++ {
		ln := e.top + i
		y := i * e.lineH
		start := e.Buf.LineStart(ln)
		e.line = e.Buf.Line(ln, e.line[:0])
		end := start + len(e.line)
		e.layoutLine(e.line)

		// Current line and selection backgrounds.
		textRect := func(c0, c1 int) clip.Rect {
			x0 := e.gutterW + int(e.colX(c0))
			x1 := e.gutterW + int(e.colX(c1))
			return clip.Rect{Min: image.Pt(max(x0, e.gutterW), y), Max: image.Pt(max(x1, e.gutterW), y+e.lineH)}
		}
		if ln+1 == e.Exec {
			paint.FillShape(gtx.Ops, e.Style.Exec, clip.Rect{Min: image.Pt(e.markW, y), Max: image.Pt(e.size.X, y+e.lineH)}.Op())
		}
		if e.Marks != nil {
			e.drawMark(gtx, e.Marks(ln), ln+1 == e.Exec, y)
		}
		if ln == caretLine && selStart == selEnd && ln+1 != e.Exec {
			paint.FillShape(gtx.Ops, e.Style.CurrentLine, clip.Rect{Min: image.Pt(e.gutterW, y), Max: image.Pt(e.size.X, y+e.lineH)}.Op())
		}
		if selStart < selEnd && selStart <= end && selEnd >= start {
			a := max(selStart, start) - start
			b := min(selEnd, end) - start
			c1 := e.colOf[b]
			if selEnd > end {
				c1++ // the newline is selected too
			}
			paint.FillShape(gtx.Ops, e.Style.Selection, textRect(e.colOf[a], c1).Op())
		}

		// Line number.
		num := itoa(ln + 1)
		nx := e.gutterW - gtx.Dp(8) - len(num)*int(e.advance)/64 - int(e.advance)/64
		e.drawText(tgtx, label, num, float32(nx), y, gutterMat)

		// Text, token by token.
		tclip := clip.Rect{Min: image.Pt(e.gutterW, y), Max: image.Pt(e.size.X, y+e.lineH)}.Push(gtx.Ops)
		e.toks = e.toks[:0]
		if e.HL != nil {
			e.toks = e.HL.Line(e.Buf, ln, e.toks)
		}
		pos := 0
		draw := func(s, t int, k syntax.Kind) {
			if s >= t || e.colOf[t] <= e.left || e.colOf[s] > e.left+e.visCols+1 {
				return
			}
			x := float32(e.gutterW) + e.colX(e.colOf[s])
			e.drawText(tgtx, label, string(e.disp[e.dispOf[s]:e.dispOf[t]]), x, y, mats[k])
		}
		for _, t := range e.toks {
			if t.Start < pos || t.End > len(e.line) {
				continue // defensive: a lexer bug must not crash the editor
			}
			draw(pos, t.Start, syntax.Plain)
			draw(t.Start, t.End, t.Kind)
			pos = t.End
		}
		draw(pos, len(e.line), syntax.Plain)

		// Caret.
		if ln == caretLine && e.focused {
			_, col := e.Buf.LineOf(e.caret)
			x := e.gutterW + int(e.colX(e.colOf[min(col, len(e.colOf)-1)]))
			if x >= e.gutterW {
				w := max(gtx.Dp(2), 1)
				paint.FillShape(gtx.Ops, e.Style.Caret, clip.Rect{Min: image.Pt(x, y), Max: image.Pt(x+w, y+e.lineH)}.Op())
			}
		}
		tclip.Pop()
	}
	return layout.Dimensions{Size: e.size}
}

func (e *Editor) drawText(gtx layout.Context, l widget.Label, s string, x float32, y int, mat op.CallOp) {
	// Center the text vertically in the line.
	dy := (e.lineH - gtx.Sp(e.TextSize)*13/10) / 2
	t := op.Affine(f32.AffineId().Offset(f32.Pt(x, float32(y+dy)))).Push(gtx.Ops)
	l.Layout(gtx, e.Shaper, MonoFont, e.TextSize, s, mat)
	t.Pop()
}

func material(gtx layout.Context, c color.NRGBA) op.CallOp {
	m := op.Record(gtx.Ops)
	paint.ColorOp{Color: c}.Add(gtx.Ops)
	return m.Stop()
}

// itoa formats a non-negative int without allocation-heavy fmt.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
