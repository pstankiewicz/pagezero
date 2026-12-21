// Package vicerom finds the C64 ROM images in the data directory of the
// user's VICE installation. PageZero never ships ROM data: an image is read
// from the user's own VICE when a feature needs it (the character set of the
// text screen editor, the BASIC and KERNAL ROMs for BASIC tunes) and kept in
// memory only.
package vicerom

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"pagezero/internal/fsutil"
)

// Kind is a ROM image.
type Kind uint8

// ROM images.
const (
	// Chargen is the character ROM (4096 bytes).
	Chargen Kind = iota
	// Basic is the BASIC ROM at $A000 (8192 bytes).
	Basic
	// Kernal is the KERNAL ROM at $E000 (8192 bytes).
	Kernal
)

func (k Kind) String() string {
	switch k {
	case Chargen:
		return "character"
	case Basic:
		return "BASIC"
	case Kernal:
		return "KERNAL"
	}
	return fmt.Sprintf("Kind(%d)", uint8(k))
}

// Size is the size of the image in bytes.
func (k Kind) Size() int {
	if k == Chargen {
		return 4096
	}
	return 8192
}

// names are the file names VICE has used for each image, most usual first.
var names = map[Kind][]string{
	Chargen: {"chargen-901225-01.bin", "chargen-906143-02.bin", "chargen"},
	Basic:   {"basic-901226-01.bin", "basic"},
	Kernal:  {"kernal-901227-03.bin", "kernal-901227-02.bin", "kernal-901227-01.bin", "kernal"},
}

// roots are the places, relative to the folder of the emulator program,
// where VICE keeps its data directory (the one with the C64 folder): a Unix
// install (bin and share/vice), a macOS application bundle, and the Windows
// archives (the program in bin, or next to the data).
var roots = []string{
	"../share/vice", "../lib/vice", "../Resources/share/vice", "../Resources",
	"../data", "..", "share/vice", "data", ".",
}

// ErrNotFound is returned (wrapped) by Find when the image is not in the
// VICE installation.
var ErrNotFound = errors.New("the ROM image was not found in the VICE installation")

// Find reads a ROM image from the data directory of the VICE installation
// that exe (its emulator program) belongs to.
func Find(exe string, k Kind) ([]byte, error) {
	list, ok := names[k]
	if !ok {
		return nil, fmt.Errorf("vicerom: unknown image %d", k)
	}
	if exe == "" {
		return nil, fmt.Errorf("%w: no emulator program is set (%s ROM)", ErrNotFound, k)
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	dir := filepath.Dir(exe)
	for _, root := range roots {
		for _, name := range list {
			p := filepath.Join(dir, filepath.FromSlash(root), "C64", name)
			if b, err := read(p, k.Size()); err == nil {
				return b, nil
			}
		}
	}
	return nil, fmt.Errorf("%w (%s ROM)", ErrNotFound, k)
}

// read reads a file that must be exactly size bytes.
func read(path string, size int) ([]byte, error) {
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(size)+1))
	if err != nil {
		return nil, err
	}
	if len(b) != size {
		return nil, fmt.Errorf("%s: %d bytes, not %d", path, len(b), size)
	}
	return b, nil
}
