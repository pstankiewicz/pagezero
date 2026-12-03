// The cases in this file that mirror the VIC tests of the C64 Studio plugin
// (tests/c64_asm/test_debug_pro.py) are ported from them. The plugin is used
// under the MIT License, Copyright (c) 2026 Marcin Staniszczak and
// contributors. See THIRD_PARTY_NOTICES.md at the repository root.
//
// No character ROM is part of the repository: the tests build their own
// glyphs.

package screen

import (
	"bytes"
	"image"
	"testing"
)

// machine is a synthetic C64: RAM, the VIC registers, colour RAM and a
// character ROM that holds only glyphs made up by the tests.
type machine struct {
	ram  [65536]byte
	vic  [0x2F]byte
	col  [1000]byte
	rom  [4096]byte
	dd00 byte
}

func newMachine() *machine {
	m := &machine{dd00: 0x97} // bank 0
	m.vic[0x11], m.vic[0x16], m.vic[0x18] = 0x1B, 0xC8, 0x15
	m.vic[0x20], m.vic[0x21] = 14, 6
	return m
}

func (m *machine) snap() *Snapshot {
	return &Snapshot{RAM: m.ram[:], VIC: m.vic[:], ColorRAM: m.col[:], CIA2PortA: m.dd00, CharROM: m.rom[:]}
}

func (m *machine) setReg(addr int, v byte) { m.vic[addr-0xD000] = v }

// glyphH is a test glyph shaped like an H.
var glyphH = [8]byte{0x66, 0x66, 0x66, 0x7E, 0x66, 0x66, 0x66, 0x00}

func indexed(m *machine) []byte {
	var r Renderer
	pic, _ := r.Indexed(m.snap())
	return append([]byte(nil), pic...)
}

// cell returns the 8 rows of 8 indices of a character cell.
func cell(pic []byte, col, row int) [8][]byte {
	var out [8][]byte
	for r := range out {
		at := (DisplayTop+row*8+r)*Width + DisplayLeft + col*8
		out[r] = pic[at : at+8]
	}
	return out
}

func hires(rows [8]byte, fg, bg byte) [8][]byte {
	var out [8][]byte
	for r, b := range rows {
		out[r] = make([]byte, 8)
		for i := range out[r] {
			out[r][i] = bg
			if b&(0x80>>i) != 0 {
				out[r][i] = fg
			}
		}
	}
	return out
}

func sameCell(t *testing.T, got, want [8][]byte) {
	t.Helper()
	for r := range got {
		if !bytes.Equal(got[r], want[r]) {
			t.Fatalf("row %d: got %v want %v", r, got[r], want[r])
		}
	}
}

func TestTextFromCharacterROM(t *testing.T) {
	m := newMachine()
	copy(m.rom[8*8:], glyphH[:]) // character 8 at $1000+64
	m.ram[0x0400] = 8
	m.col[0] = 1
	pic := indexed(m)
	if len(pic) != Width*Height || pic[0] != 14 {
		t.Fatalf("size %d, corner %d", len(pic), pic[0])
	}
	sameCell(t, cell(pic, 0, 0), hires(glyphH, 1, 6))
	sameCell(t, cell(pic, 1, 0), hires([8]byte{}, 1, 6))
	in := Describe(m.snap())
	if in.Mode != StandardText || !in.CharROM || in.ScreenAddr != 0x0400 || in.GlyphAddr != 0x1000 {
		t.Fatalf("%+v", in)
	}
	if in.Border != 14 || in.Background != 6 || in.Rows != 25 || in.Columns != 40 || in.YScroll != 3 {
		t.Fatalf("%+v", in)
	}
}

func TestCharsetInRAMOfAnotherBank(t *testing.T) {
	m := newMachine()
	m.dd00 = 0x96 // bank 1: $4000
	m.setReg(0xD018, 0x1C)
	copy(m.ram[0x7000+3*8:], glyphH[:])
	m.ram[0x4400+41] = 3 // row 1, column 1
	m.col[41] = 2
	s := m.snap()
	in := Describe(s)
	if in.Bank != 1 || in.CharROM || in.ScreenAddr != 0x4400 || in.GlyphAddr != 0x7000 {
		t.Fatalf("%+v", in)
	}
	sameCell(t, cell(indexed(m), 1, 1), hires(glyphH, 2, 6))
}

func TestCharacterROMShowsInBanks0And2Only(t *testing.T) {
	for _, tc := range []struct {
		dd00 byte
		rom  bool
	}{{0x97, true}, {0x96, false}, {0x95, true}, {0x94, false}} {
		m := newMachine()
		m.dd00 = tc.dd00
		m.setReg(0xD018, 0x14) // screen +$0400, charset +$1000
		bank := 3 - int(tc.dd00&3)
		m.ram[bank<<14|0x0400] = 1
		m.col[0] = 1
		copy(m.rom[8:], glyphH[:])
		ram := [8]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}
		copy(m.ram[bank<<14|0x1000+8:], ram[:])
		want := hires(ram, 1, 6)
		if tc.rom {
			want = hires(glyphH, 1, 6)
		}
		sameCell(t, cell(indexed(m), 0, 0), want)
	}
}

func TestVICSeesRAMUnderTheTopOfBank3(t *testing.T) {
	m := newMachine()
	m.dd00 = 0x94 // bank 3: $C000
	m.setReg(0xD018, 0x00)
	m.ram[0xC000] = 1
	m.ram[0xC008] = 0x80
	m.col[0] = 1
	if got := cell(indexed(m), 0, 0)[0][0]; got != 1 {
		t.Fatalf("pixel %d", got)
	}
}

func TestMulticolourAndExtendedColourText(t *testing.T) {
	m := newMachine()
	m.setReg(0xD016, 0xD8)
	m.setReg(0xD022, 2)
	m.setReg(0xD023, 5)
	for r := 0; r < 8; r++ {
		m.rom[8+r] = 0b00011011 // pairs 00 01 10 11
	}
	m.ram[0x400], m.ram[0x401] = 1, 1
	m.col[0], m.col[1] = 8+7, 7 // multicolour cell (yellow), hires cell
	var r Renderer
	pic, fg := r.Indexed(m.snap())
	if got := cell(pic, 0, 0)[0]; !bytes.Equal(got, []byte{6, 6, 2, 2, 5, 5, 7, 7}) {
		t.Fatalf("multicolour %v", got)
	}
	if got := cell(pic, 1, 0)[0]; !bytes.Equal(got, []byte{6, 6, 6, 7, 7, 6, 7, 7}) {
		t.Fatalf("hires cell %v", got)
	}
	if !bytes.Equal(fg[:8], []byte{0, 0, 0, 0, 1, 1, 1, 1}) { // 10 and 11 are foreground
		t.Fatalf("fg %v", fg[:8])
	}

	m = newMachine()
	m.setReg(0xD011, 0x5B) // ECM
	m.setReg(0xD024, 9)
	m.ram[0x400] = 0xC0 | 1 // character 1 on background 3
	m.col[0] = 1
	if got := cell(indexed(m), 0, 0)[0]; !bytes.Equal(got, bytes.Repeat([]byte{9}, 8)) {
		t.Fatalf("ecm %v", got)
	}
	m.setReg(0xD016, 0xD8) // ECM + multicolour: invalid, black
	if got := Describe(m.snap()).Mode; got != Invalid {
		t.Fatal(got)
	}
	if got := cell(indexed(m), 0, 0)[0]; !bytes.Equal(got, make([]byte, 8)) {
		t.Fatalf("invalid %v", got)
	}
}

func TestBitmaps(t *testing.T) {
	m := newMachine()
	m.setReg(0xD011, 0x3B)
	m.setReg(0xD018, 0x18) // bitmap at $2000, screen at $0400
	m.ram[0x2000] = 0xF0
	m.ram[0x0400] = 0x21 // 1 = white, 0 = red
	if got := Describe(m.snap()); got.Mode != HiresBitmap || got.GlyphAddr != 0x2000 {
		t.Fatalf("%+v", got)
	}
	if got := cell(indexed(m), 0, 0)[0]; !bytes.Equal(got, []byte{2, 2, 2, 2, 1, 1, 1, 1}) {
		t.Fatalf("hires %v", got)
	}
	m.setReg(0xD016, 0xD8)
	m.ram[0x2000] = 0b00011011
	m.col[0] = 5
	if got := Describe(m.snap()).Mode; got != MulticolourBitmap {
		t.Fatal(got)
	}
	if got := cell(indexed(m), 0, 0)[0]; !bytes.Equal(got, []byte{6, 6, 2, 2, 1, 1, 5, 5}) {
		t.Fatalf("multicolour %v", got)
	}
}

func TestBitmapRowsFollowTheCellLayout(t *testing.T) {
	m := newMachine()
	m.setReg(0xD011, 0x3B)
	m.setReg(0xD018, 0x18)
	m.ram[0x2000+8*41+5] = 0x80 // cell (1,1), pixel row 5
	m.ram[0x0400+41] = 0x30
	if got := cell(indexed(m), 1, 1)[5][0]; got != 3 {
		t.Fatalf("pixel %d", got)
	}
}

func TestBorderScrollAndDisplayOff(t *testing.T) {
	m := newMachine()
	for r := 0; r < 8; r++ {
		m.rom[8+r] = 0xFF
	}
	m.ram[0x400] = 1
	m.col[0] = 1
	m.setReg(0xD011, 0x13) // 24 rows, Y scroll 3
	m.setReg(0xD016, 0xC2) // 38 columns, X scroll 2
	pic := indexed(m)
	top := DisplayTop*Width + DisplayLeft
	if pic[top+10] != 14 { // the 24-row border covers the first 4 lines
		t.Fatalf("top %d", pic[top+10])
	}
	row4 := (DisplayTop+4)*Width + DisplayLeft
	if !bytes.Equal(pic[row4:row4+12], []byte{14, 14, 14, 14, 14, 14, 14, 1, 1, 1, 6, 6}) {
		t.Fatalf("row 4 %v", pic[row4:row4+12])
	}
	m.setReg(0xD011, 0x0B) // display off
	for i, v := range indexed(m) {
		if v != 14 {
			t.Fatalf("pixel %d is %d", i, v)
		}
	}
}

func TestYScrollMovesContent(t *testing.T) {
	m := newMachine()
	for r := 0; r < 8; r++ {
		m.rom[8+r] = 0xFF
	}
	m.ram[0x400] = 1
	m.col[0] = 1
	m.setReg(0xD011, 0x1B+2) // Y scroll 5: two lines down
	pic := indexed(m)
	if pic[DisplayTop*Width+DisplayLeft] != 6 || pic[(DisplayTop+1)*Width+DisplayLeft] != 6 ||
		pic[(DisplayTop+2)*Width+DisplayLeft] != 1 {
		t.Fatal("content did not move down by two lines")
	}
}

func spriteMachine() *machine {
	m := newMachine()
	m.setReg(0xD015, 0b11)
	m.setReg(0xD000, 24)
	m.setReg(0xD001, 50) // sprite 0 at the display's top left
	m.setReg(0xD002, 0)
	m.setReg(0xD003, 60)
	m.setReg(0xD010, 0b10) // sprite 1 at x 256
	m.setReg(0xD027, 7)
	m.setReg(0xD028, 3)
	m.setReg(0xD01D, 0b1) // sprite 0 twice as wide
	m.ram[0x07F8], m.ram[0x07F9] = 0x80, 0x81
	m.ram[0x2000] = 0x80 // one pixel at the top left
	for i := 0; i < 63; i++ {
		m.ram[0x2040+i] = 0xFF
	}
	return m
}

func TestSprites(t *testing.T) {
	m := spriteMachine()
	s := m.snap()
	pic := indexed(m)
	at := DisplayTop*Width + DisplayLeft
	if !bytes.Equal(pic[at:at+3], []byte{7, 7, 6}) {
		t.Fatalf("%v", pic[at:at+3])
	}
	info := Sprites(s)
	want := SpriteInfo{N: 1, Enabled: true, X: 256, Y: 60, Color: 3, Pointer: 0x81, Address: 0x2040}
	if info[1] != want {
		t.Fatalf("%+v", info[1])
	}
	if pic[(DisplayTop+10)*Width+DisplayLeft+256-24] != 3 {
		t.Fatal("sprite 1 missing at x 256")
	}
	// Behind the foreground: the character's set pixels win.
	for r := 0; r < 8; r++ {
		m.rom[r] = 0xFF
	}
	m.col[0] = 1
	m.setReg(0xD01B, 0b1)
	if indexed(m)[at] != 1 {
		t.Fatal("sprite 0 should be behind the character")
	}
}

func TestSpriteExpandAndMulticolour(t *testing.T) {
	m := newMachine()
	m.setReg(0xD015, 1)
	m.setReg(0xD000, 24)
	m.setReg(0xD001, 50)
	m.setReg(0xD027, 7)
	m.setReg(0xD025, 2)
	m.setReg(0xD026, 5)
	m.setReg(0xD01C, 1)
	m.setReg(0xD01D, 1)
	m.setReg(0xD017, 1)
	m.ram[0x07F8] = 0x80
	m.ram[0x2000] = 0b01_10_11_00
	pic := indexed(m)
	at := DisplayTop*Width + DisplayLeft
	// each multicolour pair is 2 pixels, doubled to 4 by the X expansion
	want := []byte{2, 2, 2, 2, 7, 7, 7, 7, 5, 5, 5, 5, 6, 6, 6, 6}
	if !bytes.Equal(pic[at:at+16], want) {
		t.Fatalf("%v", pic[at:at+16])
	}
	// Y expansion: row 0 of the data covers two lines.
	if pic[at+Width] != 2 || pic[at+2*Width] != 6 {
		t.Fatalf("y expand %d %d", pic[at+Width], pic[at+2*Width])
	}
}

func TestLowerSpriteWinsEvenWhenBehind(t *testing.T) {
	m := newMachine()
	m.setReg(0xD015, 3)
	for n := 0; n < 2; n++ {
		m.setReg(0xD000+2*n, 24)
		m.setReg(0xD001+2*n, 50)
		m.setReg(0xD027+n, byte(2+n))
		m.ram[0x07F8+n] = 0x80
	}
	m.ram[0x2000] = 0x80
	m.setReg(0xD01B, 1) // sprite 0 behind
	for r := 0; r < 8; r++ {
		m.rom[r] = 0xFF
	}
	m.col[0] = 1
	at := DisplayTop*Width + DisplayLeft
	if got := indexed(m)[at]; got != 1 {
		t.Fatalf("sprite 1 showed through sprite 0: %d", got)
	}
}

func TestSpriteXMSBAndBorderClipping(t *testing.T) {
	m := newMachine()
	m.setReg(0xD015, 1)
	m.setReg(0xD000, 0xFF)
	m.setReg(0xD010, 1) // x = 511: far outside the picture
	m.setReg(0xD001, 255)
	m.ram[0x07F8] = 0x80
	for i := 0; i < 63; i++ {
		m.ram[0x2000+i] = 0xFF
	}
	for _, v := range indexed(m) {
		if v == 0 {
			t.Fatal("sprite should be clipped away")
		}
	}
}

func TestShortSnapshotsDoNotPanic(t *testing.T) {
	for _, s := range []*Snapshot{{}, {VIC: []byte{1, 2, 3}}, {RAM: make([]byte, 10), VIC: make([]byte, 0x2F)}} {
		s.VIC = append(s.VIC, 0)
		_ = Render(s)
		var r Renderer
		_, _ = r.Indexed(&Snapshot{})
	}
}

func TestRenderReusesTheImage(t *testing.T) {
	m := newMachine()
	var r Renderer
	img := r.Render(nil, m.snap())
	if img.Rect != image.Rect(0, 0, Width, Height) {
		t.Fatal(img.Rect)
	}
	if again := r.Render(img, m.snap()); again != img {
		t.Fatal("image not reused")
	}
	c := img.NRGBAAt(0, 0)
	if c != Pepto[14] {
		t.Fatalf("border %v", c)
	}
	m.vic[0x20] = 0
	s := m.snap()
	s.Palette = &Colodore
	if got := Render(s).NRGBAAt(0, 0); got != Colodore[m.vic[0x20]&15] {
		t.Fatalf("custom palette: %v", got)
	}
	sub := img.SubImage(DisplayRect).(*image.NRGBA)
	if sub.Bounds().Dx() != DisplayWidth || sub.Bounds().Dy() != DisplayHeight {
		t.Fatal(sub.Bounds())
	}
}

func TestModeOf(t *testing.T) {
	for _, tc := range []struct {
		d011, d016 byte
		want       Mode
	}{
		{0x1B, 0xC8, StandardText}, {0x1B, 0xD8, MulticolourText}, {0x5B, 0xC8, ExtendedText},
		{0x3B, 0xC8, HiresBitmap}, {0x3B, 0xD8, MulticolourBitmap}, {0x7B, 0xC8, Invalid},
		{0x5B, 0xD8, Invalid}, {0x7B, 0xD8, Invalid},
	} {
		if got := ModeOf(tc.d011, tc.d016); got != tc.want {
			t.Errorf("%02X %02X: %v, want %v", tc.d011, tc.d016, got, tc.want)
		}
	}
}

func BenchmarkRender(b *testing.B) {
	m := newMachine()
	for i := 0; i < 1000; i++ {
		m.ram[0x400+i] = byte(i)
		m.col[i] = byte(i)
	}
	for i := range m.rom {
		m.rom[i] = byte(i * 37)
	}
	m.setReg(0xD015, 0xFF)
	m.setReg(0xD01C, 0x55)
	for n := 0; n < 8; n++ {
		m.setReg(0xD000+2*n, byte(40+n*30))
		m.setReg(0xD001+2*n, byte(60+n*20))
		m.setReg(0xD01D, 0xF0)
		m.setReg(0xD017, 0x3C)
		m.ram[0x07F8+n] = 0x80
	}
	for i := 0; i < 63; i++ {
		m.ram[0x2000+i] = 0xA5
	}
	s := m.snap()
	var r Renderer
	img := r.Render(nil, s)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.Render(img, s)
	}
}

func FuzzRender(f *testing.F) {
	f.Add([]byte{1, 2, 3}, []byte{4, 5}, byte(0x97))
	f.Fuzz(func(t *testing.T, seed []byte, vic []byte, dd00 byte) {
		// Spread the fuzz bytes over a full memory image.
		var ram [65536]byte
		for i := range ram {
			if len(seed) > 0 {
				ram[i] = seed[i%len(seed)] ^ byte(i>>8)
			}
		}
		var rom [4096]byte
		for i := range rom {
			if len(seed) > 0 {
				rom[i] = seed[(i*7)%len(seed)]
			}
		}
		col := make([]byte, 1000)
		copy(col, seed)
		if len(vic) > 0x2F {
			vic = vic[:0x2F]
		}
		s := &Snapshot{RAM: ram[:], VIC: vic, ColorRAM: col, CIA2PortA: dd00, CharROM: rom[:]}
		img := Render(s)
		if img.Rect.Dx() != Width {
			t.Fatal("bad size")
		}
		// Truncated inputs must be fine as well.
		_ = Render(&Snapshot{RAM: ram[:len(seed)*100%65536], VIC: vic, CIA2PortA: dd00})
	})
}
