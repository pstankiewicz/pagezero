package buffer

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestBatchSelRestoresSelections(t *testing.T) {
	b := New([]byte("aa\nbb\ncc"))
	before := []Sel{{0, 0}, {3, 3}, {6, 6}}
	after := []Sel{{1, 1}, {5, 5}, {9, 9}}
	b.BatchSel(Other, before, func() []Sel {
		// Apply from the last caret to the first, as the editor does.
		for _, at := range []int{6, 3, 0} {
			if _, err := b.Edit(at, at, []byte("X"), Other); err != nil {
				t.Fatal(err)
			}
		}
		return after
	})
	if got := string(b.Bytes()); got != "Xaa\nXbb\nXcc" {
		t.Fatalf("text %q", got)
	}
	if _, ok := b.Undo(); !ok {
		t.Fatal("nothing to undo")
	}
	if got := string(b.Bytes()); got != "aa\nbb\ncc" {
		t.Fatalf("after undo %q", got)
	}
	if !sameSels(b.Restored(), before) {
		t.Fatalf("restored %v, want %v", b.Restored(), before)
	}
	b.Redo()
	if !sameSels(b.Restored(), after) {
		t.Fatalf("redo restored %v, want %v", b.Restored(), after)
	}
	// A single-caret step restores nothing.
	b.Edit(0, 0, []byte("q"), Other)
	b.Undo()
	if b.Restored() != nil {
		t.Fatalf("restored %v for a plain step", b.Restored())
	}
}

func TestBatchSelMergesTyping(t *testing.T) {
	b := New([]byte("a\nb"))
	clk := &fakeClock{t: time.Unix(100, 0)}
	b.now = clk.now
	typeAt := func(sels []Sel, text string) []Sel {
		next := make([]Sel, len(sels))
		b.BatchSel(Typing, sels, func() []Sel {
			for i := len(sels) - 1; i >= 0; i-- { // descending order
				b.Edit(sels[i].Head, sels[i].Head, []byte(text), Other)
			}
			for i, s := range sels {
				p := s.Head + (i+1)*len(text)
				next[i] = Sel{p, p}
			}
			return next
		})
		return next
	}
	s := []Sel{{0, 0}, {2, 2}}
	s = typeAt(s, "x")
	clk.t = clk.t.Add(100 * time.Millisecond)
	s = typeAt(s, "y")
	if got := string(b.Bytes()); got != "xya\nxyb" {
		t.Fatalf("text %q", got)
	}
	if len(b.undo) != 1 {
		t.Fatalf("%d undo steps, want 1", len(b.undo))
	}
	b.Undo()
	if got := string(b.Bytes()); got != "a\nb" {
		t.Fatalf("after undo %q", got)
	}
	if !sameSels(b.Restored(), []Sel{{0, 0}, {2, 2}}) {
		t.Fatalf("restored %v", b.Restored())
	}
	b.Redo()
	// A pause longer than the merge window starts a new step.
	clk.t = clk.t.Add(2 * time.Second)
	typeAt(s, "z")
	if len(b.undo) != 2 {
		t.Fatalf("%d undo steps after a pause, want 2", len(b.undo))
	}
}

func TestListeners(t *testing.T) {
	b := New([]byte("one\ntwo"))
	var edits, changes, slot int
	rmE := b.AddOnEdit(func(Edit) { edits++ })
	rmC := b.AddOnChange(func(Edit) { changes++ })
	b.SetOnEdit(func(Edit) { slot++ })
	b.Edit(0, 0, []byte("x"), Typing) // inside a line: change listeners only
	b.Edit(0, 0, []byte("\n"), Other) // a line break: all of them
	if edits != 1 || changes != 2 || slot != 1 {
		t.Fatalf("edits %d changes %d slot %d", edits, changes, slot)
	}
	rmE()
	rmC()
	b.Edit(0, 0, []byte("\n"), Other)
	if edits != 1 || changes != 2 || slot != 2 {
		t.Fatalf("after remove: edits %d changes %d slot %d", edits, changes, slot)
	}
}

func TestCRLFKeptThroughBatch(t *testing.T) {
	b := New([]byte("a\r\nb\r\nc"))
	b.BatchSel(Other, nil, func() []Sel {
		for _, at := range []int{4, 2, 0} { // LF offsets of the line starts
			b.Edit(at, at, []byte("X\r\n"), Other) // CRLF in pasted text
		}
		return nil
	})
	var out bytes.Buffer
	if err := b.Encode(&out); err != nil {
		t.Fatal(err)
	}
	if want := "X\r\na\r\nX\r\nb\r\nX\r\nc"; out.String() != want {
		t.Fatalf("encoded %q, want %q", out.String(), want)
	}
}

// TestCompactionKeepsText runs the random-edit model with a tiny piece limit,
// so the table is rebuilt over and over, and checks that the piece count stays
// bounded.
func TestCompactionKeepsText(t *testing.T) {
	old := maxPieces
	maxPieces = 6
	defer func() { maxPieces = old }()
	TestRandomEditsAgainstModel(t)

	b := New([]byte(strings.Repeat("line\n", 1000)))
	for i := 0; i < 3000; i++ {
		at := (i * 37) % (b.Len() + 1)
		b.Edit(at, at, []byte("x"), Other)
		if len(b.pieces) > maxPieces+3 {
			t.Fatalf("%d pieces after %d edits", len(b.pieces), i)
		}
	}
	for b.Modified() {
		if _, ok := b.Undo(); !ok {
			break
		}
	}
	if got := string(b.Bytes()); got != strings.Repeat("line\n", 1000) {
		t.Fatal("undo after compaction did not restore the text")
	}
}
