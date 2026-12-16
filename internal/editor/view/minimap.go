package view

import (
	"image"
	"image/color"
	"unicode/utf8"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/syntax"
)

// Minimap: an overview strip at the right edge.
//
// Each source line is a row of tiny blocks, one per run of characters of the
// same colour, taken from the highlighter's tokens. The strip is one image,
// drawn with one paint operation. Only as many lines as fit the strip's height
// are drawn: when the text has more lines than that, the strip shows the
// part of the text that matches the scroll position (the way VS Code does with
// its proportional minimap), so the image has a fixed small size however large
// the file is: at most mmMaxHeight pixels high and a few hundred wide, and the
// pixel buffer is reused from frame to frame.
//
// The runs of a line are cached per line. A change of the text invalidates the
// lines it touches (and moves the cache with inserted or removed lines); a
// cached line is also dropped when the lexer state at its start no longer
// matches the one it was coloured with, which is what an edit in a block
// comment above would cause.

const (
	mmCols      = 90   // characters of a line that are drawn
	mmMinEditor = 480  // narrower editors get no minimap
	mmMaxHeight = 1600 // cap of the image height, in pixels
	mmMaxCached = 6000 // cached lines before the cache is dropped
)

// minimap is the state of the strip.
type minimap struct {
	on    bool
	dirty bool // the image must be redrawn

	lines  []*mmLine // cache, indexed by buffer line
	filled int       // non-nil entries of lines

	img    *image.RGBA // reused pixel buffer
	op     paint.ImageOp
	hasOp  bool
	key    mmKey
	toks   []syntax.Token
	runBuf []uint32

	// Geometry, set by layout.
	w, cell, cellH int // strip width, pixels per column, pixels per line
	top            int // index of the first visible line the strip shows
	rows           int
	dragging       bool
}

// mmKey is what the image depends on besides the text.
type mmKey struct{ top, rows, w, h, tab int }

// mmLine is the cached runs of one line.
type mmLine struct {
	state syntax.State // lexer state the line was coloured with
	tab   uint8
	runs  []uint32 // column<<16 | width<<8 | kind
}

// SetMinimap shows or hides the minimap.
func (e *Editor) SetMinimap(on bool) {
	if e.mm.on == on {
		return
	}
	e.mm = minimap{on: on, dirty: true}
}

// Minimap reports whether the minimap is shown.
func (e *Editor) Minimap() bool { return e.mm.on }

// mmEdited moves and invalidates the cache with a change of the text.
func (e *Editor) mmEdited(ed buffer.Edit) {
	m := &e.mm
	if !m.on {
		return
	}
	m.dirty = true
	if len(m.lines) == 0 || ed.Line >= len(m.lines) {
		return
	}
	delta := ed.Inserted - ed.Removed
	at := ed.Line + 1
	switch {
	case delta > 0:
		m.lines = append(m.lines, make([]*mmLine, delta)...)
		copy(m.lines[at+delta:], m.lines[at:])
		clear(m.lines[at : at+delta])
	case delta < 0:
		n := min(-delta, len(m.lines)-at)
		for _, l := range m.lines[at : at+n] {
			if l != nil {
				m.filled--
			}
		}
		m.lines = append(m.lines[:at], m.lines[at+n:]...)
	}
	for i := ed.Line; i <= ed.Line+ed.Inserted && i < len(m.lines); i++ {
		if m.lines[i] != nil {
			m.lines[i] = nil
			m.filled--
		}
	}
}

// mmSetup decides whether the strip is shown and how wide it is.
func (e *Editor) mmSetup(gtx layout.Context) {
	m := &e.mm
	m.w = 0
	if !m.on || e.size.X < mmMinEditor {
		return
	}
	m.cell = max(int(gtx.Metric.PxPerDp+0.5), 1)
	m.cellH = 2 * m.cell
	m.w = mmCols*m.cell + 6*m.cell
}

// mmRuns returns the cached runs of line, colouring it when needed.
func (e *Editor) mmRuns(ln int) []uint32 {
	m := &e.mm
	if n := e.Buf.Lines(); len(m.lines) < n {
		m.lines = append(m.lines, make([]*mmLine, n-len(m.lines))...)
	}
	var st syntax.State
	if e.HL != nil {
		st = e.HL.StateAt(e.Buf, ln)
	}
	if l := m.lines[ln]; l != nil {
		if l.state == st && int(l.tab) == e.TabWidth {
			return l.runs
		}
		m.lines[ln] = nil
		m.filled--
	}
	if m.filled >= mmMaxCached {
		clear(m.lines)
		m.filled = 0
	}
	e.line = e.Buf.Line(ln, e.line[:0])
	m.toks = m.toks[:0]
	if e.HL != nil {
		m.toks = e.HL.Line(e.Buf, ln, m.toks)
	}
	m.runBuf = mmMakeRuns(e.line, m.toks, e.TabWidth, m.runBuf[:0])
	l := &mmLine{state: st, tab: uint8(min(e.TabWidth, 255)), runs: append([]uint32(nil), m.runBuf...)}
	m.lines[ln] = l
	m.filled++
	return l.runs
}

// mmMakeRuns turns a line and its tokens into runs of equally coloured
// characters. Blanks separate runs; columns past mmCols are dropped.
func mmMakeRuns(line []byte, toks []syntax.Token, tab int, dst []uint32) []uint32 {
	col, ti := 0, 0
	runKind, runStart, runEnd := -1, 0, 0
	flush := func() {
		if runKind >= 0 {
			dst = append(dst, uint32(runStart)<<16|uint32(runEnd-runStart)<<8|uint32(runKind))
		}
		runKind = -1
	}
	for i := 0; i < len(line) && col < mmCols; {
		r, n := utf8.DecodeRune(line[i:])
		switch {
		case r == ' ':
			flush()
			col++
		case r == '\t':
			flush()
			col += tab - col%tab
		default:
			for ti < len(toks) && toks[ti].End <= i {
				ti++
			}
			k := syntax.Plain
			if ti < len(toks) && toks[ti].Start <= i {
				k = toks[ti].Kind
			}
			if runKind != int(k) || runEnd != col {
				flush()
				runKind, runStart = int(k), col
			}
			col++
			runEnd = col
		}
		i += n
	}
	flush()
	return dst
}

// mmTop returns the index of the first visible line the strip shows.
func (e *Editor) mmTop(rows int) int {
	vt := e.visTotal()
	if vt <= rows {
		return 0
	}
	topVis := e.visIndex(e.top)
	return int(int64(topVis) * int64(vt-rows) / int64(max(vt-1, 1)))
}

// mmDraw draws the strip at the right edge of the editor.
func (e *Editor) mmDraw(gtx layout.Context) {
	m := &e.mm
	if m.w == 0 {
		return
	}
	m.rows = min(e.size.Y, mmMaxHeight) / m.cellH
	if m.rows <= 0 {
		return
	}
	m.top = e.mmTop(m.rows)
	h := m.rows * m.cellH
	key := mmKey{m.top, m.rows, m.w, h, e.TabWidth}
	if m.dirty || !m.hasOp || key != m.key {
		e.mmRender(h)
		m.key, m.dirty = key, false
	}
	x0 := e.size.X - m.w
	defer op.Offset(image.Pt(x0, 0)).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(m.w, h)}.Push(gtx.Ops).Pop()
	m.op.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)

	// The bookmarks: a short bar at the left edge of the strip. They are
	// drawn on top of the cached image, so the image need not be made again
	// when one is set.
	if e.Bookmark != nil {
		line := e.lineOfVis(m.top)
		for r := 0; r < m.rows && line < e.Buf.Lines(); r++ {
			if e.Bookmark(line) {
				bar := clip.Rect{Min: image.Pt(0, r*m.cellH), Max: image.Pt(min(3*m.cell, m.w), (r+1)*m.cellH)}
				paint.FillShape(gtx.Ops, e.Style.Bookmark, bar.Op())
			}
			line = e.nextVisible(line)
		}
	}

	// The part of the text on screen.
	y0 := (e.visIndex(e.top) - m.top) * m.cellH
	y1 := y0 + e.linesOnScreen()*m.cellH
	y0, y1 = max(y0, 0), min(y1, h)
	if y1 > y0 {
		c := e.Style.Selection
		c.A = 0x70
		paint.FillShape(gtx.Ops, c, clip.Rect{Min: image.Pt(0, y0), Max: image.Pt(m.w, y1)}.Op())
	}
}

// mmRender redraws the pixel buffer.
func (e *Editor) mmRender(h int) {
	m := &e.mm
	w := m.w
	if need := w * h * 4; m.img != nil && cap(m.img.Pix) >= need {
		m.img = &image.RGBA{Pix: m.img.Pix[:need], Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
	} else {
		m.img = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	pix := m.img.Pix
	bg := e.Style.Gutter
	pix[0], pix[1], pix[2], pix[3] = bg.R, bg.G, bg.B, 0xff
	for filled := 4; filled < len(pix); filled *= 2 {
		copy(pix[filled:], pix[:filled])
	}
	var cols [syntax.NumKinds]color.NRGBA
	for k := range cols {
		c := e.Style.Kinds[k]
		cols[k] = color.NRGBA{blend(c.R, bg.R), blend(c.G, bg.G), blend(c.B, bg.B), 0xff}
	}
	pad := 3 * m.cell
	line := e.lineOfVis(m.top)
	for r := 0; r < m.rows && line < e.Buf.Lines(); r++ {
		for _, run := range e.mmRuns(line) {
			x := pad + int(run>>16)*m.cell
			rw := int(run>>8&0xff) * m.cell
			c := cols[min(int(run&0xff), int(syntax.NumKinds)-1)]
			for y := r * m.cellH; y < r*m.cellH+m.cell; y++ {
				row := pix[y*m.img.Stride:]
				for xx := x; xx < x+rw && xx < w; xx++ {
					row[xx*4], row[xx*4+1], row[xx*4+2], row[xx*4+3] = c.R, c.G, c.B, 0xff
				}
			}
		}
		line = e.nextVisible(line)
	}
	e.mmFindMarks()
	m.op = paint.NewImageOp(m.img)
	m.hasOp = true
}

// blend mixes a colour channel 75 % into the background.
func blend(c, bg uint8) uint8 { return uint8((3*int(c) + int(bg)) / 4) }

// mmScroll scrolls the editor so that the line under y in the strip is in the
// middle of the view.
func (e *Editor) mmScroll(y int) {
	m := &e.mm
	if m.rows <= 0 {
		return
	}
	v := m.top + min(max(y, 0)/m.cellH, m.rows-1) - e.linesOnScreen()/2
	v = min(max(v, 0), e.visTotal()-1)
	e.setTop(e.lineOfVis(v))
	e.clampTop()
}
