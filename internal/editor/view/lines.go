package view

import (
	"sort"

	"pagezero/internal/editor/buffer"
)

// Move Line Up and Down, Duplicate Line Up and Down.
//
// Both work on the lines the carets touch: a caret touches its line, a
// selection every line it covers, except the last one when the selection ends
// at the very start of it (as in VS Code). Touching lines form blocks; each
// block moves, or is duplicated, as a whole. The selections go with the text.
// A press is one undo step; the bookmarks, breakpoints and folds of the moved
// lines go along (buffer.MoveLines) and a duplicate gets none of them.

// lineBlock is a run of whole lines, 0-based and inclusive.
type lineBlock struct{ first, last int }

// touchedBlocks returns the blocks of lines the carets touch, ascending.
func (e *Editor) touchedBlocks() []lineBlock {
	var bs []lineBlock
	for _, c := range e.carets {
		l1, _ := e.Buf.LineOf(c.lo())
		l2, col := e.Buf.LineOf(c.hi())
		if !c.empty() && col == 0 && l2 > l1 {
			l2--
		}
		bs = append(bs, lineBlock{l1, l2})
	}
	sort.Slice(bs, func(i, j int) bool { return bs[i].first < bs[j].first })
	out := bs[:0]
	for _, b := range bs {
		if n := len(out); n > 0 && b.first <= out[n-1].last+1 {
			out[n-1].last = max(out[n-1].last, b.last)
			continue
		}
		out = append(out, b)
	}
	return out
}

// blockOf returns the block that holds the offset p: the one whose lines
// contain it, or the one that ends just before it when p is the start of the
// next line (the end of a selection that does not count that line).
func blockOf(bs []lineBlock, line, col int) int {
	for i, b := range bs {
		if line >= b.first && line <= b.last || col == 0 && line == b.last+1 {
			return i
		}
	}
	return 0
}

// carets that a line command moves: the selections before the change, and
// each end with its block and column.
type linePoint struct {
	block, col int
}

func (e *Editor) linePoints(bs []lineBlock) (pts []linePoint) {
	for _, c := range e.carets {
		for _, p := range [2]int{c.anchor, c.head} {
			l, col := e.Buf.LineOf(p)
			pts = append(pts, linePoint{blockOf(bs, l, col), col})
		}
	}
	return pts
}

// MoveSelectedLines moves the lines the carets touch up (delta -1) or down
// (+1) by one line, as one undo step; the selections move with the text. A
// block that is at the edge stays. It reports whether anything moved.
func (e *Editor) MoveSelectedLines(delta int) bool {
	if e.Buf.ReadOnly() || delta != -1 && delta != 1 {
		return false
	}
	e.box = nil
	bs := e.touchedBlocks()
	before := e.selsSnapshot()
	// Where each end of each caret is: line, relative to its block's start,
	// and byte column; the block moves by moved[i].
	type end struct{ line, col int }
	ends := make([]end, 0, 2*len(before))
	moved := make([]int, len(bs))
	for i, b := range bs {
		switch {
		case delta < 0 && b.first > 0:
			moved[i] = -1
		case delta > 0 && b.last < e.Buf.Lines()-1:
			moved[i] = 1
		}
	}
	for _, c := range e.carets {
		for _, p := range [2]int{c.anchor, c.head} {
			l, col := e.Buf.LineOf(p)
			ends = append(ends, end{l + moved[blockOf(bs, l, col)], col})
		}
	}
	moves := false
	for _, m := range moved {
		moves = moves || m != 0
	}
	if !moves {
		return false
	}
	after := make([]buffer.Sel, len(before))
	e.Buf.BatchSel(buffer.Other, before, func() []buffer.Sel {
		step := func(i int) {
			if b := bs[i]; moved[i] != 0 {
				e.MoveLines(b.first, b.last, b.first+moved[i])
			}
		}
		if delta < 0 {
			for i := range bs {
				step(i)
			}
		} else {
			for i := len(bs) - 1; i >= 0; i-- {
				step(i)
			}
		}
		for i := range after {
			pos := func(x end) int {
				if x.line >= e.Buf.Lines() {
					return e.Buf.Len()
				}
				return min(e.Buf.LineStart(x.line)+x.col, e.Buf.LineEnd(x.line))
			}
			after[i] = buffer.Sel{Anchor: pos(ends[2*i]), Head: pos(ends[2*i+1])}
		}
		return after
	})
	e.setSelsPrimary(after, e.primary)
	e.ensureVisible()
	return true
}

// DuplicateLines copies the lines the carets touch (see above): with down the
// copy goes below the lines and the selections move onto it; otherwise the
// copy goes above and the selections stay where they are (on the copy).
// Whole lines are copied, also when a selection covers only part of a line.
// The copy has no bookmarks, breakpoints or folds: they stay with the original
// lines. It is one undo step.
func (e *Editor) DuplicateLines(down bool) bool {
	if e.Buf.ReadOnly() {
		return false
	}
	e.box = nil
	bs := e.touchedBlocks()
	before := e.selsSnapshot()
	texts := make([][]byte, len(bs)) // the copy with its line break
	ats := make([]int, len(bs))      // where each copy is inserted
	for i, b := range bs {
		start, end := e.Buf.LineStart(b.first), e.Buf.LineEnd(b.last)
		line := e.Buf.Slice(start, end, nil)
		switch {
		case !down:
			// Before the first line: its marks and folds move down with it.
			ats[i], texts[i] = start, append(line, '\n')
		case b.last+1 < e.Buf.Lines():
			// At the start of the next line, so a fold ending here does not
			// grow over the copy.
			ats[i], texts[i] = e.Buf.LineStart(b.last+1), append(line, '\n')
		default: // the last line may have no line break of its own
			ats[i], texts[i] = end, append([]byte{'\n'}, line...)
		}
	}
	// An offset moves by the copies above its block, and by its own block's
	// copy when the selections go down onto it.
	add := make([]int, len(bs))
	for i, t := range texts {
		add[i] = len(t)
	}
	pos := make([]int, 0, 2*len(before))
	for i, p := range e.linePoints(bs) {
		c := before[i/2]
		off := c.Anchor
		if i%2 == 1 {
			off = c.Head
		}
		shift := 0
		for j := 0; j < p.block; j++ {
			shift += add[j]
		}
		if down {
			shift += add[p.block]
		}
		pos = append(pos, off+shift)
	}
	after := make([]buffer.Sel, len(before))
	for i := range after {
		after[i] = buffer.Sel{Anchor: pos[2*i], Head: pos[2*i+1]}
	}
	e.Buf.BatchSel(buffer.Other, before, func() []buffer.Sel {
		for i := len(bs) - 1; i >= 0; i-- {
			e.rawEdit(ats[i], ats[i], texts[i])
		}
		return after
	})
	e.setSelsPrimary(after, e.primary)
	e.ensureVisible()
	return true
}
