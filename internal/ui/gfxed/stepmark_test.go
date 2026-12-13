package gfxed

import (
	"testing"

	"pagezero/internal/gfx"
)

func sameCell(a, b gfx.Conflict) bool { return a.CellX == b.CellX && a.CellY == b.CellY }


func TestStepMarkWalksTheConflictsAndWraps(t *testing.T) {
	img := make([]uint8, picW*picH)
	for _, y := range []int{100, 20, 150} {
		for i := 0; i < 8; i++ {
			img[y*picW+40+i] = uint8(i)
		}
	}
	ed, bad, err := NewFromColours(tr(t), TargetAFLI, img)
	if err != nil || len(bad) < 2 {
		t.Fatalf("%v, %d conflicts", err, len(bad))
	}
	n := ed.MarkCount()
	if n != len(bad) {
		t.Fatalf("count %d, want %d", n, len(bad))
	}
	if _, ok := ed.currentMark(); ok {
		t.Fatal("a mark is current before the first step")
	}
	for i := 0; i < n; i++ {
		if !ed.StepMark(1) {
			t.Fatal("no step")
		}
		if got, _ := ed.currentMark(); !sameCell(got, ed.Marks()[i]) {
			t.Fatalf("step %d shows %v", i, got)
		}
	}
	ed.StepMark(1) // wraps to the first
	if got, _ := ed.currentMark(); !sameCell(got, ed.Marks()[0]) {
		t.Fatalf("no wrap: %v", got)
	}
	ed.StepMark(-1) // back to the last
	if got, _ := ed.currentMark(); !sameCell(got, ed.Marks()[n-1]) {
		t.Fatalf("no wrap back: %v", got)
	}
	if ed.Status() == "" {
		t.Fatal("no message")
	}
	ed.SetInk(3)
	ed.commit()
	if ed.StepMark(1) {
		t.Fatal("stepped without marks")
	}
}
