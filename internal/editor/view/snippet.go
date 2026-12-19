package view

import (
	"slices"

	"gioui.org/io/key"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/macro"
	"pagezero/internal/snippet"
)

// Snippets with tab stops.
//
// Inserting a snippet is one edit, so one undo step. The snippet then stays
// "active": the editor knows where each tab stop is (the ranges move with
// every edit of the buffer) and puts one cursor on every place of the current
// stop. These are ordinary multiple cursors, so typing edits all mirrors
// together. Tab and Shift+Tab move to the next and the previous stop. The
// mode ends at the last stop, with Escape, when a cursor leaves the text of
// the snippet, and with undo.

// snipSession is an active snippet.
type snipSession struct {
	stops  []snipStop
	cur    int
	lo, hi int // the text of the snippet
}

type snipStop struct {
	ranges  []snippet.Range // absolute byte offsets, ascending
	choices []string
}

// SnippetActive reports whether a snippet is being filled in (Tab moves to
// its next tab stop).
func (e *Editor) SnippetActive() bool { return e.snip != nil }

// EndSnippet leaves the snippet mode; the text and the cursors stay.
func (e *Editor) EndSnippet() { e.snip = nil }

// SnippetOK reports whether a snippet can be inserted now: the text is not
// read only and, in the Vim mode, the mode is insert.
func (e *Editor) SnippetOK() bool {
	return !e.Buf.ReadOnly() && (e.vim.m == nil || e.vimInserting())
}

// InsertSnippet puts a snippet in place of the primary cursor's selection
// (at the cursor when it has none), with the indentation of the line on its
// other lines, and starts the snippet mode at its first tab stop. The other
// cursors are dropped. It reports whether it inserted.
func (e *Editor) InsertSnippet(t *snippet.Template) bool {
	p := e.prim()
	if !e.insertSnippetAt(t, p.lo(), p.hi()) {
		return false
	}
	e.macroCompletion(macro.KindSnippet, t.Body, 0)
	return true
}

func (e *Editor) insertSnippetAt(t *snippet.Template, start, end int) bool {
	if t == nil || !e.SnippetOK() {
		return false
	}
	e.snip, e.cmp, e.box = nil, nil, nil
	start = min(max(start, 0), e.Buf.Len())
	end = min(max(end, start), e.Buf.Len())
	line, _ := e.Buf.LineOf(start)
	ls := e.Buf.LineStart(line)
	ind := ls
	for ind < start && isBlank(e.Buf.ByteAt(ind)) {
		ind++
	}
	text, at := indentBody(t.Text, e.Buf.Slice(ls, ind, nil))
	ver := e.Buf.Version()
	e.edit(start, end, text, buffer.Other)
	if e.Buf.Version() == ver {
		return false
	}
	s := &snipSession{lo: start, hi: start + len(text)}
	for _, st := range t.Stops {
		ss := snipStop{choices: st.Choices}
		for _, r := range st.Ranges {
			ss.ranges = append(ss.ranges, snippet.Range{Start: start + at[r.Start], End: start + at[r.End]})
		}
		s.stops = append(s.stops, ss)
	}
	e.snip = s
	e.snipSelect()
	return true
}

// indentBody puts indent after every line break of text except before an
// empty line, and returns, for every byte offset of text (and its end), the
// offset in the result.
func indentBody(text string, indent []byte) ([]byte, []int) {
	out := make([]byte, 0, len(text)+len(indent)*4)
	at := make([]int, len(text)+1)
	for i := 0; i < len(text); i++ {
		if i > 0 && text[i-1] == '\n' && text[i] != '\n' {
			out = append(out, indent...)
		}
		at[i] = len(out)
		out = append(out, text[i])
	}
	at[len(text)] = len(out)
	return out, at
}

// snipSelect puts the cursors on the current stop; the last stop ends the
// mode.
func (e *Editor) snipSelect() {
	s := e.snip
	if s == nil {
		return
	}
	st := s.stops[s.cur]
	sels := make([]buffer.Sel, len(st.ranges))
	for i, r := range st.ranges {
		sels[i] = buffer.Sel{Anchor: r.Start, Head: r.End}
	}
	e.box = nil
	e.setSelsPrimary(sels, 0)
	e.revealCarets()
	if s.cur == len(s.stops)-1 {
		e.snip = nil
	}
}

// snipStep moves to the next (dir 1) or the previous (dir -1) tab stop.
func (e *Editor) snipStep(dir int) {
	s := e.snip
	s.cur = min(max(s.cur+dir, 0), len(s.stops)-1)
	e.snipSelect()
}

// snipKey handles Tab, Shift+Tab, Escape and, on a stop with choices, Up and
// Down while a snippet is active. It reports whether it used the key.
func (e *Editor) snipKey(ev key.Event) bool {
	if e.snip == nil || e.cmp != nil {
		return false
	}
	if e.vim.m != nil && !e.vimInserting() {
		return false
	}
	switch {
	case ev.Name == key.NameTab && (ev.Modifiers == 0 || ev.Modifiers == key.ModShift):
		if ev.Modifiers == key.ModShift {
			e.snipStep(-1)
		} else {
			e.snipStep(1)
		}
		return true
	case ev.Name == key.NameEscape && ev.Modifiers == 0:
		e.snip = nil
		if e.vim.m != nil {
			return false // the Vim mode leaves insert mode
		}
		e.CollapseCarets()
		return true
	case (ev.Name == key.NameUpArrow || ev.Name == key.NameDownArrow) && ev.Modifiers == 0:
		st := e.snip.stops[e.snip.cur]
		if len(st.choices) < 2 {
			return false
		}
		d := 1
		if ev.Name == key.NameUpArrow {
			d = -1
		}
		e.snipChoice(d)
		return true
	}
	return false
}

// snipChoice replaces the text of the current stop by the next or previous
// choice.
func (e *Editor) snipChoice(d int) {
	s := e.snip
	st := s.stops[s.cur]
	n := len(st.choices)
	r0 := st.ranges[0]
	cur := string(e.Buf.Slice(r0.Start, r0.End, nil))
	i := slices.Index(st.choices, cur)
	if i < 0 {
		i = 0
	}
	next := []byte(st.choices[((i+d)%n+n)%n])
	rs := make([]repl, len(st.ranges))
	for j, r := range st.ranges {
		rs[j] = repl{r.Start, r.End, next}
	}
	e.replaceAll(rs, buffer.Other)
	if e.snip != nil {
		e.snipSelect()
	}
}

// snipCheck ends the mode when a cursor has left the text of the snippet.
func (e *Editor) snipCheck() {
	s := e.snip
	if s == nil {
		return
	}
	for _, c := range e.carets {
		if c.lo() < s.lo || c.hi() > s.hi {
			e.snip = nil
			return
		}
	}
}

// snipShift moves the ranges of the active snippet with an edit of the
// buffer. Text typed at an edge of the current stop belongs to it; at an edge
// of another stop it does not.
func (e *Editor) snipShift(ed buffer.Edit) {
	s := e.snip
	if s == nil || ed.Deleted == 0 && ed.Added == 0 {
		return
	}
	for i := range s.stops {
		active := i == s.cur
		rs := s.stops[i].ranges
		for j := range rs {
			rs[j].Start = snipMap(rs[j].Start, ed, false, active)
			rs[j].End = max(snipMap(rs[j].End, ed, true, active), rs[j].Start)
		}
	}
	s.lo = snipMap(s.lo, ed, false, true)
	s.hi = max(snipMap(s.hi, ed, true, true), s.lo)
}

// snipMap moves offset p with the edit ed. isEnd says p ends a range;
// grow says that the range takes in text inserted at its edges.
func snipMap(p int, ed buffer.Edit, isEnd, grow bool) int {
	end := ed.Start + ed.Deleted
	switch {
	case p < ed.Start:
		return p
	case p == ed.Start && ed.Deleted == 0:
		if isEnd == grow {
			return p + ed.Added
		}
		return p
	case p >= end:
		return p + ed.Added - ed.Deleted
	case isEnd:
		return ed.Start + ed.Added
	}
	return ed.Start
}
