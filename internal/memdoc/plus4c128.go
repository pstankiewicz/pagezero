package memdoc

import (
	_ "embed"

	"pagezero/internal/machine"
)

// The documentation of the Commodore Plus/4 and of the Commodore 128 in
// C128 mode. Their banking is no processor port (the TED's $FF3E and $FF3F,
// the C128's MMU), so the cells are documented for the power-on
// configuration and a note says how the banking works.
var (
	//go:embed data/plus4/ram.txt.z
	plus4RAM []byte
	//go:embed data/plus4/rom.txt.z
	plus4ROM []byte
	//go:embed data/plus4/io.txt.z
	plus4IO []byte
	//go:embed data/c128/ram.txt.z
	c128RAM []byte
	//go:embed data/c128/rom.txt.z
	c128ROM []byte
	//go:embed data/c128/io.txt.z
	c128IO []byte
)

func init() {
	Register(machine.Plus4ID, Source{Files: []File{
		{Name: "plus4/ram.txt", Z: plus4RAM},
		{Name: "plus4/rom.txt", Z: plus4ROM},
		{Name: "plus4/io.txt", Z: plus4IO},
	}, Banking: "memdoc_banking_plus4"}, func() machine.Profile { return machine.Plus4 })
	Register(machine.C128ID, Source{Files: []File{
		{Name: "c128/ram.txt", Z: c128RAM},
		{Name: "c128/rom.txt", Z: c128ROM},
		{Name: "c128/io.txt", Z: c128IO},
	}, Banking: "memdoc_banking_c128"}, func() machine.Profile { return machine.C128 })
}
