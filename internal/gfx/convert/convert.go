package convert

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"

	"pagezero/internal/c64/screen"
)

// Options control a conversion. The zero value is valid: Pepto palette,
// fit inside the target, box filter, no dithering, the background chosen by
// the search.
type Options struct {
	// Palette is the colour set to match against; nil means Pepto.
	Palette *Palette
	Scale   ScaleOptions
	Dither  Dither
	// DitherStrength scales the dither (the diffused error, or the swing of
	// the Bayer matrix). 0 means 1; the valid range is up to 4.
	DitherStrength float32

	// FixedBackground pins the background colour (the global colour of the
	// bitmaps and text, the transparent colour of sprites) to Background.
	// Otherwise all 16 are tried and the one with the least error wins.
	FixedBackground bool
	Background      uint8

	// Exhaustive makes the multicolour bitmap search try every triple of
	// colours per cell instead of the best 8 candidates. Slower, rarely
	// different.
	Exhaustive bool

	// FixedMC pins the two extra global colours of multicolour text
	// (MC1 = $D022, MC2 = $D023). Otherwise they are chosen from the picture.
	FixedMC  bool
	MC1, MC2 uint8

	// Charset is the 256 characters (2048 bytes) of the character set the
	// text targets match against. The caller supplies it, for example from
	// the user's VICE ROM; nothing is built in.
	Charset []byte
	// Chars limits the text targets to these character codes; nil means all.
	Chars []byte
}

type prepared struct {
	pal *Palette
	pi  *palInfo
	str float32
}

func (o *Options) prepare(ctx context.Context, src image.Image) (*prepared, error) {
	if ctx == nil {
		return nil, errors.New("convert: nil context")
	}
	if src == nil {
		return nil, errors.New("convert: nil image")
	}
	if o.Dither < DitherNone || o.Dither > DitherBayer8 {
		return nil, fmt.Errorf("convert: invalid dither %d", int(o.Dither))
	}
	str := o.DitherStrength
	if str == 0 {
		str = 1
	}
	if !(str > 0 && str <= 4) {
		return nil, errors.New("convert: dither strength must be in (0, 4]")
	}
	if o.FixedBackground && o.Background > 15 {
		return nil, errors.New("convert: background colour must be 0-15")
	}
	if o.FixedMC && (o.MC1 > 15 || o.MC2 > 15) {
		return nil, errors.New("convert: multicolour colours must be 0-15")
	}
	pal := o.Palette
	if pal == nil {
		pal = &screen.Pepto
	}
	return &prepared{pal: pal, pi: newPalInfo(pal), str: str}, ctx.Err()
}

func (o *Options) backgrounds() []int {
	if o.FixedBackground {
		return []int{int(o.Background)}
	}
	all := make([]int, 16)
	for i := range all {
		all[i] = i
	}
	return all
}

// inf32 starts a minimum search; costs can come out slightly negative from
// rounding, so no negative value may serve as "not found yet".
var inf32 = float32(math.Inf(1))

func noErrors() [16]float64 {
	var e [16]float64
	for i := range e {
		e[i] = math.Inf(1)
	}
	return e
}

// Bitmap is a C64 bitmap in the byte layout of the VIC-II: Bitmap holds the
// 25x40 cells of 8 bytes each, cell by cell (not line by line).
//
// Hires: a set bit shows the high nibble of Screen, a clear bit the low
// nibble; Colour and Background are not used.
// Multicolour: bit pairs 01 and 10 show the high and the low nibble of
// Screen, 11 shows the low nibble of Colour, 00 shows Background ($D021).
type Bitmap struct {
	Bitmap      [8000]byte
	Screen      [1000]byte
	Colour      [1000]byte
	Background  byte
	Multicolour bool
}

// BitmapResult is a converted bitmap with its quality measures.
type BitmapResult struct {
	Bitmap Bitmap
	// Error is the mean CIELAB distance (delta E 1976) between the source
	// and the final picture, dithering included.
	Error float64
	// BackgroundErrors is the mean squared distance of the colour choice
	// (before dithering) for each background tried, +Inf for those not tried
	// (all of them for hires bitmaps and multicolour text, which have no
	// searched background).
	BackgroundErrors [16]float64
	// Preview is the 320x200 picture the C64 would show.
	Preview *image.NRGBA
}

// Sprite is a C64 sprite: 21 rows of 3 bytes.
//
// Hires: a set bit shows Colour. Multicolour: pairs 01 show MC1 ($D025),
// 10 show Colour, 11 show MC2 ($D026). Clear bits and pairs 00 are
// transparent: they show Background, which is what lies behind the sprite
// and is only a hint of the colour the conversion assumed.
type Sprite struct {
	Data        [63]byte
	Colour      byte
	MC1, MC2    byte
	Background  byte
	Multicolour bool
}

// SpriteResult is a converted sprite with its quality measures.
type SpriteResult struct {
	Sprite           Sprite
	Error            float64
	BackgroundErrors [16]float64
	// Preview is the 24x21 picture, transparent pixels in the background colour.
	Preview *image.NRGBA
}

// Text is a 40x25 text screen: Chars are screen codes, Colours the colour
// RAM.
//
// Standard: Colours are 0-15, Background is $D021.
// Multicolour: a colour of 8-15 makes the cell multicolour with the colour
// 0-7 in its low bits for the bit pair 11 (pairs 00, 01, 10 show
// Background, MC1 and MC2); a colour of 0-7 makes a hires cell.
type Text struct {
	Chars       [1000]byte
	Colours     [1000]byte
	Background  byte
	MC1, MC2    byte
	Multicolour bool
}

// TextResult is a converted text screen with its quality measures.
type TextResult struct {
	Text             Text
	Error            float64
	BackgroundErrors [16]float64
	// Preview is the 320x200 picture the C64 would show.
	Preview *image.NRGBA
}

// render draws the snapshot and returns its w x h top left display pixels
// as an image, together with the mean CIELAB distance to the source plane
// (xdiv is how many display pixels one plane pixel covers horizontally).
// Transparent pixels of the plane are left out.
func render(s *screen.Snapshot, pal *Palette, w, h int, pl *plane, xdiv int) (*image.NRGBA, float64) {
	var r screen.Renderer
	pic, _ := r.Indexed(s)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	var sum float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := pic[(screen.DisplayTop+y)*screen.Width+screen.DisplayLeft+x] & 15
			c := pal[idx]
			o := out.PixOffset(x, y)
			out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = c.R, c.G, c.B, 0xFF
			i := y*pl.w + x/xdiv
			if !pl.skipped(i) {
				sum += math.Sqrt(float64(pl.d2[i*16+int(idx)]))
			}
		}
	}
	n := float64(pl.n * xdiv)
	if n == 0 {
		return out, 0
	}
	return out, sum / n
}

func newSnapshot() *screen.Snapshot {
	// The VIC reads bank 0 ($DD00 bits 0-1 are 11): screen at $0400, the
	// glyph or bitmap data at $2000.
	return &screen.Snapshot{
		RAM:       make([]byte, 0x10000),
		VIC:       make([]byte, 0x2F),
		ColorRAM:  make([]byte, 1000),
		CIA2PortA: 3,
	}
}
