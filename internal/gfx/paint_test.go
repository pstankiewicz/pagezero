package gfx

import (
	"bytes"
	"errors"
	"math/rand"
	"testing"
)

var (
	_ Painter = (*NUFLI)(nil)
	_ Painter = (*FLI)(nil)
)

// paintCheck paints (x, y) and checks the rule every paint keeps: on
// success the pixel has the colour and no other pixel changed, the edits
// are the bytes that changed and one undo step reverts them; on refusal
// nothing changed and the error names a rule.
func paintCheck(t *testing.T, n *NUFLI, x, y, v int) ([]Edit, error) {
	t.Helper()
	img, pic, depth := n.Image(), n.Render(), n.UndoDepth()
	pre, perr := n.PaintPreview(x, y, v)
	if !bytes.Equal(n.Image(), img) || n.UndoDepth() != depth {
		t.Fatalf("(%d,%d)=%d: the preview changed the picture", x, y, v)
	}
	edits, err := n.Paint(x, y, v)
	if (err == nil) != (perr == nil) || len(edits) != len(pre) {
		t.Fatalf("(%d,%d)=%d: preview %v %v, paint %v %v", x, y, v, pre, perr, edits, err)
	}
	if err != nil {
		var ce *ConstraintError
		if !errors.As(err, &ce) || ce.Key == "" {
			t.Fatalf("(%d,%d)=%d: refusal %v names no rule", x, y, v, err)
		}
		if !bytes.Equal(n.Image(), img) || n.UndoDepth() != depth {
			t.Fatalf("(%d,%d)=%d: a refused paint changed the picture", x, y, v)
		}
		return nil, err
	}
	after := n.Render()
	for i := range after {
		want := pic[i]
		if i == y*320+x {
			want = uint8(v)
		}
		if after[i] != want {
			t.Fatalf("(%d,%d)=%d: pixel (%d,%d) is %d, not %d", x, y, v, i%320, i/320, after[i], want)
		}
	}
	now := n.Image()
	changed := 0
	for i := range now {
		if now[i] != img[i] {
			changed++
		}
	}
	if changed != len(edits) {
		t.Fatalf("(%d,%d)=%d: %d bytes changed, %d edits", x, y, v, changed, len(edits))
	}
	for i, e := range edits {
		if e.Part != PartData || img[e.Off] != e.Old || now[e.Off] != e.New || pre[i] != e {
			t.Fatalf("(%d,%d)=%d: edit %+v (preview %+v)", x, y, v, e, pre[i])
		}
	}
	if len(edits) > 0 {
		if n.UndoDepth() != depth+1 {
			t.Fatalf("(%d,%d)=%d: %d undo steps", x, y, v, n.UndoDepth()-depth)
		}
		n.Undo()
		if !bytes.Equal(n.Image(), img) {
			t.Fatalf("(%d,%d)=%d: undo does not restore the picture", x, y, v)
		}
		n.Redo()
	}
	return edits, nil
}

func ruleKey(err error) string {
	var ce *ConstraintError
	if errors.As(err, &ce) {
		return ce.Key
	}
	return ""
}

// screenEdit says whether e changes a screen byte (a cell's colours).
func screenEdit(n *NUFLI, e Edit) bool { return n.screen[e.Off+2] }

func TestNUFLIPaintUnderlay(t *testing.T) {
	const ink, paper, under = 1, 6, 14
	n := NewNUFLI(ink, paper, under)
	// A single pixel of the underlay colour on an empty cell: the underlay
	// bit covers the pixel beside it too, which keeps paper only through
	// its bitmap bit, with the cell's unused ink made paper.
	edits, err := paintCheck(t, n, 101, 50, under)
	if err != nil {
		t.Fatal(err)
	}
	slot := false
	for _, e := range edits {
		slot = slot || screenEdit(n, e)
	}
	if !slot {
		t.Errorf("expected a colour slot change: %+v", edits)
	}

	// With ink and paper both in use the neighbour cannot keep paper.
	n = NewNUFLI(ink, paper, under)
	if _, err := paintCheck(t, n, 96, 50, ink); err != nil {
		t.Fatal(err)
	}
	if _, err := paintCheck(t, n, 101, 50, under); ruleKey(err) != "gfx_rule_nufli_pair" {
		t.Errorf("want the pair rule, got %v", err)
	}
	// Painting the pair as an area works: one sprite bit, no colours.
	n.ClearHistory()
	img := n.Image()
	if err := n.Write(100, 50, 2, 1, []int{under, under}); err != nil {
		t.Fatal(err)
	}
	if n.At(100, 50) != under || n.At(101, 50) != under || n.At(96, 50) != ink || n.At(102, 50) != paper {
		t.Error("area paint")
	}
	now := n.Image()
	for i := range now {
		if now[i] != img[i] && n.screen[i+2] {
			t.Errorf("the area paint changed screen byte $%04X", i+NUFLILoad)
		}
	}
	if n.UndoDepth() != 1 {
		t.Errorf("the area paint is %d undo steps", n.UndoDepth())
	}
	// A pixel of the pair back to ink: its bitmap bit.
	if edits, err := paintCheck(t, n, 101, 50, ink); err != nil || len(edits) != 1 {
		t.Errorf("ink over under: %+v %v", edits, err)
	}
}

func TestNUFLIPaintBugArea(t *testing.T) {
	const ink, paper, under = 1, 6, 14
	n := NewNUFLI(ink, paper, under)
	// Lines 2-7 of a cell row read $FF (light grey) in the first three
	// columns; the other colours there come from the sprites: paper, under
	// and ink from the multicolour sprite's 2-bit pixels, ink from the
	// hires sprite over it.
	for _, y := range []int{2, 3, 50, 133} {
		for _, x := range []int{0, 7, 12, 23} {
			for _, v := range []int{ink, paper, 15, paper} {
				if _, err := paintCheck(t, n, x, y, v); err != nil {
					t.Errorf("(%d,%d)=%d: %v", x, y, v, err)
				}
			}
			// Under is a multicolour value, two pixels wide: beside paper
			// it cannot go, beside ink (the hires sprite) it can, clearing
			// the pixel's hires bit and setting the multicolour value.
			if _, err := paintCheck(t, n, x, y, under); ruleKey(err) != "gfx_rule_nufli_pair" {
				t.Errorf("(%d,%d): want the pair rule, got %v", x, y, err)
			}
			if _, err := paintCheck(t, n, x^1, y, ink); err != nil {
				t.Fatal(err)
			}
			if _, err := paintCheck(t, n, x, y, ink); err != nil {
				t.Fatal(err)
			}
			edits, err := paintCheck(t, n, x, y, under)
			if err != nil {
				t.Errorf("(%d,%d) under beside ink: %v", x, y, err)
			} else if len(edits) != 2 {
				t.Errorf("(%d,%d) under beside ink: %+v", x, y, edits)
			}
		}
	}
	// A colour neither the bitmap nor the sprites have there.
	if _, err := paintCheck(t, n, 5, 3, 2); ruleKey(err) != "gfx_rule_nufli_colour" {
		t.Errorf("want the colour rule, got %v", err)
	}
}

func TestNUFLIPaintCell(t *testing.T) {
	n := NewNUFLI(1, 6, 14)
	if _, err := paintCheck(t, n, 200, 60, 1); err != nil {
		t.Fatal(err)
	}
	// No colour of the cell is free: ink and paper both show.
	if _, err := paintCheck(t, n, 203, 60, 2); ruleKey(err) != "gfx_rule_nufli_cell" {
		t.Errorf("want the cell rule, got %v", err)
	}
	// In a cell with paper only, a new colour becomes its ink.
	edits, err := paintCheck(t, n, 300, 60, 2)
	if err != nil || len(edits) != 2 {
		t.Errorf("new colour: %+v %v", edits, err)
	}
}

// Random paints on random pictures keep the paint rule and display as the
// model says (the VICE check of a painted picture is in package display).
func TestNUFLIPaintRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	n := NewNUFLI(0, 1, 2)
	ok, refused := 0, 0
	for i := 0; i < 600; i++ {
		x, y, v := rng.Intn(320), rng.Intn(200), rng.Intn(16)
		if i%3 == 0 {
			v = []int{0, 1, 2}[rng.Intn(3)]
		}
		if _, err := paintCheck(t, n, x, y, v); err != nil {
			refused++
		} else {
			ok++
		}
	}
	t.Logf("%d painted, %d refused", ok, refused)
	if ok < 300 {
		t.Errorf("only %d of 600 paints worked (%d refused)", ok, refused)
	}
}

// A picture painted pixel by pixel can be written as a whole onto a new
// one with the same colours: blocks the search cannot paint together (two
// screen colours to change) are painted line by line or pixel by pixel.
func TestNUFLIWritePicture(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	src := NewNUFLI(0, 1, 2)
	for i := 0; i < 3000; i++ {
		_ = src.Set(rng.Intn(320), rng.Intn(200), rng.Intn(16))
	}
	pic := src.Render()
	vals := make([]int, len(pic))
	for i, c := range pic {
		vals[i] = int(c)
	}
	n := NewNUFLI(0, 1, 2)
	if err := n.Write(0, 0, 320, 200, vals); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(n.Render(), pic) || n.UndoDepth() != 1 {
		t.Error("the written picture differs")
	}
	// All or nothing: an area that cannot be painted changes nothing.
	img := n.Image()
	noise := make([]int, 32*32)
	for i := range noise {
		noise[i] = rng.Intn(16)
	}
	if err := n.Write(100, 100, 32, 32, noise); ruleKey(err) == "" {
		t.Errorf("noise: %v", err)
	}
	if !bytes.Equal(n.Image(), img) || n.UndoDepth() != 1 {
		t.Error("a refused write changed the picture")
	}
}

func TestFLIPaintSlot(t *testing.T) {
	f := NewFLI(AFLI)
	before := f.At(100, 10)
	data, scr := f.Bytes(PartData), f.Bytes(PartScreen)
	pre, err := f.PaintPreview(100, 10, 5)
	if err != nil || len(pre) == 0 {
		t.Fatalf("preview %+v %v", pre, err)
	}
	if f.At(100, 10) != before || !bytes.Equal(f.Bytes(PartData), data) || !bytes.Equal(f.Bytes(PartScreen), scr) {
		t.Fatal("the preview changed the picture")
	}
	edits, err := f.Paint(100, 10, 5)
	if err != nil || len(edits) != len(pre) {
		t.Fatalf("paint %+v %v", edits, err)
	}
	slot := false
	for i, e := range edits {
		slot = slot || e.Part == PartScreen
		if e != pre[i] {
			t.Errorf("edit %+v, preview %+v", e, pre[i])
		}
	}
	if !slot || f.At(100, 10) != 5 || f.At(101, 10) != before {
		t.Errorf("slot change: %+v", edits)
	}
	if f.UndoDepth() != 1 {
		t.Errorf("%d undo steps", f.UndoDepth())
	}
	if _, err := f.Paint(3, 10, 5); ruleKey(err) != "gfx_rule_fli_bug" {
		t.Errorf("bug cell: %v", err)
	}
}
