package memdoc

import (
	_ "embed"

	"pagezero/internal/machine"
)

// The documentation of the Commodore VIC-20. It has no banking: the ROMs
// and the I/O are always where they are. Which RAM there is below $A000
// depends on the expansion, so the documentation says what each range holds
// with and without one.
var (
	//go:embed data/vic20/ram.txt.z
	vic20RAM []byte
	//go:embed data/vic20/rom.txt.z
	vic20ROM []byte
	//go:embed data/vic20/io.txt.z
	vic20IO []byte
)

func init() {
	Register(machine.VIC20ID, Source{Files: []File{
		{Name: "vic20/ram.txt", Z: vic20RAM},
		{Name: "vic20/rom.txt", Z: vic20ROM},
		{Name: "vic20/io.txt", Z: vic20IO},
	}}, vic20Profile)
}

// vic20Profile is the VIC-20 without the empty-memory areas of the
// unexpanded machine: the set serves every expansion, and a range that is
// empty without one is described as expansion RAM.
func vic20Profile() machine.Profile {
	p := machine.VIC20
	m := p.Memory
	m.ROMs = nil
	for _, a := range p.Memory.ROMs {
		if a.ID != "nomem" {
			m.ROMs = append(m.ROMs, a)
		}
	}
	p.Memory = m
	return p
}
