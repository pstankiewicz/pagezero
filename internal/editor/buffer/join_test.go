package buffer

import "testing"

func TestJoinSince(t *testing.T) {
	b := New([]byte("abc"))
	n := b.UndoLen()
	_, _ = b.Edit(0, 0, []byte("x"), Typing)
	_, _ = b.Edit(4, 4, []byte("y"), Other)
	_, _ = b.Edit(1, 2, nil, Deleting)
	b.JoinSince(n)
	if b.UndoLen() != n+1 {
		t.Fatalf("UndoLen %d", b.UndoLen())
	}
	if string(b.Bytes()) != "xbcy" {
		t.Fatalf("text %q", b.Bytes())
	}
	if _, ok := b.Undo(); !ok || string(b.Bytes()) != "abc" {
		t.Fatalf("undo: %q", b.Bytes())
	}
	if _, ok := b.Redo(); !ok || string(b.Bytes()) != "xbcy" {
		t.Fatalf("redo: %q", b.Bytes())
	}
}

func TestJoinSinceSealsTyping(t *testing.T) {
	b := New(nil)
	_, _ = b.Edit(0, 0, []byte("a"), Typing)
	b.JoinSince(0)
	_, _ = b.Edit(1, 1, []byte("b"), Typing)
	if b.UndoLen() != 2 {
		t.Fatalf("typing merged into a joined step: %d", b.UndoLen())
	}
	b.Seal()
	_, _ = b.Edit(2, 2, []byte("c"), Typing)
	if b.UndoLen() != 3 {
		t.Fatalf("typing merged into a sealed step: %d", b.UndoLen())
	}
}

func TestJoinSinceKeepsSavedState(t *testing.T) {
	b := New([]byte("a"))
	_, _ = b.Edit(0, 0, []byte("x"), Other)
	_, _ = b.Edit(0, 0, []byte("y"), Other)
	b.MarkSaved()
	b.JoinSince(0)
	if b.Modified() {
		t.Fatal("saved at the end of the joined steps: should be clean")
	}
	_, _ = b.Edit(0, 0, []byte("z"), Other)
	b.MarkSaved()
	_, _ = b.Edit(0, 0, []byte("w"), Other)
	b.JoinSince(1)
	if !b.Modified() {
		t.Fatal("saved state inside the joined steps: should be modified")
	}
}
