package c64emu

import (
	"errors"
	"fmt"
	"hash/crc32"
	"io"

	"pagezero/internal/fsutil"
	"pagezero/internal/vicerom"
)

// ROM sizes.
const (
	KernalSize  = 8192
	BasicSize   = 8192
	ChargenSize = 4096
)

// ROMSource says where the ROM images come from. PageZero never ships ROM
// data: an image is read from a file the user named (the settings) or, when
// no file is named, from the data folder of the user's VICE installation.
type ROMSource struct {
	// ViceExe is the VICE emulator program (x64sc); its installation is
	// searched for the images no path is given for.
	ViceExe string
	// Kernal, Basic and Chargen are optional paths to image files.
	Kernal, Basic, Chargen string
}

// ROMInfo describes one loaded image.
type ROMInfo struct {
	Kind vicerom.Kind
	// Path is the file the image came from, empty when it came from the
	// VICE installation.
	Path string
	CRC  uint32
	// Known is the part number of a known-good image ("901227-03"), empty
	// for an image PageZero does not know (it is used anyway).
	Known string
}

// Note is a sentence about the image for the user: which known image it is,
// or that it is unknown.
func (r ROMInfo) Note() string {
	if r.Known != "" {
		return fmt.Sprintf("%s ROM %s", r.Kind, r.Known)
	}
	return fmt.Sprintf("%s ROM is not a known image (CRC32 %08x); it is used as it is", r.Kind, r.CRC)
}

// ROMSet holds the three images the machine needs.
type ROMSet struct {
	Kernal, Basic, Chargen []byte
	Info                   [3]ROMInfo // indexed by vicerom.Kind
}

// knownROMs maps the CRC32 of known-good images to their part numbers.
var knownROMs = map[uint32]string{
	0xDCE782FA: "901227-01",
	0xA5C687B3: "901227-02",
	0xDBE3E7C7: "901227-03",
	0x2C5965D4: "251104-04 (SX-64)",
	0x3A9EF6F1: "906145-02 (Japanese)",
	0x505365D4: "390852-01 (4064)",
	0x789C8CC5: "901246-01",
	0xF833D117: "901226-01",
	0xEC4272EE: "901225-01",
	0x1604F6C1: "906143-02 (Japanese)",
}

// ErrROM is returned (wrapped) when an image is missing or has the wrong
// size.
var ErrROM = errors.New("C64 ROM image")

// LoadROMs reads the three images from src.
func LoadROMs(src ROMSource) (*ROMSet, error) {
	set := &ROMSet{}
	for _, k := range []vicerom.Kind{vicerom.Kernal, vicerom.Basic, vicerom.Chargen} {
		path := src.pathFor(k)
		var b []byte
		var err error
		if path != "" {
			b, err = readROM(path, k.Size())
		} else {
			b, err = vicerom.Find(src.ViceExe, k)
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %v", ErrROM, k, err)
		}
		set.put(k, b, path)
	}
	return set, nil
}

// NewROMSet makes a set from images in memory (the tests use synthetic
// ones). The sizes are checked.
func NewROMSet(kernal, basic, chargen []byte) (*ROMSet, error) {
	set := &ROMSet{}
	for k, b := range map[vicerom.Kind][]byte{vicerom.Kernal: kernal, vicerom.Basic: basic, vicerom.Chargen: chargen} {
		if len(b) != k.Size() {
			return nil, fmt.Errorf("%w: %s: %d bytes, not %d", ErrROM, k, len(b), k.Size())
		}
		set.put(k, append([]byte(nil), b...), "")
	}
	return set, nil
}

func (s *ROMSet) put(k vicerom.Kind, b []byte, path string) {
	crc := crc32.ChecksumIEEE(b)
	s.Info[k] = ROMInfo{Kind: k, Path: path, CRC: crc, Known: knownROMs[crc]}
	switch k {
	case vicerom.Kernal:
		s.Kernal = b
	case vicerom.Basic:
		s.Basic = b
	case vicerom.Chargen:
		s.Chargen = b
	}
}

func (s *ROMSet) valid() error {
	if s == nil {
		return fmt.Errorf("%w: no ROM images", ErrROM)
	}
	if len(s.Kernal) != KernalSize || len(s.Basic) != BasicSize || len(s.Chargen) != ChargenSize {
		return fmt.Errorf("%w: wrong sizes", ErrROM)
	}
	return nil
}

// Notes returns one sentence per image.
func (s *ROMSet) Notes() []string {
	out := make([]string, 0, 3)
	for _, k := range []vicerom.Kind{vicerom.Kernal, vicerom.Basic, vicerom.Chargen} {
		out = append(out, s.Info[k].Note())
	}
	return out
}

func (s ROMSource) pathFor(k vicerom.Kind) string {
	switch k {
	case vicerom.Kernal:
		return s.Kernal
	case vicerom.Basic:
		return s.Basic
	}
	return s.Chargen
}

// readROM reads a file that must be exactly size bytes.
func readROM(path string, size int) ([]byte, error) {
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
		return nil, fmt.Errorf("%s: the image must be %d bytes", path, size)
	}
	return b, nil
}
