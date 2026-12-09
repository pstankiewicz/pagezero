package memdoc

import (
	_ "embed"

	"pagezero/internal/machine"
)

// The documentation of the MEGA65 in MEGA65 mode: the RAM of bank 0 the CPU
// sees, the I/O area in MEGA65 I/O mode and the KERNAL window. The 28-bit
// address space and the MAP banking are not modelled.
var (
	//go:embed data/mega65/ram.txt.z
	mega65RAM []byte
	//go:embed data/mega65/io.txt.z
	mega65IO []byte
	//go:embed data/mega65/kernal.txt.z
	mega65KERNAL []byte
)

func init() {
	Register(machine.MEGA65ID, Source{Files: []File{
		{Name: "mega65/ram.txt", Z: mega65RAM},
		{Name: "mega65/io.txt", Z: mega65IO},
		{Name: "mega65/kernal.txt", Z: mega65KERNAL},
	}, Banking: "memdoc_banking_mega65"}, func() machine.Profile { return machine.MEGA65 })
}
