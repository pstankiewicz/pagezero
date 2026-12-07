package gfxfile

import "pagezero/internal/gfx"

// FLI file layout. The four formats share one picture block of FLIBlockLen
// bytes that is a memory image of the machine, from FLILoadAddr:
//
//	+$0000  colour RAM, 1000 bytes + 24 spare bytes (unused by AFLI)
//	+$0400  8 screen RAMs of $0400 bytes: 1000 bytes + 24 spare bytes each;
//	        screen s holds the colours of the raster lines with y%8 == s
//	+$2400  bitmap, 8000 bytes
//	+$4340  191 bytes: border colour, background colour, then spare bytes
//
// .fli and .afl are the 2-byte load address and one block (17409 bytes),
// .ifl is the load address and two blocks (34816 bytes), .nuf is an .ifl
// plus the background colour of each of the 200 lines of frame A and then of
// frame B (35216 bytes). The shared colour RAM of IFLI and NUFLI is the one
// of the first block; the colour RAM of the second block is not read, and written the same.
//
// This is PageZero's own layout. It follows the memory image of the common
// FLI editors ($3C00 start, 17409 bytes for FLI, screens, bitmap and colour
// RAM at the usual places) but it has not been compared with files written
// by those editors: only files written by PageZero are known to read back.
// Spare bytes are kept, so a file read and written again is unchanged.
const (
	FLILoadAddr = 0x3C00
	FLIBlockLen = 0x43FF
	FLILen      = 2 + FLIBlockLen
	IFLILen     = 2 + 2*FLIBlockLen
	NUFLILen    = IFLILen + 2*200

	fliColourOff = 0x0000
	fliScreenOff = 0x0400
	fliBitmapOff = 0x2400
	fliTailOff   = 0x4340
)

// fliFileLen is the size of the file of a mode, with the load address.
func fliFileLen(mode gfx.FLIMode) int {
	switch mode {
	case gfx.IFLI:
		return IFLILen
	case gfx.NUFLI:
		return NUFLILen
	}
	return FLILen
}

// fliName is the name used in error messages.
func fliName(mode gfx.FLIMode) string {
	switch mode {
	case gfx.AFLI:
		return "AFLI"
	case gfx.IFLI:
		return "IFLI"
	case gfx.NUFLI:
		return "NUFLI"
	}
	return "FLI"
}

// fliOrigin is what the reader keeps: the raw blocks, for the bytes the
// model does not hold.
type fliOrigin struct{ blocks [2][]byte }

// FLIFileLen is the length of a file of the mode, with or without the load
// address.
func FLIFileLen(mode gfx.FLIMode, withLoad bool) int {
	n := fliFileLen(mode)
	if !withLoad {
		n -= 2
	}
	return n
}

// ReadFLI reads an FLI, AFLI, IFLI or NUFLI file with its load address.
func ReadFLI(mode gfx.FLIMode, b []byte) (*gfx.FLI, uint16, error) {
	if err := checkLen(fliName(mode), b, fliFileLen(mode)); err != nil {
		return nil, 0, err
	}
	m, err := ReadFLIBin(mode, b[2:])
	return m, uint16(b[0]) | uint16(b[1])<<8, err
}

// ReadFLIBin reads the picture blocks without a load address.
func ReadFLIBin(mode gfx.FLIMode, d []byte) (*gfx.FLI, error) {
	if err := checkLen(fliName(mode), d, FLIFileLen(mode, false)); err != nil {
		return nil, err
	}
	n := mode.Frames()
	var bitmap, screens, lineBg []byte
	org := &fliOrigin{}
	for i := 0; i < n; i++ {
		blk := d[i*FLIBlockLen : (i+1)*FLIBlockLen]
		org.blocks[i] = append([]byte(nil), blk...)
		bitmap = append(bitmap, blk[fliBitmapOff:fliBitmapOff+8000]...)
		for s := 0; s < gfx.FLIScreens; s++ {
			o := fliScreenOff + s*0x400
			screens = append(screens, blk[o:o+1000]...)
		}
	}
	colour := append([]byte(nil), d[fliColourOff:fliColourOff+1000]...)
	if mode == gfx.NUFLI {
		lineBg = append(lineBg, d[2*FLIBlockLen:]...)
	}
	tail := d[fliTailOff:]
	m, err := gfx.NewFLIFrom(mode, bitmap, screens, colour, lineBg, tail[0], tail[1])
	if err == nil {
		m.Origin = org
	}
	return m, err
}

// WriteFLI writes the file of the picture's mode with the given load
// address.
func WriteFLI(m *gfx.FLI, load uint16) []byte {
	out := []byte{byte(load), byte(load >> 8)}
	return append(out, WriteFLIBin(m)...)
}

// WriteFLIBin writes the picture blocks without a load address.
func WriteFLIBin(m *gfx.FLI) []byte {
	org, _ := m.Origin.(*fliOrigin)
	bitmap, screens, colour := m.Bytes(gfx.PartData), m.Bytes(gfx.PartScreen), m.Bytes(gfx.PartColour)
	regs := m.Bytes(gfx.PartRegs)
	var out []byte
	for i := 0; i < m.Frames(); i++ {
		blk := make([]byte, FLIBlockLen)
		if org != nil && org.blocks[i] != nil {
			copy(blk, org.blocks[i])
		}
		if colour != nil {
			copy(blk[fliColourOff:], colour) // both blocks of an interlaced file agree
		}
		for s := 0; s < gfx.FLIScreens; s++ {
			copy(blk[fliScreenOff+s*0x400:], screens[(i*gfx.FLIScreens+s)*1000:(i*gfx.FLIScreens+s+1)*1000])
		}
		copy(blk[fliBitmapOff:], bitmap[i*8000:(i+1)*8000])
		blk[fliTailOff], blk[fliTailOff+1] = regs[0], regs[1]
		out = append(out, blk...)
	}
	if m.Mode() == gfx.NUFLI {
		for f := 0; f < 2; f++ {
			for y := 0; y < 200; y++ {
				out = append(out, m.LineBackground(f, y))
			}
		}
	}
	return out
}
