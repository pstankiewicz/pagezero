// Package memgfx draws bytes of memory as C64 graphics: character cells,
// sprites and bitmaps, hires and multicolour, in the C64's colours. It is for
// hunting graphics in RAM from the debugger: give it the bytes at an address
// and a mode, and it shows what the VIC-II would make of them.
package memgfx

import (
	"image"

	"pagezero/internal/c64/screen"
)

// Mode is how the bytes are read.
type Mode uint8

// Modes.
const (
	Chars        Mode = iota // 8x8 characters, hires: 8 bytes each
	CharsMulti               // multicolour characters (4 double-width pixels per row)
	Sprites                  // 24x21 sprites, 64 bytes each
	SpritesMulti             // multicolour sprites
	Bitmap                   // 320x200 hires bitmap, 8000 bytes
	BitmapMulti              // 160x200 multicolour bitmap
	NumModes
)

// MaxBytes is the most bytes a picture reads.
const MaxBytes = 0x4000

// Options say what to draw.
type Options struct {
	Mode Mode
	// Cols and Rows count cells: characters or sprites. Chars: Cols of 1..32
	// by Rows of 1..32; Sprites: Cols 1..16, Rows 1..8. Bitmaps ignore them.
	Cols, Rows int
	// Colours as palette indexes (0..15): the background, the foreground
	// (for multicolour modes only 0..7 count, as in colour RAM), and the two
	// extra colours of multicolour modes.
	BG, FG, MC1, MC2 uint8
	// Screen and Color are the 1000-byte screen matrix and colour RAM of a
	// bitmap; when present the cells take their colours from them as on the
	// real machine (hires: the nibbles of the screen byte; multicolour: both
	// nibbles and the colour RAM nibble), else the fixed colours above.
	Screen, Color []byte
	Palette       screen.Palette
}

func (o *Options) normalize() {
	switch o.Mode {
	case Sprites, SpritesMulti:
		o.Cols, o.Rows = clamp(o.Cols, 1, 16, 8), clamp(o.Rows, 1, 8, 2)
	case Chars, CharsMulti:
		o.Cols, o.Rows = clamp(o.Cols, 1, 32, 16), clamp(o.Rows, 1, 32, 8)
	default:
		o.Cols, o.Rows = 40, 25
	}
	if o.Palette == (screen.Palette{}) {
		o.Palette = screen.Pepto
	}
	o.BG, o.FG, o.MC1, o.MC2 = o.BG&15, o.FG&15, o.MC1&15, o.MC2&15
}

func clamp(v, lo, hi, def int) int {
	if v == 0 {
		return def
	}
	return min(max(v, lo), hi)
}

// cellBytes is the size of one cell in bytes.
func cellBytes(m Mode) int {
	switch m {
	case Sprites, SpritesMulti:
		return 64
	case Bitmap, BitmapMulti:
		return 8000
	}
	return 8
}

// Need is the number of bytes Render reads from the start address (the
// caller reads that many, cut at the end of memory).
func Need(o Options) int {
	o.normalize()
	if o.Mode == Bitmap || o.Mode == BitmapMulti {
		return 8000
	}
	return min(o.Cols*o.Rows*cellBytes(o.Mode), MaxBytes)
}

// Size is the pixel size of the picture, one pixel per C64 pixel.
func Size(o Options) image.Point {
	o.normalize()
	switch o.Mode {
	case Sprites, SpritesMulti:
		return image.Pt(o.Cols*24, o.Rows*21)
	case Bitmap, BitmapMulti:
		return image.Pt(320, 200)
	}
	return image.Pt(o.Cols*8, o.Rows*8)
}

// Render draws mem (which starts at the chosen address) as a picture of
// Size(o). Bytes past the end of mem read as zero. Multicolour pixels are
// drawn two C64 pixels wide, so the picture keeps its true proportions.
func Render(mem []byte, o Options) *image.NRGBA {
	o.normalize()
	sz := Size(o)
	img := image.NewNRGBA(image.Rect(0, 0, sz.X, sz.Y))
	at := func(i int) byte {
		if i >= 0 && i < len(mem) {
			return mem[i]
		}
		return 0
	}
	put := func(x, y int, c uint8) {
		if x < 0 || y < 0 || x >= sz.X || y >= sz.Y {
			return
		}
		p := o.Palette[c&15]
		i := y*img.Stride + x*4
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = p.R, p.G, p.B, 255
	}
	switch o.Mode {
	case Chars, CharsMulti, Sprites, SpritesMulti:
		multi := o.Mode == CharsMulti || o.Mode == SpritesMulti
		cw, rows, bpr := 8, 8, 1 // cell width, rows per cell, bytes per row
		if o.Mode == Sprites || o.Mode == SpritesMulti {
			cw, rows, bpr = 24, 21, 3
		}
		for cy := 0; cy < o.Rows; cy++ {
			for cx := 0; cx < o.Cols; cx++ {
				base := (cy*o.Cols + cx) * cellBytes(o.Mode)
				for row := 0; row < rows; row++ {
					for bx := 0; bx < bpr; bx++ {
						b := at(base + row*bpr + bx)
						x0, y := cx*cw+bx*8, cy*rows+row
						if multi {
							for k := 0; k < 4; k++ {
								put(x0+k*2, y, o.multiColour(b>>(6-2*uint(k))&3))
								put(x0+k*2+1, y, o.multiColour(b>>(6-2*uint(k))&3))
							}
							continue
						}
						for k := 0; k < 8; k++ {
							c := o.BG
							if b&(0x80>>uint(k)) != 0 {
								c = o.FG
							}
							put(x0+k, y, c)
						}
					}
				}
			}
		}
	case Bitmap, BitmapMulti:
		for cell := 0; cell < 1000; cell++ {
			cx, cy := cell%40, cell/40
			sc, col := byte(0), byte(0)
			haveScreen := len(o.Screen) > cell
			if haveScreen {
				sc = o.Screen[cell]
			}
			if len(o.Color) > cell {
				col = o.Color[cell] & 15
			}
			for row := 0; row < 8; row++ {
				b := at(cell*8 + row)
				y := cy*8 + row
				if o.Mode == Bitmap {
					fg, bg := o.FG, o.BG
					if haveScreen {
						fg, bg = sc>>4, sc&15
					}
					for k := 0; k < 8; k++ {
						c := bg
						if b&(0x80>>uint(k)) != 0 {
							c = fg
						}
						put(cx*8+k, y, c)
					}
					continue
				}
				for k := 0; k < 4; k++ {
					var c uint8
					switch b >> (6 - 2*uint(k)) & 3 {
					case 0:
						c = o.BG
					case 1:
						c = o.MC1
						if haveScreen {
							c = sc >> 4
						}
					case 2:
						c = o.MC2
						if haveScreen {
							c = sc & 15
						}
					default:
						c = o.FG
						if len(o.Color) > cell {
							c = col
						}
					}
					put(cx*8+k*2, y, c)
					put(cx*8+k*2+1, y, c)
				}
			}
		}
	}
	return img
}

// multiColour is the colour of a bit pair in a character or sprite.
func (o *Options) multiColour(pair byte) uint8 {
	switch pair {
	case 0:
		return o.BG
	case 1:
		return o.MC1
	case 2:
		return o.FG
	}
	return o.MC2
}
