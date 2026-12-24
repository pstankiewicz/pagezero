// Package buffer is the text buffer of the PageZero editor: a piece table
// with line lookup, undo/redo and line-ending handling.
//
// The buffer holds bytes, not runes: C64 sources may contain bytes that are
// not valid UTF-8, and they must survive a load/save round trip unchanged.
// Line endings are normalised to LF on load and written back in the file's
// own style on save.
//
// Offsets are byte offsets into the LF-normalised text. Lines are numbered
// from 0. A Buffer is not safe for concurrent use.
package buffer

import (
	"bytes"
	"errors"
	"io"
	"sort"
	"strings"
	"time"
)

// source identifies the backing array of a piece.
type source uint8

const (
	original source = iota // the loaded file, never modified
	added                  // append-only store of inserted text
)

// piece is a run of bytes in one of the two backing arrays.
type piece struct {
	src   source
	start int // offset in the backing array
	len   int
	nl    int // newlines in the run
}

// Buffer is a piece table.
type Buffer struct {
	orig, add     []byte
	origNL, addNL []int // sorted offsets of '\n' in orig and add
	pieces        []piece
	size, lines   int // total bytes, total newlines

	eol     EOL
	mixed   bool
	version uint64

	undo, redo []group
	onEdit     func(Edit)
	listeners  []listener
	restored   []Sel // selections of the group the last Undo or Redo applied
	clean      int   // len(undo) at the last save; -1 when unreachable
	undoBytes  int   // bytes held by the undo steps, text and overhead
	trimmed    bool  // history steps were dropped (reported once)
	dropped    int   // undo steps dropped for size since the buffer was made (never reset)
	onTrim     func()
	batch      int // depth of Batch calls
	batchOpen  bool
	now        func() time.Time
	readOnly   bool
	stashing   bool    // the edit listeners are running: Stash takes stashes
	stashes    []Stash // what they stashed
}

// EOL is a line-ending style.
type EOL uint8

const (
	LF   EOL = iota // "\n"
	CRLF            // "\r\n"
	CR              // "\r" (classic Mac; rare, but must round-trip)
)

func (e EOL) String() string {
	switch e {
	case CRLF:
		return "CRLF"
	case CR:
		return "CR"
	}
	return "LF"
}

func (e EOL) bytes() []byte {
	switch e {
	case CRLF:
		return []byte("\r\n")
	case CR:
		return []byte("\r")
	}
	return []byte("\n")
}

// New returns a buffer holding data. Line endings are normalised to LF;
// the dominant style is kept for Save (LF on a tie or without newlines).
// New takes ownership of data.
func New(data []byte) *Buffer {
	norm, eol, mixed := normalize(data)
	b := &Buffer{orig: norm, eol: eol, mixed: mixed, now: time.Now}
	b.origNL = newlines(norm, 0, nil)
	if len(norm) > 0 {
		b.pieces = []piece{{src: original, start: 0, len: len(norm), nl: len(b.origNL)}}
	}
	b.size = len(norm)
	b.lines = len(b.origNL)
	return b
}

// normalize converts CRLF and lone CR to LF and reports the dominant
// line ending and whether the input mixed styles.
func normalize(data []byte) (out []byte, eol EOL, mixed bool) {
	var nLF, nCRLF, nCR int
	if bytes.IndexByte(data, '\r') < 0 {
		return data, LF, false
	}
	out = make([]byte, 0, len(data))
	for i := 0; i < len(data); i++ {
		c := data[i]
		switch {
		case c == '\r' && i+1 < len(data) && data[i+1] == '\n':
			nCRLF++
			i++
			out = append(out, '\n')
		case c == '\r':
			nCR++
			out = append(out, '\n')
		case c == '\n':
			nLF++
			out = append(out, '\n')
		default:
			out = append(out, c)
		}
	}
	kinds := 0
	for _, n := range []int{nLF, nCRLF, nCR} {
		if n > 0 {
			kinds++
		}
	}
	switch {
	case nCRLF > nLF && nCRLF >= nCR:
		eol = CRLF
	case nCR > nLF && nCR > nCRLF:
		eol = CR
	default:
		eol = LF
	}
	return out, eol, kinds > 1
}

// newlines appends the offsets (plus base) of every '\n' in p to dst.
func newlines(p []byte, base int, dst []int) []int {
	for i := 0; ; {
		j := bytes.IndexByte(p[i:], '\n')
		if j < 0 {
			return dst
		}
		dst = append(dst, base+i+j)
		i += j + 1
	}
}

// Len returns the length in bytes.
func (b *Buffer) Len() int { return b.size }

// Lines returns the number of lines (newlines + 1).
func (b *Buffer) Lines() int { return b.lines + 1 }

// EOL returns the line-ending style used by Save.
func (b *Buffer) EOL() EOL { return b.eol }

// SetEOL changes the line-ending style used by Save. It marks the buffer
// as modified.
func (b *Buffer) SetEOL(e EOL) {
	if e != b.eol {
		b.eol = e
		b.mixed = false
		b.clean = -1
		b.version++
	}
}

// SetLineEndings takes the line-ending style and the mixed mark of a buffer
// freshly read from disk, without marking this buffer modified (the caller
// marks it saved, as the text is the disk's).
func (b *Buffer) SetLineEndings(e EOL, mixed bool) {
	b.eol, b.mixed = e, mixed
}

// Mixed reports whether the loaded file mixed line-ending styles.
func (b *Buffer) Mixed() bool { return b.mixed }

// Version changes on every modification of the text.
func (b *Buffer) Version() uint64 { return b.version }

// Modified reports whether the text differs from the last save (or load).
func (b *Buffer) Modified() bool { return b.clean != len(b.undo) }

func (b *Buffer) backing(s source) ([]byte, []int) {
	if s == original {
		return b.orig, b.origNL
	}
	return b.add, b.addNL
}

// countNL returns the newlines in [start, end) of a backing array.
func countNL(nl []int, start, end int) int {
	return sort.SearchInts(nl, end) - sort.SearchInts(nl, start)
}

// LineStart returns the offset of the first byte of line. Lines outside
// [0, Lines()) are clamped.
func (b *Buffer) LineStart(line int) int {
	if line <= 0 {
		return 0
	}
	if line > b.lines {
		line = b.lines
	}
	// Find the piece holding the line-th newline; the line starts after it.
	need, off := line, 0
	for _, p := range b.pieces {
		if p.nl < need {
			need -= p.nl
			off += p.len
			continue
		}
		_, nl := b.backing(p.src)
		i := sort.SearchInts(nl, p.start) + need - 1
		return off + nl[i] - p.start + 1
	}
	return b.size
}

// LineEnd returns the offset of the newline that ends line, or Len() for
// the last line.
func (b *Buffer) LineEnd(line int) int {
	if line < 0 {
		line = 0
	}
	if line >= b.lines {
		return b.size
	}
	return b.LineStart(line+1) - 1
}

// LineOf returns the line holding offset and the byte column in it.
func (b *Buffer) LineOf(offset int) (line, col int) {
	offset = b.clamp(offset)
	lines, off := 0, 0
	for _, p := range b.pieces {
		if off+p.len <= offset {
			lines += p.nl
			off += p.len
			continue
		}
		_, nl := b.backing(p.src)
		lines += countNL(nl, p.start, p.start+offset-off)
		break
	}
	return lines, offset - b.LineStart(lines)
}

// Line appends the bytes of line, without its newline, to dst.
func (b *Buffer) Line(line int, dst []byte) []byte {
	return b.Slice(b.LineStart(line), b.LineEnd(line), dst)
}

// Slice appends the bytes in [start, end) to dst.
func (b *Buffer) Slice(start, end int, dst []byte) []byte {
	start, end = b.clamp(start), b.clamp(end)
	if start >= end {
		return dst
	}
	off := 0
	for _, p := range b.pieces {
		ps, pe := off, off+p.len
		off = pe
		if pe <= start {
			continue
		}
		if ps >= end {
			break
		}
		data, _ := b.backing(p.src)
		lo, hi := max(start, ps)-ps, min(end, pe)-ps
		dst = append(dst, data[p.start+lo:p.start+hi]...)
	}
	return dst
}

// Bytes returns the whole LF-normalised text.
func (b *Buffer) Bytes() []byte { return b.Slice(0, b.size, make([]byte, 0, b.size)) }

// Text returns the whole LF-normalised text as a string, copying it once
// (Bytes followed by string would copy it twice).
func (b *Buffer) Text() string {
	var sb strings.Builder
	sb.Grow(b.size)
	for _, p := range b.pieces {
		data, _ := b.backing(p.src)
		sb.Write(data[p.start : p.start+p.len])
	}
	return sb.String()
}

// ByteAt returns the byte at offset, or 0 outside the text.
func (b *Buffer) ByteAt(offset int) byte {
	if offset < 0 || offset >= b.size {
		return 0
	}
	off := 0
	for _, p := range b.pieces {
		if offset < off+p.len {
			data, _ := b.backing(p.src)
			return data[p.start+offset-off]
		}
		off += p.len
	}
	return 0
}

func (b *Buffer) clamp(o int) int { return min(max(o, 0), b.size) }

// Edit describes a change to the text in terms of lines, for things that
// are tied to lines (breakpoints, marks) and must move with them. The text
// of the lines in [Line, Line+Removed] was replaced by text that spans
// Inserted new lines: line numbers after Line+Removed move by
// Inserted-Removed, lines Line+1..Line+Removed are gone, and Line itself
// stays (joined with what followed).
type Edit struct {
	Line      int  // 0-based line the change starts on
	Col       int  // byte column on that line
	Removed   int  // newlines in the removed text
	Inserted  int  // newlines in the inserted text
	LineStart bool // the change starts at the beginning of a line that it does not empty

	// WholeLines says the change removed whole lines: it starts at the
	// beginning of a line, the removed text ends with a line break and the
	// inserted text is empty or ends with one too. The Removed lines from
	// Line on are the ones taken out (or rewritten); the line after them is
	// untouched and only moves. LineStart and WholeLines never both hold.
	WholeLines bool

	// Moved says the change only moved lines (see [Buffer.MoveLines]): the
	// MoveN lines that began at line MoveFrom now begin at line MoveTo, and
	// the lines they went past moved the other way. Line, Removed and
	// Inserted describe the rewritten lines for listeners that do not look at
	// Moved. [Edit.MovedLine] maps a line.
	Moved                   bool
	MoveFrom, MoveN, MoveTo int

	// Start, Deleted and Added describe the change in bytes: the Deleted
	// bytes at offset Start were replaced by Added bytes. Other views of
	// the buffer use them to keep their carets in place.
	Start, Deleted, Added int
}

// SetOnEdit registers f to be called after every change of the text that
// adds or removes a line break: typing, deleting, undo and redo. It runs on
// the caller's goroutine, before the edit call returns. A nil f removes it.
// There is one such slot; AddOnEdit and AddOnChange are for further
// listeners that must not displace it.
func (b *Buffer) SetOnEdit(f func(Edit)) { b.onEdit = f }

type listener struct {
	id  int
	f   func(Edit)
	all bool
}

// AddOnEdit registers an additional listener with the semantics of
// SetOnEdit and returns the function that removes it.
func (b *Buffer) AddOnEdit(f func(Edit)) (remove func()) { return b.addListener(f, false) }

// AddOnChange registers a listener for every change of the text, also those
// inside one line (then Removed and Inserted are 0). It returns the function
// that removes it.
func (b *Buffer) AddOnChange(f func(Edit)) (remove func()) { return b.addListener(f, true) }

func (b *Buffer) addListener(f func(Edit), all bool) func() {
	id := 1
	for _, l := range b.listeners {
		id = max(id, l.id+1)
	}
	b.listeners = append(b.listeners[:len(b.listeners):len(b.listeners)], listener{id, f, all})
	return func() {
		var keep []listener
		for _, l := range b.listeners {
			if l.id != id {
				keep = append(keep, l)
			}
		}
		b.listeners = keep
	}
}

// replace replaces [start, end) with text without touching undo history. mv
// is the line move it makes, if any. It returns what the listeners stashed.
func (b *Buffer) replace(start, end int, text []byte, mv lineMove) []Stash {
	var ed Edit
	notify := (b.onEdit != nil || len(b.listeners) > 0) && (end > start || len(text) > 0)
	if notify {
		ed.Line, ed.Col = b.LineOf(start)
		removed := b.Slice(start, end, nil)
		ed.Removed = bytes.Count(removed, []byte{'\n'})
		ed.Inserted = bytes.Count(text, []byte{'\n'})
		ed.Start, ed.Deleted, ed.Added = start, end-start, len(text)
		// Pushing a line down: text ending in a newline typed at the start of
		// a line, with the line's own text after it.
		ed.LineStart = ed.Col == 0 && end == start && ed.Inserted > 0 && text[len(text)-1] == '\n'
		// Taking whole lines out (Vim dd, a selected full line and Delete):
		// the line after them keeps its identity.
		ed.WholeLines = ed.Col == 0 && ed.Removed > 0 && removed[len(removed)-1] == '\n' &&
			(len(text) == 0 || text[len(text)-1] == '\n')
		if mv.n > 0 {
			ed.Moved, ed.MoveFrom, ed.MoveN, ed.MoveTo = true, mv.from, mv.n, mv.to
		}
	}
	b.remove(start, end)
	b.insert(start, text)
	b.version++
	if len(b.pieces) > maxPieces || len(b.add) > 2*b.size+addSlack {
		b.compact()
	}
	if !notify {
		return nil
	}
	b.stashing, b.stashes = true, nil
	lines := ed.Removed > 0 || ed.Inserted > 0
	if lines && b.onEdit != nil {
		b.onEdit(ed)
	}
	for _, l := range b.listeners {
		if lines || l.all {
			l.f(ed)
		}
	}
	b.stashing = false
	return b.takeStashes()
}

func (b *Buffer) remove(start, end int) {
	if start >= end {
		return
	}
	out := b.pieces[:0:0]
	off := 0
	for _, p := range b.pieces {
		ps, pe := off, off+p.len
		off = pe
		if pe <= start || ps >= end {
			out = append(out, p)
			continue
		}
		_, nl := b.backing(p.src)
		if ps < start { // keep the head
			h := piece{src: p.src, start: p.start, len: start - ps}
			h.nl = countNL(nl, h.start, h.start+h.len)
			out = append(out, h)
		}
		if pe > end { // keep the tail
			t := piece{src: p.src, start: p.start + end - ps, len: pe - end}
			t.nl = countNL(nl, t.start, t.start+t.len)
			out = append(out, t)
		}
	}
	b.pieces = out
	b.recount()
}

func (b *Buffer) insert(at int, text []byte) {
	if len(text) == 0 {
		return
	}
	base := len(b.add)
	b.add = append(b.add, text...)
	b.addNL = newlines(text, base, b.addNL)
	np := piece{src: added, start: base, len: len(text), nl: countNL(b.addNL, base, base+len(text))}

	off := 0
	for i, p := range b.pieces {
		ps, pe := off, off+p.len
		off = pe
		switch {
		case at == pe && p.src == added && p.start+p.len == base:
			// Typing at the end of the last insert: grow the piece.
			b.pieces[i].len += np.len
			b.pieces[i].nl += np.nl
			b.recount()
			return
		case at == ps:
			b.pieces = append(b.pieces[:i], append([]piece{np}, b.pieces[i:]...)...)
			b.recount()
			return
		case at > ps && at < pe:
			_, nl := b.backing(p.src)
			h := piece{src: p.src, start: p.start, len: at - ps}
			h.nl = countNL(nl, h.start, h.start+h.len)
			t := piece{src: p.src, start: p.start + h.len, len: p.len - h.len}
			t.nl = p.nl - h.nl
			b.pieces = append(b.pieces[:i], append([]piece{h, np, t}, b.pieces[i+1:]...)...)
			b.recount()
			return
		}
	}
	b.pieces = append(b.pieces, np)
	b.recount()
}

// maxPieces is the piece count above which the table is rebuilt as one piece.
// Lookups walk the pieces, so a long editing session (or typing at many
// carets at once, which adds pieces at every caret) must not let them pile up.
var maxPieces = 2048

// addSlack is how much more than twice the text the add array may hold before
// the text is compacted. Undo and Redo append the text they bring back, so
// without it a big paste undone and redone would pile up in the array.
var addSlack = 1 << 20

// compact rewrites the text as a single piece of the original array. Undo
// records hold text and offsets, not pieces, so history is unaffected.
func (b *Buffer) compact() {
	data := b.Slice(0, b.size, make([]byte, 0, b.size))
	b.orig, b.add = data, nil
	b.origNL = newlines(data, 0, nil)
	b.addNL = nil
	b.pieces = b.pieces[:0]
	if len(data) > 0 {
		b.pieces = append(b.pieces, piece{src: original, start: 0, len: len(data), nl: len(b.origNL)})
	}
	b.recount()
}

func (b *Buffer) recount() {
	b.size, b.lines = 0, 0
	for _, p := range b.pieces {
		b.size += p.len
		b.lines += p.nl
	}
}

// Save writes the text with the buffer's line-ending style and marks the
// buffer as unmodified.
func (b *Buffer) Save(w io.Writer) error {
	if err := b.Encode(w); err != nil {
		return err
	}
	b.MarkSaved()
	return nil
}

// MarkSaved marks the current text as the saved state.
func (b *Buffer) MarkSaved() { b.clean = len(b.undo) }

// Encode writes the text with the buffer's line-ending style.
func (b *Buffer) Encode(w io.Writer) error {
	eol := b.eol.bytes()
	for _, p := range b.pieces {
		data, _ := b.backing(p.src)
		run := data[p.start : p.start+p.len]
		if b.eol == LF {
			if _, err := w.Write(run); err != nil {
				return err
			}
			continue
		}
		for len(run) > 0 {
			i := bytes.IndexByte(run, '\n')
			if i < 0 {
				if _, err := w.Write(run); err != nil {
					return err
				}
				break
			}
			if _, err := w.Write(run[:i]); err != nil {
				return err
			}
			if _, err := w.Write(eol); err != nil {
				return err
			}
			run = run[i+1:]
		}
	}
	return nil
}

// ErrRange is returned for an edit outside the text.
var ErrRange = errors.New("buffer: range out of bounds")

// ErrReadOnly is returned for an edit of a read-only buffer.
var ErrReadOnly = errors.New("buffer: read-only")

// SetReadOnly makes the buffer refuse edits, Undo and Redo (a view of a file
// at a git revision, for example).
func (b *Buffer) SetReadOnly(on bool) { b.readOnly = on }

// ReadOnly reports whether the buffer refuses edits.
func (b *Buffer) ReadOnly() bool { return b.readOnly }
