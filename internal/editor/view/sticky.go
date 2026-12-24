package view

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"pagezero/internal/editor/buffer"

	"pagezero/internal/editor/fold"
	"pagezero/internal/syntax"
)

// Sticky scroll and the scope chain.
//
// When the top of the view is inside a scope (a global label, a procedure, a
// macro, a function), the header lines of the enclosing scopes stay pinned
// at the top of the editor, outermost first, at most three. The scopes are
// the ones the folding finds (fold.Scopes). They are computed for the whole
// text once after an edit, in one linear pass, and only when a frame asks
// for them; scrolling and drawing then cost a binary search per pinned row.

const (
	// stickyMax is the most lines that stay pinned.
	stickyMax = 3
	// stickyMinLines is the shortest editor (in lines) that pins anything:
	// in a small view the pinned lines would cover the code.
	stickyMinLines = 10
)

// A text of more lines than scopeDebounceLines keeps its old scopes, moved
// with the edits, until scopeDebounce after the last edit: finding the scopes
// again costs a few milliseconds there, too much for a keystroke.
const (
	scopeDebounceLines = 2000
	scopeDebounce      = 150 * time.Millisecond
)

type stickyState struct {
	on bool

	// have says scopes was computed once; editAt is the time of the last edit;
	// pending says a frame used stale scopes and one is due after the pause;
	// runs counts the computations (for tests).
	have, pending bool
	editAt        time.Time
	runs          int

	scopes   []fold.Scope
	scopesOK bool

	// lines are the header lines pinned by the last layout (0-based, outermost
	// first); chain is scratch for the chain of a line.
	lines []int
	chain []int
}

// SetSticky turns sticky scroll on or off.
func (e *Editor) SetSticky(on bool) {
	e.sticky.on = on
	if !on {
		e.sticky.lines = e.sticky.lines[:0]
	}
}

// Sticky reports whether sticky scroll is on.
func (e *Editor) Sticky() bool { return e.sticky.on }

// StickyLines returns the header lines pinned at the top by the last layout,
// outermost first (0-based).
func (e *Editor) StickyLines() []int { return e.sticky.lines }

// scopesEdited marks the scopes stale after an edit of the buffer and moves
// them with the lines the edit adds or removes, so that the old list stays
// usable until it is computed again.
func (e *Editor) scopesEdited(ed buffer.Edit) {
	s := &e.sticky
	s.scopesOK = false
	s.editAt = time.Now()
	if ed.Moved {
		if s.have {
			moveScopes(s.scopes, ed)
		}
		return
	}
	if delta := ed.Inserted - ed.Removed; delta != 0 && s.have {
		L, R := ed.Line, ed.Removed
		for i := range s.scopes {
			sc := &s.scopes[i]
			switch {
			case sc.End < L:
			case sc.Start > L+R, sc.Start == L && ed.LineStart, sc.Start == L+R && ed.WholeLines:
				sc.Start += delta
				sc.End += delta
			default: // the edit is in the scope
				sc.End = max(sc.End+delta, sc.Start)
			}
		}
	}
}

// moveScopes takes the scopes along with lines that moved, so that the old
// list stays usable until it is computed again. When that would break the
// order of the list (sorted by start, each scope inside its parent), or a
// move split a scope, the list stays as it was.
func moveScopes(list []fold.Scope, ed buffer.Edit) {
	moved := make([]fold.Scope, len(list))
	for i, sc := range list {
		s, t, ok := ed.MovedRange(sc.Start, sc.End)
		if !ok {
			return
		}
		sc.Start, sc.End = s, t
		if i > 0 && sc.Start < moved[i-1].Start {
			return
		}
		if p := sc.Parent; p >= 0 && (p >= i || sc.Start < moved[p].Start || sc.End > moved[p].End) {
			return
		}
		moved[i] = sc
	}
	copy(list, moved)
}

// Scopes returns the scopes of the text (see package fold), computed again
// after an edit. The result is valid until the next edit.
func (e *Editor) Scopes() []fold.Scope {
	s := &e.sticky
	if !s.scopesOK {
		if s.have && e.Buf.Lines() > scopeDebounceLines && time.Since(s.editAt) < scopeDebounce {
			s.pending = true
			return s.scopes
		}
		s.scopes = fold.Scopes(e.Buf, e.folds.rules)
		s.scopesOK, s.have, s.pending = true, true, false
		s.runs++
	}
	return s.scopes
}

// ScopeChain returns the scopes that hold line (0-based), outermost first.
func (e *Editor) ScopeChain(line int) []fold.Scope {
	list := e.Scopes()
	idx := fold.ScopeChain(list, line, e.sticky.chain)
	e.sticky.chain = idx
	out := make([]fold.Scope, len(idx))
	for i, j := range idx {
		out[i] = list[j]
	}
	return out
}

// stickyUpdate finds the lines to pin for the current top of the view. The
// k-th pinned line is the scope of depth k that holds the line shown in
// screen row k and starts above it: what is pinned covers the rows under it,
// and each row asks for its own enclosing scope.
func (e *Editor) stickyUpdate() {
	s := &e.sticky
	s.lines = s.lines[:0]
	if !s.on || e.wrap.on || e.visLines < stickyMinLines || e.top == 0 {
		return
	}
	lines := e.Buf.Lines()
	list := e.Scopes()
	if len(list) == 0 {
		return
	}
	limit := min(stickyMax, e.visLines/stickyMinLines+1)
	for k := 0; k < limit; k++ {
		ln := e.lineAtRow(k)
		if ln >= lines {
			break
		}
		s.chain = fold.ScopeChain(list, ln, s.chain)
		if len(s.chain) <= k {
			break
		}
		sc := list[s.chain[k]]
		if sc.Start >= ln || sc.Start < 0 || len(s.lines) > 0 && sc.Start <= s.lines[len(s.lines)-1] {
			break
		}
		s.lines = append(s.lines, sc.Start)
	}
}

// stickyRows is the number of pinned rows.
func (e *Editor) stickyRows() int { return len(e.sticky.lines) }

// stickyAt reports whether a point of the widget is on a pinned row.
func (e *Editor) stickyAt(pt image.Point) (line int, ok bool) {
	n := e.stickyRows()
	if n == 0 || pt.Y < 0 || pt.Y >= n*e.lineH || pt.X >= e.size.X-e.mm.w {
		return 0, false
	}
	return e.sticky.lines[pt.Y/e.lineH], true
}

// JumpToLine puts the caret at the start of a line (0-based) and scrolls so
// that the line shows right under the lines pinned for it. It is what a
// click on a pinned line and the breadcrumbs do.
func (e *Editor) JumpToLine(line int) {
	line = min(max(line, 0), e.Buf.Lines()-1)
	e.SetCaret(e.Buf.LineStart(line))
	e.ensureLineVisible()
	e.reveal = true
}

// stickyDepthAt is how many lines would be pinned when the view starts at
// top, for scrolling the caret out from under them.
func (e *Editor) stickyDepthAt(top int) int {
	s := &e.sticky
	if !s.on || e.wrap.on || e.visLines < stickyMinLines || top == 0 {
		return 0
	}
	list := e.Scopes()
	if len(list) == 0 {
		return 0
	}
	n, last := 0, -1
	for k := 0; k < min(stickyMax, e.visLines/stickyMinLines+1); k++ {
		ln := e.stepVisible(top, k)
		if ln >= e.Buf.Lines() {
			break
		}
		s.chain = fold.ScopeChain(list, ln, s.chain)
		if len(s.chain) <= k {
			break
		}
		sc := list[s.chain[k]]
		if sc.Start >= ln || sc.Start <= last {
			break
		}
		last = sc.Start
		n++
	}
	return n
}

// stickyClear scrolls up so that the caret line is not under the pinned
// lines: the view starts as many lines above it as the lines pinned there.
func (e *Editor) stickyClear(line int) {
	top := e.top
	for i := 0; i < stickyMax+1; i++ {
		n := e.stickyDepthAt(top)
		if n == 0 || e.visIndex(line) >= e.visIndex(top)+n {
			return
		}
		top = e.stepVisible(line, -n)
		e.setTop(top)
	}
}

// drawSticky paints the pinned lines over the first rows of the editor: the
// gutter with the line number, the text in the colours of the code, a quiet
// background and a divider under the last one.
func (e *Editor) drawSticky(gtx layout.Context, tgtx layout.Context, label widget.Label, mats *[syntax.NumKinds]op.CallOp, gutterMat op.CallOp, textW, foldW int) {
	n := e.stickyRows()
	if n == 0 {
		return
	}
	infoW := e.infoW()
	for i, ln := range e.sticky.lines {
		y := i * e.lineH
		paint.FillShape(gtx.Ops, e.Style.Gutter, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(e.gutterW, y+e.lineH)}.Op())
		paint.FillShape(gtx.Ops, e.Style.Sticky, clip.Rect{Min: image.Pt(e.gutterW, y), Max: image.Pt(textW, y+e.lineH)}.Op())
		num := itoa(ln + 1)
		nx := e.gutterW - foldW - infoW - gtx.Dp(8) - len(num)*int(e.gutAdv)/64 - int(e.gutAdv)/64
		e.drawGutterText(tgtx, label, num, float32(nx), y, gutterMat)

		e.line = e.Buf.Line(ln, e.line[:0])
		e.layoutLine(e.line)
		e.toks = e.toks[:0]
		if e.HL != nil {
			e.toks = e.HL.Line(e.Buf, ln, e.toks)
		}
		tclip := clip.Rect{Min: image.Pt(e.gutterW, y), Max: image.Pt(textW, y+e.lineH)}.Push(gtx.Ops)
		draw := func(s, t int, kind syntax.Kind) {
			if s >= t || e.colOf[t] <= e.left || e.colOf[s] > e.left+e.visCols+1 {
				return
			}
			if e.colOf[t]-e.colOf[s] > 2*e.visCols+16 {
				s, t = e.visibleRun(s, t)
			}
			x := float32(e.gutterW) + e.colX(e.colOf[s])
			e.drawText(tgtx, label, string(e.disp[e.dispOf[s]:e.dispOf[t]]), x, y, mats[kind])
		}
		pos := 0
		for _, t := range e.toks {
			if t.Start < pos || t.End > len(e.line) {
				continue
			}
			draw(pos, t.Start, syntax.Plain)
			draw(t.Start, t.End, t.Kind)
			pos = t.End
		}
		draw(pos, len(e.line), syntax.Plain)
		tclip.Pop()
	}
	edge := max(gtx.Dp(1), 1)
	paint.FillShape(gtx.Ops, e.Style.StickyEdge, clip.Rect{Min: image.Pt(0, n*e.lineH-edge), Max: image.Pt(textW, n*e.lineH)}.Op())
}
