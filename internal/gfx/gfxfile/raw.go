// Package gfxfile reads and writes the graphics file formats of the C64
// scene for the models of package gfx: raw .bin parts, .64c charsets,
// Petmate, Koala, Advanced Art Studio, Art Studio, SpritePad and PNG export.
//
// Readers validate every length and value, never panic on hostile input and
// return a *FormatError. Writers produce exactly the layout the format
// defines, so write-read-write is byte exact. Each format's doc comment
// says what its layout was verified against.
package gfxfile

import (
	"fmt"

	"pagezero/internal/gfx"
)

// FormatError reports a file that is not valid for the format.
type FormatError struct {
	Format string
	Msg    string
}

func (e *FormatError) Error() string { return "gfxfile: " + e.Format + ": " + e.Msg }

// Detail is the reason in the tool's own words (English); the interface
// words the sentence around it in its language.
func (e *FormatError) Detail() string { return e.Msg }

func bad(format, msg string, args ...any) error {
	return &FormatError{Format: format, Msg: fmt.Sprintf(msg, args...)}
}

// MaxInput is the largest file the readers look at.
const MaxInput = 16 << 20

func checkLen(format string, b []byte, want ...int) error {
	for _, w := range want {
		if len(b) == w {
			return nil
		}
	}
	return bad(format, "length is %d bytes, expected %v", len(b), want)
}

// ReadCharsetBin reads a raw charset: N x 8 bytes for 1 to 256 characters.
// A shorter set fills the first characters of the editor's 256; the rest stay
// empty and are not written back (see the editor's file information).
func ReadCharsetBin(b []byte, multi bool) (*gfx.Charset, error) {
	if len(b) == 0 || len(b)%8 != 0 || len(b) > gfx.CharsetBytes {
		return nil, bad("charset .bin", "length is %d bytes, expected a multiple of 8 up to %d", len(b), gfx.CharsetBytes)
	}
	full := make([]byte, gfx.CharsetBytes)
	copy(full, b)
	return gfx.NewCharsetFrom(full, multi)
}

// WriteCharsetBin writes the 2048 bytes of a charset.
func WriteCharsetBin(cs *gfx.Charset) []byte { return cs.Bytes(gfx.PartData) }

// Read64C reads a .64c charset file: a 2-byte little-endian load address and
// 2048 bytes (the format as used by the VICE charset tools and CharPad).
// Layout from memory of the common description; no sample file was available.
func Read64C(b []byte, multi bool) (*gfx.Charset, uint16, error) {
	if err := checkLen(".64c", b, 2+gfx.CharsetBytes); err != nil {
		return nil, 0, err
	}
	cs, err := gfx.NewCharsetFrom(b[2:], multi)
	return cs, uint16(b[0]) | uint16(b[1])<<8, err
}

// Write64C writes a .64c file with the given load address.
func Write64C(cs *gfx.Charset, load uint16) []byte {
	return append([]byte{byte(load), byte(load >> 8)}, cs.Bytes(gfx.PartData)...)
}

// ReadScreenBin reads a raw text screen: 1000 screen codes, optionally
// followed by 1000 colour bytes. Without colours every cell is light blue.
func ReadScreenBin(b []byte, mode gfx.TextMode) (*gfx.TextScreen, error) {
	if err := checkLen("screen .bin", b, gfx.Cells, 2*gfx.Cells); err != nil {
		return nil, err
	}
	colour := make([]byte, gfx.Cells)
	for i := range colour {
		colour[i] = 14
	}
	if len(b) == 2*gfx.Cells {
		copy(colour, b[gfx.Cells:])
	}
	return gfx.NewTextScreenFrom(mode, b[:gfx.Cells], colour, [5]byte{14, 6, 0, 0, 0})
}

// WriteScreenBin writes the screen codes, and the colour bytes too when
// withColour is set.
func WriteScreenBin(s *gfx.TextScreen, withColour bool) []byte {
	out := s.Bytes(gfx.PartScreen)
	if withColour {
		out = append(out, s.Bytes(gfx.PartColour)...)
	}
	return out
}

// ReadSpritesBin reads raw sprite data: n blocks of 64 bytes (1..256), or n
// blocks of 63 bytes, which are padded with a zero byte each.
func ReadSpritesBin(b []byte) (*gfx.SpriteSet, error) {
	if IsSprites63(len(b)) {
		var padded []byte
		for i := 0; i < len(b); i += gfx.SpriteBytes {
			padded = append(padded, b[i:i+gfx.SpriteBytes]...)
			padded = append(padded, 0)
		}
		b = padded
	}
	s, err := gfx.NewSpriteSetFrom(b)
	if err != nil {
		return nil, bad("sprites .bin", "%v", err)
	}
	return s, nil
}

// WriteSpritesBin writes the 64-byte blocks.
func WriteSpritesBin(s *gfx.SpriteSet) []byte { return s.Bytes(gfx.PartData) }

// IsSprites63 says whether raw sprite data of this length is read as blocks
// of 63 bytes (ReadSpritesBin pads each with a zero byte). A length that is
// a multiple of both 63 and 64 (4032 bytes) is read as 64-byte blocks: neither
// the file nor the project records the layout, so there is nothing to honour.
func IsSprites63(n int) bool {
	return n > 0 && n%gfx.SpriteBlock != 0 && n%gfx.SpriteBytes == 0 &&
		n/gfx.SpriteBytes <= gfx.MaxSprites
}

// WriteSpritesBin63 writes the sprites as blocks of 63 bytes, the layout
// ReadSpritesBin pads, so that a file read so is written back byte for byte.
func WriteSpritesBin63(s *gfx.SpriteSet) []byte {
	b := s.Bytes(gfx.PartData)
	out := make([]byte, 0, len(b)/gfx.SpriteBlock*gfx.SpriteBytes)
	for i := 0; i+gfx.SpriteBlock <= len(b); i += gfx.SpriteBlock {
		out = append(out, b[i:i+gfx.SpriteBytes]...)
	}
	return out
}

// ReadBitmapBin reads the raw parts of a bitmap concatenated: 8000 bytes of
// bitmap, 1000 of screen RAM and, for multicolour, 1000 of colour RAM (so
// 9000 or 10000 bytes). The colours of border and background are not in the
// file; border is light blue and background black.
func ReadBitmapBin(b []byte, multi bool) (*gfx.Bitmap, error) {
	want := gfx.BitmapBytes + gfx.Cells
	if multi {
		want += gfx.Cells
	}
	if err := checkLen("bitmap .bin", b, want); err != nil {
		return nil, err
	}
	var col []byte
	if multi {
		col = b[gfx.BitmapBytes+gfx.Cells:]
	}
	return gfx.NewBitmapFrom(multi, b[:gfx.BitmapBytes], b[gfx.BitmapBytes:gfx.BitmapBytes+gfx.Cells], col, 14, 0)
}

// WriteBitmapBin writes bitmap, screen RAM and (multicolour) colour RAM.
func WriteBitmapBin(m *gfx.Bitmap) []byte {
	out := m.Bytes(gfx.PartData)
	out = append(out, m.Bytes(gfx.PartScreen)...)
	if m.Multi() {
		out = append(out, m.Bytes(gfx.PartColour)...)
	}
	return out
}
