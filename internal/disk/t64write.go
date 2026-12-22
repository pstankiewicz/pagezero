package disk

import (
	"errors"
	"fmt"
)

// Writing .t64 files. The layout (C64S, as described in the VICE manual,
// chapter "The T64 tape image format", and by the C64S distribution):
//
//	$00  32 bytes  signature "C64S tape image file", padded with zeros
//	$20   2 bytes  version, $0100 (little endian)
//	$22   2 bytes  number of directory entries in the table (max)
//	$24   2 bytes  number of used entries
//	$26   2 bytes  unused
//	$28  24 bytes  tape name, padded with $20
//	$40  32 bytes per entry:
//	       +0  entry type: 0 free, 1 normal tape file, 3 memory snapshot
//	       +1  1541 file type: $82 for a closed PRG
//	       +2  start address (load address of the PRG)
//	       +4  end address, the address after the last byte
//	       +6  unused (2 bytes)
//	       +8  offset of the data in the container (4 bytes)
//	       +12 unused (4 bytes)
//	       +16 name, 16 bytes, padded with $20
//	then the data of the files one after another, without the load address.
//
// The writer makes a table with exactly as many entries as there are files
// (at least one), so every entry is used. Editing a tape rebuilds the whole
// container and reads it back, so what Bytes returns always parses; entries
// that are not tape files (snapshots) keep their data.

// Limits of the .t64 writer.
const (
	MaxTapeName = 24
	MaxT64Files = maxT64Items
	t64Sig      = "C64S tape image file"
	t64FileType = 0x82
)

// Errors of the .t64 writer.
var (
	ErrNoData    = errors.New("the file has no data after its load address")
	ErrTooLarge  = errors.New("the file does not fit below $10000")
	ErrTapeFull  = errors.New("the tape has too many files")
	ErrNotAPRG   = errors.New("not a PRG: a load address is missing")
	ErrTapeLarge = errors.New("the tape would be too big")
	ErrTapeName  = errors.New("tape name is longer than 24 characters")
	// ErrTapePRGOnly is for a file of another type put on a tape.
	ErrTapePRGOnly = errors.New("only PRG files can go on a tape")
)

// TapeName converts a tape name (up to 24 characters).
func TapeName(s string) ([]byte, error) {
	b, err := PETSCII(s, MaxTapeName, `"`)
	if errors.Is(err, ErrNameLength) {
		return nil, ErrTapeName
	}
	return b, err
}

type t64Item struct {
	kind, ft   byte
	start, end int
	name       []byte
	data       []byte
	hasOff     bool // the entry points into the container
}

// NewT64 starts an empty tape with the given name (PETSCII, up to 24 bytes).
func NewT64(name []byte) (*Tape, error) {
	t := &Tape{}
	if err := t.rebuild(name, nil); err != nil {
		return nil, err
	}
	return t, nil
}

// items lists what the tape holds.
func (t *Tape) items() []t64Item {
	out := make([]t64Item, len(t.entries))
	for i := range t.entries {
		it := t64Item{kind: t.kind[i], ft: t.ftype[i], start: t.start[i], end: t.end[i], name: t.entries[i].Name}
		switch {
		case t.kind[i] == 1 && t.entries[i].Note == "":
			it.data = t.data[t.off[i] : t.off[i]+t.size[i]]
			it.end = (it.start + len(it.data)) & 0xFFFF
			it.hasOff = true
		case t.raw[i] != nil:
			it.data = t.raw[i]
			it.hasOff = true
		}
		out[i] = it
	}
	return out
}

func padTape(dst []byte, name []byte) {
	for i := range dst {
		dst[i] = 0x20
	}
	copy(dst, name)
}

// rebuild writes the container for name and items, reads it back and takes
// it over. t is not changed on error.
func (t *Tape) rebuild(name []byte, items []t64Item) error {
	if len(name) > MaxTapeName {
		return ErrTapeName
	}
	if len(items) > maxT64Items {
		return ErrTapeFull
	}
	max := len(items)
	if max < 1 {
		max = 1
	}
	table := t64Header + t64Entry*max
	size := table
	for _, it := range items {
		size += len(it.data)
		if size > MaxContainer {
			return ErrTapeLarge
		}
	}
	out := make([]byte, table, size)
	copy(out, t64Sig)
	out[0x20], out[0x21] = 0x00, 0x01
	out[0x22], out[0x23] = byte(max), byte(max>>8)
	out[0x24], out[0x25] = byte(len(items)), byte(len(items)>>8)
	padTape(out[0x28:0x40], name)
	for i, it := range items {
		e := out[t64Header+i*t64Entry : t64Header+(i+1)*t64Entry]
		e[0], e[1] = it.kind, it.ft
		e[2], e[3] = byte(it.start), byte(it.start>>8)
		e[4], e[5] = byte(it.end), byte(it.end>>8)
		if it.hasOff {
			off := len(out)
			e[8], e[9], e[10], e[11] = byte(off), byte(off>>8), byte(off>>16), byte(off>>24)
			out = append(out, it.data...)
		}
		padTape(e[16:32], it.name)
	}
	nt, err := OpenT64(out)
	if err != nil {
		return fmt.Errorf("t64: internal error, the tape does not read back: %w", err)
	}
	if len(nt.entries) != len(items) {
		return fmt.Errorf("t64: internal error, %d files read back of %d", len(nt.entries), len(items))
	}
	*t = *nt
	return nil
}

// Bytes is the container as a file holds it.
func (t *Tape) Bytes() []byte { return t.data }

// Restore replaces the tape by the container in data (undo and redo).
func (t *Tape) Restore(data []byte) error {
	nt, err := OpenT64(data)
	if err != nil {
		return err
	}
	*t = *nt
	return nil
}

// AddFile appends a PRG (load address and data) and returns its index. The
// name is PETSCII, 1 to 16 bytes.
func (t *Tape) AddFile(name, prg []byte) (int, error) {
	if len(name) == 0 {
		return -1, ErrEmptyName
	}
	if len(name) > MaxNameLen {
		return -1, ErrNameLength
	}
	if len(prg) < 2 {
		return -1, ErrNotAPRG
	}
	if len(prg) == 2 {
		return -1, ErrNoData
	}
	start := int(prg[0]) | int(prg[1])<<8
	body := prg[2:]
	// The end address is stored modulo $10000, so a full 64 KB file at $0000
	// would read back with size 0 and lose a byte on the next rebuild.
	if start+len(body) > 0x10000 || start == 0 && len(body) == 0x10000 {
		return -1, ErrTooLarge
	}
	items := t.items()
	items = append(items, t64Item{
		kind: 1, ft: t64FileType, start: start, end: (start + len(body)) & 0xFFFF,
		name: append([]byte(nil), name...), data: append([]byte(nil), body...), hasOff: true,
	})
	if err := t.rebuild(t.name, items); err != nil {
		return -1, err
	}
	return len(items) - 1, nil
}

// Delete removes file i.
func (t *Tape) Delete(i int) error {
	if i < 0 || i >= len(t.entries) {
		return ErrNoEntry
	}
	items := t.items()
	items = append(items[:i:i], items[i+1:]...)
	return t.rebuild(t.name, items)
}

// Rename gives file i a new PETSCII name (1 to 16 bytes).
func (t *Tape) Rename(i int, name []byte) error {
	if i < 0 || i >= len(t.entries) {
		return ErrNoEntry
	}
	if len(name) == 0 {
		return ErrEmptyName
	}
	if len(name) > MaxNameLen {
		return ErrNameLength
	}
	items := t.items()
	items[i].name = append([]byte(nil), name...)
	return t.rebuild(t.name, items)
}

// Move puts file i at position to.
func (t *Tape) Move(i, to int) error {
	if i < 0 || i >= len(t.entries) || to < 0 || to >= len(t.entries) {
		return ErrNoEntry
	}
	items := t.items()
	it := items[i]
	items = append(items[:i:i], items[i+1:]...)
	items = append(items[:to:to], append([]t64Item{it}, items[to:]...)...)
	return t.rebuild(t.name, items)
}

// SetName sets the tape name (PETSCII, up to 24 bytes).
func (t *Tape) SetName(name []byte) error {
	return t.rebuild(name, t.items())
}
