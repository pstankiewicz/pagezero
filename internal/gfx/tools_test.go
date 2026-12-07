package gfx

// Golden values for the transforms, fill, line, rectangle and block tests
// are ported from the c64_asm plugin of C64 Studio for Untitled 3000
// (tests/c64_asm/js/test_gfx_logic.mjs), MIT License, Copyright (c) 2026
// Marcin Staniszczak and contributors.

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

var arrow = [8]byte{0x18, 0x3c, 0x7e, 0x18, 0x18, 0x18, 0x18, 0x00}

// art renders a rectangle of a canvas as text: '.' for 0, the value digit
// (hex) otherwise.
func art(c Canvas, r Rect) string {
	var sb strings.Builder
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			v := c.At(x, y)
			if v == 0 {
				sb.WriteByte('.')
			} else {
				sb.WriteByte("0123456789abcdef"[v&15])
			}
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

func TestTransformsPorted(t *testing.T) {
	cs := NewCharset(false)
	cs.SetGlyph(1, arrow)
	v := cs.Char(1)
	FlipV(v, Full(v))
	g := cs.Glyph(1)
	for i := range g {
		if g[i] != arrow[7-i] {
			t.Fatalf("flipV %x", g)
		}
	}
	FlipV(v, Full(v))
	cs.SetGlyph(2, [8]byte{0x80, 0x03})
	v2 := cs.Char(2)
	FlipH(v2, Full(v2))
	if g := cs.Glyph(2); g[0] != 0x01 || g[1] != 0xc0 {
		t.Fatalf("flipH %x", g)
	}
	// multicolour: pairs 11 00 01 10 -> 10 01 00 11
	cs.SetMulti(true)
	cs.SetGlyph(3, [8]byte{0b11000110})
	m := cs.Char(3)
	FlipH(m, Full(m))
	if cs.Glyph(3)[0] != 0b10010011 {
		t.Fatalf("mc flip %08b", cs.Glyph(3)[0])
	}
	if err := Rotate90(m, Full(m)); !errors.Is(err, ErrNotAllowed) {
		t.Fatal("no rotation of mc pixels")
	}
	cs.SetMulti(false)
	// a quarter turn: the top row becomes the right column; four turns: back
	cs.SetGlyph(4, [8]byte{0xff})
	r := cs.Char(4)
	Rotate90(r, Full(r))
	if cs.Glyph(4) != [8]byte{1, 1, 1, 1, 1, 1, 1, 1} {
		t.Fatalf("rotate %x", cs.Glyph(4))
	}
	for i := 0; i < 4; i++ {
		Rotate90(v, Full(v))
	}
	if cs.Glyph(1) != arrow {
		t.Fatal("four turns")
	}
	// roll
	cs.SetGlyph(5, [8]byte{0x01})
	s := cs.Char(5)
	Shift(s, Full(s), 1, 0)
	if cs.Glyph(5)[0] != 0x80 {
		t.Fatalf("shift wraps: %x", cs.Glyph(5))
	}
	Shift(s, Full(s), -1, 0)
	if cs.Glyph(5)[0] != 0x01 {
		t.Fatal("shift back")
	}
	cs.SetGlyph(6, arrow)
	s6 := cs.Char(6)
	Shift(s6, Full(s6), 0, 1)
	want := [8]byte{0x00, 0x18, 0x3c, 0x7e, 0x18, 0x18, 0x18, 0x18}
	if cs.Glyph(6) != want {
		t.Fatalf("shift down %x", cs.Glyph(6))
	}
	Shift(s6, Full(s6), 0, -1)
	if cs.Glyph(6) != arrow {
		t.Fatal("shift up")
	}
	cs.SetMulti(true)
	cs.SetGlyph(7, [8]byte{0b11000000})
	s7 := cs.Char(7)
	Shift(s7, Full(s7), 1, 0)
	if cs.Glyph(7)[0] != 0b00110000 {
		t.Fatalf("mc shift %08b", cs.Glyph(7)[0])
	}
}

func TestSpriteRotateClipped(t *testing.T) {
	s := NewSpriteSet(1)
	sp := s.Sprite(0)
	Rectangle(sp, 0, 0, 23, 0, 1, false) // the top row
	if err := Rotate90(sp, Full(sp)); err != nil {
		t.Fatal(err)
	}
	// the 24-long row is now a column, centred and clipped to 21 rows
	for y := 0; y < 21; y++ {
		if sp.At(21, y) != 1 { // x = ox + 21... column right of centre
			continue
		}
	}
	n := 0
	for y := 0; y < 21; y++ {
		for x := 0; x < 24; x++ {
			n += sp.At(x, y)
		}
	}
	if n != 21 {
		t.Fatalf("%d pixels survive, want 21", n)
	}
	for y := 0; y < 21; y++ {
		if sp.At(21, y) != 1 {
			t.Fatalf("column x=21 row %d", y)
		}
	}
}

func TestShapesGolden(t *testing.T) {
	cs := NewCharset(false)
	sh := cs.Sheet()
	Line(sh, 0, 0, 7, 3, 1)
	if got := art(sh, Rect{0, 0, 8, 4}); got != "11......\n..11....\n....11..\n......11\n" {
		t.Fatalf("line:\n%s", got)
	}
	if got := LinePoints(0, 0, 3, 3); !reflect.DeepEqual(got, [][2]int{{0, 0}, {1, 1}, {2, 2}, {3, 3}}) {
		t.Fatal(got)
	}
	if n := len(LinePoints(0, 0, 39, 24)); n != 40 {
		t.Fatal(n)
	}
	if len(RectPoints(0, 0, 2, 2, false)) != 8 || len(RectPoints(2, 2, 0, 0, true)) != 9 {
		t.Fatal("rect points")
	}
	cs = NewCharset(false)
	sh = cs.Sheet()
	Rectangle(sh, 1, 1, 5, 3, 1, false)
	if got := art(sh, Rect{0, 0, 7, 5}); got != ".......\n.11111.\n.1...1.\n.11111.\n.......\n" {
		t.Fatalf("rect:\n%s", got)
	}
	cs = NewCharset(false)
	sh = cs.Sheet()
	Ellipse(sh, 0, 0, 8, 6, 1, false)
	if got := art(sh, Rect{0, 0, 9, 7}); got != ellipseGolden {
		t.Fatalf("ellipse:\n%s", got)
	}
	cs = NewCharset(false)
	sh = cs.Sheet()
	Ellipse(sh, 0, 0, 8, 6, 1, true)
	if sh.At(4, 3) != 1 || sh.At(0, 0) != 0 || sh.At(4, 0) != 1 || sh.At(0, 3) != 1 {
		t.Fatal("filled ellipse")
	}
	// clipping at the edges is silent
	if err := Line(sh, -5, -5, 3, 3, 1); err != nil {
		t.Fatal(err)
	}
	if err := Line(sh, 0, 0, 1<<20, 0, 1); !errors.Is(err, ErrRange) {
		t.Fatal("hostile coordinates")
	}
}

const ellipseGolden = "" +
	"..11111..\n" +
	".1.....1.\n" +
	"1.......1\n" +
	"1.......1\n" +
	"1.......1\n" +
	".1.....1.\n" +
	"..11111..\n"

func TestFloodAndBlocksPorted(t *testing.T) {
	s := NewTextScreen(TextStandard)
	for y := 0; y < Rows; y++ {
		s.SetCell(10, y, Cell{Code: 160, Colour: 14}) // a wall at x = 10
	}
	val := func(code, col int) int { return code | col<<8 }
	if err := FloodFill(s, 0, 0, val(81, 2)); err != nil {
		t.Fatal(err)
	}
	if s.At(0, 0) != val(81, 2) || s.At(9, 0) != val(81, 2) || s.At(10, 0) != val(160, 14) ||
		s.At(11, 0) != val(32, 14) || s.At(9, 24) != val(81, 2) {
		t.Fatal("fill")
	}
	cl, err := Copy(s, NewRect(9, 0, 11, 1))
	if err != nil || cl.W != 3 || cl.H != 2 {
		t.Fatal(cl, err)
	}
	if !reflect.DeepEqual(cl.Vals[:3], []int{val(81, 2), val(160, 14), val(32, 14)}) {
		t.Fatal(cl.Vals)
	}
	if err := Paste(s, cl, 38, 24); err != nil { // cut at the edges
		t.Fatal(err)
	}
	if s.At(38, 24) != val(81, 2) || s.At(39, 24) != val(160, 14) {
		t.Fatal("paste")
	}
	ecm := NewTextScreen(TextECM)
	if err := Paste(ecm, cl, 0, 0); !errors.Is(err, ErrClipType) {
		t.Fatal("clipboard type")
	}
	if err := s.Undo(); !err {
		t.Fatal("paste is one step")
	}
}

func TestToolsOnConstrainedBitmap(t *testing.T) {
	b := NewBitmap(false)
	// a line across a cell in two colours is fine
	if err := Line(b, 0, 0, 7, 0, 5); err != nil {
		t.Fatal(err)
	}
	// a diagonal of a third colour in the same cell conflicts, atomically
	before := b.Bytes(PartData)
	var c *Conflict
	if err := Line(b, 0, 0, 7, 7, 9); !errors.As(err, &c) {
		t.Fatalf("want conflict, got %v", err)
	}
	if !reflect.DeepEqual(before, b.Bytes(PartData)) || b.UndoDepth() != 1 {
		t.Fatal("failed tool left traces")
	}
	// flipping a cell with two colours is fine (final state is checked)
	Rectangle(b, 0, 0, 7, 7, 3, true)
	Line(b, 0, 0, 7, 0, 5)
	if err := FlipV(b, Rect{0, 0, 8, 8}); err != nil {
		t.Fatal(err)
	}
	if b.At(0, 7) != 5 || b.At(0, 0) != 3 {
		t.Fatal("flip")
	}
	// swap the two colours
	if err := SwapColours(b, Rect{0, 0, 8, 8}, 3, 5); err != nil {
		t.Fatal(err)
	}
	if b.At(0, 7) != 3 || b.At(0, 0) != 5 {
		t.Fatal("swap")
	}
	// one stroke is one undo step
	n := b.UndoDepth()
	Rectangle(b, 16, 0, 23, 7, 2, true)
	if b.UndoDepth() != n+1 {
		t.Fatal("grouping")
	}
	b.Undo()
	if b.At(16, 0) != 0 {
		t.Fatal("undo stroke")
	}
}

func TestOverlays(t *testing.T) {
	b := NewBitmap(true)
	o := CharGrid(b)
	if len(o.X) != 41 || o.X[1] != 4 || len(o.Y) != 26 {
		t.Fatalf("%d %d", len(o.X), len(o.Y))
	}
	if g := CellGrid(NewSpriteSet(1).Sprite(0)); len(g.X) != 25 || len(g.Y) != 22 {
		t.Fatal("pixel grid")
	}
	rl := RasterLines(NewTextScreen(TextStandard))
	if len(rl) != 25 || rl[1].Line != 59 {
		t.Fatalf("%v", rl[:2])
	}
}
