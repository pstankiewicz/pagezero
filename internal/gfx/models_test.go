package gfx

// Tests ported in part from the c64_asm plugin of C64 Studio for Untitled
// 3000 (tests/c64_asm/js/test_gfx_logic.mjs, test_debug_parts.py), MIT
// License, Copyright (c) 2026 Marcin Staniszczak and contributors.

import (
	"errors"
	"reflect"
	"testing"
)

func TestCharsetPixels(t *testing.T) {
	cs := NewCharset(false)
	v := cs.Char(0)
	v.Set(0, 0, 1)
	v.Set(7, 1, 1)
	if g := cs.Glyph(0); g[0] != 0x80 || g[1] != 0x01 {
		t.Fatalf("glyph %x", g)
	}
	if v.At(7, 1) != 1 {
		t.Fatal("At")
	}
	v.Set(0, 0, 0)
	if cs.Glyph(0)[0] != 0 {
		t.Fatal("clear")
	}
	cs.SetMulti(true)
	m := cs.Char(0)
	if w, h := m.Size(); w != 4 || h != 8 {
		t.Fatalf("size %d %d", w, h)
	}
	m.Set(1, 2, 2) // pixel 1 = bits 5-4
	if cs.Glyph(0)[2] != 0b00100000 || m.At(1, 2) != 2 {
		t.Fatalf("mc %b", cs.Glyph(0)[2])
	}
	m.Set(1, 2, 3)
	if cs.Glyph(0)[2] != 0b00110000 {
		t.Fatal("mc 3")
	}
	if err := m.Set(0, 0, 4); !errors.Is(err, ErrRange) {
		t.Fatal("value 4 in mc")
	}
	if err := m.Set(4, 0, 1); !errors.Is(err, ErrRange) {
		t.Fatal("x out")
	}
}

func TestHiresConflict(t *testing.T) {
	b := NewBitmap(false)
	b.Set(0, 0, 5)
	err := b.Set(1, 0, 6)
	var c *Conflict
	if !errors.As(err, &c) {
		t.Fatalf("want conflict, got %v", err)
	}
	if c.CellX != 0 || c.CellY != 0 || c.Want != 6 || c.Limit != 2 || len(c.Colours) != 3 {
		t.Fatalf("%+v", c)
	}
	if b.At(1, 0) != 0 || b.At(0, 0) != 5 {
		t.Fatal("a failed Set changed pixels")
	}
	// another cell is independent
	if err := b.Set(8, 0, 6); err != nil {
		t.Fatal(err)
	}
	// repaint the whole 8x8 cell in two colours via Write: no conflict
	vals := make([]int, 64)
	for i := range vals {
		vals[i] = 1 + i%2
	}
	if err := b.Write(0, 0, 8, 8, vals); err != nil {
		t.Fatal(err)
	}
	if b.At(0, 0) != 1 || b.At(1, 0) != 2 {
		t.Fatal("write")
	}
	// colour replacement keeps the cell valid: slot colour changes
	if err := b.Set(0, 0, 3); err == nil {
		t.Fatal("third colour must conflict")
	}
	b.Undo()
	if b.At(0, 0) != 5 {
		t.Fatal("undo of Write")
	}
}

func TestMulticolourBitmap(t *testing.T) {
	b := NewBitmap(true)
	b.SetBackground(6)
	if b.At(0, 0) != 6 {
		t.Fatal("00 pixels show the background")
	}
	// background-coloured pixels never need a slot
	for x := 0; x < 4; x++ {
		if err := b.Set(x, 0, 6); err != nil {
			t.Fatal(err)
		}
	}
	// 3 non-background colours fit; the fourth does not
	for i, c := range []int{1, 2, 3} {
		if err := b.Set(i, 1, c); err != nil {
			t.Fatalf("colour %d: %v", c, err)
		}
	}
	var c *Conflict
	if err := b.Set(3, 1, 4); !errors.As(err, &c) || c.Limit != 3 {
		t.Fatalf("want conflict, got %v", err)
	}
	// but the cell's old colour 0 occupies a slot until it is overwritten:
	// all other pixels of the cell are colour 0, so 0,1,2,3 is already 4.
}

func TestMulticolourSlotsRoundTrip(t *testing.T) {
	b := NewBitmap(true)
	b.SetBackground(0)
	for x := 0; x < 4; x++ {
		b.Set(x, 0, []int{0, 1, 2, 3}[x])
	}
	// all other pixels of cell 0 are the background (colour 0)
	if got := b.cellColours(0)[:4]; !reflect.DeepEqual(got, []uint8{0, 1, 2, 3}) {
		t.Fatal(got)
	}
	by := b.Bytes(PartData)[0]
	if by != 0b00_01_10_11 {
		t.Fatalf("byte %08b", by)
	}
}

func TestFromColoursConflicts(t *testing.T) {
	img := make([]uint8, 320*200)
	for x := 0; x < 3; x++ {
		img[x] = uint8(x + 1) // cell 0 has 4 colours with the 0s
	}
	b, bad, err := FromColours(false, img, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(bad) != 1 || bad[0].CellX != 0 || bad[0].CellY != 0 {
		t.Fatalf("%+v", bad)
	}
	if b.UndoDepth() != 0 {
		t.Fatal("history")
	}
	if _, _, err := FromColours(false, img[:5], 0); err == nil {
		t.Fatal("short image")
	}
}

func TestTextScreen(t *testing.T) {
	s := NewTextScreen(TextStandard)
	if err := s.SetCell(0, 0, Cell{Code: 200, Colour: 3}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCell(0, 0, Cell{Code: 1, Bg: 2}); err == nil {
		t.Fatal("bg select outside ECM")
	}
	s.SetMode(TextECM)
	var ce *ConstraintError
	if err := s.SetCell(1, 0, Cell{Code: 64}); !errors.As(err, &ce) {
		t.Fatal("ECM has 64 chars")
	}
	if err := s.SetCell(1, 0, Cell{Code: 5, Bg: 3, Colour: 1}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Cell(1, 0); got != (Cell{Code: 5, Bg: 3, Colour: 1}) {
		t.Fatalf("%+v", got)
	}
	if s.Bytes(PartScreen)[1] != 3<<6|5 {
		t.Fatal("ecm byte")
	}
	s.SetMode(TextMulticolour)
	s.SetCell(2, 0, Cell{Code: 1, Colour: 9})
	s.SetCell(3, 0, Cell{Code: 1, Colour: 2})
	if !s.IsMulticolour(2, 0) || s.IsMulticolour(3, 0) || s.EffectiveColour(2, 0) != 1 {
		t.Fatal("mc cell")
	}
}

func TestScreenCode(t *testing.T) {
	cases := []struct {
		ch         rune
		lower, rev bool
		want       int
	}{
		{'@', false, false, 0}, {'A', false, false, 1}, {'a', false, false, 1},
		{'Z', false, false, 26}, {'A', true, false, 65}, {'a', true, false, 1},
		{' ', false, false, 32}, {'1', false, false, 49}, {'?', false, false, 63},
		{'A', false, true, 129}, {'~', false, false, -1},
	}
	for _, c := range cases {
		if got := ScreenCode(c.ch, c.lower, c.rev); got != c.want {
			t.Errorf("%q: %d want %d", c.ch, got, c.want)
		}
	}
}

func TestSprite(t *testing.T) {
	s := NewSpriteSet(2)
	a, b := s.Sprite(0), s.Sprite(1)
	a.Set(0, 0, 1)
	a.Set(23, 20, 1)
	by := a.Bytes()
	if by[0] != 0x80 || by[62] != 0x01 {
		t.Fatalf("%x", by)
	}
	a.SetMulti(true)
	if w, _ := a.Size(); w != 12 || a.PixelW() != 2 {
		t.Fatal("mc size")
	}
	a.Set(11, 20, 3)
	if a.Bytes()[62] != 0x03 {
		t.Fatal("mc pixel")
	}
	// overlay rules
	if err := b.SetOverlay(true); err != nil {
		t.Fatal(err)
	}
	var ce *ConstraintError
	if err := a.SetMulti(false); !errors.As(err, &ce) {
		t.Fatal("base must stay multicolour")
	}
	if err := b.SetMulti(true); !errors.As(err, &ce) {
		t.Fatal("overlay must stay hires")
	}
	a.SetColour(1)
	s.SetColours(6, 2, 7)
	b.SetColour(0)
	b.Set(0, 0, 1)
	r := a.Render()
	if r[0] != 0 { // overlay's black pixel over the multicolour one
		t.Fatalf("overlay pixel %d", r[0])
	}
	if r[2] != -1 {
		t.Fatal("transparent")
	}
	a.SetExpand(true, true)
	if _, w, h := a.RenderExpanded(); w != 48 || h != 42 {
		t.Fatal("expand")
	}
	if err := a.Set(0, 0, 4); !errors.Is(err, ErrRange) {
		t.Fatal("range")
	}
}

func TestSpritePlugin(t *testing.T) {
	// ported from test_sprite_bytes_and_format: 21 rows of %11110000,$ii,ii
	data := make([]byte, SpriteBlock)
	for i := 0; i < 21; i++ {
		data[i*3], data[i*3+1], data[i*3+2] = 0xF0, byte(i), byte(i)
	}
	s, err := NewSpriteSetFrom(data)
	if err != nil {
		t.Fatal(err)
	}
	if b := s.Sprite(0).Bytes(); len(b) != 63 || b[0] != 0xF0 || b[62] != 20 {
		t.Fatal("bytes")
	}
	if _, err := NewSpriteSetFrom(data[:10]); err == nil {
		t.Fatal("short")
	}
	if err := s.Sprite(0).SetBytes([]byte{1, 2, 3}); err == nil {
		t.Fatal("a sprite has 63 bytes")
	}
}

func TestAnimation(t *testing.T) {
	s := NewSpriteSet(4)
	a := Animation{Name: "walk", Frames: []int{0, 1, 2, 3}, PingPong: true, Speed: 2}
	if err := s.AddAnimation(a); err != nil {
		t.Fatal(err)
	}
	if got := a.Sequence(); !reflect.DeepEqual(got, []int{0, 1, 2, 3, 2, 1}) {
		t.Fatal(got)
	}
	want := []int{0, 0, 1, 1, 2, 2, 3, 3, 2, 2, 1, 1, 0, 0}
	for tick, w := range want {
		if got := a.FrameAt(tick); got != w {
			t.Fatalf("tick %d: %d want %d", tick, got, w)
		}
	}
	if err := s.AddAnimation(Animation{Frames: []int{9}, Speed: 1}); err == nil {
		t.Fatal("frame out of range")
	}
	if err := s.AddAnimation(Animation{Frames: []int{1}, Speed: 0}); err == nil {
		t.Fatal("speed")
	}
	// removing a sprite shifts the frames; undo restores everything
	s.Sprite(3).Set(0, 0, 1)
	s.Remove(1)
	if got := s.Animations()[0].Frames; !reflect.DeepEqual(got, []int{0, 1, 2}) {
		t.Fatal(got)
	}
	if s.Sprite(2).At(0, 0) != 1 {
		t.Fatal("data moved")
	}
	s.Undo()
	if s.Len() != 4 || !reflect.DeepEqual(s.Animations()[0].Frames, []int{0, 1, 2, 3}) {
		t.Fatal("undo remove")
	}
	s.Redo()
	if s.Len() != 3 {
		t.Fatal("redo remove")
	}
}

func TestPointerTable(t *testing.T) {
	s := NewSpriteSet(3)
	got, err := s.PointerTable(0x2000) // $2000 in bank 0: pointer $80
	if err != nil || !reflect.DeepEqual(got, []byte{0x80, 0x81, 0x82}) {
		t.Fatal(got, err)
	}
	if _, err := s.PointerTable(0x2001); err == nil {
		t.Fatal("alignment")
	}
	if _, err := s.PointerTable(0x3FC0); err == nil {
		t.Fatal("bank crossing")
	}
}

func TestUndoGroupsAndChanges(t *testing.T) {
	cs := NewCharset(false)
	v := cs.Char(1)
	cs.Begin()
	v.Set(0, 0, 1)
	v.Set(1, 0, 1)
	cs.End()
	v.Set(2, 0, 1)
	if cs.UndoDepth() != 2 {
		t.Fatalf("steps %d", cs.UndoDepth())
	}
	ch := cs.Changes()
	if len(ch) != 1 || ch[0].Addr != 8 || !reflect.DeepEqual(ch[0].Bytes, []byte{0xE0}) {
		t.Fatalf("%+v", ch)
	}
	cs.ClearChanges()
	cs.Undo()
	if cs.Glyph(1)[0] != 0xC0 {
		t.Fatal("undo single")
	}
	if ch := cs.TakeChanges(); len(ch) != 1 || ch[0].Bytes[0] != 0xC0 {
		t.Fatalf("undo is a change too: %+v", ch)
	}
	cs.Undo()
	if cs.Glyph(1)[0] != 0 || cs.Undo() {
		t.Fatal("undo group")
	}
	cs.Redo()
	cs.Redo()
	if cs.Glyph(1)[0] != 0xE0 || cs.Redo() {
		t.Fatal("redo")
	}
	v.Set(3, 0, 1)
	cs.Undo()
	cs.Begin()
	v.Set(7, 7, 1)
	cs.Abort()
	if cs.Glyph(1)[7] != 0 {
		t.Fatal("abort")
	}
	// meta edits are undoable but never patches
	cs.ClearChanges()
	cs.SetMulti(true)
	if len(cs.Changes()) != 0 {
		t.Fatal("meta in changes")
	}
	cs.Undo()
	if cs.Multi() {
		t.Fatal("undo meta")
	}
	// an edit that changes nothing is not a step
	n := cs.UndoDepth()
	v.Set(0, 0, 1)
	if cs.UndoDepth() != n {
		t.Fatal("no-op recorded")
	}
}

func TestUndoMemoryIsDiffs(t *testing.T) {
	b := NewBitmap(false)
	for i := 0; i < 1000; i++ {
		b.Set(i%320, i/320, 0) // no-ops: nothing stored
	}
	if b.UndoDepth() != 0 {
		t.Fatal("no-ops stored")
	}
	b.Set(0, 0, 1)
	if len(b.undo[0]) > 3 { // a few bytes, not a copy
		t.Fatalf("%d entries", len(b.undo[0]))
	}
}

func TestStepIDIsAStateNotADepth(t *testing.T) {
	cs := NewCharset(false)
	start := cs.StepID()
	_ = cs.SetGlyph(65, [8]byte{1})
	saved := cs.StepID()
	if saved == start {
		t.Fatal("an edit keeps the identity")
	}
	cs.Undo()
	if cs.StepID() != start {
		t.Fatal("undo does not return to the start identity")
	}
	cs.Redo()
	if cs.StepID() != saved {
		t.Fatal("redo does not return to the saved identity")
	}
	cs.Undo()
	_ = cs.SetGlyph(65, [8]byte{2})
	if cs.UndoDepth() != 1 || cs.StepID() == saved {
		t.Fatalf("depth %d, same identity %v after a branch", cs.UndoDepth(), cs.StepID() == saved)
	}
	cs.ClearHistory()
	now := cs.StepID()
	_ = cs.SetGlyph(65, [8]byte{3})
	cs.Undo()
	if cs.StepID() != now {
		t.Fatal("identity lost across ClearHistory")
	}
}
