package view

import (
	"bytes"
	"sort"

	"pagezero/internal/editor/buffer"
)

// Multiple carets.
//
// The editor holds a sorted list of non-overlapping cursors. One of them is
// the primary one: the caret that the status bar, scrolling and the
// Caret/Selection accessors refer to. Every command works on all cursors; the
// edits of one command are applied from the last cursor to the first, so the
// offsets of the others stay valid, and form one undo step that restores the
// cursors. Cursors that overlap after a command merge.

// maxCarets bounds the cursors that "select all occurrences" creates.
const maxCarets = 100000

// cursor is one caret with its selection.
type cursor struct {
	anchor, head int  // byte offsets; the selection is between them
	pref         int  // display column kept by up/down moves, -1 for none
	prim         bool // the primary cursor
	// end shows a head at a break of a wrapped line at the end of the row
	// before the break instead of at the start of the next one.
	end bool
}

func (c cursor) lo() int     { return min(c.anchor, c.head) }
func (c cursor) hi() int     { return max(c.anchor, c.head) }
func (c cursor) empty() bool { return c.anchor == c.head }

// normalize sorts the cursors and merges those that overlap or touch with an
// empty one, then finds the primary one again.
func (e *Editor) normalize() {
	cs := e.carets
	sorted := true
	for i := 1; i < len(cs); i++ {
		if cs[i].lo() < cs[i-1].lo() || cs[i].lo() == cs[i-1].lo() && cs[i].hi() < cs[i-1].hi() {
			sorted = false
			break
		}
	}
	if !sorted {
		sort.SliceStable(cs, func(i, j int) bool {
			if cs[i].lo() != cs[j].lo() {
				return cs[i].lo() < cs[j].lo()
			}
			return cs[i].hi() < cs[j].hi()
		})
	}
	out := cs[:0]
	for _, c := range cs {
		if n := len(out); n > 0 {
			p := &out[n-1]
			if c.lo() < p.hi() || c.lo() == p.hi() && (p.empty() || c.empty()) {
				lo, hi := min(p.lo(), c.lo()), max(p.hi(), c.hi())
				if c.head < c.anchor {
					p.anchor, p.head = hi, lo
				} else {
					p.anchor, p.head = lo, hi
				}
				p.prim = p.prim || c.prim
				p.pref = -1
				continue
			}
		}
		out = append(out, c)
	}
	e.carets = out
	e.primary = 0
	for i := range out {
		if out[i].prim {
			e.primary = i
		}
	}
	// Exactly one primary cursor.
	for i := range out {
		out[i].prim = i == e.primary
	}
}

// selsSnapshot returns the cursors as buffer selections.
func (e *Editor) selsSnapshot() []buffer.Sel {
	out := make([]buffer.Sel, len(e.carets))
	for i, c := range e.carets {
		out[i] = buffer.Sel{Anchor: c.anchor, Head: c.head}
	}
	return out
}

// setSels replaces the cursors; the last one becomes the primary one.
func (e *Editor) setSels(sels []buffer.Sel) { e.setSelsPrimary(sels, len(sels)-1) }

// setSelsPrimary replaces the cursors; sels[pi] becomes the primary one.
func (e *Editor) setSelsPrimary(sels []buffer.Sel, pi int) {
	n := e.Buf.Len()
	e.carets = e.carets[:0]
	for _, s := range sels {
		e.carets = append(e.carets, cursor{anchor: min(max(s.Anchor, 0), n), head: min(max(s.Head, 0), n), pref: -1})
	}
	if len(e.carets) == 0 {
		e.carets = append(e.carets, cursor{pref: -1})
	}
	e.carets[min(max(pi, 0), len(e.carets)-1)].prim = true
	e.normalize()
}

// Carets returns the cursors of the editor, ascending; the primary one is
// the last that was added or moved.
func (e *Editor) Carets() []buffer.Sel { return e.selsSnapshot() }

// SetCarets replaces all cursors. Offsets are clamped to the text; the last
// one becomes the primary cursor. Folds that hide a cursor are opened.
func (e *Editor) SetCarets(sels []buffer.Sel) {
	e.box = nil
	e.snip = nil
	e.setSels(sels)
	e.revealCarets()
}

// CaretCount returns the number of cursors.
func (e *Editor) CaretCount() int { return len(e.carets) }

// AddCaret adds a cursor at offset, or removes the empty one that is there
// when others remain.
func (e *Editor) AddCaret(offset int) {
	e.box = nil
	offset = min(max(offset, 0), e.Buf.Len())
	if len(e.carets) > 1 {
		for i, c := range e.carets {
			if c.empty() && c.head == offset {
				e.carets = append(e.carets[:i], e.carets[i+1:]...)
				e.carets[len(e.carets)-1].prim = true
				e.normalize()
				return
			}
		}
	}
	for i := range e.carets {
		e.carets[i].prim = false
	}
	e.carets = append(e.carets, cursor{anchor: offset, head: offset, pref: -1, prim: true})
	e.normalize()
	e.revealCarets()
}

// CollapseCarets keeps only the primary cursor (Esc).
func (e *Editor) CollapseCarets() {
	e.box = nil
	e.snip = nil
	if len(e.carets) > 1 {
		p := e.carets[e.primary]
		e.carets = append(e.carets[:0], p)
		e.primary = 0
	}
}

// revealCarets unfolds folds that hide a cursor and scrolls to the primary one.
func (e *Editor) revealCarets() {
	for _, c := range e.carets {
		line, _ := e.Buf.LineOf(c.head)
		if _, hidden := e.hiddenAt(line); hidden {
			e.RevealLine(line)
		}
	}
	e.ensureVisible()
	e.reveal = e.visLines <= 0
}

func (e *Editor) prim() *cursor { return &e.carets[e.primary] }

// eachCursor runs f on every cursor, then merges overlapping ones.
func (e *Editor) eachCursor(f func(c *cursor)) {
	for i := range e.carets {
		f(&e.carets[i])
	}
	e.normalize()
	e.ensureVisible()
}

// moveCursor moves the head of c to off; with extend the anchor stays.
func (e *Editor) moveCursor(c *cursor, off int, extend bool) {
	c.head = e.settleHead(c.head, min(max(off, 0), e.Buf.Len()))
	if !extend {
		c.anchor = c.head
	}
	c.pref = -1
	c.end = false
}

// settleHead keeps a move out of folded lines: a move that lands in hidden
// lines continues past the fold (forward) or stops at its header (back).
func (e *Editor) settleHead(from, to int) int {
	line, _ := e.Buf.LineOf(to)
	r, ok := e.hiddenAt(line)
	if !ok {
		return to
	}
	if to >= from {
		if r.e+1 >= e.Buf.Lines() {
			return e.Buf.LineEnd(r.s - 1)
		}
		return e.Buf.LineStart(r.e + 1)
	}
	return e.Buf.LineEnd(r.s - 1)
}

// repl is one replacement of a multi-cursor edit.
type repl struct {
	start, end int
	text       []byte
}

// replaceAll applies replacements, ascending and not overlapping, as one
// step: the cursors become empty carets after the new texts. Text must have
// LF line ends.
func (e *Editor) replaceAll(rs []repl, kind buffer.Kind) {
	e.box = nil
	if len(rs) == 0 {
		return
	}
	if len(rs) == 1 && len(e.carets) == 1 {
		e.edit(rs[0].start, rs[0].end, rs[0].text, kind)
		return
	}
	before := e.selsSnapshot()
	after := make([]buffer.Sel, len(rs))
	e.own++
	defer func() { e.own-- }()
	e.Buf.BatchSel(kind, before, func() []buffer.Sel {
		for i := len(rs) - 1; i >= 0; i-- {
			e.rawEdit(rs[i].start, rs[i].end, rs[i].text)
		}
		shift := 0
		for i, r := range rs {
			p := r.start + len(r.text) + shift
			after[i] = buffer.Sel{Anchor: p, Head: p}
			shift += len(r.text) - (r.end - r.start)
		}
		return after
	})
	pi := e.primary
	if len(rs) != len(before) {
		pi = len(rs) - 1 // ranges were merged: the cursors do not match one to one
	}
	e.setSelsPrimary(after, pi)
	e.ensureVisible()
}

// rawEdit changes the buffer and tells the highlighter; it never moves the
// cursors.
func (e *Editor) rawEdit(start, end int, text []byte) {
	line, _ := e.Buf.LineOf(start)
	endLine, _ := e.Buf.LineOf(end)
	e.own++
	_, err := e.Buf.Edit(start, end, text, buffer.Other)
	e.own--
	if err != nil {
		return
	}
	if e.HL != nil {
		e.HL.Edited(line, endLine-line, bytes.Count(text, []byte{'\n'}))
	}
}

// MoveLines moves the lines first..last (0-based) so that they begin at line
// to, as one undo step (see buffer.MoveLines): bookmarks, breakpoints and
// folds go with the lines, and Undo moves them back. The carets of this view
// stay; the caller places them. It reports whether the text changed.
func (e *Editor) MoveLines(first, last, to int) bool {
	if first == to || e.Buf.ReadOnly() {
		return false
	}
	lo, hi := min(first, to), max(first, to)+last-first+1
	end := e.Buf.Len()
	if hi < e.Buf.Lines() {
		end = e.Buf.LineStart(hi)
	}
	endLine, _ := e.Buf.LineOf(end)
	e.own++
	err := e.Buf.MoveLines(first, last, to)
	e.own--
	if err != nil {
		return false
	}
	if e.HL != nil {
		e.HL.Edited(lo, endLine-lo, endLine-lo)
	}
	return true
}

// eolText converts CR and CRLF in text to LF, which the buffer holds.
func eolText(b []byte) []byte {
	if bytes.IndexByte(b, '\r') < 0 {
		return b
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		switch {
		case b[i] == '\r' && i+1 < len(b) && b[i+1] == '\n':
		case b[i] == '\r':
			out = append(out, '\n')
		default:
			out = append(out, b[i])
		}
	}
	return out
}

// typeText replaces every selection with text, as typing does.
func (e *Editor) typeText(text []byte, kind buffer.Kind) {
	text = eolText(text)
	rs := make([]repl, len(e.carets))
	for i, c := range e.carets {
		rs[i] = repl{c.lo(), c.hi(), text}
		if !c.empty() && kind == buffer.Typing {
			kind = buffer.Other // replacing a selection is its own undo step
		}
	}
	e.replaceAll(rs, kind)
}

// pasteText pastes clipboard text. With as many lines as cursors each cursor
// gets one line.
func (e *Editor) pasteText(data []byte) {
	data = eolText(data)
	rs := make([]repl, len(e.carets))
	var parts [][]byte
	if len(e.carets) > 1 {
		trimmed := bytes.TrimSuffix(data, []byte{'\n'})
		if n := bytes.Count(trimmed, []byte{'\n'}) + 1; n == len(e.carets) {
			parts = bytes.Split(trimmed, []byte{'\n'})
		}
	}
	for i, c := range e.carets {
		t := data
		if parts != nil {
			t = parts[i]
		}
		rs[i] = repl{c.lo(), c.hi(), t}
	}
	e.replaceAll(rs, buffer.Other)
}

// deleteRanges deletes, per cursor, its selection or the range pick returns
// for an empty one. Ranges that overlap are merged.
func (e *Editor) deleteRanges(pick func(c cursor) (from, to int)) {
	var rs []repl
	for _, c := range e.carets {
		from, to := c.lo(), c.hi()
		if c.empty() {
			from, to = pick(c)
		}
		if n := len(rs); n > 0 && from <= rs[n-1].end {
			rs[n-1].end = max(rs[n-1].end, to)
			continue
		}
		rs = append(rs, repl{start: from, end: to})
	}
	e.replaceAll(rs, buffer.Deleting)
}

// newline inserts a line break with the indentation of the line, per cursor.
func (e *Editor) newline() {
	if e.autoOn() {
		if r, ok := e.autoNewline(e.carets[0]); ok {
			e.replaceAll([]repl{r}, buffer.Other)
			return
		}
	}
	rs := make([]repl, len(e.carets))
	for i, c := range e.carets {
		line, _ := e.Buf.LineOf(c.lo())
		start := e.Buf.LineStart(line)
		indent := start
		for indent < c.lo() && isBlank(e.Buf.ByteAt(indent)) {
			indent++
		}
		text := append([]byte{'\n'}, e.Buf.Slice(start, indent, nil)...)
		rs[i] = repl{c.lo(), c.hi(), text}
	}
	e.replaceAll(rs, buffer.Other)
}

// selectedText returns the selected texts joined by newlines.
func (e *Editor) selectedText() []byte {
	var out []byte
	first := true
	for _, c := range e.carets {
		if c.empty() {
			continue
		}
		if !first {
			out = append(out, '\n')
		}
		first = false
		out = e.Buf.Slice(c.lo(), c.hi(), out)
	}
	return out
}

// cutSelections deletes every non-empty selection.
func (e *Editor) cutSelections() {
	var rs []repl
	for _, c := range e.carets {
		if !c.empty() {
			rs = append(rs, repl{start: c.lo(), end: c.hi()})
		}
	}
	e.replaceAll(rs, buffer.Other)
}

// wordAt returns the identifier-like word around or at off, or ok false.
func (e *Editor) wordAt(off int) (start, end int, ok bool) {
	isWord := func(o int) bool { return o >= 0 && o < e.Buf.Len() && wordClass(e.Buf.ByteAt(o)) == 2 }
	start, end = off, off
	for isWord(start - 1) {
		start--
	}
	for isWord(end) {
		end++
	}
	return start, end, end > start
}

// forEachMatch calls f with the offset of every non-overlapping occurrence
// of needle in [from, to), ascending, until f returns false. It reads the
// text in chunks, so it is linear in the text however dense the matches are.
func (e *Editor) forEachMatch(needle []byte, from, to int, f func(at int) bool) {
	if len(needle) == 0 {
		return
	}
	const chunk = 64 << 10
	var buf []byte
	pos := from
	for pos+len(needle) <= to {
		end := min(pos+chunk+len(needle)-1, to)
		buf = e.Buf.Slice(pos, end, buf[:0])
		i := 0
		for {
			j := bytes.Index(buf[i:], needle)
			if j < 0 {
				break
			}
			at := pos + i + j
			if !f(at) {
				return
			}
			i += j + len(needle)
		}
		if end >= to {
			return
		}
		// Continue where an occurrence cannot have started in this chunk
		// yet; matches inside the overlap were found already.
		next := pos + max(i, len(buf)-len(needle)+1)
		pos = next
	}
}

// needle returns the text that Ctrl+D and Ctrl+Shift+L look for: the primary
// selection, or the word at the primary caret, which then becomes selected.
func (e *Editor) needle() (text []byte, ok bool) {
	p := e.prim()
	if !p.empty() {
		return e.Buf.Slice(p.lo(), p.hi(), nil), true
	}
	s, t, ok := e.wordAt(p.head)
	if !ok {
		return nil, false
	}
	p.anchor, p.head, p.pref = s, t, -1
	return e.Buf.Slice(s, t, nil), false
}

// AddNextOccurrence adds a cursor that selects the next occurrence of the
// selection (Ctrl+D). With an empty selection it selects the word at the
// caret instead.
func (e *Editor) AddNextOccurrence() {
	e.box = nil
	needle, haveSel := e.needle()
	if len(needle) == 0 {
		return
	}
	if !haveSel {
		e.ensureVisible()
		return
	}
	from := e.prim().hi()
	found := -1
	try := func(at int) bool {
		if e.overlapsCursor(at, at+len(needle)) {
			return true
		}
		found = at
		return false
	}
	e.forEachMatch(needle, from, e.Buf.Len(), try)
	if found < 0 { // wrap around
		e.forEachMatch(needle, 0, min(from+len(needle)-1, e.Buf.Len()), try)
	}
	if found < 0 {
		return
	}
	for i := range e.carets {
		e.carets[i].prim = false
	}
	e.carets = append(e.carets, cursor{anchor: found, head: found + len(needle), pref: -1, prim: true})
	e.normalize()
	e.revealCarets()
}

// overlapsCursor reports whether [s, t) overlaps a cursor's selection.
func (e *Editor) overlapsCursor(s, t int) bool {
	i := sort.Search(len(e.carets), func(i int) bool { return e.carets[i].hi() > s })
	return i < len(e.carets) && e.carets[i].lo() < t
}

// SelectAllOccurrences puts a cursor on every occurrence of the selection, or
// of the word at the caret (Ctrl+Shift+L).
func (e *Editor) SelectAllOccurrences() {
	e.box = nil
	needle, _ := e.needle()
	if len(needle) == 0 {
		return
	}
	var sels []buffer.Sel
	e.forEachMatch(needle, 0, e.Buf.Len(), func(at int) bool {
		sels = append(sels, buffer.Sel{Anchor: at, Head: at + len(needle)})
		return len(sels) < maxCarets
	})
	if len(sels) == 0 {
		return
	}
	// The primary cursor stays the occurrence that was selected.
	p := e.prim().lo()
	e.setSels(sels)
	for i := range e.carets {
		e.carets[i].prim = e.carets[i].lo() == p
	}
	e.normalize()
	e.revealCarets()
}

// AddCaretAbove adds a cursor on the line above each cursor, at the same
// display column (Ctrl+Alt+Up).
func (e *Editor) AddCaretAbove() { e.addCaretsVertically(-1) }

// AddCaretBelow adds a cursor on the line below each cursor.
func (e *Editor) AddCaretBelow() { e.addCaretsVertically(1) }

func (e *Editor) addCaretsVertically(dir int) {
	e.box = nil
	n := len(e.carets)
	added := make([]cursor, 0, n)
	for i := 0; i < n; i++ {
		c := e.carets[i]
		if e.wrap.on {
			off, end, pref, ok := e.vertTarget(c, dir)
			e.carets[i].pref = pref
			if ok {
				added = append(added, cursor{anchor: off, head: off, pref: pref, prim: c.prim, end: end})
			}
			continue
		}
		if c.pref < 0 {
			c.pref = e.displayCol(c.head)
			e.carets[i].pref = c.pref
		}
		line, _ := e.Buf.LineOf(c.head)
		var target int
		if dir < 0 {
			target = e.prevVisible(line)
		} else {
			target = e.nextVisible(line)
		}
		if target < 0 || target >= e.Buf.Lines() {
			continue
		}
		e.line = e.Buf.Line(target, e.line[:0])
		e.layoutLine(e.line)
		off := e.Buf.LineStart(target) + e.offsetAtCol(c.pref)
		added = append(added, cursor{anchor: off, head: off, pref: c.pref, prim: c.prim})
	}
	if len(added) == 0 {
		return
	}
	for i := range e.carets {
		e.carets[i].prim = false
	}
	e.carets = append(e.carets, added...)
	e.normalize()
	e.ensureVisible()
}

// box is a column selection: a rectangle of display columns over lines.
type box struct {
	aLine, aCol int // where the selection started
	hLine, hCol int // the moving corner
}

// ColumnSelect selects the rectangle between two corners given as line and
// display column (a tab counts as the columns it spans). Every line of the
// rectangle gets its own cursor; a line shorter than the rectangle gets an
// empty cursor at its end.
func (e *Editor) ColumnSelect(aLine, aCol, hLine, hCol int) {
	n := e.Buf.Lines()
	b := box{min(max(aLine, 0), n-1), max(aCol, 0), min(max(hLine, 0), n-1), max(hCol, 0)}
	e.box = &b
	e.applyBox()
}

// applyBox turns the box into cursors.
func (e *Editor) applyBox() {
	b := e.box
	l0, l1 := min(b.aLine, b.hLine), max(b.aLine, b.hLine)
	c0, c1 := min(b.aCol, b.hCol), max(b.aCol, b.hCol)
	e.carets = e.carets[:0]
	for l := l0; l <= l1; l++ {
		if _, hidden := e.hiddenAt(l); hidden {
			continue
		}
		e.line = e.Buf.Line(l, e.line[:0])
		e.layoutLine(e.line)
		start := e.Buf.LineStart(l)
		lo, hi := start+e.offsetNearCol(c0), start+e.offsetNearCol(c1)
		c := cursor{anchor: lo, head: hi, pref: b.hCol}
		if b.hCol < b.aCol {
			c.anchor, c.head = hi, lo
		}
		c.prim = l == b.hLine
		e.carets = append(e.carets, c)
	}
	if len(e.carets) == 0 {
		e.carets = append(e.carets, cursor{pref: -1, prim: true})
	}
	keep := e.box
	e.normalize()
	e.box = keep
	e.ensureVisible()
}

// offsetNearCol returns the byte offset in the laid-out line closest to
// display column col, rounding inside a tab to the nearer edge.
func (e *Editor) offsetNearCol(col int) int {
	best, bestD := 0, int(^uint(0)>>1)
	for i, c := range e.colOf {
		if i > 0 && e.colOf[i-1] == c {
			continue // inside a multi-byte rune
		}
		d := c - col
		if d < 0 {
			d = -d
		}
		if d < bestD || d == bestD && c < col {
			best, bestD = i, d
		}
		if c > col {
			break
		}
	}
	return best
}

// boxMove moves the corner of the column selection with the keyboard
// (Alt+Shift+arrows), starting one at the primary caret if there is none.
func (e *Editor) boxMove(dLine, dCol int) {
	if e.box == nil {
		p := e.prim()
		line, _ := e.Buf.LineOf(p.head)
		col := e.displayCol(p.head)
		e.box = &box{line, col, line, col}
		if !p.empty() {
			aLine, _ := e.Buf.LineOf(p.anchor)
			e.box.aLine, e.box.aCol = aLine, e.displayCol(p.anchor)
		}
	}
	b := e.box
	if dLine != 0 {
		b.hLine = min(max(e.stepVisible(b.hLine, dLine), 0), e.Buf.Lines()-1)
	}
	b.hCol = max(b.hCol+dCol, 0)
	e.applyBox()
}

// stepVisible moves n visible lines from line (n may be negative).
func (e *Editor) stepVisible(line, n int) int {
	v := e.visIndex(line) + n
	v = min(max(v, 0), e.visTotal()-1)
	return e.lineOfVis(v)
}
