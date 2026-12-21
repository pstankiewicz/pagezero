package syntax

import (
	"bytes"
	"sort"
)

// Highlighter caches lexer states per line and re-lexes lazily.
//
// states[i] is the state at the start of line i, for the lines that were
// lexed before; it can be stale in the spans of dirty. A dirty span is a
// run of lines whose text changed since the states after them were computed.
// To get the state at a line, the spans above it are repaired in order: lexing
// starts at the first line of a span and goes on until it is past the span and
// a recomputed state equals the cached one, which means that everything below
// is still right. So an edit costs the lines it changes plus however far the
// change in state carries (an opened block comment), however far away the
// viewport is, and edits at many places (several carets) do not make the lines
// between them be lexed again.
type Highlighter struct {
	lx     Lexer
	states []State
	dirty  []span // sorted, not overlapping, not touching
	buf    []byte
}

// span is a run of lines [from, to] with changed text.
type span struct{ from, to int }

// NewHighlighter returns a highlighter for lx.
func NewHighlighter(lx Lexer) *Highlighter {
	return &Highlighter{lx: lx, states: []State{0}}
}

// Edited tells the highlighter about an edit that started in line, removed
// text holding removed newlines and inserted text holding added newlines.
func (h *Highlighter) Edited(line, removed, added int) {
	if line < 0 {
		line = 0
	}
	if line >= len(h.states) {
		return
	}
	delta := added - removed
	switch {
	case delta > 0:
		ins := make([]State, delta)
		h.states = append(h.states[:line+1], append(ins, h.states[line+1:]...)...)
	case delta < 0:
		end := min(line+1-delta, len(h.states))
		h.states = append(h.states[:line+1], h.states[end:]...)
	}
	// The edit changed the lines line .. line+added. Spans below the edit
	// move with it; those it touches join it.
	cur := span{line, line + added}
	out := h.dirty[:0]
	var below []span
	for _, s := range h.dirty {
		switch {
		case s.to+1 < line: // above, not touching
			out = append(out, s)
		case s.from > line+removed+1: // below, not touching
			below = append(below, span{s.from + delta, s.to + delta})
		default:
			cur.from = min(cur.from, s.from)
			if s.to > line+removed {
				cur.to = max(cur.to, s.to+delta)
			}
		}
	}
	// A shifted span may now touch the merged one.
	out = append(out, cur)
	for _, s := range below {
		if n := len(out); s.from <= out[n-1].to+1 {
			out[n-1].to = max(out[n-1].to, s.to)
			continue
		}
		out = append(out, s)
	}
	h.dirty = out
}

// Reset forgets all cached states.
func (h *Highlighter) Reset() {
	h.states = h.states[:1]
	h.states[0] = 0
	h.dirty = h.dirty[:0]
}

// stateAt makes sure the state at the start of line is known and returns
// it.
func (h *Highlighter) stateAt(t Text, line int) State {
	n := t.Lines()
	if line >= n {
		line = n - 1
	}
	if len(h.states) > n {
		h.states = h.states[:n]
		k := sort.Search(len(h.dirty), func(i int) bool { return h.dirty[i].from >= n })
		h.dirty = h.dirty[:k]
	}
	var toks [64]Token
	lex := func(i int) State {
		h.buf = t.Line(i, h.buf[:0])
		_, out := h.lexLine(i, h.buf, h.states[i], toks[:0])
		return out
	}
	// Repair the spans above the line.
	for len(h.dirty) > 0 && h.dirty[0].from < line {
		s := h.dirty[0]
		i, done := s.from, false
		for i < line {
			if i >= len(h.states) {
				done = true // nothing is cached below
				break
			}
			out := lex(i)
			i++
			if i == len(h.states) {
				h.states = append(h.states, out)
				done = true
				break
			}
			old := h.states[i]
			h.states[i] = out
			if i > s.to && old == out {
				done = true // everything below is as it was
				break
			}
		}
		if done {
			h.dirty = h.dirty[1:]
			continue
		}
		// The line was reached before the change died out: lines up to it
		// are right, the rest stays dirty. Spans passed on the way join it.
		h.dirty[0].from = i
		h.dirty[0].to = max(h.dirty[0].to, i)
		for len(h.dirty) > 1 && h.dirty[1].from <= i {
			h.dirty[0].to = max(h.dirty[0].to, h.dirty[1].to)
			h.dirty = append(h.dirty[:1], h.dirty[2:]...)
		}
		break
	}
	for len(h.states) <= line {
		i := len(h.states) - 1
		h.states = append(h.states, lex(i))
	}
	return h.states[line]
}

// Line appends the tokens of line to dst.
func (h *Highlighter) Line(t Text, line int, dst []Token) []Token {
	in := h.stateAt(t, line)
	h.buf = t.Line(line, h.buf[:0])
	dst, _ = h.lexLine(line, h.buf, in, dst)
	return dst
}

var bom = []byte{0xEF, 0xBB, 0xBF}

// lexLine gives one line to the lexer. A UTF-8 byte order mark at the start of
// the file is not code: the lexer sees line 0 without it and the tokens are
// shifted back over it.
func (h *Highlighter) lexLine(line int, text []byte, in State, dst []Token) ([]Token, State) {
	if line != 0 || !bytes.HasPrefix(text, bom) {
		return h.lx.Lex(text, in, dst)
	}
	base := len(dst)
	dst, out := h.lx.Lex(text[len(bom):], in, dst)
	for i := base; i < len(dst); i++ {
		dst[i].Start += len(bom)
		dst[i].End += len(bom)
	}
	return dst, out
}

// StateAt returns the lexer state at the start of line. It is cheap while
// the cache is valid; callers use it to tell whether the colours of a line
// they cached can still be right.
func (h *Highlighter) StateAt(t Text, line int) State { return h.stateAt(t, max(line, 0)) }

// LexAll computes the states of all lines, which is the cost of fully
// colouring a file.
func (h *Highlighter) LexAll(t Text) { h.stateAt(t, t.Lines()-1) }
