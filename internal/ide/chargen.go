package ide

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"pagezero/internal/machine"
)

// CharROMSize is the size of the character ROM image: two sets of 256
// characters (upper case and graphics, lower and upper case) of 8 bytes,
// each with its reversed half.
const CharROMSize = 4096

// ErrNoCharROM is returned when the character ROM of the user's VICE cannot
// be found.
var ErrNoCharROM = errors.New("the character ROM of VICE was not found")

// charROMNames are the file names VICE has used for the C64 character ROM.
var charROMNames = []string{"chargen-901225-01.bin", "chargen-906143-02.bin", "chargen"}

// charROMRoots are the places, relative to the folder of the emulator
// program, where VICE keeps its data directory (the one with the C64
// folder): a Unix install (bin and share/vice), a macOS application bundle,
// and the Windows archives (the program in bin, or next to the data).
var charROMRoots = []string{
	"../share/vice", "../lib/vice", "../Resources/share/vice", "../Resources",
	"../data", "..", "share/vice", "data", ".",
}

// FindCharROM reads the C64 character ROM from the data directory of the
// VICE installation that exe belongs to. PageZero never ships ROM data: the
// ROM is the user's own copy, read when a text screen is edited or imported.
func FindCharROM(exe string) ([]byte, error) {
	if exe == "" {
		return nil, ErrNoCharROM
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	dir := filepath.Dir(exe)
	for _, root := range charROMRoots {
		for _, name := range charROMNames {
			p := filepath.Join(dir, filepath.FromSlash(root), "C64", name)
			if b, err := readROM(p); err == nil {
				return b, nil
			}
		}
	}
	return nil, ErrNoCharROM
}

func readROM(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, CharROMSize+1))
	if err != nil {
		return nil, err
	}
	if len(b) != CharROMSize {
		return nil, fmt.Errorf("%s: %d bytes, not %d", path, len(b), CharROMSize)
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
