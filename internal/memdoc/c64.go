package memdoc

import (
	_ "embed"

	"pagezero/internal/machine"
)

// The documentation of the Commodore 64. Each file holds one part of the
// address space; see the package comment for the format.
var (
	//go:embed data/c64/zeropage.txt.z
	c64ZeroPage []byte
	//go:embed data/c64/ram.txt.z
	c64RAM []byte
	//go:embed data/c64/io.txt.z
	c64IO []byte
	//go:embed data/c64/basicrom.txt.z
	c64BASIC []byte
	//go:embed data/c64/kernal.txt.z
	c64KERNAL []byte
	//go:embed data/c64/charcart.txt.z
	c64CharCart []byte
)

func init() {
	Register(machine.C64.ID, Source{Files: []File{
		{Name: "c64/zeropage.txt", Z: c64ZeroPage},
		{Name: "c64/ram.txt", Z: c64RAM},
		{Name: "c64/io.txt", Z: c64IO},
		{Name: "c64/basicrom.txt", Z: c64BASIC},
		{Name: "c64/kernal.txt", Z: c64KERNAL},
		{Name: "c64/charcart.txt", Z: c64CharCart},
	}}, func() machine.Profile { return machine.C64 })
}
