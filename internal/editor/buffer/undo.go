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
}

type group struct {
	changes []change
	kind    Kind
	last    time.Time
}

// Edit replaces [start, end) with text and records it for undo. CR and
// CRLF in text become LF. It returns the offset just after the inserted
// text.
func (b *Buffer) Edit(start, end int, text []byte, kind Kind) (int, error) {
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
	b.replace(start, end, ins)
	b.redo = b.redo[:0]
	if b.clean > len(b.undo) {
		b.clean = -1 // the saved state was in the redo history
	}

	now := b.now()
	if b.batch > 0 && b.batchOpen {
		g := &b.undo[len(b.undo)-1]
		g.changes = append(g.changes, change{start, removed, ins})
		g.last = now
		return start + len(ins), nil
	}
	if b.merge(start, end, removed, ins, kind, now) {
		return start + len(ins), nil
	}
	b.undo = append(b.undo, group{changes: []change{{start, removed, ins}}, kind: kind, last: now})
	if b.batch > 0 {
		b.batchOpen = true
	}
	return start + len(ins), nil
}

// merge adds the edit to the last undo group when it continues it.
func (b *Buffer) merge(start, end int, removed, ins []byte, kind Kind, now time.Time) bool {
	if kind == Other || len(b.undo) == 0 || len(b.undo) == b.clean {
		return false
	}
	g := &b.undo[len(b.undo)-1]
	if g.kind != kind || len(g.changes) != 1 || now.Sub(g.last) > mergeWindow {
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
	b.batch++
	defer func() {
		b.batch--
		if b.batch == 0 {
			b.batchOpen = false
		}
	}()
	f()
}

// Undo reverts the last step. It returns the offset where the caret
// belongs and false when there is nothing to undo.
func (b *Buffer) Undo() (int, bool) {
	if len(b.undo) == 0 {
		return 0, false
	}
	g := b.undo[len(b.undo)-1]
	b.undo = b.undo[:len(b.undo)-1]
	caret := 0
	for i := len(g.changes) - 1; i >= 0; i-- {
		c := g.changes[i]
		b.replace(c.at, c.at+len(c.inserted), c.removed)
		caret = c.at + len(c.removed)
	}
	b.redo = append(b.redo, g)
	return caret, true
}

// Redo re-applies the last undone step. It returns the offset where the
// caret belongs and false when there is nothing to redo.
func (b *Buffer) Redo() (int, bool) {
	if len(b.redo) == 0 {
		return 0, false
	}
	g := b.redo[len(b.redo)-1]
	b.redo = b.redo[:len(b.redo)-1]
	caret := 0
	for _, c := range g.changes {
		b.replace(c.at, c.at+len(c.removed), c.inserted)
		caret = c.at + len(c.inserted)
	}
	g.kind = Other // a redone step never merges with new typing
	b.undo = append(b.undo, g)
	return caret, true
}
