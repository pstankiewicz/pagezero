package memdoc

import (
	_ "embed"

	"pagezero/internal/machine"
)

// The documentation of the Commander X16: its fixed RAM, the I/O area and
// the window into the ROM banks. The windows are documented as windows; the
// bank in them is not modelled.
var (
	//go:embed data/x16/ram.txt.z
	x16RAM []byte
	//go:embed data/x16/rom.txt.z
	x16ROM []byte
	//go:embed data/x16/io.txt.z
	x16IO []byte
)

func init() {
	Register(machine.X16ID, Source{Files: []File{
		{Name: "x16/ram.txt", Z: x16RAM},
		{Name: "x16/rom.txt", Z: x16ROM},
		{Name: "x16/io.txt", Z: x16IO},
	}, Banking: "memdoc_banking_x16"}, func() machine.Profile { return machine.X16 })
}
