package view

import (
	"image"
	"sort"
	"unicode/utf8"

	"pagezero/internal/c64/pettext"
	"pagezero/internal/editor/buffer"
)

// Soft word wrap.
//
// With wrapping on, a line wider than the text area is shown as several
// screen rows. A line breaks after a blank (a space or a tab) when it can
// and anywhere between two characters when a word is wider than the view.
// One blank at the end of a row may hang past the right edge, so a row
// never starts with the space that separated two words. The rows after the
// first are indented like the first (by its leading blanks, and in BASIC by
// the line number too), up to half the width.
//
// Nothing is wrapped ahead of time. The rows of a line are worked out when
// the line is drawn or a move needs them, from the same laid-out line the
// drawing uses, so the cost is linear in the line. The number of rows of
// each line is kept in a cache (wrapIndex) that follows edits the way the
// minimap's cache does: an edit forgets the lines it touched and moves the
// others, and a change of the width, the tab width or the font forgets
// everything. Scrolling, page moves and keeping the caret in view walk the
// rows from the top of the view, so they never touch more lines than a
// screen or two, however large the file is.
//
// A buffer offset at a row break is both the end of one row and the start of
// the next. A cursor shows at the start of the next row unless its end flag
// is set (End on a row, a click past the end of a row, a move up or down to
// a shorter row), which keeps it at the end of the row before.
//
// The sideways scroll is off while wrapping: the view starts at column 0 and
// widest is not measured.

// wrapState is the soft wrap of one view.
type wrapState struct {
	on     bool
	topSub int // the first visible row of the top line
	idx    wrapIndex
	starts []int // scratch: the row starts of the line laid out last
	shown  int   // lines with a row on screen at the last layout
}

// wrapKey is what the rows of a line depend on besides its text.
type wrapKey struct {
	width, tab, cell int
	petscii          pettext.Options
	basic            bool
}

// wrapIndex caches the number of screen rows of each line.
type wrapIndex struct {
	key  wrapKey
	rows []int32 // by line; 0 means not known
}

// get returns the cached row count of line.
func (x *wrapIndex) get(line int) (int, bool) {
	if line < 0 || line >= len(x.rows) || x.rows[line] == 0 {
		return 0, false
	}
	return int(x.rows[line]), true
}

// put caches the row count of line; lines is the number of lines of the text.
func (x *wrapIndex) put(line, n, lines int) {
	if line < 0 || line >= lines {
		return
	}
	if len(x.rows) < lines {
		x.rows = append(x.rows, make([]int32, lines-len(x.rows))...)
	}
	x.rows[line] = int32(min(max(n, 1), 1<<30))
}

// sync forgets everything when what the rows depend on changed.
func (x *wrapIndex) sync(k wrapKey) {
	if k != x.key {
		x.key = k
		x.reset()
	}
}

// reset forgets every row count.
func (x *wrapIndex) reset() { x.rows = x.rows[:0] }

// edited follows a change of the text: the counts of the lines it touched
// are forgotten and those below move with inserted and removed lines.
func (x *wrapIndex) edited(ed buffer.Edit) {
	if ed.Line >= len(x.rows) {
		return
	}
	delta := ed.Inserted - ed.Removed
	at := ed.Line + 1
	switch {
	case delta > 0:
		x.rows = append(x.rows, make([]int32, delta)...)
		copy(x.rows[at+delta:], x.rows[at:])
		clear(x.rows[at : at+delta])
	case delta < 0:
		n := min(-delta, len(x.rows)-at)
		x.rows = append(x.rows[:at], x.rows[at+n:]...)
	}
	for i := ed.Line; i <= ed.Line+ed.Inserted && i < len(x.rows); i++ {
		x.rows[i] = 0
	}
}

// wrapLine breaks a laid-out line into rows of at most width columns (the
// rows after the first have the width less the indent). colOf is the
// display column of every byte of line and one more for its end, as
// layoutLine makes it. It returns the byte offsets where the rows start (the
// first is 0) and the indent of the rows after the first, in columns. basic
// makes a leading BASIC line number part of the indent.
func wrapLine(line []byte, colOf []int, width int, basic bool, dst []int) (starts []int, indent int) {
	starts = append(dst[:0], 0)
	n := len(line)
	if n == 0 || len(colOf) != n+1 {
		return starts, 0
	}
	width = max(width, 1)
	if colOf[n] <= width {
		return starts, 0
	}
	// The indent: the leading blanks, after the line number in BASIC.
	i := 0
	if basic {
		for i < n && line[i] >= '0' && line[i] <= '9' {
			i++
		}
	}
	for i < n && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	lead := i // the first byte after the indent
	if i < n {
		indent = min(colOf[i], width/2)
	}

	segStart, segCol, avail := 0, 0, width
	brk := -1     // where the next row may start: after the last blank
	hung := false // a blank of this row hangs past the right edge
	for i := 0; i < n; {
		j := i + 1
		for j < n && colOf[j] == colOf[i] {
			j++ // the bytes of one character, or of one PETSCII cell
		}
		blank := line[i] == ' ' || line[i] == '\t'
		if colOf[j]-segCol > avail && i > segStart {
			switch {
			case blank && !hung:
				// The blank after a word hangs; the row ends after it.
				hung = true
				brk = j
				i = j
				continue
			case !blank && brk > segStart && brk <= i:
				// Back to the start of the word: it opens the next row.
				i = brk
			}
			starts = append(starts, i)
			segStart, segCol, avail = i, colOf[i], max(width-indent, 1)
			brk, hung = -1, false
			continue
		}
		if blank && i >= lead {
			brk = j // not in the indent: a row of blanks only says nothing
		}
		i = j
	}
	return starts, indent
}

// rowOf returns the row of starts that a byte offset of the line is shown
// on; end keeps an offset at a row start on the row before.
func rowOf(starts []int, off int, end bool) int {
	k := sort.Search(len(starts), func(i int) bool { return starts[i] > off }) - 1
	if end && k > 0 && starts[k] == off {
		k--
	}
	return max(k, 0)
}

// SetWrap turns soft word wrap on or off for this view.
func (e *Editor) SetWrap(on bool) {
	if e.wrap.on == on {
		return
	}
	e.wrap.on = on
	e.wrap.topSub = 0
	e.wrap.idx.reset()
	e.wrap.idx.rows = nil
	e.left = 0
	e.widestStale = true
	for i := range e.carets {
		e.carets[i].pref = -1
		e.carets[i].end = false
	}
	e.reveal = true
}

// Wrap reports whether soft word wrap is on.
func (e *Editor) Wrap() bool { return e.wrap.on }

// wrapWidth is the number of columns a row holds: one less than fit, so a
// caret after a hanging blank stays in view.
func (e *Editor) wrapWidth() int { return max(e.visCols-1, 1) }

// wrapSync forgets the cached rows when the width or the look changed.
func (e *Editor) wrapSync() {
	if !e.wrap.on {
		return
	}
	e.wrap.idx.sync(wrapKey{
		width:   e.wrapWidth(),
		tab:     e.TabWidth,
		cell:    e.cellCols,
		petscii: e.Petscii,
		basic:   e.basicLang(),
	})
}

// basicLang reports whether the text is a BASIC program with line numbers.
func (e *Editor) basicLang() bool { return e.vim.lang == "basic" }

// lineRows lays out line ln (e.line, e.colOf) and returns where its rows
// start and the indent of the rows after the first. Without wrapping the
// line is one row.
func (e *Editor) lineRows(ln int) ([]int, int) {
	e.line = e.Buf.Line(ln, e.line[:0])
	e.layoutLine(e.line)
	if !e.wrap.on {
		e.wrap.starts = append(e.wrap.starts[:0], 0)
		return e.wrap.starts, 0
	}
	var indent int
	e.wrap.starts, indent = wrapLine(e.line, e.colOf, e.wrapWidth(), e.basicLang(), e.wrap.starts)
	e.wrap.idx.put(ln, len(e.wrap.starts), e.Buf.Lines())
	return e.wrap.starts, indent
}

// rowCount returns the number of screen rows of line ln. It may lay out the
// line.
func (e *Editor) rowCount(ln int) int {
	if !e.wrap.on {
		return 1
	}
	if n, ok := e.wrap.idx.get(ln); ok {
		return n
	}
	s, _ := e.lineRows(ln)
	return len(s)
}

// stepRows moves n screen rows (negative: up) from row sub of line ln, over
// folded lines. It stops at the first and the last row of the text and
// returns how many rows it could not move.
func (e *Editor) stepRows(ln, sub, n int) (int, int, int) {
	lines := e.Buf.Lines()
	for n > 0 {
		rc := e.rowCount(ln)
		if sub+n < rc {
			return ln, sub + n, 0
		}
		nl := e.nextVisible(ln)
		if nl >= lines {
			return ln, rc - 1, n - (rc - 1 - sub)
		}
		n -= rc - sub
		ln, sub = nl, 0
	}
	for n < 0 {
		if sub+n >= 0 {
			return ln, sub + n, 0
		}
		pl := e.prevVisible(ln)
		if pl < 0 {
			return ln, 0, n + sub
		}
		n += sub + 1
		ln, sub = pl, e.rowCount(pl)-1
	}
	return ln, sub, 0
}

// rowsBetween counts the screen rows from row s1 of line l1 down to row s2
// of line l2, which is not above it; it stops counting at limit.
func (e *Editor) rowsBetween(l1, s1, l2, s2, limit int) int {
	if l1 == l2 {
		return s2 - s1
	}
	n := e.rowCount(l1) - s1
	l := e.nextVisible(l1)
	lines := e.Buf.Lines()
	for l < l2 && l < lines && n < limit {
		n += e.rowCount(l)
		l = e.nextVisible(l)
	}
	if l != l2 {
		return max(n, limit)
	}
	return n + s2
}

// before reports whether row s1 of line l1 is above row s2 of line l2.
func before(l1, s1, l2, s2 int) bool { return l1 < l2 || l1 == l2 && s1 < s2 }

// offsetRow returns the line of a buffer offset and the row of the line it
// shows on (end: at the end of the row before a break). It lays out the
// line.
func (e *Editor) offsetRow(off int, end bool) (ln, k int) {
	ln, col := e.Buf.LineOf(off)
	starts, _ := e.lineRows(ln)
	return ln, rowOf(starts, col, end)
}

// rowGeom is one screen row: a line, which of its rows, the bytes of the
// line on it and the display column at the left edge of the text area.
type rowGeom struct {
	ln, k  int
	start  int  // buffer offset of the line
	lo, hi int  // bytes of the line on the row
	last   bool // the last row of the line
	base   int  // display column at the left edge
}

// rowGeomOf describes row k of a laid-out line with the given row starts.
func (e *Editor) rowGeomOf(ln, k int, starts []int, indent int) rowGeom {
	k = min(max(k, 0), len(starts)-1)
	g := rowGeom{ln: ln, k: k, start: e.Buf.LineStart(ln), lo: starts[k], hi: len(e.line), last: k == len(starts)-1, base: e.left}
	if !g.last {
		g.hi = starts[k+1]
	}
	if e.wrap.on {
		g.base = e.colOf[g.lo]
		if k > 0 {
			g.base -= indent
		}
	}
	return g
}

// screenRow returns the row shown at screen row row (0 is the top of the
// view) and lays out its line. ok is false below the end of the text.
func (e *Editor) screenRow(row int) (rowGeom, bool) {
	row = max(row, 0)
	if !e.wrap.on {
		ln := e.lineAtRow(row)
		if ln >= e.Buf.Lines() {
			return rowGeom{}, false
		}
		starts, ind := e.lineRows(ln)
		return e.rowGeomOf(ln, 0, starts, ind), true
	}
	ln, k, rest := e.stepRows(e.top, e.wrap.topSub, row)
	if rest != 0 {
		return rowGeom{}, false
	}
	starts, ind := e.lineRows(ln)
	return e.rowGeomOf(ln, k, starts, ind), true
}

// offsetIn returns the byte offset of the laid-out line in [lo, hi] closest
// to display column col (the last character edge at or before it).
func (e *Editor) offsetIn(lo, hi, col int) int {
	best := lo
	for i := lo; i <= hi && i < len(e.colOf); i++ {
		if i > lo && e.colOf[i-1] == e.colOf[i] {
			continue // inside a multi-byte rune or a PETSCII cell
		}
		if e.colOf[i] > col {
			break
		}
		best = i
	}
	return best
}

// colAtRow returns the display column under x on a row: rounded to the
// nearest column edge.
func (e *Editor) colAtRow(g rowGeom, x int) int {
	return g.base + (max(x-e.gutterW, 0)*64+int(e.advance)/2)/int(e.advance)
}

// hitAt returns the offset under a point of the widget, and whether it is
// at the end of a row before a break.
func (e *Editor) hitAt(p image.Point) (off int, end bool) {
	g, ok := e.screenRow(max(p.Y, 0) / e.lineH)
	if !ok {
		return e.Buf.Len(), false
	}
	o := e.offsetIn(g.lo, g.hi, e.colAtRow(g, p.X))
	return g.start + o, !g.last && o == g.hi
}

// screenPos returns where a buffer offset shows: the x of its left edge and
// its screen row. ok is false when it is not on screen.
func (e *Editor) screenPos(off int, end bool) (x, row int, ok bool) {
	off = min(max(off, 0), e.Buf.Len())
	if !e.wrap.on {
		line, _ := e.Buf.LineOf(off)
		if _, hidden := e.hiddenAt(line); hidden {
			return 0, 0, false
		}
		row = e.visIndex(line) - e.visIndex(e.top)
		if row < 0 || row >= e.visLines {
			return 0, 0, false
		}
		return e.gutterW + int(e.colX(e.displayCol(off))), row, true
	}
	ln, k := e.offsetRow(off, end)
	if _, hidden := e.hiddenAt(ln); hidden || before(ln, k, e.top, e.wrap.topSub) {
		return 0, 0, false
	}
	row = e.rowsBetween(e.top, e.wrap.topSub, ln, k, e.visLines)
	if row >= e.visLines {
		return 0, 0, false
	}
	starts, ind := e.lineRows(ln)
	g := e.rowGeomOf(ln, k, starts, ind)
	_, col := e.Buf.LineOf(off)
	x = e.gutterW + int(float32(e.colOf[min(col, len(e.colOf)-1)]-g.base)*float32(e.advance)/64)
	return x, row, true
}

// cursorRow returns the screen row geometry of a cursor's head and lays out
// its line.
func (e *Editor) cursorRow(c cursor) rowGeom {
	ln, col := e.Buf.LineOf(c.head)
	starts, ind := e.lineRows(ln)
	return e.rowGeomOf(ln, rowOf(starts, col, c.end), starts, ind)
}

// vertTarget is where a vertical move of n screen rows takes cursor c: the
// offset, its end flag and the column the move keeps (c.pref, or the
// cursor's column on its row). ok is false when the move runs past the
// first or last row; then off is the start or the end of the text.
func (e *Editor) vertTarget(c cursor, n int) (off int, end bool, pref int, ok bool) {
	g := e.cursorRow(c)
	pref = c.pref
	if pref < 0 {
		pref = e.colOf[c.head-g.start] - g.base
	}
	ln, k, rest := e.stepRows(g.ln, g.k, n)
	if rest != 0 {
		if n < 0 {
			return 0, false, pref, false
		}
		return e.Buf.Len(), false, pref, false
	}
	starts, ind := e.lineRows(ln)
	t := e.rowGeomOf(ln, k, starts, ind)
	o := e.offsetIn(t.lo, t.hi, t.base+pref)
	return t.start + o, !t.last && o == t.hi, pref, true
}

// wrapHome is Home on a wrapped line, as in VS Code: on a row after the
// first it goes to the start of the row, unless the caret is there already;
// ok false leaves the move to the usual Home of the line.
func (e *Editor) wrapHome(c cursor) (int, bool) {
	if !e.wrap.on {
		return 0, false
	}
	g := e.cursorRow(c)
	if g.k == 0 || c.head == g.start+g.lo {
		return 0, false
	}
	return g.start + g.lo, true
}

// wrapEnd is End on a wrapped line: on a row before the last it goes to the
// end of the row, unless the caret is there already.
func (e *Editor) wrapEnd(c cursor) (int, bool) {
	if !e.wrap.on {
		return 0, false
	}
	g := e.cursorRow(c)
	if g.last || c.head == g.start+g.hi && c.end {
		return 0, false
	}
	return g.start + g.hi, true
}

// linesOnScreen is how many lines the view shows: the rows, or with
// wrapping the lines the last layout showed a row of.
func (e *Editor) linesOnScreen() int {
	if e.wrap.on && e.wrap.shown > 0 {
		return e.wrap.shown
	}
	return max(e.visLines, 1)
}

// setTop makes line the first line on screen, from its first row.
func (e *Editor) setTop(line int) {
	e.top = line
	e.wrap.topSub = 0
}

// StepScreen moves n screen rows from offset pos, for the Vim mode's gj
// and gk: the result is on the same screen column where the row is long
// enough, else on its last character. ok is false without wrapping.
func (e *Editor) StepScreen(pos, n int) (int, bool) {
	if !e.wrap.on || e.visLines <= 0 {
		return 0, false
	}
	c := cursor{head: min(max(pos, 0), e.Buf.Len()), pref: -1}
	g := e.cursorRow(c)
	pref := e.colOf[c.head-g.start] - g.base
	ln, k, rest := e.stepRows(g.ln, g.k, n)
	if rest == n {
		return pos, true // no row to go to
	}
	starts, ind := e.lineRows(ln)
	t := e.rowGeomOf(ln, k, starts, ind)
	o := e.offsetIn(t.lo, t.hi, t.base+pref)
	if o == t.hi && o > t.lo {
		// Normal mode sits on a character: the last one of the row.
		_, size := utf8.DecodeLastRune(e.line[t.lo:o])
		o -= max(size, 1)
		for o > t.lo && e.colOf[o-1] == e.colOf[o] {
			o--
		}
	}
	return t.start + o, true
}
