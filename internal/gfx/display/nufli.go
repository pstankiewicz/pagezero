package display

import (
	"errors"

	"pagezero/internal/gfx"
)

// NUFLI returns the displayer of a NUFLI picture as a .prg: the picture's
// memory image at $2000 and a start that jumps to $3000. A NUFLI picture
// carries its own display code: the NUFLI Editor saves it in the image at
// $3000, between the screens and the colour tables, and Crest's
// "nuf-displayer" starts a loaded .nuf the same way. PageZero adds no code
// of its own, so a picture whose image lacks that code does not show.
//
// Not yet checked against a picture saved by the NUFLI Editor (none was at
// hand): see TestRealSamples.
func NUFLI(n *gfx.NUFLI) ([]byte, error) {
	if n == nil {
		return nil, errors.New("display: no picture")
	}
	mem := newMemory()
	if err := mem.put(gfx.NUFLILoad, n.Image()); err != nil {
		return nil, err
	}
	if _, err := mem.assemble(basicStub + "        jmp $3000\n"); err != nil {
		return nil, err
	}
	return mem.prg(), nil
}
