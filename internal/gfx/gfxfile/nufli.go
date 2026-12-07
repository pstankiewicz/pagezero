package gfxfile

import (
	"bytes"

	"pagezero/internal/gfx"
)

// NUFLILen is the size of a NUFLI Editor file (.nuf): the load address
// $2000 and the memory image up to $79FF (layout as RECOIL reads it, see
// gfx.NUFLI). A packed file (.nup) has $FD in its third byte and the RLE
// escape byte in the fourth; the data is unpacked backwards from the end.
const NUFLILen = 2 + gfx.NUFLIImageLen

type nufliOrigin struct {
	file, image []byte // as read, and its unpacked image
}

// ReadNUFLI reads a .nuf or a packed .nup file.
func ReadNUFLI(b []byte) (*gfx.NUFLI, error) {
	if len(b) > MaxInput {
		return nil, bad("NUFLI", "file of %d bytes is too long", len(b))
	}
	var img []byte
	switch {
	case len(b) == NUFLILen:
		if b[0] != 0 || b[1] != gfx.NUFLILoad>>8 {
			return nil, bad("NUFLI", "load address $%02X%02X, not $2000", b[1], b[0])
		}
		img = b[2:]
	case len(b) >= 7 && len(b) < NUFLILen && b[2] == 0xFD:
		img = make([]byte, gfx.NUFLIImageLen)
		if err := uifUnpack("NUFLI", b, b[3], img); err != nil {
			return nil, err
		}
	default:
		return nil, bad("NUFLI", "length is %d bytes, expected %d or a packed file", len(b), NUFLILen)
	}
	n, err := gfx.NewNUFLIFrom(img)
	if err != nil {
		return nil, bad("NUFLI", "%v", err)
	}
	n.Origin = &nufliOrigin{file: append([]byte(nil), b...), image: append([]byte(nil), img...)}
	return n, nil
}

// WriteNUFLI writes a .nuf file: every byte as read, with the edits. A
// packed file that was not changed is written back as it was read.
func WriteNUFLI(n *gfx.NUFLI) []byte {
	img := n.Image()
	if o, ok := n.Origin.(*nufliOrigin); ok && bytes.Equal(img, o.image) {
		return append([]byte(nil), o.file...)
	}
	return append([]byte{0, gfx.NUFLILoad >> 8}, img...)
}
