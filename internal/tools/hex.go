package tools

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/fsutil"
)

// Limits of the hex document.
const (
	// MaxHexFile is the most bytes a hex document holds. A bigger file is
	// opened read-only with its first MaxHexFile bytes: the editor keeps the
	// file in memory and the window has a memory budget.
	MaxHexFile = 8 << 20
	// MaxHexUndo is how many edits the undo history keeps; the oldest are
	// dropped first.
	MaxHexUndo = 1 << 16
)

// Errors of the hex document.
var (
	ErrHexReadOnly = errors.New("the file is too large to edit: it is shown read-only")
	ErrHexRange    = errors.New("address is outside the file")
	ErrNotRegular  = errors.New("not a regular file")
)

type hexEdit struct {
	off      int
	old, new byte
	group    int
}

// HexDoc is the bytes of a file being edited, with an undo history. Edits
// overwrite bytes; the size of the file does not change.
type HexDoc struct {
	Path string
	// Total is the size of the file on disk; the document holds
	// min(Total, MaxHexFile) bytes. Capped is true when it holds less.
	Total  int64
	Capped bool

	data  []byte
	undo  []hexEdit
	redo  []hexEdit
	clean int // len(undo) when the document was last saved; -1: not reachable
	// Ver counts the changes, for views that cache what they derive.
	Ver   uint64
	group int
	// A byte being typed one digit at a time: the second digit goes to the
	// same byte and into the same undo step.
}

// NewHexDoc makes a document from bytes (for tests and for new data).
func NewHexDoc(data []byte) *HexDoc {
	d := &HexDoc{data: bytes.Clone(data), Total: int64(len(data))}
	return d
}

// OpenHex reads a file. Only regular files are read; a larger file than
// MaxHexFile gives a capped, read-only document.
func OpenHex(path string) (*HexDoc, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, ErrNotRegular
	}
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxHexFile))
	if err != nil {
		return nil, err
	}
	return &HexDoc{Path: path, data: data, Total: st.Size(), Capped: st.Size() > MaxHexFile}, nil
}

// Len is the number of bytes in the document.
func (d *HexDoc) Len() int { return len(d.data) }

// Bytes returns the contents. Do not change them.
func (d *HexDoc) Bytes() []byte { return d.data }

// At returns the byte at off, or 0 outside the document.
func (d *HexDoc) At(off int) byte {
	if off < 0 || off >= len(d.data) {
		return 0
	}
	return d.data[off]
}

// ReadOnly says that the document cannot be changed or saved.
func (d *HexDoc) ReadOnly() bool { return d.Capped }

// Modified says the bytes differ from the last save.
func (d *HexDoc) Modified() bool { return d.clean != len(d.undo) }

// IsPRG says the file has the extension of a program file: its first two
// bytes are the load address.
func (d *HexDoc) IsPRG() bool {
	return strings.EqualFold(filepath.Ext(d.Path), ".prg") && len(d.data) >= 2
}

// LoadAddr is the load address of a PRG file.
func (d *HexDoc) LoadAddr() (int, bool) {
	if !d.IsPRG() {
		return 0, false
	}
	return int(d.data[0]) | int(d.data[1])<<8, true
}

// AddrOf is the C64 address of the byte at off for a PRG file (the bytes
// after the load address are loaded from the load address on); ok is false
// for the two header bytes and for files that are not PRG.
func (d *HexDoc) AddrOf(off int) (addr int, ok bool) {
	load, isPRG := d.LoadAddr()
	if !isPRG || off < 2 {
		return 0, false
	}
	return (load + off - 2) & 0xFFFF, true
}

// OffsetOf finds the file offset a C64 address (PRG) or a file offset (any
// other file) means. It reports ErrHexRange outside the file.
func (d *HexDoc) OffsetOf(v int) (int, error) {
	if load, ok := d.LoadAddr(); ok {
		off := v - load + 2
		if off < 2 || off >= len(d.data) {
			return 0, ErrHexRange
		}
		return off, nil
	}
	if v < 0 || v >= len(d.data) {
		return 0, ErrHexRange
	}
	return v, nil
}

// Set overwrites the byte at off. Every call is an undo step of its own,
// unless it follows SetNibble on the same byte.
func (d *HexDoc) Set(off int, v byte) error {
	return d.set(off, v, false)
}

func (d *HexDoc) set(off int, v byte, same bool) error {
	if d.Capped {
		return ErrHexReadOnly
	}
	if off < 0 || off >= len(d.data) {
		return ErrHexRange
	}
	old := d.data[off]
	if old == v {
		return nil
	}
	if !same {
		d.group++
	}
	d.data[off] = v
	d.Ver++
	d.push(hexEdit{off: off, old: old, new: v, group: d.group})
	return nil
}

// SetNibble changes the high (high == true) or the low half of the byte at
// off. Typing the two digits of a byte is one undo step.
func (d *HexDoc) SetNibble(off int, high bool, v byte) error {
	if off < 0 || off >= len(d.data) {
		return ErrHexRange
	}
	b := d.data[off]
	if high {
		b = b&0x0F | v<<4
	} else {
		b = b&0xF0 | v&0x0F
	}
	same := !high && len(d.undo) > 0 && d.undo[len(d.undo)-1].off == off && d.undo[len(d.undo)-1].group == d.group
	return d.set(off, b, same)
}

// SetRange overwrites bytes from off on as one undo step; it stops at the
// end of the document and reports how many it wrote.
func (d *HexDoc) SetRange(off int, b []byte) (int, error) {
	if d.Capped {
		return 0, ErrHexReadOnly
	}
	if off < 0 || off > len(d.data) {
		return 0, ErrHexRange
	}
	d.group++
	n := 0
	for i := 0; i < len(b) && off+i < len(d.data); i++ {
		if d.data[off+i] != b[i] {
			_ = d.set(off+i, b[i], true)
		}
		n++
	}
	return n, nil
}

func (d *HexDoc) push(e hexEdit) {
	if len(d.redo) > 0 {
		// A new edit ends the redo history; a save point in it is lost.
		if d.clean > len(d.undo) {
			d.clean = -1
		}
		d.redo = d.redo[:0]
	}
	d.undo = append(d.undo, e)
	if len(d.undo) > MaxHexUndo {
		drop := len(d.undo) - MaxHexUndo
		d.undo = append(d.undo[:0], d.undo[drop:]...)
		if d.clean >= 0 {
			d.clean -= drop
			if d.clean < 0 {
				d.clean = -1
			}
		}
	}
}

// CanUndo says whether Undo has a step to take back.
func (d *HexDoc) CanUndo() bool { return len(d.undo) > 0 }

// CanRedo says whether Redo has a step to repeat.
func (d *HexDoc) CanRedo() bool { return len(d.redo) > 0 }

// Undo takes back the last step and returns the offset of its first byte.
func (d *HexDoc) Undo() (off int, ok bool) {
	n := len(d.undo)
	if n == 0 {
		return 0, false
	}
	g := d.undo[n-1].group
	for n > 0 && d.undo[n-1].group == g {
		e := d.undo[n-1]
		d.data[e.off] = e.old
		d.Ver++
		d.redo = append(d.redo, e)
		off = e.off
		n--
	}
	d.undo = d.undo[:n]
	return off, true
}

// Redo repeats the step that Undo took back.
func (d *HexDoc) Redo() (off int, ok bool) {
	n := len(d.redo)
	if n == 0 {
		return 0, false
	}
	g := d.redo[n-1].group
	for n > 0 && d.redo[n-1].group == g {
		e := d.redo[n-1]
		d.data[e.off] = e.new
		d.Ver++
		d.undo = append(d.undo, e)
		off = e.off
		n--
	}
	d.redo = d.redo[:n]
	return off, true
}

// Find looks for pattern from offset from on and returns its offset, or -1.
func (d *HexDoc) Find(pattern []byte, from int) int {
	if len(pattern) == 0 || from < 0 || from > len(d.data) {
		return -1
	}
	i := bytes.Index(d.data[from:], pattern)
	if i < 0 {
		return -1
	}
	return from + i
}

// Save writes the document to its file with write, which should replace the
// file atomically, and marks it as saved.
func (d *HexDoc) Save(write func(path string, data []byte) error) error {
	if d.Capped {
		return ErrHexReadOnly
	}
	if d.Path == "" {
		return errors.New("no file name")
	}
	if err := write(d.Path, d.data); err != nil {
		return err
	}
	d.clean = len(d.undo)
	return nil
}

// MarkSaved says the bytes are on disk (after a Save As by the caller).
func (d *HexDoc) MarkSaved() { d.clean = len(d.undo) }

// Row formats the row of 16 bytes at off as the hex editor shows it: the
// address column (C64 address for a PRG, else the file offset), the bytes in
// hex and the PETSCII-ish text column. Short rows are padded.
func (d *HexDoc) Row(off int) string {
	if off < 0 || off >= len(d.data) {
		return ""
	}
	var b strings.Builder
	if a, ok := d.AddrOf(off); ok {
		b.WriteString(hexDigits(a, 4, "$"))
	} else {
		b.WriteString(fmt.Sprintf("%06X", off))
	}
	b.WriteString("  ")
	end := min(off+16, len(d.data))
	for i := off; i < off+16; i++ {
		if i < end {
			b.WriteString(hexDigits(int(d.data[i]), 2, ""))
		} else {
			b.WriteString("  ")
		}
		b.WriteByte(' ')
		if i == off+7 {
			b.WriteByte(' ')
		}
	}
	b.WriteByte(' ')
	for i := off; i < end; i++ {
		c := d.data[i]
		if c >= 0x20 && c < 0x7F {
			b.WriteByte(c)
		} else {
			b.WriteByte('.')
		}
	}
	return b.String()
}
