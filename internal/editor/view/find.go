package view

import (
	"bytes"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/search"
)

// Find and replace.
//
// The editor does not own the find bar (the IDE window does); it offers what
// the bar needs: highlighting the matches on screen, stepping from the caret to
// the next and previous match, selecting every match as a caret, replacing one
// match or all of them (all as one undo step), and a counter that can run off
// the UI goroutine.
//
// Everything is linear: stepping searches from the caret (a window around it
// for the previous match), the highlight covers the visible lines only, and
// the counter stops at search.MaxMatches. The matcher is RE2 (see package
// search), so no pattern can make any of it slow.

// maxHighlightBytes bounds the text searched for the highlight of one frame
// (a minified one-line file must not make every frame a search of megabytes).
const maxHighlightBytes = 1 << 20

// maxStepwise is the number of replacements above which replace all makes one
// edit of the whole stretch instead of one edit per match.
const maxStepwise = 50000

// findState is what the editor keeps for find.
type findState struct {
	m *search.Matcher // highlighted; nil for none

	scope    bool // matches are looked for in [sLo, sHi) only
	sLo, sHi int

	snap    []byte // the text at snapVer, for stepping
	snapVer uint64
	snapBuf *buffer.Buffer
	hasSnap bool

	hl struct { // the highlight of the visible lines
		ok       bool
		ver      uint64
		m        *search.Matcher
		from, to int
		scope    bool
		sLo, sHi int
		spans    []search.Span
	}
}

// SetFind makes the editor highlight the matches of m on the screen and in the
// minimap. nil removes the highlight and frees the copy of the text that
// stepping keeps.
func (e *Editor) SetFind(m *search.Matcher) {
	f := &e.find
	f.m, f.hl.ok = m, false
	if m == nil {
		f.snap, f.hasSnap = nil, false
		f.hl.spans = nil
	}
	e.mm.dirty = true
}

// Finding returns the matcher set with SetFind.
func (e *Editor) Finding() *search.Matcher { return e.find.m }

// SetFindScope limits find to the bytes [lo, hi) (find in selection). The range
// follows edits.
func (e *Editor) SetFindScope(lo, hi int) {
	n := e.Buf.Len()
	lo, hi = min(max(lo, 0), n), min(max(hi, 0), n)
	e.find.scope, e.find.sLo, e.find.sHi = hi > lo, lo, max(hi, lo)
	e.find.hl.ok = false
	e.mm.dirty = true
}

// ClearFindScope makes find look at the whole text again.
func (e *Editor) ClearFindScope() {
	e.find.scope = false
	e.find.hl.ok = false
	e.mm.dirty = true
}

// FindScope returns the range find is limited to.
func (e *Editor) FindScope() (lo, hi int, ok bool) {
	return e.find.sLo, e.find.sHi, e.find.scope
}

// shiftFind keeps the scope on the same text through an edit.
func (e *Editor) shiftFind(ed buffer.Edit) {
	f := &e.find
	f.hl.ok = false
	if f.m != nil {
		e.mm.dirty = true
	}
	if !f.scope || ed.Deleted == 0 && ed.Added == 0 {
		return
	}
	end := ed.Start + ed.Deleted
	delta := ed.Added - ed.Deleted
	switch {
	case end <= f.sLo: // before the scope
		f.sLo += delta
		f.sHi += delta
	case ed.Start >= f.sHi: // after it
	default: // inside or overlapping: the scope grows or shrinks with it
		if ed.Start < f.sLo {
			f.sLo = ed.Start
		}
		f.sHi = max(f.sHi+delta, f.sLo)
	}
	f.sLo, f.sHi = max(f.sLo, 0), max(f.sHi, f.sLo)
}

// text returns the text as it is now, copied once per version.
func (e *Editor) text() []byte {
	f := &e.find
	if !f.hasSnap || f.snapVer != e.Buf.Version() || f.snapBuf != e.Buf {
		f.snap, f.snapVer, f.snapBuf, f.hasSnap = e.Buf.Bytes(), e.Buf.Version(), e.Buf, true
	}
	return f.snap
}

// bounds returns the range find works on.
func (e *Editor) bounds() (lo, hi int) {
	if f := &e.find; f.scope {
		return min(f.sLo, e.Buf.Len()), min(f.sHi, e.Buf.Len())
	}
	return 0, e.Buf.Len()
}

// selectSpan makes [s, t) the only selection and shows it, in the middle of the
// window when it was out of sight.
func (e *Editor) selectSpan(s, t int) {
	e.box = nil
	e.carets = append(e.carets[:0], cursor{anchor: s, head: t, pref: -1, prim: true})
	e.primary = 0
	line, _ := e.Buf.LineOf(s)
	if e.visLines > 0 {
		if _, hidden := e.hiddenAt(line); !hidden {
			tv, lv := e.visIndex(e.top), e.visIndex(line)
			if n := e.linesOnScreen(); lv < tv || lv >= tv+n {
				e.setTop(e.lineOfVis(max(lv-n/2, 0)))
			}
		}
	}
	e.revealCarets()
}

// FindNext selects the first match of m after the selection (or at the caret),
// going round to the start when there is none after it. found is false when
// there is no match at all; wrapped says the search passed the end.
func (e *Editor) FindNext(m *search.Matcher) (found, wrapped bool) {
	lo, hi := e.bounds()
	if hi <= lo {
		return false, false
	}
	data := e.text()[lo:hi]
	from := min(max(e.prim().hi()-lo, 0), len(data))
	s, t, ok := m.Find(data, from)
	if !ok {
		if s, t, ok = m.Find(data, 0); !ok {
			return false, false
		}
		wrapped = true
	}
	e.selectSpan(lo+s, lo+t)
	return true, wrapped
}

// FindPrev selects the last match that starts before the selection, going round
// to the end when there is none.
func (e *Editor) FindPrev(m *search.Matcher) (found, wrapped bool) {
	lo, hi := e.bounds()
	if hi <= lo {
		return false, false
	}
	data := e.text()[lo:hi]
	before := min(max(e.prim().lo()-lo, 0), len(data))
	s, t, ok := m.FindLast(data, before)
	if !ok {
		if s, t, ok = m.FindLast(data, len(data)+1); !ok {
			return false, false
		}
		wrapped = true
	}
	e.selectSpan(lo+s, lo+t)
	return true, wrapped
}

// FindFrom selects the first match of m that starts at or after offset, going
// round to the start when there is none: the incremental search while the user
// types the pattern.
func (e *Editor) FindFrom(m *search.Matcher, offset int) (found bool) {
	lo, hi := e.bounds()
	if hi <= lo {
		return false
	}
	data := e.text()[lo:hi]
	s, t, ok := m.Find(data, min(max(offset-lo, 0), len(data)))
	if !ok {
		if s, t, ok = m.Find(data, 0); !ok {
			return false
		}
	}
	e.selectSpan(lo+s, lo+t)
	return true
}

// SelectAllMatches puts a caret with a selection on every match of m (at most
// maxCarets), like Ctrl+Shift+L does for the word at the caret. It returns the
// number of matches. The one at or after the old caret is the primary caret.
func (e *Editor) SelectAllMatches(m *search.Matcher) int {
	lo, hi := e.bounds()
	if hi <= lo {
		return 0
	}
	spans, _ := m.FindAll(e.text()[lo:hi], maxCarets)
	if len(spans) == 0 {
		return 0
	}
	at := e.prim().lo()
	pi := len(spans) - 1
	for i, sp := range spans {
		if lo+sp.End > at {
			pi = i
			break
		}
	}
	sels := make([]buffer.Sel, len(spans))
	for i, sp := range spans {
		sels[i] = buffer.Sel{Anchor: lo + sp.Start, Head: lo + sp.End}
	}
	e.box = nil
	e.setSelsPrimary(sels, pi)
	e.revealCarets()
	return len(spans)
}

// MatchLister returns a function that lists the matches of m in the text as it
// is now (in the scope, if there is one), offsets in the whole text, at most
// search.MaxMatches. The function reads a copy and may run on another
// goroutine.
func (e *Editor) MatchLister(m *search.Matcher) func() search.MatchList {
	lo, hi := e.bounds()
	if hi <= lo {
		return func() search.MatchList { return search.MatchList{} }
	}
	data := e.text()[lo:hi]
	return func() search.MatchList {
		l := m.Count(data)
		if lo > 0 {
			for i := range l.Spans {
				l.Spans[i].Start += lo
				l.Spans[i].End += lo
			}
		}
		return l
	}
}

// ReplaceNext replaces the selection with the replacement when the selection is
// a match of the template's pattern, and then selects the next match. When the
// selection is not a match it only selects the next one. replaced says whether
// something was replaced; found whether a match is selected now.
func (e *Editor) ReplaceNext(t *search.Template) (replaced, found, wrapped bool) {
	lo, hi := e.bounds()
	p := e.prim()
	if p.lo() < p.hi() && p.lo() >= lo && p.hi() <= hi {
		data := e.text()[lo:hi]
		if text, ok := t.ReplaceAt(data, p.lo()-lo, p.hi()-lo); ok {
			s, t0 := p.lo(), p.hi()
			e.edit(s, t0, eolText(text), buffer.Other)
			replaced = true
		}
	}
	found, wrapped = e.FindNext(t.Matcher())
	return replaced, found, wrapped
}

// ReplaceAll replaces every match in the text (or the scope) as one undo step
// and returns how many there were. The caret ends after the last replacement.
func (e *Editor) ReplaceAll(t *search.Template) int {
	lo, hi := e.bounds()
	if hi <= lo {
		return 0
	}
	data := e.text()[lo:hi]
	rs, _ := t.ReplaceAll(data)
	if len(rs) == 0 {
		return 0
	}
	e.box = nil
	for i := range rs {
		rs[i].Text = eolText(rs[i].Text)
	}
	before := e.selsSnapshot()
	var after []buffer.Sel
	e.own++
	defer func() { e.own-- }()
	e.Buf.BatchSel(buffer.Other, before, func() []buffer.Sel {
		if len(rs) > maxStepwise {
			first, last := rs[0].Start, rs[len(rs)-1].End
			merged := search.Apply(data[first:last], shiftReplacements(rs, first))
			e.rawEdit(lo+first, lo+last, merged)
			after = []buffer.Sel{{Anchor: lo + first + len(merged), Head: lo + first + len(merged)}}
			return after
		}
		for i := len(rs) - 1; i >= 0; i-- {
			e.rawEdit(lo+rs[i].Start, lo+rs[i].End, rs[i].Text)
		}
		shift := 0
		for _, r := range rs[:len(rs)-1] {
			shift += len(r.Text) - (r.End - r.Start)
		}
		at := lo + rs[len(rs)-1].Start + shift + len(rs[len(rs)-1].Text)
		after = []buffer.Sel{{Anchor: at, Head: at}}
		return after
	})
	e.setSels(after)
	e.revealCarets()
	return len(rs)
}

// ReplaceSpans replaces the given ranges of the whole text (ascending, not
// overlapping, offsets in the buffer) as one undo step and returns how many.
// The caret keeps its place. Each range is its own edit, so the lines between
// two ranges keep their marks and folds; only above maxStepwise ranges is the
// whole stretch one edit.
func (e *Editor) ReplaceSpans(rs []search.Replacement) int {
	if len(rs) == 0 {
		return 0
	}
	e.box = nil
	before := e.selsSnapshot()
	var after []buffer.Sel
	e.own++
	defer func() { e.own-- }()
	e.Buf.BatchSel(buffer.Other, before, func() []buffer.Sel {
		if len(rs) > maxStepwise {
			first, last := rs[0].Start, rs[len(rs)-1].End
			merged := search.Apply(e.text()[first:last], shiftReplacements(rs, first))
			e.rawEdit(first, last, merged)
		} else {
			for i := len(rs) - 1; i >= 0; i-- {
				e.rawEdit(rs[i].Start, rs[i].End, rs[i].Text)
			}
		}
		// Keep the carets where they were, moved by what changed before them.
		for _, sel := range before {
			shift := 0
			for _, r := range rs {
				if r.End <= sel.Head {
					shift += len(r.Text) - (r.End - r.Start)
				}
			}
			h := min(max(sel.Head+shift, 0), e.Buf.Len())
			after = append(after, buffer.Sel{Anchor: h, Head: h})
		}
		return after
	})
	e.setSels(after)
	return len(rs)
}

func shiftReplacements(rs []search.Replacement, by int) []search.Replacement {
	out := make([]search.Replacement, len(rs))
	for i, r := range rs {
		out[i] = search.Replacement{Start: r.Start - by, End: r.End - by, Text: r.Text}
	}
	return out
}

// FindSeed returns the text the find bar starts with: the selection when it is
// one line, else the word at the caret. multiline reports a selection over
// several lines, which the bar takes as the scope of the search.
func (e *Editor) FindSeed() (text string, multiline bool) {
	p := e.prim()
	if p.lo() < p.hi() {
		sel := e.Buf.Slice(p.lo(), p.hi(), nil)
		if bytes.IndexByte(sel, '\n') >= 0 {
			return "", true
		}
		if len(sel) <= search.MaxPattern {
			return string(sel), false
		}
		return "", false
	}
	if s, t, ok := e.wordAt(p.head); ok && t-s <= search.MaxPattern {
		return string(e.Buf.Slice(s, t, nil)), false
	}
	return "", false
}

// ---- the highlight ----

// spansIn returns the matches of the current finder in [from, to), which must
// start at a line start and end at a line end.
func (e *Editor) spansIn(from, to int) []search.Span {
	f := &e.find
	if f.m == nil {
		return nil
	}
	if f.scope {
		from, to = max(from, f.sLo), min(to, f.sHi)
		if from >= to {
			return nil
		}
		// Inside a scope the search treats its start as a line start.
	}
	if to-from > maxHighlightBytes {
		to = from + maxHighlightBytes
	}
	spans, _ := f.m.FindAll(e.Buf.Slice(from, to, nil), 5000)
	for i := range spans {
		spans[i].Start += from
		spans[i].End += from
	}
	return spans
}

// visibleMatches returns the matches on the lines in view (a cached list).
func (e *Editor) visibleMatches(lines int) []search.Span {
	f := &e.find
	if f.m == nil || e.visLines <= 0 {
		return nil
	}
	last := e.top
	for r := 0; r <= e.visLines; r++ {
		n := e.nextVisible(last)
		if n >= lines {
			break
		}
		last = n
	}
	from, to := e.Buf.LineStart(e.top), e.Buf.LineEnd(last)
	h := &f.hl
	if h.ok && h.ver == e.Buf.Version() && h.m == f.m && h.from == from && h.to == to &&
		h.scope == f.scope && h.sLo == f.sLo && h.sHi == f.sHi {
		return h.spans
	}
	h.spans = e.spansIn(from, to)
	h.ok, h.ver, h.m, h.from, h.to = true, e.Buf.Version(), f.m, from, to
	h.scope, h.sLo, h.sHi = f.scope, f.sLo, f.sHi
	return h.spans
}

// mmFindMarks draws a tick at the right edge of the minimap for every line row
// that holds a match of find.
func (e *Editor) mmFindMarks() {
	m, f := &e.mm, &e.find
	if f.m == nil || m.img == nil {
		return
	}
	lines := e.Buf.Lines()
	first := e.lineOfVis(m.top)
	last, line := first, first
	for r := 0; r < m.rows && line < lines; r++ {
		last, line = line, e.nextVisible(line)
	}
	spans := e.spansIn(e.Buf.LineStart(first), e.Buf.LineEnd(last))
	if len(spans) == 0 {
		return
	}
	col := e.Style.FindMatch
	x0, x1 := m.w-3*m.cell, m.w-m.cell
	k := 0
	line = first
	for r := 0; r < m.rows && line < lines; r++ {
		ls, le := e.Buf.LineStart(line), e.Buf.LineEnd(line)
		for k < len(spans) && spans[k].End <= ls {
			k++
		}
		if k < len(spans) && spans[k].Start <= le {
			for y := r * m.cellH; y < (r+1)*m.cellH && y < m.img.Rect.Dy(); y++ {
				row := m.img.Pix[y*m.img.Stride:]
				for x := x0; x < x1 && x >= 0 && x < m.w; x++ {
					row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = col.R, col.G, col.B, 0xff
				}
			}
		}
		line = e.nextVisible(line)
	}
}
