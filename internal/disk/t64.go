package disk

import (
	"bytes"
	"fmt"
	"sort"
)

// T64 layout: a 64 byte header (signature, version, entry counts, tape name
// at $28) and entries of 32 bytes from $40: used flag, 1541 file type, start
// and end address, offset of the data, name at +16.
const (
	t64Header   = 0x40
	t64Entry    = 32
	maxT64Items = 1024
)

// Tape is a .t64 file. It is read only.
type Tape struct {
	data    []byte
	name    []byte
	entries []Entry
	start   []int // load addresses
	off     []int // data offsets
	size    []int // data sizes
}

// OpenT64 reads a .t64. It copes with the headers real tools write badly:
// an entry count of 0, a used count that does not match, an end address that
// is wrong (then the data runs to the next file or the end of the file) and
// data that is cut off. Only a missing signature or a file too small for the
// header is an error.
func OpenT64(data []byte) (*Tape, error) {
	if len(data) < t64Header || !bytes.HasPrefix(data, []byte("C64")) {
		return nil, fmt.Errorf("%w: not a .t64 file", ErrBadImage)
	}
	t := &Tape{data: data, name: trimTape(data[0x28:0x40])}
	maxN := le16(data[0x22:])
	tableEnd := len(data) // the table cannot reach into data
	capN := maxT64Items
	if maxN > 0 && maxN < capN {
		capN = maxN
	}
	type raw struct {
		kind       byte
		start, end int
		off        int
		name       []byte
	}
	var items []raw
	for i := 0; i < capN; i++ {
		p := t64Header + i*t64Entry
		if p+t64Entry > len(data) || p >= tableEnd {
			break
		}
		e := data[p : p+t64Entry]
		if e[0] == 0 {
			if maxN == 0 {
				break // no count: the first free entry ends the table
			}
			continue
		}
		off := int(le32(e[8:]))
		if off >= t64Header && off < tableEnd && off > p {
			tableEnd = off
		}
		items = append(items, raw{e[0], le16(e[2:]), le16(e[4:]), off, trimTape(e[16:32])})
	}
	// Data sizes: the end address, limited by the next file and the end of the
	// file; when the end address is useless, everything up to the next file.
	offs := make([]int, 0, len(items))
	for _, it := range items {
		if it.off >= t64Header && it.off < len(data) {
			offs = append(offs, it.off)
		}
	}
	sort.Ints(offs)
	nextAfter := func(off int) int {
		i := sort.SearchInts(offs, off+1)
		if i < len(offs) {
			return offs[i]
		}
		return len(data)
	}
	for i, it := range items {
		e := Entry{Name: it.name, Type: PRG, Closed: true, Index: i}
		sz := 0
		switch {
		case it.kind != 1:
			e.Note = NoteSnapshot
		case it.off < t64Header || it.off >= len(data):
			e.Note = NoteOutside
		default:
			avail := nextAfter(it.off) - it.off
			sz = it.end - it.start
			if sz <= 0 || sz > avail {
				sz = avail
			}
			if sz > 0xFFFF {
				sz = 0xFFFF
			}
		}
		e.Size = sz
		e.Blocks = (sz + blockPayload - 1) / blockPayload
		t.entries = append(t.entries, e)
		t.start = append(t.start, it.start)
		t.off = append(t.off, it.off)
		t.size = append(t.size, sz)
	}
	return t, nil
}

// Kind implements Volume.
func (t *Tape) Kind() string { return "t64" }

// Title implements Volume.
func (t *Tape) Title() []byte { return t.name }

// Writable implements Volume: a .t64 is read only.
func (t *Tape) Writable() bool { return false }

// Entries implements Volume.
func (t *Tape) Entries() ([]Entry, error) { return append([]Entry(nil), t.entries...), nil }

// Export implements Volume: the file as a PRG.
func (t *Tape) Export(i int) ([]byte, error) {
	if i < 0 || i >= len(t.entries) {
		return nil, ErrNoEntry
	}
	if t.entries[i].Note != "" {
		return nil, ErrNotExportable
	}
	return prgBytes(t.start[i], t.data[t.off[i]:t.off[i]+t.size[i]]), nil
}
