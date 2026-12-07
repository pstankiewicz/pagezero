// Package pixfont is the built-in C64-style pixel font of the editor: an
// 8 x 8 cell per character, drawn by PageZero itself. The text glyphs are
// tables written for this program, and the graphics characters of PETSCII
// (blocks, lines, suits, circles) are made by small drawing routines. None
// of it comes from the Commodore character ROM, and no ROM data is read or
// stored.
//
// A glyph is a Bitmap of 8 rows, the top row first; bit 7 of a row is the
// left column of the cell.
package pixfont

import (
	"strings"
	"sync"
)

// Cell is the width and height of a glyph in pixels.
const Cell = 8

// Bitmap is a glyph: 8 rows, bit 7 of each row is the leftmost pixel.
type Bitmap [Cell]byte

// Reverse returns the bitmap with every pixel flipped.
func (b Bitmap) Reverse() Bitmap {
	for i := range b {
		b[i] = ^b[i]
	}
	return b
}

// Key packs the bitmap into one number, for use as a cache key.
func (b Bitmap) Key() uint64 {
	var k uint64
	for _, r := range b {
		k = k<<8 | uint64(r)
	}
	return k
}

// FromKey is the inverse of Key.
func FromKey(k uint64) Bitmap {
	var b Bitmap
	for i := Cell - 1; i >= 0; i-- {
		b[i] = byte(k)
		k >>= 8
	}
	return b
}

var (
	parsed     map[rune]Bitmap
	parsedOnce sync.Once
)

// table parses the glyph descriptions on first use, so a window that never
// draws the pixel font does not pay for them at start.
func table() map[rune]Bitmap {
	parsedOnce.Do(func() {
		parsed = make(map[rune]Bitmap, len(ascii))
		for r, s := range ascii {
			parsed[r] = parse(s)
		}
	})
	return parsed
}

// parse reads a glyph description: rows separated by "/", "." for an empty
// pixel and "#" for a set one, "-" for an empty row.
func parse(s string) Bitmap {
	var b Bitmap
	if s == "" {
		return b
	}
	for i, row := range strings.Split(s, "/") {
		if i >= Cell || row == "-" {
			continue
		}
		var v byte
		for x := 0; x < len(row) && x < 7; x++ {
			if row[x] == '#' {
				v |= 0x40 >> uint(x) // one column in from the left
			}
		}
		b[i] = v
	}
	return b
}

// Glyph returns the bitmap of a character, or false when the font has no
// glyph for it. Printable ASCII, the pound sign, the up and left arrows and
// pi are text glyphs; the block, line, suit and circle characters PETSCII
// uses are drawn (see Graphic).
func Glyph(r rune) (Bitmap, bool) {
	if b, ok := table()[r]; ok {
		return b, true
	}
	return Graphic(r)
}
