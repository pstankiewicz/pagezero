package disk

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// Volume is a container of C64 files the explorer can show as a folder: a
// disk image, a .t64 or a .tap.
type Volume interface {
	// Kind is "d64", "d71", "d81", "t64" or "tap".
	Kind() string
	// Title is the disk or tape name (PETSCII).
	Title() []byte
	// Entries lists the files in order. A damaged container gives the entries
	// found before the damage and an error.
	Entries() ([]Entry, error)
	// Export returns the bytes of file i as a host file holds them: a PRG with
	// its load address, a SEQ or USR file as is.
	Export(i int) ([]byte, error)
	// Writable tells whether files can be added, removed and renamed (an
	// *Image that is not a partition).
	Writable() bool
}

// Errors of the read-only containers.
var (
	ErrNotExportable = errors.New("this block cannot be exported")
	ErrTooBig        = errors.New("file is too big")
)

// MaxContainer is the size of the largest container Load takes.
const MaxContainer = 16 << 20

// Load opens a container from its bytes. The name only helps to choose: its
// extension (.d64, .d71, .d81, .t64, .tap) is tried first, then the content
// is recognised by its size or signature.
func Load(name string, data []byte) (Volume, error) {
	if len(data) > MaxContainer {
		return nil, ErrTooBig
	}
	ext := strings.ToLower(name)
	if i := strings.LastIndexAny(ext, "./\\"); i >= 0 && ext[i] == '.' {
		ext = ext[i:]
	} else {
		ext = ""
	}
	switch {
	case ext == ".t64" || bytes.HasPrefix(data, []byte("C64")) && ext != ".tap" && !bytes.HasPrefix(data, []byte(tapSig)):
		return OpenT64(data)
	case ext == ".tap" || bytes.HasPrefix(data, []byte(tapSig)):
		return OpenTAP(data)
	}
	if _, _, _, ok := detect(len(data)); ok {
		return Open(data)
	}
	return nil, fmt.Errorf("%w: %q", ErrBadImage, name)
}

// Kind implements Volume.
func (im *Image) Kind() string { return im.g.format.String() }

// Title implements Volume.
func (im *Image) Title() []byte { return im.Name() }

// Writable implements Volume.
func (im *Image) Writable() bool { return !im.readOnly }

// Export implements Volume.
func (im *Image) Export(i int) ([]byte, error) { return im.ReadFile(i) }

// ---- helpers shared by .t64 and .tap ----

func le16(b []byte) int { return int(b[0]) | int(b[1])<<8 }

func le32(b []byte) int64 {
	return int64(b[0]) | int64(b[1])<<8 | int64(b[2])<<16 | int64(b[3])<<24
}

// trimTape cuts the padding of a tape name: spaces, NULs and $A0.
func trimTape(b []byte) []byte {
	n := len(b)
	for n > 0 && (b[n-1] == 0x20 || b[n-1] == 0 || b[n-1] == 0xA0) {
		n--
	}
	return append([]byte(nil), b[:n]...)
}

// prgBytes puts a load address in front of data.
func prgBytes(addr int, data []byte) []byte {
	out := make([]byte, 0, len(data)+2)
	out = append(out, byte(addr), byte(addr>>8))
	return append(out, data...)
}
