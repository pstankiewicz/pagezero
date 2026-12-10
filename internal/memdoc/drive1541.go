package memdoc

import (
	_ "embed"

	"pagezero/internal/machine"
)

// Drive1541ID is the documentation of the Commodore 1541 disk drive's own
// address space: hover and F1 use it for addresses of the drive while the
// debugger's target is a drive. It is no machine of package machine.
const Drive1541ID = "drive1541"

var (
	//go:embed data/drive1541/ram.txt.z
	drive1541RAM []byte
	//go:embed data/drive1541/io.txt.z
	drive1541IO []byte
	//go:embed data/drive1541/rom.txt.z
	drive1541ROM []byte
)

func init() {
	Register(Drive1541ID, Source{Files: []File{
		{Name: "drive1541/ram.txt", Z: drive1541RAM},
		{Name: "drive1541/io.txt", Z: drive1541IO},
		{Name: "drive1541/rom.txt", Z: drive1541ROM},
	}}, drive1541Profile)
}

// drive1541Profile is the memory model of the 1541: 2 KiB of RAM, the two
// VIAs and 16 KiB of DOS ROM, with no banking.
func drive1541Profile() machine.Profile {
	return machine.Profile{
		ID:        Drive1541ID,
		Name:      "Commodore 1541",
		ShortName: "1541",
		Memory: machine.Memory{
			Size:  0x10000,
			Fixed: true,
			ROMs: []machine.ROMArea{
				{ID: string(LayerIO), Start: 0x1800, End: 0x2000, Visible: 1},
				{ID: string(LayerDOS), Start: 0xC000, End: 0x10000, Visible: 1},
			},
		},
	}
}
