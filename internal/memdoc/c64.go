package memdoc

import (
	_ "embed"

	"pagezero/internal/machine"
)

// The documentation of the Commodore 64. Each file holds one part of the
// address space; see the package comment for the format.
var (
	//go:embed data/c64/zeropage.txt
	c64ZeroPage string
	//go:embed data/c64/ram.txt
	c64RAM string
	//go:embed data/c64/io.txt
	c64IO string
	//go:embed data/c64/basicrom.txt
	c64BASIC string
	//go:embed data/c64/kernal.txt
	c64KERNAL string
	//go:embed data/c64/charcart.txt
	c64CharCart string
)

func init() {
	Register(machine.C64.ID, Source{Files: []File{
		{Name: "c64/zeropage.txt", Data: c64ZeroPage},
		{Name: "c64/ram.txt", Data: c64RAM},
		{Name: "c64/io.txt", Data: c64IO},
		{Name: "c64/basicrom.txt", Data: c64BASIC},
		{Name: "c64/kernal.txt", Data: c64KERNAL},
		{Name: "c64/charcart.txt", Data: c64CharCart},
	}}, func() machine.Profile { return machine.C64 })
}
