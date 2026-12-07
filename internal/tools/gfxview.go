package tools

// GfxMode is how the hex editor shows bytes as a picture.
type GfxMode uint8

// The modes. Hi-res pixels are 1 bit, multicolour pixels 2 bits (shown twice
// as wide, like the VIC-II does).
const (
	GfxOff GfxMode = iota
	GfxChars
	GfxCharsMC
	GfxSprites
	GfxSpritesMC
	GfxBitmap
	GfxBitmapMC
	gfxModes
)

// NextGfx cycles to the next mode, back to GfxOff after the last.
func NextGfx(m GfxMode) GfxMode { return (m + 1) % gfxModes }

// Tile is a small picture: W*H pixels of colour 0 to 3, row by row.
type Tile struct {
	W, H int
	Px   []uint8
}

// Sizes of the picture modes.
const (
	CharBytes   = 8
	SpriteBytes = 64 // 63 used, one pad byte
	BitmapBytes = 8000
)

// GfxTiles makes at most max tiles from data: characters (8 bytes each),
// sprites (64 bytes each, the pad byte skipped), or one 320x200 bitmap in the
// VIC-II's cell order (8 bytes per 8x8 cell, 40 cells per row). A partial
// last tile is drawn with its missing bytes as zero.
func GfxTiles(m GfxMode, data []byte, max int) []Tile {
	mc := m == GfxCharsMC || m == GfxSpritesMC || m == GfxBitmapMC
	switch m {
	case GfxChars, GfxCharsMC:
		var out []Tile
		for off := 0; off < len(data) && len(out) < max; off += CharBytes {
			t := newTile(8, 8)
			for y := range 8 {
				t.row(y, 0, byteAt(data, off+y), 1, mc)
			}
			out = append(out, t)
		}
		return out
	case GfxSprites, GfxSpritesMC:
		var out []Tile
		for off := 0; off < len(data) && len(out) < max; off += SpriteBytes {
			t := newTile(24, 21)
			for y := range 21 {
				for k := range 3 {
					t.row(y, k*8, byteAt(data, off+y*3+k), 1, mc)
				}
			}
			out = append(out, t)
		}
		return out
	case GfxBitmap, GfxBitmapMC:
		if len(data) == 0 || max < 1 {
			return nil
		}
		t := newTile(320, 200)
		for cell := range 1000 {
			cx, cy := cell%40, cell/40
			for y := range 8 {
				t.row(cy*8+y, cx*8, byteAt(data, cell*8+y), 1, mc)
			}
		}
		return []Tile{t}
	}
	return nil
}

func byteAt(d []byte, i int) byte {
	if i < len(d) {
		return d[i]
	}
	return 0
}

func newTile(w, h int) Tile { return Tile{W: w, H: h, Px: make([]uint8, w*h)} }

// row writes the 8 pixels of one byte at (x, y).
func (t *Tile) row(y, x int, b byte, _ int, mc bool) {
	if y >= t.H {
		return
	}
	if mc {
		for k := range 4 {
			v := b >> uint(6-2*k) & 3
			t.Px[y*t.W+x+2*k] = v
			t.Px[y*t.W+x+2*k+1] = v
		}
		return
	}
	for k := range 8 {
		t.Px[y*t.W+x+k] = b >> uint(7-k) & 1
	}
}
