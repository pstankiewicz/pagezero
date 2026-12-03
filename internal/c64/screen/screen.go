// Package screen draws the C64 screen from a memory snapshot: one picture of
// what the VIC-II would show with the memory exactly as it is at the moment
// of a stop. It is not a raster emulation, so raster splits and other
// mid-frame changes do not show.
//
// Handled: standard, multicolour and extended-background-colour text, hires
// and multicolour bitmap, invalid mode combinations (black), the VIC bank
// from CIA 2 ($DD00), the $D018 screen/charset/bitmap pointers, the
// character ROM at $1000-$1FFF of banks 0 and 2 (supplied by the caller, it
// is never part of this repository), border and background colours, 24-row
// and 38-column modes, fine scroll, and the eight sprites (hires and
// multicolour, expanded, behind the foreground, X MSB).
//
// The renderer is derived from c64_asm/dbg_backend/vic.py of the C64 Studio
// plugin, used under the MIT License, Copyright (c) 2026 Marcin Staniszczak
// and contributors. See THIRD_PARTY_NOTICES.md at the repository root. The
// package is pure Go, has no UI and does not talk to VICE.
package screen

import "image"

// The picture is PAL sized: the 320x200 display window with a border around
// it. Sprite coordinates are relative to the same grid (sprite X 24, Y 50 is
// the top left pixel of the display window).
const (
	Width         = 384
	Height        = 272
	DisplayLeft   = 32
	DisplayTop    = 36
	DisplayWidth  = 320
	DisplayHeight = 200
	Columns       = 40
	Rows          = 25
)

// DisplayRect is the 320x200 display window inside the picture. Use
// (*image.NRGBA).SubImage with it to get the picture without the border.
var DisplayRect = image.Rect(DisplayLeft, DisplayTop, DisplayLeft+DisplayWidth, DisplayTop+DisplayHeight)

// Snapshot is everything the renderer reads. Missing or short slices read as
// zero, so a partial snapshot never panics.
type Snapshot struct {
	// RAM is the 64 KiB of RAM. The VIC never sees ROM or I/O: it reads the
	// RAM under them, except for the character ROM.
	RAM []byte
	// VIC holds the registers $D000-$D02E (index 0 is $D000).
	VIC []byte
	// ColorRAM is colour RAM $D800-$DBE7; only the low nibbles count.
	ColorRAM []byte
	// CIA2PortA is the value of $DD00. Bits 0-1 select the VIC bank
	// (inverted). The zero value selects bank 3.
	CIA2PortA byte
	// CharROM is the 4 KiB character ROM ($D000-$DFFF of the ROM image),
	// supplied by the caller. When nil the glyphs read as blank.
	CharROM []byte
	// Palette overrides the colours; nil means Pepto.
	Palette *Palette
}

func (s *Snapshot) reg(addr int) byte {
	i := addr - 0xD000
	if i >= 0 && i < len(s.VIC) {
		return s.VIC[i]
	}
	return 0
}

// Bank is the VIC bank 0-3 selected by CIA 2.
func (s *Snapshot) Bank() int { return 3 - int(s.CIA2PortA&3) }

// vicByte reads a byte at an offset in the VIC's 16 KiB view, the character
// ROM showing at $1000-$1FFF in banks 0 and 2.
func (s *Snapshot) vicByte(bank, off int) byte {
	off &= 0x3FFF
	if off >= 0x1000 && off < 0x2000 && (bank == 0 || bank == 2) {
		if i := off - 0x1000; i < len(s.CharROM) {
			return s.CharROM[i]
		}
		return 0
	}
	if a := bank<<14 | off; a < len(s.RAM) {
		return s.RAM[a]
	}
	return 0
}

// Mode is a VIC-II graphics mode.
type Mode uint8

// The VIC-II graphics modes.
const (
	StandardText Mode = iota
	MulticolourText
	ExtendedText
	HiresBitmap
	MulticolourBitmap
	Invalid
)

var modeNames = [...]string{
	"standard text", "multicolour text", "extended colour text",
	"hires bitmap", "multicolour bitmap", "invalid (black)",
}

func (m Mode) String() string {
	if int(m) < len(modeNames) {
		return modeNames[m]
	}
	return "invalid (black)"
}

// ModeOf decodes ECM ($D011 bit 6), BMM ($D011 bit 5) and MCM ($D016 bit 4).
func ModeOf(d011, d016 byte) Mode {
	ecm, bmm, mcm := d011&0x40 != 0, d011&0x20 != 0, d016&0x10 != 0
	switch {
	case ecm && (bmm || mcm):
		return Invalid
	case ecm:
		return ExtendedText
	case bmm && mcm:
		return MulticolourBitmap
	case bmm:
		return HiresBitmap
	case mcm:
		return MulticolourText
	}
	return StandardText
}

// Info describes where the VIC reads from, for the debugger panel.
type Info struct {
	Mode       Mode
	Bank       int
	BankBase   int // $0000, $4000, $8000 or $C000
	ScreenAddr int // CPU address of the video matrix
	GlyphAddr  int // CPU address of the charset or bitmap
	CharROM    bool
	DisplayOn  bool
	Rows       int // 24 or 25
	Columns    int // 38 or 40
	XScroll    int
	YScroll    int
	Border     byte
	Background byte
}

// Describe decodes the registers of s.
func Describe(s *Snapshot) Info {
	d011, d016, d018 := s.reg(0xD011), s.reg(0xD016), s.reg(0xD018)
	in := Info{
		Mode:       ModeOf(d011, d016),
		Bank:       s.Bank(),
		DisplayOn:  d011&0x10 != 0,
		Rows:       24,
		Columns:    38,
		XScroll:    int(d016 & 7),
		YScroll:    int(d011 & 7),
		Border:     s.reg(0xD020) & 15,
		Background: s.reg(0xD021) & 15,
	}
	if d011&8 != 0 {
		in.Rows = 25
	}
	if d016&8 != 0 {
		in.Columns = 40
	}
	in.BankBase = in.Bank << 14
	in.ScreenAddr = in.BankBase + int(d018>>4)*0x400
	glyph := int(d018&0x0E) * 0x400
	if d011&0x20 != 0 {
		glyph = int(d018&0x08) * 0x400
	}
	in.GlyphAddr = in.BankBase + glyph
	in.CharROM = d011&0x20 == 0 && (in.Bank == 0 || in.Bank == 2) && glyph >= 0x1000 && glyph < 0x2000
	return in
}

// SpriteInfo is the state of one sprite.
type SpriteInfo struct {
	N          int
	Enabled    bool
	X, Y       int // X includes the MSB
	Color      byte
	Multicolor bool
	ExpandX    bool
	ExpandY    bool
	Behind     bool // priority: behind the foreground
	Pointer    byte
	Address    int // CPU address of the 63 data bytes
}

// Sprites decodes the eight sprites of s.
func Sprites(s *Snapshot) [8]SpriteInfo {
	var out [8]SpriteInfo
	bank := s.Bank()
	base := bank << 14
	screen := int(s.reg(0xD018)>>4) * 0x400
	for n := range out {
		bit := byte(1) << n
		ptr := s.vicByte(bank, screen+0x3F8+n)
		x := int(s.reg(0xD000 + 2*n))
		if s.reg(0xD010)&bit != 0 {
			x |= 0x100
		}
		out[n] = SpriteInfo{
			N:          n,
			Enabled:    s.reg(0xD015)&bit != 0,
			X:          x,
			Y:          int(s.reg(0xD001 + 2*n)),
			Color:      s.reg(0xD027+n) & 15,
			Multicolor: s.reg(0xD01C)&bit != 0,
			ExpandX:    s.reg(0xD01D)&bit != 0,
			ExpandY:    s.reg(0xD017)&bit != 0,
			Behind:     s.reg(0xD01B)&bit != 0,
			Pointer:    ptr,
			Address:    base + int(ptr)*64,
		}
	}
	return out
}
