// Package view is the Gio widget of the PageZero code editor.
//
// It draws only the visible lines, on a fixed monospace grid, and never
// animates: the caret does not blink, so an idle editor draws no frames.
package view

import (
	"image"
	"image/color"
	"runtime"
	"sort"
	"time"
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

	"pagezero/internal/c64/pettext"
	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/fold"
	"pagezero/internal/editor/vim"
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
	// ChangeAdded, ChangeModified and ChangeDeleted are the colours of the
	// change markers of the gutter.
	ChangeAdded, ChangeModified, ChangeDeleted color.NRGBA
	// HeatCold and HeatHot are the ends of the colour scale of the profiler's
	// heat map.
	HeatCold, HeatHot color.NRGBA
	// FindMatch is the background of the matches of find (see SetFind); it is
	// translucent, so the selection and the current line show through.
	FindMatch color.NRGBA
	// Bulb is the colour of the lightbulb of a line with quick fixes.
	Bulb  color.NRGBA
	Kinds [syntax.NumKinds]color.NRGBA
}

// DefaultStyle is a dark theme.
var DefaultStyle = func() Style {
	s := Style{
		Background:     rgb(0x1d1f26),
		Gutter:         rgb(0x1a1c22),
		GutterText:     rgb(0x5c6370),
		CurrentLine:    rgb(0x252830),
		Selection:      rgb(0x3a4a6b),
		Caret:          rgb(0xe5c07b),
		Bulb:           rgb(0xf2c94c),
		Breakpoint:     rgb(0xe06c75),
		Exec:           rgb(0x3b4a2e),
		ChangeAdded:    rgb(0x98c379),
		ChangeModified: rgb(0x61afef),
		ChangeDeleted:  rgb(0xe06c75),
		HeatCold:       rgb(0xe5c07b),
		HeatHot:        rgb(0xe06c75),
		FindMatch:      color.NRGBA{R: 0xe5, G: 0xc0, B: 0x7b, A: 0x55},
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
	// SemanticLabel is the accessible name of the text area (the file's
	// name); the owner sets it.
	SemanticLabel string

	// CtrlClickMenu makes Ctrl+click a right click, as on macOS, where Gio
	// reports it as a primary press with Ctrl held. On by default there.
	CtrlClickMenu bool

	// PixelFont draws the text with the built-in C64-style font (see
	// SetPixelFont). Petscii says which strings show PETSCII escapes and
	// letters as C64 characters (see SetPetscii).
	PixelFont bool
	Petscii   pettext.Options
	// PetsciiLang says how strings of the file carry PETSCII, PetsciiDialect
	// is the assembler of an assembly file and PetsciiKeys the C64 keyboard
	// mode (see SetPetscii and SetPetsciiKeys).
	PetsciiLang    pettext.Mode
	PetsciiDialect string
	PetsciiKeys    bool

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
	// Band is a 1-based line lit by the owner (the line a row of the 6502
	// panel under the pointer came from); 0 for none.
	Band int
	// Info, when set, adds the info columns to the gutter (address, cycles
	// and bytes of assembler lines) and says what they show for a 0-based
	// line. It runs for the visible lines on every frame, so it must be
	// cheap and must not block.
	Info func(line int) InfoCell
	// Change, when set, says what to draw in the change column of the gutter
	// (a bar at the left edge, and triangles for deleted lines) for a
	// 0-based line. It runs for the visible lines on every frame, so it must
	// be cheap and must not block.
	Change func(line int) ChangeMark
	// Heat, when set, says how hot a 0-based line is, from 0 (not at all, the
	// usual case) to 1: the profiler's heat map, drawn as a bar next to the
	// line number and a tint over the line. It runs for the visible lines on
	// every frame, so it must be cheap and must not block.
	Heat func(line int) float32

	// Bulb, when set, adds a column to the gutter, after the breakpoint
	// column, and says whether a 0-based line has quick fixes: such a line
	// shows a lightbulb there, and a click on it is reported as a BulbClick.
	// It runs for the visible lines on every frame, so it must be cheap.
	Bulb func(line int) bool
	// Inlay, when set, gives the inlay hint of a 0-based line: a short text
	// drawn dimmed after the end of the line ("" for none). It runs for the
	// visible lines on every frame, so it must be cheap and must not block.
	Inlay func(line int) string

	// Squiggles, when set, appends the wavy underlines of a 0-based line to
	// dst (diagnostics from a language server) and returns it.
	Squiggles func(line int, dst []Squiggle) []Squiggle

	carets    []cursor // sorted, not overlapping; at least one
	primary   int      // index of the primary cursor
	box       *box     // the active column selection, if any
	top, left int      // first visible line and display column
	scrollAcc int      // pixels of scrolling not yet turned into lines
	// scrollAccX is the sideways scrolling not yet turned into columns, in
	// pixels. widest is the largest display column seen on a drawn line or
	// under the caret (it bounds the sideways scrolling; an edit has it
	// measured again from the visible lines), widestStale says so.
	scrollAccX, widest int
	widestStale        bool
	drawn              int // bytes of text drawn by the last layout (for tests)
	// dragPt is the last pointer position of a drag, dragAt when it last
	// scrolled sideways on its own (the pointer is past the text area).
	dragPt image.Point
	dragAt time.Time

	folds    foldState
	find     findState
	mm       minimap
	chord    bool // Ctrl+K was pressed: the next key completes a chord
	drag     dragMode
	unlisten func()
	own      int // >0 while this editor changes the buffer itself

	// Set by the last layout.
	lineH, gutterW, markW, bulbW, visLines, visCols int
	advance                                         fixed.Int26_6
	gutAdv                                          fixed.Int26_6 // the text font's advance, for the gutter
	cellCols                                        int           // columns of a PETSCII cell
	metricsFor                                      unit.Metric
	size                                            image.Point
	focused                                         bool
	reveal                                          bool // scroll to the caret at the next layout

	events []any

	// InfoTip, when set, gives the tooltip of the info columns for a 0-based
	// line (asked after the pointer rested on them); "" shows none.
	InfoTip func(line int) string
	// CompleteTriggers lists characters, besides identifier characters, that
	// ask the owner for completions when typed ("!" in assembly).
	CompleteTriggers string

	hov hoverState

	sq  []Squiggle  // scratch for Squiggles
	cmp *completion // the completion popup, nil when closed

	// Scratch buffers reused every frame.
	line   []byte
	disp   []byte
	dispOf []int
	colOf  []int
	toks   []syntax.Token
	spans  []pettext.Span
	// dropEdit drops the text a key press typed after a PETSCII key took it.
	dropEdit bool
	// dropTextAt drops the text events of the frame at that time: the key
	// that typed them ran a command of the window (DropText).
	dropTextAt time.Time

	// FilePath is the file the buffer holds ("" for none): the Vim mode's
	// "% register and file marks use it.
	FilePath string
	// VimFormat, when set, re-indents the lines the Vim mode's = operator
	// works on (see vim.Host.Format).
	VimFormat func(src []byte) ([]byte, bool)
	vim       vimState
}

// dragMode says what a pointer drag does.
type dragMode uint8

const (
	dragNone dragMode = iota
	dragText
	dragBox
	dragMinimap
)

// New returns an editor for buf. hl may be nil. The editor listens to buf
// (to move folds and the minimap with edits); Close removes the listener.
func New(buf *buffer.Buffer, hl *syntax.Highlighter, shaper *text.Shaper) *Editor {
	e := &Editor{
		Buf: buf, HL: hl, Shaper: shaper,
		Style: DefaultStyle, TextSize: 14, TabWidth: 8,
		carets:        []cursor{{pref: -1, prim: true}},
		CtrlClickMenu: runtime.GOOS == "darwin",
	}
	e.folds.rules = fold.RulesFor("")
	e.unlisten = buf.AddOnChange(e.onChange)
	return e
}

// Close detaches the editor from its buffer. The editor must not be used
// afterwards.
func (e *Editor) Close() {
	e.SetVim(nil)
	if e.unlisten != nil {
		e.unlisten()
		e.unlisten = nil
	}
}

// onChange follows an edit of the buffer.
func (e *Editor) onChange(ed buffer.Edit) {
	e.widestStale = true
	e.shiftFolds(ed)
	e.shiftFind(ed)
	e.mmEdited(ed)
	if e.own == 0 {
		e.shiftCarets(ed)
	}
}

// shiftCarets moves the carets with a change that another view of the buffer
// made: a caret after the change moves by its size, one inside the replaced
// text goes to its start.
func (e *Editor) shiftCarets(ed buffer.Edit) {
	if ed.Deleted == 0 && ed.Added == 0 {
		return
	}
	end := ed.Start + ed.Deleted
	fix := func(p int) int {
		switch {
		case p <= ed.Start:
			return p
		case p >= end:
			return p + ed.Added - ed.Deleted
		default:
			return ed.Start
		}
	}
	for i := range e.carets {
		c := &e.carets[i]
		c.anchor, c.head = fix(c.anchor), fix(c.head)
		c.pref = -1
	}
	e.normalize()
	e.box = nil
}

// Caret returns the primary caret position as line and byte column.
func (e *Editor) Caret() (line, col int) { return e.Buf.LineOf(e.prim().head) }

// CaretOffset returns the primary caret position as a byte offset.
func (e *Editor) CaretOffset() int { return e.prim().head }

// SetCaret moves the caret to offset, clears the selection and removes all
// other carets. A fold that hides the caret is opened.
func (e *Editor) SetCaret(offset int) {
	offset = min(max(offset, 0), e.Buf.Len())
	e.box = nil
	e.carets = append(e.carets[:0], cursor{anchor: offset, head: offset, pref: -1, prim: true})
	e.primary = 0
	line, _ := e.Buf.LineOf(offset)
	e.RevealLine(line)
	e.ensureVisible()
	// Before the first layout the size is unknown: scroll then.
	e.reveal = e.visLines <= 0
}

// Selection returns the range selected by the primary cursor, start <= end.
func (e *Editor) Selection() (start, end int) {
	p := e.prim()
	return p.lo(), p.hi()
}

// metrics measures the font once per change of scale.
func (e *Editor) metrics(gtx layout.Context) {
	if e.advance != 0 && gtx.Metric == e.metricsFor {
		return
	}
	e.metricsFor = gtx.Metric
	e.lineH = gtx.Sp(e.TextSize * 1.45)
	e.cellCols = 1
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
	// The gutter keeps the spacing of the text font; so does the grid unless
	// the pixel font sets its own cell.
	e.gutAdv = e.advance
	u := pixUnit(gtx.Sp(e.TextSize), e.lineH)
	if e.PixelFont {
		e.advance = fixed.I(u * 8)
		return
	}
	// A PETSCII cell is drawn at the pixel scale that fits the line and takes
	// as many columns of the text font as it needs.
	if adv := int(e.advance) / 64; adv > 0 {
		e.cellCols = max((u*8+adv-1)/adv, 1)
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
	e.spans = pettext.Scan(line, e.Petscii, e.spans[:0])
	si := 0
	for i := 0; i < len(line); {
		if si < len(e.spans) && e.spans[si].Start == i {
			// A PETSCII escape or letter: one cell for all its bytes.
			sp := e.spans[si]
			si++
			for k := sp.Start; k < sp.End; k++ {
				e.dispOf = append(e.dispOf, len(e.disp))
				e.colOf = append(e.colOf, col)
			}
			e.disp = utf8.AppendRune(e.disp, sp.R)
			col++
			for k := 1; k < e.cellCols; k++ { // room for a larger cell
				e.disp = append(e.disp, ' ')
				col++
			}
			i = sp.End
			continue
		}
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

// visibleRun narrows the run of bytes [s, t) of the laid out line to the
// characters that show in the view: from the one that holds the first visible
// column to the first one past the last visible column. Both ends are on
// character boundaries, so tabs, wide characters and PETSCII cells stay whole.
func (e *Editor) visibleRun(s, t int) (int, int) {
	cols := e.colOf[s : t+1]
	right := e.left + e.visCols + 1
	i := sort.Search(len(cols), func(i int) bool { return cols[i] > e.left })
	lo := s
	if i > 0 {
		j := i - 1
		for j > 0 && cols[j-1] == cols[j] {
			j--
		}
		lo = s + j
	}
	hi := t
	if k := sort.Search(len(cols), func(i int) bool { return cols[i] > right }); k < len(cols) {
		hi = s + k
	}
	return lo, max(hi, lo)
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

// ensureVisible scrolls so the primary caret is on screen.
func (e *Editor) ensureVisible() {
	if e.visLines <= 0 {
		return
	}
	e.ensureLineVisible()
	e.ensureColVisible()
}

// ensureLineVisible scrolls vertically so the primary caret is on screen.
func (e *Editor) ensureLineVisible() {
	p := e.prim()
	line, _ := e.Buf.LineOf(p.head)
	tv, lv := e.visIndex(e.top), e.visIndex(line)
	if lv < tv {
		e.top = line
	} else if lv >= tv+e.visLines {
		e.top = e.lineOfVis(lv - e.visLines + 1)
	}
}

// Margins, in columns, kept between the caret and the edge of the text.
const (
	marginLeft  = 4
	marginRight = 8
)

// ensureColVisible scrolls sideways so the primary caret is on screen.
func (e *Editor) ensureColVisible() {
	col := e.displayCol(e.prim().head)
	e.widest = max(e.widest, col+1)
	if col < e.left {
		e.left = max(col-marginLeft, 0)
	}
	if e.visCols > marginRight && col >= e.left+e.visCols-1 {
		e.left = col - e.visCols + marginRight
	}
}

// Top returns the first visible line (0-based).
func (e *Editor) Top() int { return e.top }

// SetView restores a scroll position: the first visible line and display
// column. Both are clamped to the text, a column also once the width of the
// lines is known (at the next layout).
func (e *Editor) SetView(top, left int) {
	e.top = top
	e.clampTop()
	e.left = max(left, 0)
	e.widestStale = true
}

// Left returns the first visible display column.
func (e *Editor) Left() int { return e.left }

// maxLeft is the furthest the text can be scrolled to the left by the user:
// the widest line seen ends marginRight columns before the right edge.
func (e *Editor) maxLeft() int { return max(e.widest-e.visCols+marginRight, 0) }

// ScrollCols scrolls the text n display columns to the left (n > 0: the view
// moves right), within the width of the lines seen so far.
func (e *Editor) ScrollCols(n int) {
	nl := e.left + n
	if n > 0 {
		nl = min(nl, max(e.maxLeft(), e.left))
	}
	e.left = max(nl, 0)
}

// SetLeft sets the first visible display column, within the same limits as
// ScrollCols.
func (e *Editor) SetLeft(col int) { e.ScrollCols(col - e.left) }

// clampTop keeps the top line on a visible line of the text.
func (e *Editor) clampTop() {
	e.top = min(max(e.top, 0), max(e.Buf.Lines()-1, 0))
	if r, ok := e.hiddenAt(e.top); ok {
		e.top = r.s - 1
	}
}

// scrollLines scrolls n visible lines (negative: up).
func (e *Editor) scrollLines(n int) {
	e.top = e.stepVisible(e.top, n)
	e.clampTop()
}

// lineAtRow returns the buffer line shown in screen row row; Lines() when the
// row is below the text.
func (e *Editor) lineAtRow(row int) int {
	v := e.visIndex(e.top) + max(row, 0)
	if v >= e.visTotal() {
		return e.Buf.Lines()
	}
	return e.lineOfVis(v)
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
	e.bulbW = 0
	if e.Bulb != nil {
		e.bulbW = e.lineH * 3 / 4
	}
	foldW := e.foldColW()
	infoW := e.infoW()
	e.gutterW = e.markW + e.bulbW + (digits+2)*int(e.gutAdv)/64 + gtx.Dp(8) + foldW + infoW
	e.mmSetup(gtx)
	textW := e.size.X - e.mm.w
	e.visLines = max(e.size.Y/e.lineH, 1)
	e.visCols = max((textW-e.gutterW)*64/int(e.advance), 1)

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

	lines := e.Buf.Lines()
	label := widget.Label{MaxLines: 1}
	tgtx := gtx
	tgtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, e.lineH)}

	// The matches of find on the visible lines.
	hl, hli := e.visibleMatches(lines), 0

	// The first cursor that can touch the visible lines.
	firstStart := e.Buf.LineStart(e.top)
	si := sort.Search(len(e.carets), func(i int) bool { return e.carets[i].hi() >= firstStart })

	// The cursor line, for Vim's relative line numbers.
	curLn := -1
	if e.vim.m != nil {
		at := e.prim().head
		if v, ok := e.vim.m.VisualCursor(); ok {
			at = v
		}
		curLn, _ = e.Buf.LineOf(at)
	}

	e.drawn = 0
	seen := 0 // widest line drawn
	ln := e.top
	for row := 0; row <= e.visLines && ln < lines; row, ln = row+1, e.nextVisible(ln) {
		y := row * e.lineH
		start := e.Buf.LineStart(ln)
		e.line = e.Buf.Line(ln, e.line[:0])
		end := start + len(e.line)
		e.layoutLine(e.line)
		seen = max(seen, e.colOf[len(e.colOf)-1])

		textRect := func(c0, c1 int) clip.Rect {
			x0 := e.gutterW + int(e.colX(c0))
			x1 := e.gutterW + int(e.colX(c1))
			return clip.Rect{Min: image.Pt(min(max(x0, e.gutterW), textW), y), Max: image.Pt(min(max(x1, e.gutterW), textW), y+e.lineH)}
		}
		for si < len(e.carets) && e.carets[si].hi() < start {
			si++
		}
		// Current line: a caret without a selection on it.
		curLine := false
		for k := si; k < len(e.carets) && e.carets[k].lo() <= end; k++ {
			if c := e.carets[k]; c.empty() && c.head >= start && c.head <= end {
				curLine = true
			}
		}
		if ln+1 == e.Exec {
			paint.FillShape(gtx.Ops, e.Style.Exec, clip.Rect{Min: image.Pt(e.markW, y), Max: image.Pt(textW, y+e.lineH)}.Op())
		}
		if ln+1 == e.Band {
			c := e.Style.Selection
			c.A /= 2
			paint.FillShape(gtx.Ops, c, clip.Rect{Min: image.Pt(e.gutterW, y), Max: image.Pt(textW, y+e.lineH)}.Op())
		}
		if e.Marks != nil {
			e.drawMark(gtx, e.Marks(ln), ln+1 == e.Exec, y)
		}
		if e.Bulb != nil && e.Bulb(ln) {
			e.drawBulb(gtx, y)
		}
		if e.Change != nil {
			e.drawChange(gtx, e.Change(ln), y)
		}
		if e.Heat != nil {
			e.drawHeat(gtx, e.Heat(ln), y, textW)
		}
		if curLine && ln+1 != e.Exec {
			paint.FillShape(gtx.Ops, e.Style.CurrentLine, clip.Rect{Min: image.Pt(e.gutterW, y), Max: image.Pt(textW, y+e.lineH)}.Op())
		}
		for hli < len(hl) && hl[hli].End <= start {
			hli++
		}
		for k := hli; k < len(hl) && hl[k].Start <= end; k++ {
			a, b := max(hl[k].Start, start)-start, min(hl[k].End, end)-start
			if b > a {
				paint.FillShape(gtx.Ops, e.Style.FindMatch, textRect(e.colOf[a], e.colOf[b]).Op())
			}
		}
		for k := si; k < len(e.carets) && e.carets[k].lo() <= end; k++ {
			c := e.carets[k]
			if c.empty() || c.hi() < start {
				continue
			}
			a := max(c.lo(), start) - start
			b := min(c.hi(), end) - start
			c1 := e.colOf[b]
			if c.hi() > end {
				c1++ // the newline is selected too
			}
			paint.FillShape(gtx.Ops, e.Style.Selection, textRect(e.colOf[a], c1).Op())
		}

		// Line number and fold marker.
		num := itoa(ln + 1)
		if n, ok := e.vimLineNumber(ln, curLn); ok {
			num = itoa(n)
		}
		nx := e.gutterW - foldW - infoW - gtx.Dp(8) - len(num)*int(e.gutAdv)/64 - int(e.gutAdv)/64
		e.drawGutterText(tgtx, label, num, float32(nx), y, gutterMat)
		if e.Info != nil {
			e.drawInfo(tgtx, label, gutterMat, e.Info(ln), y, e.gutterW-foldW)
		}
		folded := e.IsFolded(ln)
		if folded || fold.Foldable(e.Buf, e.folds.rules, ln) {
			e.drawFoldMarker(gtx, folded, y)
		}

		// Text, token by token.
		tclip := clip.Rect{Min: image.Pt(e.gutterW, y), Max: image.Pt(textW, y+e.lineH)}.Push(gtx.Ops)
		e.toks = e.toks[:0]
		if e.HL != nil {
			e.toks = e.HL.Line(e.Buf, ln, e.toks)
		}
		pos := 0
		draw := func(s, t int, k syntax.Kind) {
			if s >= t || e.colOf[t] <= e.left || e.colOf[s] > e.left+e.visCols+1 {
				return
			}
			if e.colOf[t]-e.colOf[s] > 2*e.visCols+16 {
				// A long run: shape only the characters in view (one more
				// on each side), not the whole of it.
				s, t = e.visibleRun(s, t)
			}
			x := float32(e.gutterW) + e.colX(e.colOf[s])
			e.drawn += e.dispOf[t] - e.dispOf[s]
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
		if e.Squiggles != nil {
			e.drawSquiggles(gtx, ln, y, textW)
		}
		if e.Inlay != nil && !folded {
			if hint := e.Inlay(ln); hint != "" {
				x := float32(e.gutterW) + e.colX(e.colOf[len(e.line)]) + 2*float32(e.advance)/64
				e.drawText(tgtx, label, hint, x, y, gutterMat)
			}
		}

		// A collapsed fold shows a marker after the header text.
		if folded {
			x := e.gutterW + int(e.colX(e.colOf[len(e.line)])) + int(e.advance)/64
			w := 3 * int(e.advance) / 64
			rc := clip.Rect{Min: image.Pt(x, y+e.lineH/6), Max: image.Pt(x+w, y+e.lineH-e.lineH/6)}
			bg := e.Style.Selection
			bg.A = 0x90
			paint.FillShape(gtx.Ops, bg, rc.Op())
			e.drawText(tgtx, label, "…", float32(x)+float32(e.advance)/64, y, gutterMat)
		}

		// Carets.
		if e.focused {
			shape, vat, visual := e.vimCaret()
			drawCaret := func(at int) {
				x := e.gutterW + int(e.colX(e.colOf[at-start]))
				if x < e.gutterW {
					return
				}
				w := max(gtx.Dp(2), 1)
				top := y
				col := e.Style.Caret
				if shape != vim.ShapeBar {
					// A block over the character, or an underline under it.
					c2 := e.colOf[at-start] + 1
					if at < end {
						_, n := utf8.DecodeRune(e.line[at-start:])
						c2 = max(e.colOf[min(at-start+max(n, 1), len(e.line))], c2)
					}
					w = max(int(e.colX(c2))-int(e.colX(e.colOf[at-start])), 1)
					if shape == vim.ShapeUnderline {
						top = y + e.lineH - max(e.lineH/6, 2)
					} else {
						col.A = 0x90
					}
				}
				paint.FillShape(gtx.Ops, col, clip.Rect{Min: image.Pt(x, top), Max: image.Pt(x+w, y+e.lineH)}.Op())
			}
			if visual {
				if vat >= start && vat <= end {
					drawCaret(vat)
				}
			} else {
				for k := si; k < len(e.carets) && e.carets[k].lo() <= end; k++ {
					c := e.carets[k]
					if c.head < start || c.head > end {
						continue
					}
					drawCaret(c.head)
				}
			}
		}
		tclip.Pop()
	}
	if e.widestStale {
		// An edit: measure again from what is on screen and the caret.
		e.widestStale = false
		e.widest = max(seen, e.displayCol(e.prim().head)) + 1
		if e.left > e.maxLeft() {
			e.left = e.maxLeft()
			gtx.Execute(op.InvalidateCmd{})
		}
	} else {
		e.widest = max(e.widest, seen+1)
	}
	if e.cmp != nil {
		e.refilterCompletion()
		e.drawCompletion(gtx, tgtx, label, mats[syntax.Plain], gutterMat, textW)
	}
	if next := e.hoverTick(gtx.Now); !next.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: next})
	}
	if e.cmp == nil && e.HoverShown() {
		e.drawHover(gtx, tgtx, label, mats[syntax.Plain], mats[syntax.Keyword], gutterMat, textW)
	}
	e.mmDraw(gtx)
	return layout.Dimensions{Size: e.size}
}

func (e *Editor) drawText(gtx layout.Context, l widget.Label, s string, x float32, y int, mat op.CallOp) {
	if e.PixelFont || hasCells(s) {
		e.pixText(gtx, l, s, x, y, mat)
		return
	}
	e.drawGutterText(gtx, l, s, x, y, mat)
}

// drawGutterText draws s with the text font, whatever the editor's font: the
// gutter keeps its normal spacing with the pixel font on.
func (e *Editor) drawGutterText(gtx layout.Context, l widget.Label, s string, x float32, y int, mat op.CallOp) {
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
