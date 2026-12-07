package gfxfile

import "pagezero/internal/gfx"

// NUFLILen is the size of a NUFLI Editor file (.nuf): the load address
// $2000 and the memory image up to $79FF (layout as RECOIL reads it, see
// gfx.NUFLI). The packed .nup is not read.
const NUFLILen = 2 + gfx.NUFLIImageLen

// ReadNUFLI reads a .nuf file.
func ReadNUFLI(b []byte) (*gfx.NUFLI, error) {
	if err := checkLen("NUFLI", b, NUFLILen); err != nil {
		return nil, err
	}
	if b[0] != 0 || b[1] != gfx.NUFLILoad>>8 {
		return nil, bad("NUFLI", "load address $%02X%02X, not $2000", b[1], b[0])
	}
	n, err := gfx.NewNUFLIFrom(b[2:])
	if err != nil {
		return nil, bad("NUFLI", "%v", err)
	}
	return n, nil
}

// WriteNUFLI writes a .nuf file: every byte as read, with the edits.
func WriteNUFLI(n *gfx.NUFLI) []byte {
	return append([]byte{0, gfx.NUFLILoad >> 8}, n.Image()...)
}
