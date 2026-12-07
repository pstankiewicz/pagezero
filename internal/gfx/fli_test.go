package gfx

import (
	"errors"
	"math/rand"
	"testing"
)

func TestFLIModes(t *testing.T) {
	for _, tc := range []struct {
		m      FLIMode
		frames int
		multi  bool
		w, pw  int
	}{{AFLI, 1, false, 320, 1}, {FLIMulti, 1, true, 160, 2}, {IFLI, 2, true, 160, 2}} {
		f := NewFLI(tc.m)
		w, h := f.Size()
		if f.Frames() != tc.frames || f.Mode().Multi() != tc.multi || w != tc.w || h != 200 || f.PixelW() != tc.pw {
			t.Errorf("%v: frames %d multi %v size %dx%d pw %d", tc.m, f.Frames(), f.Mode().Multi(), w, h, f.PixelW())
		}
		if len(f.Bytes(PartData)) != tc.frames*8000 || len(f.Bytes(PartScreen)) != tc.frames*8000 {
			t.Errorf("%v: part sizes", tc.m)
		}
	}
}

func TestAFLIPerLineColours(t *testing.T) {
	f := NewFLI(AFLI)
	// Eight different colour pairs in the 8 lines of one cell: allowed.
	for y := 0; y < 8; y++ {
		for x := 24; x < 32; x++ {
			if err := f.Set(x, y, y+1); err != nil {
				t.Fatalf("line %d: %v", y, err)
			}
		}
		if err := f.Set(25, y, 15-y); err != nil {
			t.Fatalf("line %d: %v", y, err)
		}
	}
	for y := 0; y < 8; y++ {
		if f.At(24, y) != y+1 || f.At(25, y) != 15-y {
			t.Errorf("line %d: %d %d", y, f.At(24, y), f.At(25, y))
		}
	}
	// A third colour in one line is a conflict, but only in that line.
	err := f.Set(26, 3, 2)
	var c *Conflict
	if !errors.As(err, &c) || c.Limit != 2 || c.CellY != 3 {
		t.Fatalf("want a conflict on line 3: %v", err)
	}
	if f.At(26, 3) != 4 {
		t.Error("a refused edit changed the picture")
	}
}

func TestFLIBugColumns(t *testing.T) {
	for _, m := range []FLIMode{AFLI, FLIMulti, IFLI} {
		f := NewFLI(m)
		cw := f.cw()
		err := f.Set(cw*FLIBugCols-1, 5, 7)
		var ce *ConstraintError
		if !errors.As(err, &ce) || ce.Key != "gfx_rule_fli_bug" {
			t.Errorf("%v: bug column accepted: %v", m, err)
		}
		if err := f.Set(cw*FLIBugCols, 5, 7); err != nil {
			t.Errorf("%v: first good column refused: %v", m, err)
		}
		// Write leaves bug cells alone and still works.
		vals := make([]int, 2*cw*FLIBugCols)
		for i := range vals {
			vals[i] = 9
		}
		if err := f.Write(0, 20, cw*FLIBugCols*2, 1, vals); err != nil {
			t.Errorf("%v: write: %v", m, err)
		}
		if f.At(0, 20) == 9 {
			t.Errorf("%v: bug pixel drawn", m)
		}
		if f.At(cw*FLIBugCols, 20) != 9 {
			t.Errorf("%v: pixel after the bug not drawn", m)
		}
	}
}

func TestFLIMulticolourColourRAM(t *testing.T) {
	f := NewFLI(FLIMulti)
	if err := f.SetBackground(6); err != nil {
		t.Fatal(err)
	}
	x0 := 4 * 4 // a cell clear of the bug
	// Per line two colours of the screens plus one colour RAM colour.
	for y := 0; y < 8; y++ {
		for px, c := range []int{1 + y%3, 9, 2, 6} {
			if err := f.Set(x0+px, y, c); err != nil {
				t.Fatalf("y%d px%d: %v", y, px, err)
			}
		}
	}
	for y := 0; y < 8; y++ {
		for px, c := range []int{1 + y%3, 9, 2, 6} {
			if f.At(x0+px, y) != c {
				t.Fatalf("y%d px%d: %d want %d", y, px, f.At(x0+px, y), c)
			}
		}
	}
	// Colours 2, 9 and 1+y%3 plus the background: a line with 3 other colours needs the colour RAM.
	err := f.Set(x0+3, 0, 14)
	var c *Conflict
	if !errors.As(err, &c) {
		t.Fatalf("a fourth colour in a line must conflict: %v", err)
	}
	if f.At(x0+3, 0) != 6 {
		t.Error("a refused edit changed the picture")
	}
}

func TestIFLISharedColourRAM(t *testing.T) {
	f := NewFLI(IFLI)
	x0 := 16
	f.SetFrame(1)
	if err := f.Set(x0, 2, 5); err != nil {
		t.Fatal(err)
	}
	if err := f.Set(x0+1, 2, 5); err != nil {
		t.Fatal(err)
	}
	f.SetFrame(0)
	pic1 := f.Render(1)
	// Whatever frame 0 does with the colour RAM, frame 1 keeps its picture.
	for y := 0; y < 8; y++ {
		for px := 0; px < 4; px++ {
			if err := f.Set(x0+px, y, 1+(px+y)%3); err != nil {
				t.Fatalf("y%d px%d: %v", y, px, err)
			}
		}
	}
	after := f.Render(1)
	for i := range pic1 {
		if pic1[i] != after[i] {
			t.Fatalf("frame 1 changed at %d,%d", i%320, i/320)
		}
	}
	f.SetFrame(1)
	if f.At(x0, 2) != 5 {
		t.Error("frame 1 lost its colour")
	}
}

func TestFLILineBackground(t *testing.T) {
	f := NewFLILineBg(IFLI)
	if err := f.SetLineBackground(10, 19, 11); err != nil {
		t.Fatal(err)
	}
	if f.LineBackground(12) != 11 || f.LineBackground(20) != 0 {
		t.Error("line backgrounds")
	}
	f.SetFrame(1)
	if f.At(40, 12) != 11 {
		t.Errorf("background pixel is %d", f.At(40, 12))
	}
	if err := NewFLI(FLIMulti).SetLineBackground(0, 1, 1); !errors.Is(err, ErrNotAllowed) {
		t.Error("a picture with one background took a line background")
	}
	if !f.Undo() {
		t.Error("nothing to undo")
	}
	if f.LineBackground(12) != 0 {
		t.Error("undo of a line background")
	}
	// A format that keeps lines 196-199 in one byte ties them.
	g, err := NewFLIFrom(FLIMulti, FLIData{Bitmap: make([]byte, 8000), Screens: make([]byte, 8000),
		Colour: make([]byte, 1000), LineBg: make([]byte, 200), TiedFrom: 196})
	if err != nil {
		t.Fatal(err)
	}
	if err := g.SetLineBackground(198, 198, 5); err != nil {
		t.Fatal(err)
	}
	for y := 195; y < 200; y++ {
		if want := uint8(5); y < 196 && g.LineBackground(y) != 0 || y >= 196 && g.LineBackground(y) != want {
			t.Errorf("line %d: %d", y, g.LineBackground(y))
		}
	}
}

// Lines 196-199 show one screen byte: one colour pair for all four lines
// of a cell.
func TestFLILastLinesShareTheScreen(t *testing.T) {
	f := NewFLI(AFLI)
	for x := 24; x < 32; x++ {
		if err := f.Set(x, 196, 2); err != nil {
			t.Fatal(err)
		}
	}
	// lines 197-199 still show colour 0: 0 and 2 are the pair
	if err := f.Set(24, 198, 7); err == nil {
		t.Error("a third colour in lines 196-199 of a cell was accepted")
	}
	if err := f.Set(24, 198, 2); err != nil {
		t.Fatal(err)
	}
	if f.At(24, 198) != 2 || f.At(25, 198) != 0 || f.At(25, 196) != 2 || f.ScreenByte(0, 199, 3) != f.ScreenByte(0, 196, 3) {
		t.Error("lines 196-199")
	}
	// Line 195 is free.
	if err := f.Set(24, 195, 9); err != nil {
		t.Error(err)
	}
}

// Render of the second IFLI frame is one pixel to the right.
func TestIFLIRenderShift(t *testing.T) {
	f := NewFLILineBg(IFLI)
	_ = f.SetLineBackground(0, 199, 6)
	f.SetFrame(1)
	if err := f.Set(12, 0, 1); err != nil {
		t.Fatal(err)
	}
	r := f.Render(1)
	if r[0] != 6 || r[24] != 6 || r[25] != 1 || r[26] != 1 || r[27] != 6 {
		t.Errorf("frame 1 row 0: %v", r[20:28])
	}
	if f.Render(0)[25] != 6 {
		t.Error("frame 0 changed")
	}
}
func TestFLIUndoAndChanges(t *testing.T) {
	f := NewFLI(FLIMulti)
	before := f.Bytes(PartData)
	if err := f.Set(20, 9, 7); err != nil {
		t.Fatal(err)
	}
	if f.At(20, 9) != 7 || f.UndoDepth() != 1 {
		t.Fatalf("not set or not one step: %d", f.UndoDepth())
	}
	f.Undo()
	if string(f.Bytes(PartData)) != string(before) || f.At(20, 9) != 0 {
		t.Error("undo")
	}
	f.Redo()
	if f.At(20, 9) != 7 {
		t.Error("redo")
	}
}

// Random drawing never breaks the rules: every accepted edit shows the
// colour and leaves the other frame of an interlaced picture alone.
func TestFLIRandomEdits(t *testing.T) {
	for _, m := range []FLIMode{AFLI, FLIMulti, IFLI} {
		rng := rand.New(rand.NewSource(7))
		f := NewFLI(m)
		w, h := f.Size()
		for i := 0; i < 4000; i++ {
			f.SetFrame(rng.Intn(f.Frames()))
			x, y, v := f.cw()*FLIBugCols+rng.Intn(w-f.cw()*FLIBugCols), rng.Intn(h), rng.Intn(16)
			var other []uint8
			if f.Frames() == 2 {
				other = f.Render(1 - f.Frame())
			}
			if err := f.Set(x, y, v); err != nil {
				continue
			}
			if f.At(x, y) != v {
				t.Fatalf("%v: set %d,%d=%d shows %d", m, x, y, v, f.At(x, y))
			}
			if other != nil {
				now := f.Render(1 - f.Frame())
				for j := range other {
					if other[j] != now[j] {
						t.Fatalf("%v: the other frame changed at %d,%d", m, j%320, j/320)
					}
				}
			}
		}
	}
}

func TestFLIFromColours(t *testing.T) {
	img := make([]uint8, 160*200)
	for y := 0; y < 200; y++ {
		for x := 0; x < 160; x++ {
			img[y*160+x] = uint8((x/4 + y) % 4) // 4 colours: always fits (background + 3)
		}
	}
	f, bad, err := FLIFromColours(FLIMulti, [][]uint8{img}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(bad) != 0 {
		t.Errorf("%d conflicts", len(bad))
	}
	for y := 0; y < 200; y++ {
		for x := 12; x < 160; x++ {
			if f.At(x, y) != int(img[y*160+x]) {
				t.Fatalf("%d,%d: %d want %d", x, y, f.At(x, y), img[y*160+x])
			}
		}
	}
	// Too many colours in a line: conflicts, the cell stays empty.
	for x := 0; x < 160; x++ {
		img[x] = uint8(x % 16)
	}
	_, bad, err = FLIFromColours(FLIMulti, [][]uint8{img}, 0)
	if err != nil || len(bad) == 0 {
		t.Errorf("expected conflicts: %v %d", err, len(bad))
	}
	if _, _, err := FLIFromColours(IFLI, [][]uint8{img}, 0); err == nil {
		t.Error("IFLI needs two images")
	}
}
