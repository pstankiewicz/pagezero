package vicii

import (
	"bytes"
	"flag"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// -update rewrites the golden frames in testdata/render:
//
//	go test ./internal/vicii -run Render -update
//
// The frames are drawn from synthetic memory (a generated charset, no ROMs),
// stored as paletted PNGs; read them to check a change by eye before
// committing them.
var update = flag.Bool("update", false, "rewrite the renderer golden frames")

// scene is a VIC bus built from plain arrays.
type scene struct {
	mem   [0x4000]byte
	color [1024]byte
}

func (s *scene) VICRead(a uint16) byte   { return s.mem[a&0x3FFF] }
func (s *scene) ColorRead(a uint16) byte { return s.color[a&0x3FF] }

// newScene sets up screen RAM at $0400 (matrix (i*7+3), colour i*5 or, with
// mcColors, 8 + i%8), a synthetic charset at $1000 and the registers of a
// booted machine (D018=$14: screen $0400, charset $1000).
func newScene() *scene {
	s := &scene{}
	for i := 0; i < 1000; i++ {
		s.mem[0x400+i] = byte(i*7 + 3)
		s.color[i] = byte(i*5) & 15
	}
	for ch := 0; ch < 256; ch++ {
		for r := 0; r < 8; r++ {
			s.mem[0x1000+ch*8+r] = byte(ch*37+r*91+(ch>>1)*13) ^ byte(r*ch)
		}
	}
	// A bitmap at $2000 with a pattern that varies by cell and row.
	for i := 0; i < 8000; i++ {
		s.mem[0x2000+i] = byte(i*29+i>>3*11) ^ byte(i>>7)
	}
	return s
}

// harness runs a chip and a renderer over a scene.
type harness struct {
	chip *Chip
	r    *Renderer
	s    *scene
	// hook is called before every cycle's Tick with the line and cycle that
	// is next; it may write registers.
	hook func(h *harness, line, x int)
}

func newHarness(v Variant, s *scene) *harness {
	h := &harness{chip: NewChip(v), r: NewRenderer(v), s: s}
	h.chip.SetPower()
	return h
}

func (h *harness) w(r int, v byte) { h.chip.Write(r, v) }

// frame runs one frame (from the current position to the next line 0).
func (h *harness) frame() {
	t := h.chip.Timing()
	for i := 0; i < t.CyclesPerFrame(); i++ {
		if h.hook != nil {
			line, x := h.chip.Position()
			x++
			if x > t.Cycles {
				x, line = 1, (line+1)%t.Lines
			}
			h.hook(h, line, x)
		}
		c := h.chip.Tick()
		h.r.Step(c, h.chip.Regs(), h.s)
	}
}

// settle runs a frame to start the display logic, then a second one and
// returns a copy of that frame.
func (h *harness) settle() []byte {
	h.frame()
	h.r.Collisions()
	h.frame()
	return append([]byte(nil), h.r.Frame()...)
}

func (h *harness) at(f []byte, x, y int) byte { return f[y*FrameWidth+x] }

// checkGolden compares a frame with testdata/render/name.png.
func checkGolden(t *testing.T, name string, v Variant, f []byte) {
	t.Helper()
	w, ht := NewRenderer(v).Size()
	pal := Palette()
	img := image.NewPaletted(image.Rect(0, 0, w, ht), nil)
	for _, c := range pal {
		img.Palette = append(img.Palette, c)
	}
	copy(img.Pix, f)
	path := filepath.Join("testdata", "render", name+".png")
	if *update {
		var b bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	want, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	p, ok := want.(*image.Paletted)
	if !ok || p.Bounds().Dx() != w || p.Bounds().Dy() != ht {
		t.Fatalf("%s: unexpected image", path)
	}
	diff := 0
	first := -1
	for i := range f {
		if p.Pix[i] != f[i] {
			if first < 0 {
				first = i
			}
			diff++
		}
	}
	if diff > 0 {
		t.Errorf("%s: %d pixels differ, first at (%d,%d): got %d want %d", name, diff, first%w, first/w, f[first], p.Pix[first])
	}
}

func TestRenderTextGolden(t *testing.T) {
	cases := []struct {
		name string
		prep func(h *harness)
	}{
		{"text", func(h *harness) {}},
		{"multicolor_text", func(h *harness) {
			h.w(0x16, 0xD8)
			h.w(0x22, 5)
			h.w(0x23, 2)
			for i := range h.s.color {
				h.s.color[i] = byte(8 + i%8)
				if i%3 == 0 {
					h.s.color[i] = byte(i % 8)
				}
			}
		}},
		{"std_bitmap", func(h *harness) {
			h.w(0x11, 0x3B)
			h.w(0x18, 0x18)
		}},
		{"mc_bitmap", func(h *harness) {
			h.w(0x11, 0x3B)
			h.w(0x16, 0xD8)
			h.w(0x18, 0x18)
		}},
		{"ecm_text", func(h *harness) {
			h.w(0x11, 0x5B)
			h.w(0x21, 1)
			h.w(0x22, 2)
			h.w(0x23, 3)
			h.w(0x24, 4)
		}},
		{"invalid_ecm_mcm", func(h *harness) { h.w(0x11, 0x5B); h.w(0x16, 0xD8) }},
		{"invalid_ecm_bmm", func(h *harness) { h.w(0x11, 0x7B); h.w(0x18, 0x18) }},
		{"invalid_all", func(h *harness) { h.w(0x11, 0x7B); h.w(0x16, 0xD8); h.w(0x18, 0x18) }},
		{"xscroll_yscroll", func(h *harness) { h.w(0x16, 0xC8|5); h.w(0x11, 0x1B&^7|3) }},
		{"borders_38x24", func(h *harness) { h.w(0x16, 0xC0); h.w(0x11, 0x13) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(PAL, newScene())
			h.w(0x20, 14)
			h.w(0x21, 6)
			tc.prep(h)
			checkGolden(t, tc.name, PAL, h.settle())
		})
	}
}

func TestRenderRasterBarGolden(t *testing.T) {
	h := newHarness(PAL, newScene())
	h.hook = func(h *harness, line, x int) {
		if x != 10 {
			return
		}
		switch {
		case line >= 100 && line < 108:
			h.w(0x21, byte(line-100+1))
		case line == 108:
			h.w(0x21, 6)
		case line == 40:
			h.w(0x20, 2)
		case line == 48:
			h.w(0x20, 14)
		}
	}
	h.w(0x20, 14)
	h.w(0x21, 6)
	// Empty screen: spaces (char 0 is a blank glyph below).
	for i := 0; i < 1000; i++ {
		h.s.mem[0x400+i] = 0
	}
	for r := 0; r < 8; r++ {
		h.s.mem[0x1000+r] = 0
	}
	f := h.settle()
	checkGolden(t, "raster_bar", PAL, f)
	if got := h.at(f, 100, 100-15); got != 1 {
		t.Errorf("bar line 100: got %d want 1", got)
	}
	if got := h.at(f, 100, 107-15); got != 8 {
		t.Errorf("bar line 107: got %d want 8", got)
	}
	if got := h.at(f, 100, 108-15); got != 6 {
		t.Errorf("after the bar: got %d want 6", got)
	}
	if got := h.at(f, 5, 44-15); got != 2 {
		t.Errorf("border bar: got %d want 2", got)
	}
}

// blankScene has an empty screen (a blank glyph) so that a test can set single
// pixels.
func blankScene() *scene {
	s := &scene{}
	for r := 0; r < 8; r++ {
		s.mem[0x1000+r] = 0
	}
	return s
}

func TestRenderWindowGeometry(t *testing.T) {
	// 40x25: window pixels X=24..343, lines 51..250; frame x = X+8, y = line-15.
	h := newHarness(PAL, blankScene())
	h.w(0x20, 14)
	h.w(0x21, 6)
	f := h.settle()
	ck := func(x, y int, want byte, what string) {
		t.Helper()
		if got := h.at(f, x, y); got != want {
			t.Errorf("%s (%d,%d): got %d want %d", what, x, y, got, want)
		}
	}
	ck(31, 100, 14, "left border")
	ck(32, 100, 6, "first window pixel")
	ck(351, 100, 6, "last window pixel")
	ck(352, 100, 14, "right border")
	ck(100, 35, 14, "top border")
	ck(100, 36, 6, "first window row")
	ck(100, 235, 6, "last window row")
	ck(100, 236, 14, "bottom border")
	if w, ht := h.r.Size(); w != 384 || ht != 272 || len(f) != w*ht {
		t.Errorf("size %dx%d len %d", w, ht, len(f))
	}

	// 38 columns, 24 rows.
	h = newHarness(PAL, blankScene())
	h.w(0x20, 14)
	h.w(0x21, 6)
	h.w(0x16, 0xC0)
	h.w(0x11, 0x13)
	f = h.settle()
	ck(38, 100, 14, "38 col: last border pixel")
	ck(39, 100, 6, "38 col: first window pixel (X=31)")
	ck(342, 100, 6, "38 col: last window pixel (X=334)")
	ck(343, 100, 14, "38 col: right border (X=335)")
	ck(100, 39, 14, "24 rows: last border row")
	ck(100, 40, 6, "24 rows: first window row (line 55)")
	ck(100, 231, 6, "24 rows: last window row (line 246)")
	ck(100, 232, 14, "24 rows: bottom border (line 247)")
}

func TestRenderScroll(t *testing.T) {
	// Char 1 is solid; the screen is char 1 in the first column of every row.
	s := blankScene()
	for r := 1; r < 8; r++ {
		s.mem[0x1008+r] = 0xFF // line 0 of the glyph stays blank
	}
	for row := 0; row < 25; row++ {
		s.mem[0x400+row*40] = 1
	}
	for i := range s.color {
		s.color[i] = 1
	}
	h := newHarness(PAL, s)
	h.w(0x20, 14)
	h.w(0x21, 6)
	h.w(0x16, 0xC8|3)
	h.w(0x11, 0x18|2) // YSCROLL 2: first row 2 lines down
	f := h.settle()
	// The column starts 3 pixels to the right: window x=32+3.
	if got := h.at(f, 34, 100); got != 6 {
		t.Errorf("before the shifted column: %d", got)
	}
	if got := h.at(f, 35, 100); got != 1 {
		t.Errorf("shifted column start: %d", got)
	}
	if got := h.at(f, 42, 100); got != 1 {
		t.Errorf("shifted column end: %d", got)
	}
	if got := h.at(f, 43, 100); got != 6 {
		t.Errorf("after the shifted column: %d", got)
	}
	// YSCROLL 2: the first bad line is line 50, so glyph line 0 of the first
	// row is hidden above the window and the second row starts at line 58
	// (frame row 43, its glyph line 0 is blank).
	if got := h.at(f, 36, 36); got != 1 {
		t.Errorf("first visible row (line 51, glyph line 1): %d", got)
	}
	if got := h.at(f, 36, 43); got != 6 {
		t.Errorf("blank glyph line of the second row: %d", got)
	}
	if got := h.at(f, 36, 44); got != 1 {
		t.Errorf("second row glyph line 1: %d", got)
	}
}

func TestRenderBitmapForeground(t *testing.T) {
	// Standard bitmap, first cell: the byte 0b10110000 on the first line.
	s := blankScene()
	s.mem[0x2000] = 0xB0
	for i := 0; i < 1000; i++ {
		s.mem[0x400+i] = 0x25 // fg 2, bg 5
	}
	h := newHarness(PAL, s)
	h.w(0x11, 0x3B)
	h.w(0x18, 0x18)
	h.w(0x20, 14)
	h.w(0x21, 6)
	f := h.settle()
	want := []byte{2, 5, 2, 2, 5, 5, 5, 5}
	for i, w := range want {
		if got := h.at(f, 32+i, 36); got != w {
			t.Errorf("pixel %d: got %d want %d", i, got, w)
		}
	}
	// Multicolour bitmap: pairs 10 11 00 01 of 0xB1.
	s.mem[0x2000] = 0xB1
	for i := 0; i < 1000; i++ {
		s.mem[0x400+i] = 0x23
		s.color[i] = 7
	}
	h = newHarness(PAL, s)
	h.w(0x11, 0x3B)
	h.w(0x16, 0xD8)
	h.w(0x18, 0x18)
	h.w(0x20, 14)
	h.w(0x21, 6)
	f = h.settle()
	want = []byte{3, 3, 7, 7, 6, 6, 2, 2}
	for i, w := range want {
		if got := h.at(f, 32+i, 36); got != w {
			t.Errorf("mc pixel %d: got %d want %d", i, got, w)
		}
	}
}

func TestRenderInvalidModeBlack(t *testing.T) {
	h := newHarness(PAL, newScene())
	h.w(0x11, 0x5B)
	h.w(0x16, 0xD8)
	h.w(0x20, 14)
	f := h.settle()
	for y := 40; y < 230; y += 7 {
		for x := 40; x < 340; x += 5 {
			if got := h.at(f, x, y); got != 0 {
				t.Fatalf("(%d,%d) = %d, want black", x, y, got)
			}
		}
	}
}

// spriteScene returns a scene with sprite n's pointer at $80+n (data at
// $2000+64n) and a solid 24x21 block in sprite data n, or the given row byte.
func spriteScene(rowByte byte, n int) *scene {
	s := blankScene()
	s.mem[0x400+0x3F8+n] = byte(0x80 + n)
	for i := 0; i < 63; i++ {
		s.mem[0x2000+64*n+i] = rowByte
	}
	return s
}

func TestRenderSprite(t *testing.T) {
	// Sprite 0 at X=100, Y=100: it shows from line 101 (frame row 86), 21
	// lines tall, 24 pixels wide, from frame x 108.
	s := spriteScene(0xFF, 0)
	h := newHarness(PAL, s)
	h.w(0x20, 14)
	h.w(0x21, 6)
	h.w(0x15, 1)
	h.w(0x00, 100)
	h.w(0x01, 100)
	h.w(0x27, 1)
	f := h.settle()
	ck := func(x, y int, want byte, what string) {
		t.Helper()
		if got := h.at(f, x, y); got != want {
			t.Errorf("%s (%d,%d): got %d want %d", what, x, y, got, want)
		}
	}
	ck(108, 86, 1, "top left")
	ck(131, 106, 1, "bottom right")
	ck(107, 90, 6, "left of")
	ck(132, 90, 6, "right of")
	ck(110, 85, 6, "above")
	ck(110, 107, 6, "below")

	// X and Y expanded.
	h = newHarness(PAL, spriteScene(0xFF, 0))
	h.w(0x20, 14)
	h.w(0x21, 6)
	h.w(0x15, 1)
	h.w(0x00, 100)
	h.w(0x01, 100)
	h.w(0x1D, 1)
	h.w(0x17, 1)
	h.w(0x27, 3)
	f = h.settle()
	ck(108, 86, 3, "expanded top left")
	ck(155, 86+41, 3, "expanded bottom right")
	ck(156, 90, 6, "expanded right of")
	ck(120, 86+42, 6, "expanded below")

	// X above 255: X=300 is frame x 308.
	h = newHarness(PAL, spriteScene(0xFF, 0))
	h.w(0x20, 14)
	h.w(0x21, 6)
	h.w(0x15, 1)
	h.w(0x00, 300-256)
	h.w(0x10, 1)
	h.w(0x01, 100)
	h.w(0x27, 2)
	f = h.settle()
	ck(308, 90, 2, "X>255 first pixel")
	ck(331, 90, 2, "X>255 last pixel")
	ck(332, 90, 6, "X>255 after")
	ck(307, 90, 6, "X>255 before")

	// A sprite in the left border: X=10, visible from frame x 18.
	h = newHarness(PAL, spriteScene(0xFF, 0))
	h.w(0x20, 14)
	h.w(0x21, 6)
	h.w(0x15, 1)
	h.w(0x00, 10)
	h.w(0x01, 100)
	h.w(0x27, 2)
	f = h.settle()
	ck(18, 90, 2, "sprite over left border")
	ck(17, 90, 14, "left of the sprite")
}

func TestRenderSpriteMulticolor(t *testing.T) {
	// Row bytes 0b00011011: pairs 00 01 10 11.
	h := newHarness(PAL, spriteScene(0x1B, 0))
	h.w(0x20, 14)
	h.w(0x21, 6)
	h.w(0x15, 1)
	h.w(0x00, 100)
	h.w(0x01, 100)
	h.w(0x1C, 1)
	h.w(0x25, 4)
	h.w(0x26, 5)
	h.w(0x27, 7)
	f := h.settle()
	want := []byte{6, 6, 4, 4, 7, 7, 5, 5}
	for i, w := range want {
		if got := h.at(f, 108+i, 90); got != w {
			t.Errorf("mc sprite pixel %d: got %d want %d", i, got, w)
		}
	}
}

func TestRenderSpritePriorityAndCollisions(t *testing.T) {
	// Background: char 1 solid in the first row of the screen at
	// window x=0..7; sprites 0 and 1 overlap it.
	s := spriteScene(0xFF, 0)
	for i := 0; i < 63; i++ {
		s.mem[0x2000+64+i] = 0xFF
	}
	s.mem[0x400+0x3F9] = 0x81
	for r := 0; r < 8; r++ {
		s.mem[0x1008+r] = 0xFF
	}
	for row := 0; row < 25; row++ {
		s.mem[0x400+row*40+5] = 1
		s.color[row*40+5] = 1
	}
	h := newHarness(PAL, s)
	h.w(0x20, 14)
	h.w(0x21, 6)
	h.w(0x15, 3)
	// Sprite 0 at X=60 (window x 36), sprite 1 at X=70 (overlaps by 14).
	h.w(0x00, 60)
	h.w(0x01, 100)
	h.w(0x02, 70)
	h.w(0x03, 100)
	h.w(0x27, 2)
	h.w(0x28, 3)
	f := h.settle()
	ss, sb := h.r.Collisions()
	if ss != 3 {
		t.Errorf("sprite-sprite collisions %02x, want 03", ss)
	}
	if sb != 3 {
		// Column 5 is window x 40..47 = X 64..71: both sprites overlap it.
		t.Errorf("sprite-background collisions %02x, want 03", sb)
	}
	if a, b := h.r.Collisions(); a != 0 || b != 0 {
		t.Errorf("collisions not cleared: %02x %02x", a, b)
	}
	// Sprite 0 is above sprite 1 where they overlap (X=70..83), and the
	// background is behind both (priority bit clear).
	if got := h.at(f, 78+2, 90); got != 2 {
		t.Errorf("overlap: got %d want 2 (sprite 0)", got)
	}
	if got := h.at(f, 78+20, 90); got != 3 {
		t.Errorf("sprite 1 only: got %d want 3", got)
	}
	if got := h.at(f, 78-4, 90); got != 2 {
		t.Errorf("sprite 0 over the background: got %d want 2", got)
	}

	// Priority behind the foreground: sprite 0 hidden by column 5 (X 64..71).
	h = newHarness(PAL, s)
	h.w(0x20, 14)
	h.w(0x21, 6)
	h.w(0x15, 1)
	h.w(0x00, 60)
	h.w(0x01, 100)
	h.w(0x1B, 1)
	h.w(0x27, 2)
	f = h.settle()
	_, sb = h.r.Collisions()
	if sb != 1 {
		t.Errorf("collision with priority behind: %02x", sb)
	}
	if got := h.at(f, 74, 90); got != 1 {
		t.Errorf("behind the foreground: got %d want 1 (character)", got)
	}
	if got := h.at(f, 69, 90); got != 2 {
		t.Errorf("behind but on background: got %d want 2", got)
	}
}

func TestRenderNTSC(t *testing.T) {
	h := newHarness(NTSC, blankScene())
	h.w(0x20, 14)
	h.w(0x21, 6)
	f := h.settle()
	if w, ht := h.r.Size(); w != 384 || ht != 232 || len(f) != w*ht {
		t.Fatalf("size %dx%d", w, ht)
	}
	if got := h.at(f, 100, 20); got != 6 {
		t.Errorf("first window row (line 51 = row 20): %d", got)
	}
	if got := h.at(f, 100, 19); got != 14 {
		t.Errorf("border row above: %d", got)
	}
}

func BenchmarkRenderFrame(b *testing.B) {
	s := newScene()
	for n := 0; n < 8; n++ {
		s.mem[0x400+0x3F8+n] = byte(0x80 + n)
		for i := 0; i < 63; i++ {
			s.mem[0x2000+64*n+i] = byte(i*13 + n)
		}
	}
	h := newHarness(PAL, s)
	h.w(0x15, 0xFF)
	for n := 0; n < 8; n++ {
		h.w(2*n, byte(40+n*37))
		h.w(2*n+1, byte(60+n*20))
		h.w(0x27+n, byte(n+1))
	}
	h.w(0x1C, 0x55)
	h.w(0x1D, 0x0F)
	h.frame()
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		h.frame()
	}
}

func BenchmarkRenderFrameNoSprites(b *testing.B) {
	h := newHarness(PAL, newScene())
	h.frame()
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		h.frame()
	}
}

func BenchmarkChipFrameOnly(b *testing.B) {
	c := NewChip(PAL)
	c.SetPower()
	n := c.Timing().CyclesPerFrame()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		for j := 0; j < n; j++ {
			c.Tick()
		}
	}
}

func TestRenderSpritesGolden(t *testing.T) {
	s := newScene()
	for n := 0; n < 8; n++ {
		s.mem[0x400+0x3F8+n] = byte(0x80 + n)
		for i := 0; i < 63; i++ {
			s.mem[0x2000+64*n+i] = byte(i*13+n*29) ^ byte(i>>2*7)
		}
	}
	h := newHarness(PAL, s)
	h.w(0x20, 14)
	h.w(0x21, 6)
	h.w(0x15, 0xFF)
	for n := 0; n < 8; n++ {
		h.w(2*n, byte(30+n*29))
		h.w(2*n+1, byte(70+n*13))
		h.w(0x27+n, byte(n+1))
	}
	h.w(0x10, 0xC0)
	h.w(0x1C, 0x55)
	h.w(0x1D, 0x24)
	h.w(0x17, 0x48)
	h.w(0x1B, 0x30)
	h.w(0x25, 2)
	h.w(0x26, 7)
	checkGolden(t, "sprites", PAL, h.settle())
}
