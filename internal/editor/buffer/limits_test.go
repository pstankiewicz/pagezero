package buffer

import (
	"bytes"
	"runtime"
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
	maxUndoBytes = 10 * (10 + changeOverhead + groupOverhead)
	defer func() { maxUndoBytes = old }()
	b := New(nil)
	calls := 0
	b.SetOnTrim(func() { calls++ })
	b.Edit(0, 0, []byte("0123456789"), Other)
	b.MarkSaved()
	for i := 0; i < 20; i++ {
		b.Edit(b.Len(), b.Len(), []byte("0123456789"), Other)
	}
	if b.undoBytes > maxUndoBytes || b.UndoLen() > 10 {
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
	maxUndoBytes = 4 * (10 + changeOverhead + groupOverhead)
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

func TestUndoPosSurvivesTrim(t *testing.T) {
	old := maxUndoBytes
	maxUndoBytes = 10 * (10 + changeOverhead + groupOverhead)
	defer func() { maxUndoBytes = old }()
	b := New(nil)
	pos := make([]int, 0, 30)
	for i := 0; i < 30; i++ {
		b.Edit(b.Len(), b.Len(), []byte("0123456789"), Other)
		pos = append(pos, b.UndoPos())
		if pos[i] != i+1 {
			t.Fatalf("after edit %d the position is %d", i, pos[i])
		}
	}
	if b.UndoLen() >= 30 {
		t.Fatal("history was not trimmed")
	}
	if _, ok := b.Undo(); !ok || b.UndoPos() != 29 {
		t.Fatalf("after an undo the position is %d, want 29", b.UndoPos())
	}
}

func TestUndoHistoryCountsOverhead(t *testing.T) {
	old := maxUndoBytes
	maxUndoBytes = 1 << 20
	defer func() { maxUndoBytes = old }()
	b := New(nil)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := 0; i < 30000; i++ {
		b.Edit(b.Len(), b.Len(), []byte("x"), Other)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	if b.undoBytes > maxUndoBytes {
		t.Fatalf("history holds %d counted bytes, cap %d", b.undoBytes, maxUndoBytes)
	}
	held := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	if held > 3*int64(maxUndoBytes) {
		t.Fatalf("history holds %d heap bytes for a %d cap", held, maxUndoBytes)
	}
	if b.UndoLen() > 5000 {
		t.Fatalf("%d one-byte steps kept under a 1 MiB cap", b.UndoLen())
	}
}

func TestTextMatchesBytesAndCopiesOnce(t *testing.T) {
	b := New([]byte("hello\nworld\n"))
	b.Edit(5, 5, []byte(", big"), Other)
	b.Edit(0, 0, []byte(">> "), Other)
	if got, want := b.Text(), string(b.Bytes()); got != want {
		t.Fatalf("Text %q, Bytes %q", got, want)
	}
	big := New(bytes.Repeat([]byte("0123456789abcdef\n"), 1<<16))
	if n := testing.AllocsPerRun(3, func() { _ = big.Text() }); n > 2 {
		t.Fatalf("Text made %v allocations", n)
	}
	var m0, m1 runtime.MemStats
	runtime.ReadMemStats(&m0)
	_ = big.Text()
	runtime.ReadMemStats(&m1)
	if d := m1.TotalAlloc - m0.TotalAlloc; d > uint64(big.Len())+4096 {
		t.Fatalf("Text allocated %d bytes for %d bytes of text", d, big.Len())
	}
}
