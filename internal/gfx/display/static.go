package display

import (
	"errors"
	"fmt"
	"strings"

	"pagezero/internal/gfx"
)

// The static displayers show one picture with no raster code: they set the
// VIC-II up and idle. Everything lives in VIC bank 1 ($4000-$7FFF), which
// has no character ROM: screen RAM at $4000, characters at $4800 (text),
// sprite blocks from $5000, the bitmap at $6000. The colour RAM image is
// loaded at $3C00 and copied to $D800 at start (a LOAD cannot write there).
const (
	staticColourAt = 0x3C00
	staticScreen   = 0x4000
	staticChars    = 0x4800
	staticSprites  = 0x5000
	staticBitmap   = 0x6000
	staticBank     = 0x4000
)

// staticParams is what the idle program writes to the VIC-II.
type staticParams struct {
	d011, d016, d018 byte
	border           byte
	bg               [4]byte // $D021-$D024
	colourRAM        bool    // copy the image at staticColourAt to $D800
	sprites          []spriteRegs
	mc1, mc2         byte
}

// spriteRegs are the registers of one hardware sprite.
type spriteRegs struct {
	x, y            int
	colour          byte
	multi, exX, exY bool
}

// staticProgram builds the .prg for the data already in mem.
func staticProgram(mem *memory, p staticParams) ([]byte, map[string]int, error) {
	var sb strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&sb, format+"\n", a...) }
	sb.WriteString(basicStub)
	w("        sei")
	w("        lda #$7f")
	w("        sta $dc0d")
	w("        sta $dd0d")
	w("        lda $dc0d")
	w("        lda $dd0d")
	w("        lda #%d", p.border&15)
	w("        sta $d020")
	for i, c := range p.bg {
		w("        lda #%d", c&15)
		w("        sta $d%03x", 0x21+i)
	}
	if p.colourRAM {
		w("        ldx #0")
		w("cp      lda $%04x,x", staticColourAt)
		w("        sta $d800,x")
		w("        lda $%04x,x", staticColourAt+0x100)
		w("        sta $d900,x")
		w("        lda $%04x,x", staticColourAt+0x200)
		w("        sta $da00,x")
		w("        lda $%04x,x", staticColourAt+0x2e8)
		w("        sta $dae8,x")
		w("        inx")
		w("        bne cp")
	}
	if len(p.sprites) > 0 {
		var en, msb, multi, exX, exY int
		for i, s := range p.sprites {
			en |= 1 << i
			if s.x > 255 {
				msb |= 1 << i
			}
			if s.multi {
				multi |= 1 << i
			}
			if s.exX {
				exX |= 1 << i
			}
			if s.exY {
				exY |= 1 << i
			}
			w("        lda #%d", s.x&255)
			w("        sta $d%03x", 2*i)
			w("        lda #%d", s.y)
			w("        sta $d%03x", 2*i+1)
			w("        lda #%d", s.colour&15)
			w("        sta $d%03x", 0x27+i)
		}
		for _, r := range []struct{ reg, v int }{
			{0x10, msb}, {0x1b, 0}, {0x1c, multi}, {0x17, exY}, {0x1d, exX},
			{0x25, int(p.mc1 & 15)}, {0x26, int(p.mc2 & 15)}, {0x15, en},
		} {
			w("        lda #%d", r.v)
			w("        sta $d%03x", r.reg)
		}
	}
	w("        lda $dd00")
	w("        and #$fc")
	w("        ora #%d", bankBits(staticBank))
	w("        sta $dd00")
	w("        lda #%d", p.d018)
	w("        sta $d018")
	w("        lda #%d", p.d016)
	w("        sta $d016")
	w("        lda #%d", p.d011)
	w("        sta $d011")
	w("loop    jmp loop")
	w("codeend")
	labels, err := mem.assemble(sb.String())
	if err != nil {
		return nil, nil, err
	}
	if labels["codeend"] > staticColourAt {
		return nil, nil, fmt.Errorf("display: the displayer code ends at $%04X, over the picture data", labels["codeend"])
	}
	return mem.prg(), labels, nil
}

// Bitmap returns the displayer of a hires or multicolour bitmap as a .prg.
func Bitmap(b *gfx.Bitmap) ([]byte, error) {
	p, _, err := bitmapProgram(b)
	return p, err
}

func bitmapProgram(b *gfx.Bitmap) ([]byte, map[string]int, error) {
	if b == nil {
		return nil, nil, errors.New("display: no picture")
	}
	mem := newMemory()
	if err := mem.put(staticBitmap, b.Bytes(gfx.PartData)); err != nil {
		return nil, nil, err
	}
	if err := mem.put(staticScreen, b.Bytes(gfx.PartScreen)); err != nil {
		return nil, nil, err
	}
	p := staticParams{d011: 0x3b, d016: 0x08, d018: 0x08, border: b.Border()}
	p.bg[0] = b.Background()
	if b.Multi() {
		p.d016 = 0x18
		p.colourRAM = true
		if err := mem.put(staticColourAt, nibbles(b.Bytes(gfx.PartColour))); err != nil {
			return nil, nil, err
		}
	}
	return staticProgram(mem, p)
}

// nibbles returns b with the upper nibbles cleared: colour RAM has 4 bits
// and a file may keep other data in the rest.
func nibbles(b []byte) []byte {
	out := make([]byte, len(b))
	for i, v := range b {
		out[i] = v & 15
	}
	return out
}

// Text returns the displayer of a text screen as a .prg; cs gives the
// characters (the ROM set is never included).
func Text(s *gfx.TextScreen, cs *gfx.Charset) ([]byte, error) {
	p, _, err := textProgram(s, cs)
	return p, err
}

func textProgram(s *gfx.TextScreen, cs *gfx.Charset) ([]byte, map[string]int, error) {
	if s == nil || cs == nil {
		return nil, nil, errors.New("display: no screen or character set")
	}
	p := staticParams{d011: 0x1b, d016: 0x08, d018: 0x02, border: s.Border(), colourRAM: true}
	switch s.Mode() {
	case gfx.TextMulticolour:
		p.d016 = 0x18
	case gfx.TextECM:
		p.d011 = 0x5b
	}
	for i := range p.bg {
		p.bg[i] = s.Background(i)
	}
	return textData(s.Bytes(gfx.PartScreen), s.Bytes(gfx.PartColour), cs.Bytes(gfx.PartData), p)
}

func textData(screen, colour, chars []byte, p staticParams) ([]byte, map[string]int, error) {
	mem := newMemory()
	// A short charset is padded: the VIC-II reads all 2048 bytes.
	full := make([]byte, gfx.CharsetBytes)
	copy(full, chars)
	for _, d := range []struct {
		at int
		b  []byte
	}{{staticScreen, screen}, {staticChars, full}, {staticColourAt, nibbles(colour)}} {
		if err := mem.put(d.at, d.b); err != nil {
			return nil, nil, err
		}
	}
	return staticProgram(mem, p)
}

// TileMap returns the displayer of the 40x25 characters of a tile/map
// project from character cell (cx, cy) of the map as a .prg: the map cells
// are expanded to characters, shown in the mode of the project (standard,
// multicolour or ECM text) with its characters. Cells outside the map are
// character 0. The project may not use characters above 255.
func TileMap(t *gfx.TileMap, cx, cy int) ([]byte, error) {
	p, _, err := tileMapProgram(t, cx, cy)
	return p, err
}

func tileMapProgram(t *gfx.TileMap, cx, cy int) ([]byte, map[string]int, error) {
	if t == nil {
		return nil, nil, errors.New("display: no project")
	}
	if t.Chars() > 256 {
		return nil, nil, fmt.Errorf("display: the project has %d characters, a text screen shows 256", t.Chars())
	}
	screen, colour, err := t.ScreenAt(cx, cy)
	if err != nil {
		return nil, nil, err
	}
	c := t.Colours()
	p := staticParams{d011: 0x1b, d016: 0x08, d018: 0x02, border: c[gfx.TileBg1], colourRAM: true}
	p.bg = [4]byte{c[gfx.TileBg1], 0, 0, 0}
	switch t.Mode() {
	case gfx.TileMulti:
		p.d016 = 0x18
		p.bg[1], p.bg[2] = c[gfx.TileMC1], c[gfx.TileMC2]
	case gfx.TileECM:
		p.d011 = 0x5b
		p.bg = [4]byte{c[gfx.TileBg1], c[gfx.TileMC1], c[gfx.TileMC2], c[gfx.TileBg4]}
	}
	return textData(screen, colour, t.CharsBin(), p)
}

// Sprites returns the displayer of up to 8 sprites as a .prg: the sprites
// at the VIC-II positions of the placements (the first is in front), over
// an empty screen of colour bg, with the multicolour, expansion and colours
// of the set. A sprite followed by a hires overlay sprite is shown with it:
// the overlay takes a hardware sprite of its own in front of the base, so
// the 8 hardware sprites must be enough for the bases and their overlays.
func Sprites(set *gfx.SpriteSet, pl []gfx.SpritePlacement, border, bg uint8) ([]byte, error) {
	p, _, err := spritesProgram(set, pl, border, bg)
	return p, err
}

func spritesProgram(set *gfx.SpriteSet, pl []gfx.SpritePlacement, border, bg uint8) ([]byte, map[string]int, error) {
	if set == nil {
		return nil, nil, errors.New("display: no sprites")
	}
	hw, err := set.HardwareSprites(pl)
	if err != nil {
		return nil, nil, fmt.Errorf("display: the sprite placements are not valid: %w", err)
	}
	mem := newMemory()
	// Every sprite used gets a block, in order of first use.
	block := map[int]int{}
	var order []int
	for _, h := range hw {
		if _, ok := block[h.Sprite]; !ok {
			block[h.Sprite] = len(order)
			order = append(order, h.Sprite)
		}
	}
	data := set.Bytes(gfx.PartData)
	for n, i := range order {
		if err := mem.put(staticSprites+n*gfx.SpriteBlock, data[i*gfx.SpriteBlock:(i+1)*gfx.SpriteBlock]); err != nil {
			return nil, nil, err
		}
	}
	// The screen: only the pointers at its end matter, because the
	// characters are all empty.
	ptr := make([]byte, 8)
	for i, h := range hw {
		ptr[i] = byte((staticSprites + block[h.Sprite]*gfx.SpriteBlock - staticBank) / gfx.SpriteBlock)
	}
	if err := mem.put(staticScreen, make([]byte, 1000)); err != nil {
		return nil, nil, err
	}
	if err := mem.put(staticScreen+0x3f8, ptr); err != nil {
		return nil, nil, err
	}
	if err := mem.put(staticChars, make([]byte, gfx.CharsetBytes)); err != nil {
		return nil, nil, err
	}
	sp := staticParams{d011: 0x1b, d016: 0x08, d018: 0x02, border: border}
	sp.bg[0] = bg
	_, sp.mc1, sp.mc2 = set.Colours()
	for _, h := range hw {
		sp.sprites = append(sp.sprites, spriteRegs{x: h.X, y: h.Y, colour: h.Colour, multi: h.Multi, exX: h.ExpandX, exY: h.ExpandY})
	}
	return staticProgram(mem, sp)
}
