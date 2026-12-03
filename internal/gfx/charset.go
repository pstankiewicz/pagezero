package gfx

// CharsetBytes is the size of a 256-character set.
const CharsetBytes = 2048

// Charset is 256 characters of 8x8 pixels. In hires a pixel is a bit (0
// background, 1 foreground); in multicolour a pixel is a bit pair (0
// background $D021, 1 $D022, 2 $D023, 3 character colour) and a character is
// 4x8 pixels. The colours are only for display; they are global on the C64.
type Charset struct {
	Core
}

// Charset meta layout.
const (
	csMulti = iota
	csBg
	csFg
	csMC1
	csMC2
	csMetaLen
)

// NewCharset returns an empty character set.
func NewCharset(multi bool) *Charset {
	c := &Charset{}
	c.init(PartData)
	c.parts[PartData] = make([]byte, CharsetBytes)
	c.parts[PartMeta] = make([]byte, csMetaLen)
	c.parts[PartMeta][csBg], c.parts[PartMeta][csFg] = 6, 14
	c.parts[PartMeta][csMC1], c.parts[PartMeta][csMC2] = 2, 7
	if multi {
		c.parts[PartMeta][csMulti] = 1
	}
	return c
}

// NewCharsetFrom makes a character set from exactly 2048 bytes.
func NewCharsetFrom(b []byte, multi bool) (*Charset, error) {
	c := NewCharset(multi)
	if err := c.replace(PartData, b); err != nil {
		return nil, err
	}
	c.ClearChanges()
	return c, nil
}

// Multi reports multicolour mode.
func (c *Charset) Multi() bool { return c.parts[PartMeta][csMulti] != 0 }

// SetMulti switches between hires and multicolour (the bytes stay).
func (c *Charset) SetMulti(m bool) {
	v := byte(0)
	if m {
		v = 1
	}
	c.poke(PartMeta, csMulti, v)
}

// Colours returns the display colours: background, foreground, $D022, $D023.
func (c *Charset) Colours() (bg, fg, mc1, mc2 uint8) {
	m := c.parts[PartMeta]
	return m[csBg], m[csFg], m[csMC1], m[csMC2]
}

// SetColours sets the display colours (each 0-15).
func (c *Charset) SetColours(bg, fg, mc1, mc2 uint8) error {
	if bg > 15 || fg > 15 || mc1 > 15 || mc2 > 15 {
		return ErrRange
	}
	c.Begin()
	c.poke(PartMeta, csBg, bg)
	c.poke(PartMeta, csFg, fg)
	c.poke(PartMeta, csMC1, mc1)
	c.poke(PartMeta, csMC2, mc2)
	c.End()
	return nil
}

// Glyph returns the 8 bytes of a character.
func (c *Charset) Glyph(code int) [8]byte {
	var g [8]byte
	if code >= 0 && code < 256 {
		copy(g[:], c.parts[PartData][code*8:])
	}
	return g
}

// SetGlyph replaces the 8 bytes of a character.
func (c *Charset) SetGlyph(code int, g [8]byte) error {
	if code < 0 || code > 255 {
		return ErrRange
	}
	c.Begin()
	for i, b := range g {
		c.poke(PartData, code*8+i, b)
	}
	c.End()
	return nil
}

// Char is a Canvas on one character (8x8 hires or 4x8 multicolour pixels).
func (c *Charset) Char(code int) Canvas {
	if code < 0 || code > 255 {
		code = 0
	}
	return &charView{c: c, first: code, cols: 1, rows: 1}
}

// Sheet is a Canvas on all 256 characters as a 16x16 grid.
func (c *Charset) Sheet() Canvas { return &charView{c: c, cols: 16, rows: 16} }

type charView struct {
	c          *Charset
	first      int
	cols, rows int
}

func (v *charView) cw() int {
	if v.c.Multi() {
		return 4
	}
	return 8
}

func (v *charView) Kind() string {
	if v.c.Multi() {
		return "charset-mc"
	}
	return "charset-hires"
}
func (v *charView) Size() (int, int) { return v.cols * v.cw(), v.rows * 8 }
func (v *charView) PixelW() int {
	if v.c.Multi() {
		return 2
	}
	return 1
}
func (v *charView) Begin() { v.c.Begin() }
func (v *charView) End()   { v.c.End() }
func (v *charView) Abort() { v.c.Abort() }

func (v *charView) at(x, y int) (off, shift int, mask byte) {
	cw := v.cw()
	code := v.first + (y/8)*v.cols + x/cw
	off = code*8 + y%8
	if cw == 4 {
		return off, 6 - 2*(x%4), 3
	}
	return off, 7 - x%8, 1
}

func (v *charView) At(x, y int) int {
	if !inGrid(v, x, y) {
		return -1
	}
	off, sh, m := v.at(x, y)
	return int(v.c.peek(PartData, off)>>sh) & int(m)
}

func (v *charView) Check(x, y, val int) error {
	if !inGrid(v, x, y) {
		return ErrRange
	}
	max := 1
	if v.c.Multi() {
		max = 3
	}
	if val < 0 || val > max {
		return ErrRange
	}
	return nil
}

func (v *charView) Set(x, y, val int) error {
	if err := v.Check(x, y, val); err != nil {
		return err
	}
	off, sh, m := v.at(x, y)
	b := v.c.peek(PartData, off)
	v.c.poke(PartData, off, b&^(m<<sh)|byte(val)<<sh)
	return nil
}

func (v *charView) Write(x, y, w, h int, vals []int) error { return writeEach(v, x, y, w, h, vals) }
