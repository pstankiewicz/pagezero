package ide

import (
	"errors"
	"fmt"

	"pagezero/internal/machine"
	"pagezero/internal/vicerom"
)

// CharROMSize is the size of the character ROM image: two sets of 256
// characters (upper case and graphics, lower and upper case) of 8 bytes,
// each with its reversed half.
const CharROMSize = 4096

// ErrNoCharROM is returned when the character ROM of the user's VICE cannot
// be found.
var ErrNoCharROM = errors.New("the character ROM of VICE was not found")

// FindCharROM reads the C64 character ROM from the data directory of the
// VICE installation that exe belongs to. PageZero never ships ROM data: the
// ROM is the user's own copy, read when a text screen is edited or imported.
func FindCharROM(exe string) ([]byte, error) {
	b, err := vicerom.Find(exe, vicerom.Chargen)
	if err != nil {
		return nil, ErrNoCharROM
	}
	return b, nil
}

// CharROM returns the character ROM of the emulator set in the settings for
// the C64.
func (c *Controller) CharROM() ([]byte, error) {
	set, err := c.deps.LoadSettings()
	if err != nil {
		return nil, err
	}
	mach := machine.C64
	exe, err := set.ViceProgram(mach.ID, mach.ViceBinary)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoCharROM, err)
	}
	return FindCharROM(exe)
}
