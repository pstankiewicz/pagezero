package syntax

// Highlighter caches lexer states per line and re-lexes lazily.
type Highlighter struct {
	lx Lexer

	// states[i] is the state at the start of line i; it is valid for
	// i <= valid. Entries past valid hold the states from before the last
	// edit (shifted by its line delta), used to stop re-lexing early.
	states []State
	valid  int
	// stable is the last line touched by an edit: past it, a recomputed
	// state equal to the old one means everything below is still valid.
	stable int
	buf    []byte
}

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
	delta := added - removed
	if line >= len(h.states) {
		return
	}
	// An earlier edit whose lines were not re-lexed yet must stay inside
	// the region that is always re-lexed.
	stable := line + added
	if h.valid < len(h.states)-1 {
		old := h.stable
		if old > line {
			old = max(old+delta, line)
		}
		stable = max(stable, old)
	}
	switch {
	case delta > 0:
		ins := make([]State, delta)
		h.states = append(h.states[:line+1], append(ins, h.states[line+1:]...)...)
	case delta < 0:
		end := min(line+1-delta, len(h.states))
		h.states = append(h.states[:line+1], h.states[end:]...)
	}
	h.valid = min(h.valid, line)
	h.stable = stable
}

// Reset forgets all cached states.
func (h *Highlighter) Reset() {
	h.states = h.states[:1]
	h.states[0] = 0
	h.valid = 0
	h.stable = 0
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
		h.valid = min(h.valid, n-1)
	}
	var toks [64]Token
	for h.valid < line {
		i := h.valid
		h.buf = t.Line(i, h.buf[:0])
		_, out := h.lx.Lex(h.buf, h.states[i], toks[:0])
		if i+1 < len(h.states) {
			old := h.states[i+1]
			h.states[i+1] = out
			if i+1 > h.stable && old == out {
				// The rest of the cache is unchanged by the edit.
				h.valid = len(h.states) - 1
				if h.valid >= line {
					break
				}
				continue
			}
		} else {
			h.states = append(h.states, out)
		}
		h.valid = i + 1
	}
	return h.states[line]
}

// Line appends the tokens of line to dst.
func (h *Highlighter) Line(t Text, line int, dst []Token) []Token {
	in := h.stateAt(t, line)
	h.buf = t.Line(line, h.buf[:0])
	dst, _ = h.lx.Lex(h.buf, in, dst)
	return dst
}

// StateAt returns the lexer state at the start of line. It is cheap while
// the cache is valid; callers use it to tell whether the colours of a line
// they cached can still be right.
func (h *Highlighter) StateAt(t Text, line int) State { return h.stateAt(t, max(line, 0)) }

// LexAll computes the states of all lines, which is the cost of fully
// colouring a file.
func (h *Highlighter) LexAll(t Text) { h.stateAt(t, t.Lines()-1) }
