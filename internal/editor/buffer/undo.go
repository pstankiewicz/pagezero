package buffer

import (
	"bytes"
	"time"
)

// Kind says what an edit is, so that undo can group it with the previous
// one: a run of typed characters or of deletions undoes as one step.
type Kind uint8

const (
	Other    Kind = iota // never merged (paste, cut, indent, …)
	Typing               // an insert of typed text
	Deleting             // a Backspace or Delete
)

// mergeWindow is the longest pause inside one undo step.
const mergeWindow = time.Second

type change struct {
	at       int
	removed  []byte
	inserted []byte
	move     lineMove // the change moved lines (MoveLines)
	// undone are the stashes of the markers the change took away (see
	// Stash): Undo restores them. redone are those its undo took away: Redo
	// restores them.
	undone, redone []Stash
}

// Sel is a selection: the caret is at Head, the other end at Anchor.
type Sel struct{ Anchor, Head int }

type group struct {
	changes       []change
	kind          Kind
	last          time.Time
	multi         bool  // recorded by BatchSel
	before, after []Sel // selections around a BatchSel group
}

// maxUndoBytes caps what the undo steps hold, text plus bookkeeping; the
// oldest steps go first.
var maxUndoBytes = 64 << 20

// Fixed heap cost of one change (struct plus two small slice allocations) and
// of one group, measured at about 210 bytes for a one-byte edit. They are
// counted with the text so that many tiny edits cannot hold gigabytes under
// a cap that promises 64 MiB.
const (
	changeOverhead = 96
	groupOverhead  = 128
)

// maxMergedChanges bounds how many changes typing with many carets merges
// into one undo step.
const maxMergedChanges = 1 << 14

// Edit replaces [start, end) with text and records it for undo. CR and
// CRLF in text become LF. It returns the offset just after the inserted
// text.
func (b *Buffer) Edit(start, end int, text []byte, kind Kind) (int, error) {
	return b.edit(start, end, text, kind, lineMove{})
}

func (b *Buffer) edit(start, end int, text []byte, kind Kind, mv lineMove) (int, error) {
	if b.readOnly {
		return 0, ErrReadOnly
	}
	if start < 0 || end < start || end > b.size {
		return 0, ErrRange
	}
	if bytes.IndexByte(text, '\r') >= 0 {
		text, _, _ = normalize(text)
	}
	if start == end && len(text) == 0 {
		return start, nil
	}
	removed := b.Slice(start, end, nil)
	ins := append([]byte(nil), text...)
	stashes := b.replace(start, end, ins, mv)
	clear(b.redo) // let go of the text and the stashes they hold
	b.redo = b.redo[:0]
	b.undoBytes += len(removed) + len(ins) + stashBytes(stashes)
	if b.clean > len(b.undo) {
		b.clean = -1 // the saved state was in the redo history
	}

	c := change{at: start, removed: removed, inserted: ins, move: mv, undone: stashes}
	now := b.now()
	if b.batch > 0 && b.batchOpen {
		g := &b.undo[len(b.undo)-1]
		g.changes = append(g.changes, c)
		b.undoBytes += changeOverhead
		g.last = now
		return start + len(ins), nil
	}
	// An edit that took markers away is a step of its own: the stash holds
	// lines of the text right before it.
	if len(stashes) == 0 && b.merge(start, end, removed, ins, kind, now) {
		b.trimHistory()
		return start + len(ins), nil
	}
	b.undo = append(b.undo, group{changes: []change{c}, kind: kind, last: now})
	b.undoBytes += changeOverhead + groupOverhead
	if b.batch > 0 {
		b.batchOpen = true
	}
	b.trimHistory()
	return start + len(ins), nil
}

// merge adds the edit to the last undo group when it continues it.
func (b *Buffer) merge(start, end int, removed, ins []byte, kind Kind, now time.Time) bool {
	if kind == Other || len(b.undo) == 0 || len(b.undo) == b.clean {
		return false
	}
	g := &b.undo[len(b.undo)-1]
	if g.kind != kind || g.multi || len(g.changes) != 1 || now.Sub(g.last) > mergeWindow {
		return false
	}
	c := &g.changes[0]
	switch kind {
	case Typing:
		if start != end || len(c.removed) != 0 || start != c.at+len(c.inserted) ||
			bytes.IndexByte(ins, '\n') >= 0 || bytes.IndexByte(c.inserted, '\n') >= 0 {
			return false
		}
		c.inserted = append(c.inserted, ins...)
	case Deleting:
		if len(ins) != 0 || len(c.inserted) != 0 {
			return false
		}
		switch {
		case end == c.at: // Backspace
			c.removed = append(append([]byte(nil), removed...), c.removed...)
			c.at = start
		case start == c.at: // Delete
			c.removed = append(c.removed, removed...)
		default:
			return false
		}
	}
	g.last = now
	return true
}

// Batch runs f; all edits made inside f undo as one step.
func (b *Buffer) Batch(f func()) {
	b.batchRun(f)
	b.trimHistory()
}

func (b *Buffer) batchRun(f func()) {
	b.batch++
	defer func() {
		b.batch--
		if b.batch == 0 {
			b.batchOpen = false
		}
	}()
	f()
}

// BatchSel is Batch for an edit made at several places at once. before are
// the selections when the step starts; f makes the edits and returns the
// selections after them. Undo restores before and Redo restores after (see
// Restored). A typing or deleting step that continues the previous one
// (same kind, carets where that left them, within the merge window) joins it,
// so a typed word with several carets is one undo step, as with one caret.
// The edits inside f should use kind Other.
func (b *Buffer) BatchSel(kind Kind, before []Sel, f func() []Sel) {
	n := len(b.undo)
	var after []Sel
	b.batchRun(func() { after = f() })
	defer b.trimHistory()
	if len(b.undo) != n+1 { // f changed nothing
		return
	}
	g := &b.undo[n]
	g.multi, g.kind = true, kind
	g.before = append([]Sel(nil), before...)
	g.after = append([]Sel(nil), after...)
	if n > 0 && b.mergeSel(&b.undo[n-1], g, n) {
		b.undo = b.undo[:n]
		b.undoBytes -= groupOverhead
	}
}

// mergeSel joins g, the group at index n, into prev when it continues it.
func (b *Buffer) mergeSel(prev, g *group, n int) bool {
	if g.kind == Other || prev.kind != g.kind || !prev.multi || b.clean == n ||
		g.last.Sub(prev.last) > mergeWindow || !sameSels(prev.after, g.before) ||
		len(prev.changes)+len(g.changes) > maxMergedChanges {
		return false
	}
	for _, c := range g.changes {
		if g.kind == Typing && bytes.IndexByte(c.inserted, '\n') >= 0 {
			return false
		}
	}
	prev.changes = append(prev.changes, g.changes...)
	prev.after = g.after
	prev.last = g.last
	return true
}

func sameSels(a, b []Sel) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Restored returns the selections stored with the step the last Undo or
// Redo applied (see BatchSel), or nil when that step had none.
func (b *Buffer) Restored() []Sel { return b.restored }

// Undo reverts the last step. It returns the offset where the caret
// belongs and false when there is nothing to undo.
func (b *Buffer) Undo() (int, bool) {
	if b.readOnly {
		return 0, false
	}
	if len(b.undo) == 0 {
		return 0, false
	}
	g := b.undo[len(b.undo)-1]
	b.undo = b.undo[:len(b.undo)-1]
	b.restored = g.before
	b.undoBytes -= g.bytes()
	caret := 0
	for i := len(g.changes) - 1; i >= 0; i-- {
		c := &g.changes[i]
		c.redone = b.replace(c.at, c.at+len(c.inserted), c.removed, c.move.reverse())
		restoreAll(c.undone)
		c.undone = nil // Redo makes them again
		caret = c.at + len(c.removed)
	}
	b.redo = append(b.redo, g)
	return caret, true
}

// Redo re-applies the last undone step. It returns the offset where the
// caret belongs and false when there is nothing to redo.
func (b *Buffer) Redo() (int, bool) {
	if b.readOnly {
		return 0, false
	}
	if len(b.redo) == 0 {
		return 0, false
	}
	g := b.redo[len(b.redo)-1]
	b.redo = b.redo[:len(b.redo)-1]
	b.restored = g.after
	caret := 0
	for i := range g.changes {
		c := &g.changes[i]
		c.undone = b.replace(c.at, c.at+len(c.removed), c.inserted, c.move)
		restoreAll(c.redone)
		c.redone = nil
		caret = c.at + len(c.inserted)
	}
	g.kind = Other // a redone step never merges with new typing
	b.undo = append(b.undo, g)
	b.undoBytes += g.bytes()
	b.trimHistory()
	return caret, true
}

// UndoLen returns the number of steps that Undo can revert. With JoinSince it
// makes several edits, made over several calls, one step (an insert session
// of the Vim mode, for example).
func (b *Buffer) UndoLen() int { return len(b.undo) }

// UndoPos is UndoLen counted from the start of the buffer's life: it does not
// shift when the oldest steps are dropped for size, so a position saved from
// it still compares right after a trim.
func (b *Buffer) UndoPos() int { return b.dropped + len(b.undo) }

// RedoLen returns the number of undone steps that Redo can apply again.
func (b *Buffer) RedoLen() int { return len(b.redo) }

// JoinSince joins every step recorded after the first n (see UndoLen) into
// one, which Undo reverts at once. The joined step never merges with later
// typing. The selections stored with the steps are kept: those before the
// first and those after the last. A saved state inside the joined steps
// becomes unreachable, one at their end stays the saved state.
func (b *Buffer) JoinSince(n int) {
	if n < 0 {
		n = 0
	}
	if n >= len(b.undo) {
		return
	}
	last := len(b.undo) - 1
	if n < last {
		g := &b.undo[n]
		for i := n + 1; i <= last; i++ {
			h := b.undo[i]
			g.changes = append(g.changes, h.changes...)
			g.last = h.last
			if h.multi {
				if !g.multi {
					g.before = nil
				}
				g.multi = true
			}
			g.after = h.after
		}
		if !b.undo[last].multi {
			g.after = nil
		}
		switch {
		case b.clean == len(b.undo):
			b.clean = n + 1
		case b.clean > n:
			b.clean = -1
		}
		b.undo = b.undo[:n+1]
		b.undoBytes -= (last - n) * groupOverhead
	}
	b.undo[n].kind = Other
}

// Seal keeps the last step from merging with the edits that follow it.
func (b *Buffer) Seal() {
	if len(b.undo) > 0 {
		b.undo[len(b.undo)-1].kind = Other
	}
}

// ClearHistory forgets every undo and redo step. The text stays and counts as
// saved. It is for text that something else replaced on disk, where undoing
// would bring back the old text as an unsaved change.
func (b *Buffer) ClearHistory() {
	b.undo, b.redo = nil, nil
	b.clean = 0
	b.undoBytes = 0
	b.trimmed = false
}

func (g group) bytes() int {
	n := groupOverhead
	for _, c := range g.changes {
		n += changeOverhead + len(c.removed) + len(c.inserted) + stashBytes(c.undone)
	}
	return n
}

// trimHistory drops the oldest undo steps while the history holds more than
// maxUndoBytes. The newest step always stays. Inside a batch it waits, since
// the batch holds indexes into the history.
func (b *Buffer) trimHistory() {
	if b.batch > 0 || b.undoBytes <= maxUndoBytes {
		return
	}
	drop := 0
	for drop < len(b.undo)-1 && b.undoBytes > maxUndoBytes {
		b.undoBytes -= b.undo[drop].bytes()
		b.undo[drop] = group{}
		drop++
	}
	if drop == 0 {
		return
	}
	b.undo = append([]group(nil), b.undo[drop:]...)
	b.dropped += drop
	switch {
	case b.clean >= drop:
		b.clean -= drop
	case b.clean >= 0:
		b.clean = -1 // the saved state was dropped
	}
	if b.onTrim != nil && !b.trimmed {
		b.onTrim()
	}
	b.trimmed = true
}

// SetOnTrim registers f to be called each time undo steps are dropped for
// size. The first drop after a call to SetOnTrim reports once; later drops
// stay quiet until the history has been cleared.
func (b *Buffer) SetOnTrim(f func()) { b.onTrim = f }
