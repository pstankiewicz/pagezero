package lsp

import (
	"sort"
	"unicode/utf8"
)

// Position is a protocol position: a 0-based line and a 0-based column in
// UTF-16 code units.
type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

// Range is a protocol range, end exclusive.
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// LineIndex finds the lines of a text once, in one pass, so that conversions
// between byte offsets and protocol positions cost a binary search plus a
// scan of one line. A line ends at LF, CRLF or a lone CR, as the protocol
// says; the break is not part of the line.
type LineIndex struct {
	text   string
	starts []int // byte offset where each line starts
}

// NewLineIndex indexes text.
func NewLineIndex(text string) *LineIndex {
	x := &LineIndex{text: text, starts: []int{0}}
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\n':
			x.starts = append(x.starts, i+1)
		case '\r':
			if i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
			x.starts = append(x.starts, i+1)
		}
	}
	return x
}

// Text returns the indexed text.
func (x *LineIndex) Text() string { return x.text }

// Replace returns the index of the text with bytes [a, b) replaced by repl,
// built from x by rescanning only the lines around the edit (one line
// before it, for a CR that the edit may join with an LF).
func (x *LineIndex) Replace(a, b int, repl string) *LineIndex {
	a = max(0, min(a, len(x.text)))
	b = max(a, min(b, len(x.text)))
	text := x.text[:a] + repl + x.text[b:]
	delta := len(repl) - (b - a)
	la := sort.Search(len(x.starts), func(i int) bool { return x.starts[i] > a }) - 1
	first := max(la-1, 0) // lines before it keep their starts
	end := min(a+len(repl)+1, len(text))
	starts := make([]int, first+1, len(x.starts)+len(repl)/8+1)
	copy(starts, x.starts[:first+1])
	for i := x.starts[first]; i < end; i++ {
		switch text[i] {
		case '\n':
			starts = append(starts, i+1)
		case '\r':
			if i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
			starts = append(starts, i+1)
		}
	}
	last := starts[len(starts)-1]
	for _, p := range x.starts[la+1:] {
		if p > b && p+delta > last {
			starts = append(starts, p+delta)
		}
	}
	return &LineIndex{text: text, starts: starts}
}

// Lines returns the number of lines; an empty text has one.
func (x *LineIndex) Lines() int { return len(x.starts) }

// lineEnd returns the offset where the content of line ends (before its
// break).
func (x *LineIndex) lineEnd(line int) int {
	if line+1 >= len(x.starts) {
		return len(x.text)
	}
	e := x.starts[line+1] - 1
	if e > x.starts[line] && x.text[e] == '\n' && x.text[e-1] == '\r' {
		e--
	}
	return e
}

// units is the length of a rune in UTF-16 code units. A byte that is not
// valid UTF-8 counts as one: it is sent as U+FFFD.
func units(r rune) int {
	if r >= 0x10000 && r != utf8.RuneError {
		return 2
	}
	return 1
}

// Position converts a byte offset into a protocol position. An offset inside
// a rune counts as the start of that rune and one inside or after a line
// break as the end of the line's content. Offsets are clamped to the text.
func (x *LineIndex) Position(off int) Position {
	off = min(max(off, 0), len(x.text))
	line := sort.Search(len(x.starts), func(i int) bool { return x.starts[i] > off }) - 1
	end := min(off, x.lineEnd(line))
	col := 0
	for i := x.starts[line]; i < end; {
		r, n := utf8.DecodeRuneInString(x.text[i:])
		if i+n > end && n > 1 {
			break
		}
		col += units(r)
		i += n
	}
	return Position{Line: line, Character: col}
}

// Offset converts a protocol position into a byte offset. A line past the end
// gives the end of the text, a column past the end of a line the end of its
// content, and a column that falls inside a surrogate pair the start of the
// pair.
func (x *LineIndex) Offset(p Position) int {
	if p.Line < 0 {
		return 0
	}
	if p.Line >= len(x.starts) {
		return len(x.text)
	}
	i, end := x.starts[p.Line], x.lineEnd(p.Line)
	for col := 0; i < end && col < max(p.Character, 0); {
		r, n := utf8.DecodeRuneInString(x.text[i:])
		u := units(r)
		if col+u > p.Character {
			break
		}
		col += u
		i += n
	}
	return i
}

// Change is one incremental edit: Text replaces Range of the old text.
type Change struct {
	Range Range
	Text  string
}

// Diff finds the smallest single edit that turns old into new: the common
// prefix and suffix are kept. ok is false when the texts are equal. x must
// index old. The edit never splits a UTF-8 sequence or a CRLF pair, so both
// ends are valid protocol positions.
func Diff(x *LineIndex, old, new string) (c Change, ok bool) {
	if old == new {
		return Change{}, false
	}
	p := 0
	for p < len(old) && p < len(new) && old[p] == new[p] {
		p++
	}
	for p > 0 && (p < len(old) && !utf8.RuneStart(old[p]) || p < len(new) && !utf8.RuneStart(new[p])) {
		p--
	}
	if p > 0 && old[p-1] == '\r' && (p < len(old) && old[p] == '\n' || p < len(new) && new[p] == '\n') {
		p--
	}
	s := 0
	for s < len(old)-p && s < len(new)-p && old[len(old)-1-s] == new[len(new)-1-s] {
		s++
	}
	for s > 0 && (!utf8.RuneStart(old[len(old)-s]) || !utf8.RuneStart(new[len(new)-s])) {
		s--
	}
	if s > 0 && old[len(old)-s] == '\n' && (len(old)-s-1 >= p && old[len(old)-s-1] == '\r' || len(new)-s-1 >= p && new[len(new)-s-1] == '\r') {
		s--
	}
	return Change{
		Range: Range{Start: x.Position(p), End: x.Position(len(old) - s)},
		Text:  new[p : len(new)-s],
	}, true
}

// ByteCol converts the UTF-16 column of a position into a byte column of its
// line.
func (x *LineIndex) ByteCol(p Position) int {
	if p.Line < 0 || p.Line >= len(x.starts) {
		return 0
	}
	return x.Offset(p) - x.starts[p.Line]
}

// LineStart returns the byte offset where a 0-based line starts, clamped.
func (x *LineIndex) LineStart(line int) int {
	return x.starts[min(max(line, 0), len(x.starts)-1)]
}
