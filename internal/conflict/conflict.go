// Package conflict finds git merge conflict blocks in a text and resolves
// them: <<<<<<< ours, an optional ||||||| base part (diff3 style), =======
// and >>>>>>> theirs. The scan is one pass over the text.
package conflict

import "bytes"

// Choice says which side a resolution keeps.
type Choice uint8

const (
	Current  Choice = iota // the side above =======  (ours, HEAD)
	Incoming               // the side below =======  (theirs)
	Both                   // current, then incoming
)

// MaxBlocks bounds the blocks found in one text.
const MaxBlocks = 10000

// Block is one conflict. All fields are 0-based line numbers: Start is the
// <<<<<<< line, Base the ||||||| line or -1, Mid the ======= line and End
// the >>>>>>> line.
type Block struct {
	Start, Base, Mid, End int
}

const markLen = 7

// kind of the marker at the start of line, 0 for none. A marker is seven
// equal characters at the start of the line, followed by the end of the line
// or a space (git also writes a label after it).
func marker(line []byte) byte {
	if len(line) < markLen {
		return 0
	}
	c := line[0]
	if c != '<' && c != '|' && c != '=' && c != '>' {
		return 0
	}
	for i := 1; i < markLen; i++ {
		if line[i] != c {
			return 0
		}
	}
	if len(line) > markLen && line[markLen] != ' ' && line[markLen] != '\t' && line[markLen] != '\r' {
		return 0
	}
	return c
}

// Scan lists the complete conflict blocks of src in order. Blocks that are
// not closed, and stray markers, are skipped.
func Scan(src []byte) []Block {
	var out []Block
	cur := Block{Start: -1, Base: -1, Mid: -1}
	ln := 0
	for pos := 0; pos <= len(src); ln++ {
		end := bytes.IndexByte(src[pos:], '\n')
		var line []byte
		if end < 0 {
			line, end = src[pos:], len(src)-pos
		} else {
			line = src[pos : pos+end]
		}
		switch marker(line) {
		case '<':
			cur = Block{Start: ln, Base: -1, Mid: -1}
		case '|':
			if cur.Start >= 0 && cur.Mid < 0 && cur.Base < 0 {
				cur.Base = ln
			}
		case '=':
			if cur.Start >= 0 && cur.Mid < 0 {
				cur.Mid = ln
			}
		case '>':
			if cur.Start >= 0 && cur.Mid >= 0 {
				cur.End = ln
				if len(out) < MaxBlocks {
					out = append(out, cur)
				}
			}
			cur = Block{Start: -1, Base: -1, Mid: -1}
		}
		pos += end + 1
	}
	return out
}

// Resolve returns src with block b replaced by the chosen side. The block
// must come from Scan of the same text; a block that does not fit returns
// src and false. Line ends are kept as they are.
func Resolve(src []byte, b Block, c Choice) ([]byte, bool) {
	if b.Start < 0 || b.Mid <= b.Start || b.End <= b.Mid {
		return src, false
	}
	startOf := func(line int) int {
		pos := 0
		for i := 0; i < line; i++ {
			n := bytes.IndexByte(src[pos:], '\n')
			if n < 0 {
				return -1
			}
			pos += n + 1
		}
		return pos
	}
	s := startOf(b.Start)
	if s < 0 {
		return src, false
	}
	// walk the block once, line by line
	pos := s
	var cur, inc []byte
	var blockEnd int
	for ln := b.Start; ln <= b.End; ln++ {
		if pos > len(src) {
			return src, false
		}
		n := bytes.IndexByte(src[pos:], '\n')
		next := len(src)
		if n >= 0 {
			next = pos + n + 1
		}
		text := src[pos:next]
		switch {
		case ln == b.Start || ln == b.Base || ln == b.Mid || ln == b.End:
		case b.Base >= 0 && ln > b.Base && ln < b.Mid:
			// the base side is dropped
		case ln < b.Mid:
			cur = append(cur, text...)
		default:
			inc = append(inc, text...)
		}
		pos = next
		blockEnd = next
	}
	var keep []byte
	switch c {
	case Current:
		keep = cur
	case Incoming:
		keep = inc
	default:
		keep = append(append([]byte{}, cur...), inc...)
	}
	out := make([]byte, 0, len(src)-(blockEnd-s)+len(keep))
	out = append(out, src[:s]...)
	out = append(out, keep...)
	out = append(out, src[blockEnd:]...)
	return out, true
}
