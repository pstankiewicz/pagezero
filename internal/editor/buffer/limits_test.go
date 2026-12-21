package buffer

import (
	"bytes"
	"testing"
)

func TestUndoRedoBigPasteKeepsAddBounded(t *testing.T) {
	b := New([]byte("x"))
	big := bytes.Repeat([]byte("abcdefg\n"), 1<<17) // 1 MiB
	if _, err := b.Edit(1, 1, big, Other); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 300; i++ {
		b.Undo()
		b.Redo()
	}
	if b.Len() != 1+len(big) {
		t.Fatalf("len = %d", b.Len())
	}
	if n := len(b.add); n > 4<<20 {
		t.Fatalf("add array holds %d bytes after 300 undo/redo cycles", n)
	}
	if got := b.Slice(0, b.Len(), nil); !bytes.Equal(got[1:], big) || got[0] != 'x' {
		t.Fatal("text changed")
	}
}

func TestUndoHistoryByteCap(t *testing.T) {
	old := maxUndoBytes
	maxUndoBytes = 100
	defer func() { maxUndoBytes = old }()
	b := New(nil)
	calls := 0
	b.SetOnTrim(func() { calls++ })
	b.Edit(0, 0, []byte("0123456789"), Other)
	b.MarkSaved()
	for i := 0; i < 20; i++ {
		b.Edit(b.Len(), b.Len(), []byte("0123456789"), Other)
	}
	if b.undoBytes > 100 || b.UndoLen() > 10 {
		t.Fatalf("history not capped: %d bytes, %d steps", b.undoBytes, b.UndoLen())
	}
	if calls != 1 {
		t.Fatalf("trim reported %d times, want once", calls)
	}
	if !b.Modified() {
		t.Fatal("dropped saved state must stay modified")
	}
	n := b.UndoLen()
	for {
		if _, ok := b.Undo(); !ok {
			break
		}
	}
	if b.UndoLen() != 0 || b.undoBytes != 0 || b.Len() == 0 {
		t.Fatalf("undo left %d steps, %d bytes, len %d (n=%d)", b.UndoLen(), b.undoBytes, b.Len(), n)
	}
	if !b.Modified() {
		t.Fatal("must stay modified: saved state is gone")
	}
}

func TestUndoHistoryCapCleanShift(t *testing.T) {
	old := maxUndoBytes
	maxUndoBytes = 40
	defer func() { maxUndoBytes = old }()
	b := New(nil)
	for i := 0; i < 3; i++ {
		b.Edit(b.Len(), b.Len(), []byte("0123456789"), Other)
	}
	b.MarkSaved() // 3 steps
	b.Edit(b.Len(), b.Len(), []byte("0123456789"), Other)
	b.Edit(b.Len(), b.Len(), []byte("0123456789"), Other) // drops one step
	b.Undo()
	b.Undo()
	if b.Modified() {
		t.Fatal("saved state still reachable, must be clean")
	}
}
