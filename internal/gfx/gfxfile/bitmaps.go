package gfxfile

import "pagezero/internal/gfx"

// Koala file layout (all offsets in the data after the 2-byte load address).
const (
	KoalaLen      = 10003
	KoalaLoadAddr = 0x6000
)

// ReadKoala reads a Koala Painter file: load address (usually $6000), 8000
// bytes of bitmap, 1000 of screen RAM, 1000 of colour RAM and the background
// colour: 10003 bytes. The layout is verified against the C64 format tables
// (Schepers, "Some C64 bitmap formats": load $6000, length 10003, bitmap 0,
// screen 8000, colour 9000, background 10000). Colour bytes are kept raw
// (upper nibbles too) so a file saved again is unchanged; the border colour
// is not in the format (light blue is used).
func ReadKoala(b []byte) (*gfx.Bitmap, uint16, error) {
	if err := checkLen("Koala", b, KoalaLen); err != nil {
		return nil, 0, err
	}
	d := b[2:]
	m, err := gfx.NewBitmapFrom(true, d[:8000], d[8000:9000], d[9000:10000], 14, d[10000])
	return m, uint16(b[0]) | uint16(b[1])<<8, err
}

// WriteKoala writes a Koala file with the given load address.
func WriteKoala(m *gfx.Bitmap, load uint16) ([]byte, error) {
	if !m.Multi() {
		return nil, bad("Koala", "needs a multicolour bitmap")
	}
	out := []byte{byte(load), byte(load >> 8)}
	out = append(out, m.Bytes(gfx.PartData)...)
	out = append(out, m.Bytes(gfx.PartScreen)...)
	out = append(out, m.Bytes(gfx.PartColour)...)
	return append(out, m.Bytes(gfx.PartRegs)[1]), nil
}

// Art Studio (hires) layout.
const (
	ArtLen      = 9009
	ArtShortLen = 9002
	ArtLoadAddr = 0x2000
)

// ReadArtStudio reads an Art Studio hires picture (.art, .hpi): load address
// (usually $2000), 8000 bytes of bitmap and 1000 of screen RAM. The length
// of 9009 bytes (7 bytes after the screen RAM) is verified against the C64
// format tables (Schepers); the short 9002-byte variant without the tail is
// from memory. The first tail byte is read as the border colour; that is
// from memory (Art Studio keeps the border colour after the screen RAM) and
// unverified. Background is not part of a hires bitmap.
func ReadArtStudio(b []byte) (*gfx.Bitmap, uint16, error) {
	if err := checkLen("Art Studio", b, ArtLen, ArtShortLen); err != nil {
		return nil, 0, err
	}
	d := b[2:]
	border := byte(14)
	if len(d) > 9000 {
		border = d[9000]
	}
	m, err := gfx.NewBitmapFrom(false, d[:8000], d[8000:9000], nil, border, 0)
	if err == nil {
		m.Origin = artTail(append([]byte{}, d[9000:]...)) // 0 or 7 bytes, kept for the writer
	}
	return m, uint16(b[0]) | uint16(b[1])<<8, err
}

// artTail is what ReadArtStudio keeps: the bytes after the screen RAM.
type artTail []byte

// WriteArtStudio writes the 9009-byte form (tail: border colour and six zero
// bytes). A picture read from a file is written back in the form it had, with
// its tail bytes (the first one is the border colour).
func WriteArtStudio(m *gfx.Bitmap, load uint16) ([]byte, error) {
	if m.Multi() {
		return nil, bad("Art Studio", "needs a hires bitmap")
	}
	out := []byte{byte(load), byte(load >> 8)}
	out = append(out, m.Bytes(gfx.PartData)...)
	out = append(out, m.Bytes(gfx.PartScreen)...)
	tail := []byte{m.Bytes(gfx.PartRegs)[0], 0, 0, 0, 0, 0, 0}
	if t, ok := m.Origin.(artTail); ok {
		tail = append([]byte{}, t...)
		if len(tail) > 0 {
			tail[0] = m.Bytes(gfx.PartRegs)[0]
		}
	}
	return append(out, tail...), nil
}

// Advanced Art Studio layout.
const (
	OCPLen      = 10018
	OCPLoadAddr = 0x2000
)

// ReadOCP reads an Advanced Art Studio multicolour picture (.ocp): load
// address ($2000), 8000 bytes of bitmap ($2000), 1000 of screen RAM ($3F40),
// the border colour ($4328), the background colour ($4329), 14 unused bytes
// and 1000 of colour RAM ($4338): 10018 bytes. Length and the offsets of
// bitmap, screen RAM, colour RAM and ($4329) the second colour byte are
// verified against the C64 format tables (Schepers: screen 8000, colour 9016,
// "ScrCol" 9001); which of the two bytes at 9000 and 9001 is border and which
// background is from memory and unverified.
func ReadOCP(b []byte) (*gfx.Bitmap, uint16, error) {
	if err := checkLen("Advanced Art Studio", b, OCPLen); err != nil {
		return nil, 0, err
	}
	d := b[2:]
	m, err := gfx.NewBitmapFrom(true, d[:8000], d[8000:9000], d[9016:10016], d[9000], d[9001])
	if err == nil {
		m.Origin = ocpPad(append([]byte{}, d[9002:9016]...)) // unused bytes, kept for the writer
	}
	return m, uint16(b[0]) | uint16(b[1])<<8, err
}

// ocpPad is what ReadOCP keeps: the 14 bytes between the background colour and
// the colour RAM.
type ocpPad []byte

// WriteOCP writes an Advanced Art Studio file; a picture read from a file gets
// its 14 unused bytes back.
func WriteOCP(m *gfx.Bitmap, load uint16) ([]byte, error) {
	if !m.Multi() {
		return nil, bad("Advanced Art Studio", "needs a multicolour bitmap")
	}
	out := []byte{byte(load), byte(load >> 8)}
	out = append(out, m.Bytes(gfx.PartData)...)
	out = append(out, m.Bytes(gfx.PartScreen)...)
	regs := m.Bytes(gfx.PartRegs)
	out = append(out, regs[0], regs[1])
	pad := make([]byte, 14)
	if p, ok := m.Origin.(ocpPad); ok {
		copy(pad, p)
	}
	out = append(out, pad...)
	out = append(out, m.Bytes(gfx.PartColour)...)
	return out, nil
}
