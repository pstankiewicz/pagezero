package vim

import (
	"unicode/utf8"

	"pagezero/internal/editor/buffer"
)

// text reads the buffer for the engine. It keeps a small window of bytes
// around the last access instead of a copy of the whole text, so a command
// costs what it reads, not the size of the file: a :g, a macro or a "."
// with a count over a big file stays linear. It always shows the current
// text (it follows every change). Searches, which read everything anyway,
// get the whole text from Bytes.
type text struct {
	b      *buffer.Buffer
	ok     bool
	ver    uint64
	n      int
	lo     int
	win    []byte
	full   []byte
	fullOK bool
}

// textWindow is the number of bytes read from the buffer at a time.
const textWindow = 4096

func (t *text) sync() {
	if v := t.b.Version(); !t.ok || v != t.ver {
		t.ok, t.ver, t.n = true, v, t.b.Len()
		t.win, t.lo, t.fullOK = t.win[:0], 0, false
	}
}

// Len returns the length of the text.
func (t *text) Len() int {
	t.sync()
	return t.n
}

// At returns the byte at i, 0 outside the text.
func (t *text) At(i int) byte {
	t.sync()
	if j := i - t.lo; j >= 0 && j < len(t.win) {
		return t.win[j]
	}
	if i < 0 || i >= t.n {
		return 0
	}
	if t.fullOK {
		return t.full[i]
	}
	lo := max(i-textWindow/2, 0)
	hi := min(lo+textWindow, t.n)
	t.win = t.b.Slice(lo, hi, t.win[:0])
	t.lo = lo
	return t.win[i-lo]
}

// Slice returns a copy of the bytes in [s, e).
func (t *text) Slice(s, e int) []byte {
	t.sync()
	s, e = min(max(s, 0), t.n), min(max(e, 0), t.n)
	if s >= e {
		return []byte{}
	}
	if t.fullOK {
		return append([]byte(nil), t.full[s:e]...)
	}
	if s >= t.lo && e <= t.lo+len(t.win) {
		return append([]byte(nil), t.win[s-t.lo:e-t.lo]...)
	}
	return t.b.Slice(s, e, make([]byte, 0, e-s))
}

// Bytes returns the whole text (for searches); the caller must not keep
// or change it.
func (t *text) Bytes() []byte {
	t.sync()
	if !t.fullOK {
		t.full = t.b.Slice(0, t.n, t.full[:0])
		t.fullOK = true
	}
	return t.full
}

// Rune decodes the character at i.
func (t *text) Rune(i int) (rune, int) {
	c := t.At(i)
	if c < utf8.RuneSelf {
		if i >= t.n {
			return utf8.RuneError, 0
		}
		return rune(c), 1
	}
	var buf [utf8.UTFMax]byte
	n := 0
	for ; n < utf8.UTFMax && i+n < t.n; n++ {
		buf[n] = t.At(i + n)
	}
	return utf8.DecodeRune(buf[:n])
}

// RuneBefore decodes the character that ends at i.
func (t *text) RuneBefore(i int) (rune, int) {
	if i <= 0 {
		return utf8.RuneError, 0
	}
	c := t.At(i - 1)
	if c < utf8.RuneSelf {
		return rune(c), 1
	}
	var buf [utf8.UTFMax]byte
	s := max(i-utf8.UTFMax, 0)
	n := 0
	for p := s; p < i; p++ {
		buf[n] = t.At(p)
		n++
	}
	return utf8.DecodeLastRune(buf[:n])
}

// IndexByte returns the first c at or after from (before to), or -1.
func (t *text) IndexByte(from, to int, c byte) int {
	to = min(to, t.Len())
	for i := max(from, 0); i < to; i++ {
		if t.At(i) == c {
			return i
		}
	}
	return -1
}
