package buffer

import "bytes"

// Stash is what a layer that owns line markers (bookmarks, breakpoints,
// folds) keeps with an undo step: the markers a change took away with the
// lines it removed. The buffer knows nothing about what is inside; it keeps
// the stash with the change and calls Restore when the text the markers
// belong to is back (see [Buffer.Stash]).
type Stash interface {
	// Restore puts the markers back. It runs right after the change's text
	// came back, before the rest of the step is undone or redone, so the line
	// numbers the stash was made with are valid. It must not edit the buffer.
	Restore()
	// Size is about how many bytes the stash holds. It counts against the
	// size limit of the undo history, so that old stashes go with old steps.
	Size() int
}

// Stash keeps s with the change being made. Call it from an edit listener
// (SetOnEdit, AddOnEdit, AddOnChange) for the markers the change dropped.
// When the change is undone, s.Restore runs once its text is back; a stash
// made while a change is undone is restored when it is redone. Called
// outside a listener it does nothing.
func (b *Buffer) Stash(s Stash) {
	if b.stashing && s != nil {
		b.stashes = append(b.stashes, s)
	}
}

// takeStashes returns the stashes the listeners of the last replace made and
// forgets them.
func (b *Buffer) takeStashes() []Stash {
	if len(b.stashes) == 0 {
		return nil
	}
	out := b.stashes
	b.stashes = nil
	return out
}

func stashBytes(list []Stash) int {
	n := 0
	for _, s := range list {
		n += stashOverhead + max(s.Size(), 0)
	}
	return n
}

// stashOverhead is the fixed cost of one stash in the history (interface
// value and the slice slot).
const stashOverhead = 32

func restoreAll(list []Stash) {
	for _, s := range list {
		s.Restore()
	}
}

// lineMove describes a change that moved n lines from line from so that they
// begin at line to (n == 0: not a move).
type lineMove struct{ from, n, to int }

func (m lineMove) reverse() lineMove { return lineMove{from: m.to, n: m.n, to: m.from} }

// MovedLine returns where a 0-based line of the text before a move (see
// [Edit.Moved]) is after it. Lines outside the moved range, and every line
// when the edit is not a move, stay where they are.
func (e Edit) MovedLine(l int) int {
	if !e.Moved || e.MoveN <= 0 {
		return l
	}
	f, n, t := e.MoveFrom, e.MoveN, e.MoveTo
	switch {
	case l >= f && l < f+n: // a moved line
		return l + t - f
	case t > f && l >= f+n && l < t+n: // moved up to make room
		return l - n
	case t < f && l >= t && l < f: // moved down to make room
		return l + n
	}
	return l
}

// MoveSpan returns the lines a move rewrote, [lo, hi): the moved lines and
// those they went past. Both are 0 when the edit is not a move.
func (e Edit) MoveSpan() (lo, hi int) {
	if !e.Moved || e.MoveN <= 0 {
		return 0, 0
	}
	return min(e.MoveFrom, e.MoveTo), max(e.MoveFrom, e.MoveTo) + e.MoveN
}

// MovedRange returns where the lines first..last (0-based) are after a move,
// and false when they do not stay together as one run: a part of them moved
// and a part did not, or they were on both sides of the moved lines. A run
// that holds every rewritten line stays where it is.
func (e Edit) MovedRange(first, last int) (int, int, bool) {
	if !e.Moved {
		return first, last, true
	}
	lo, hi := e.MoveSpan()
	if last < lo || first >= hi || first < lo && last >= hi-1 {
		return first, last, true
	}
	a, b := e.MovedLine(first), e.MovedLine(last)
	if a-first != b-last {
		return first, last, false
	}
	return a, b, true
}

// MoveLines moves the lines first..last (0-based) so that they begin at line
// to, as one undo step: Move Line Up is MoveLines(l, l, l-1). The lines in
// between move the other way. Listeners see one edit with Moved set, so line
// markers can go with their lines; undo moves them back. The text keeps its
// last line without a line break when it had one.
func (b *Buffer) MoveLines(first, last, to int) error {
	if b.readOnly {
		return ErrReadOnly
	}
	n := last - first + 1
	lines := b.Lines()
	if first < 0 || n <= 0 || last >= lines || to < 0 || to+n > lines {
		return ErrRange
	}
	if to == first {
		return nil
	}
	lo, hi := min(first, to), max(first, to)+n
	start, end := b.LineStart(lo), b.Len()
	if hi < lines {
		end = b.LineStart(hi)
	}
	old := b.Slice(start, end, nil)
	trail := hi < lines // the rewritten text ends with a line break
	body := old
	if trail {
		body = old[:len(old)-1]
	}
	// Split the rewritten lines where the moved run begins or ends.
	cut := n // moving down: the run comes first
	if to < first {
		cut = first - to // moving up: the lines it goes past come first
	}
	i := 0
	for k := 0; k < cut; k++ {
		j := bytes.IndexByte(body[i:], '\n')
		i += j + 1
	}
	text := make([]byte, 0, len(old))
	text = append(text, body[i:]...)
	text = append(text, '\n')
	text = append(text, body[:i-1]...)
	if trail {
		text = append(text, '\n')
	}
	_, err := b.edit(start, end, text, Other, lineMove{from: first, n: n, to: to})
	return err
}
