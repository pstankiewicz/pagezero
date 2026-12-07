package gfx

import (
	"bytes"
	"testing"
)

type rng uint32

func (r *rng) n(k int) int {
	*r = *r*1664525 + 1013904223
	return int(*r>>8) % k
}

// randomEdits does a few hundred random strokes and shifts on a canvas;
// conflicts and range errors are expected and ignored.
func randomEdits(c Canvas, r *rng, maxVal int) {
	w, h := c.Size()
	for i := 0; i < 300; i++ {
		x0, y0, x1, y1 := r.n(w), r.n(h), r.n(w), r.n(h)
		v := r.n(maxVal + 1)
		switch r.n(8) {
		case 0:
			Pencil(c, x0, y0, v)
		case 1:
			Line(c, x0, y0, x1, y1, v)
		case 2:
			Rectangle(c, x0, y0, x1, y1, v, r.n(2) == 0)
		case 3:
			Ellipse(c, x0, y0, x1, y1, v, r.n(2) == 0)
		case 4:
			FloodFill(c, x0, y0, v)
		case 5:
			Shift(c, NewRect(x0, y0, x1, y1), r.n(5)-2, r.n(5)-2)
		case 6:
			FlipH(c, NewRect(x0, y0, x1, y1))
		case 7:
			if cl, err := Copy(c, NewRect(x0, y0, x1, y1)); err == nil {
				Paste(c, cl, r.n(w), r.n(h))
			}
		}
	}
}

func snapshotAll(c *Core) [numParts][]byte {
	var s [numParts][]byte
	for p := Part(0); p < numParts; p++ {
		s[p] = c.Bytes(p)
	}
	return s
}

func equalSnap(a, b [numParts][]byte) bool {
	for p := range a {
		if !bytes.Equal(a[p], b[p]) {
			return false
		}
	}
	return true
}

// applyPatches replays Changes on a copy: the live-edit contract.
func applyPatches(base [numParts][]byte, ps []Patch) [numParts][]byte {
	var out [numParts][]byte
	for p := range base {
		out[p] = append([]byte(nil), base[p]...)
	}
	for _, p := range ps {
		copy(out[p.Part][p.Addr:], p.Bytes)
	}
	return out
}

func TestRandomEditsUndoAndPatches(t *testing.T) {
	type model struct {
		name string
		core *Core
		cv   Canvas
		max  int
	}
	mk := func() []model {
		hb, mb := NewBitmap(false), NewBitmap(true)
		cs := NewCharset(true)
		ss := NewSpriteSet(2)
		ts := NewTextScreen(TextStandard)
		return []model{
			{"hires", &hb.Core, hb, 15}, {"mc", &mb.Core, mb, 15},
			{"charset", &cs.Core, cs.Sheet(), 3}, {"sprite", &ss.Core, ss.Sprite(1), 1},
			{"text", &ts.Core, ts, 0xFFF},
		}
	}
	for _, m := range mk() {
		r := rng(7)
		start := snapshotAll(m.core)
		m.core.ClearChanges()
		randomEdits(m.cv, &r, m.max)
		end := snapshotAll(m.core)
		if equalSnap(start, end) {
			t.Fatalf("%s: edits did nothing", m.name)
		}
		// the patches take the start state to the end state
		if got := applyPatches(start, m.core.Changes()); !equalSnap(got, end) {
			t.Fatalf("%s: patches do not reproduce the edits", m.name)
		}
		for m.core.Undo() {
		}
		if !equalSnap(snapshotAll(m.core), start) {
			t.Fatalf("%s: undo to the start did not restore", m.name)
		}
		for m.core.Redo() {
		}
		if !equalSnap(snapshotAll(m.core), end) {
			t.Fatalf("%s: redo all did not restore", m.name)
		}
	}
}

// Every cell of a bitmap always decodes to at most its colour limit.
func TestBitmapNeverExceedsLimit(t *testing.T) {
	for _, multi := range []bool{false, true} {
		b := NewBitmap(multi)
		r := rng(11)
		randomEdits(b, &r, 15)
		for cell := 0; cell < Cells; cell++ {
			seen := map[uint8]bool{}
			for _, c := range b.cellColours(cell) {
				if !(multi && c == b.Background()) {
					seen[c] = true
				}
			}
			limit := 2
			if multi {
				limit = 3
			}
			if len(seen) > limit {
				t.Fatalf("multi=%v cell %d has %d colours", multi, cell, len(seen))
			}
		}
	}
}
