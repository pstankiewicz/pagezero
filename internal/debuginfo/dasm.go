package debuginfo

import "bytes"

// ParseDASMListing reads the listing DASM writes with -l. The file names come
// from the section lines
//
//	------- FILE main.asm LEVEL 1 PASS 2
//
// and the code from lines made of the source line number, the address, the
// bytes and the source text
//
//	4  1000 a9 00        start     lda #0
//	5  1002 8d 20 d0               sta $d020
//
// Fields are separated by blanks or tabs. A line with no bytes (a directive,
// a label alone) produced nothing and is skipped, as is a line whose address
// is not four hex digits. At most eight bytes are read from a line (DASM
// continues a longer one on the next line, which has no line number and is
// added to the previous line).
//
// The format follows the DASM 2.20 documentation; it has been tested on
// listings written to that description, not on a DASM binary.
func (b *Builder) ParseDASMListing(data []byte) {
	cur := ""
	have := false
	prev := -1
	skipped := eachLine(data, func(_ int, line []byte) bool {
		if name, ok := dasmFile(line); ok {
			cur, have, prev = name, true, -1
			return true
		}
		if !have {
			return true
		}
		ln, addr, size, ok := dasmLine(line)
		if !ok {
			return true
		}
		if ln == 0 { // more bytes of the previous line
			if prev >= 0 && b.ents[prev].end == addr {
				b.ents[prev].end = min(addr+size, 0x10000)
			}
			return true
		}
		prev = -1
		if b.AddLine(Line{File: cur, Line: ln, Start: addr, End: min(addr+size, 0x10000)}) {
			prev = len(b.ents) - 1
		}
		return true
	})
	if skipped > 0 {
		b.Warn("DASM listing: skipped overlong lines")
	}
}

// dasmFile recognizes "------- FILE name LEVEL n PASS m".
func dasmFile(line []byte) (string, bool) {
	rest, ok := bytes.CutPrefix(bytes.TrimLeft(line, "-"), []byte(" FILE "))
	if !ok || len(line) == 0 || line[0] != '-' {
		return "", false
	}
	rest = trimSpace(rest)
	if i := bytes.Index(rest, []byte(" LEVEL ")); i >= 0 {
		rest = trimSpace(rest[:i])
	}
	return string(rest), len(rest) > 0 && len(rest) <= maxName
}

// dasmLine parses a listing line with bytes: the line number (0 for a
// continuation), the address and the number of bytes.
func dasmLine(line []byte) (ln int, addr, size uint32, ok bool) {
	f, rest := nextField(line)
	if len(f) == 0 {
		return
	}
	if n, isDec := parseDec(f); isDec && dasmHasAddr(rest) {
		ln = n
		f, rest = nextField(rest)
	}
	if len(f) != 4 {
		return
	}
	a, good := parseHex(f)
	if !good {
		return
	}
	addr = a
	for size < 8 {
		var t []byte
		t, rest = nextField(rest)
		if len(t) != 2 || hexVal(t[0]) < 0 || hexVal(t[1]) < 0 {
			break
		}
		size++
	}
	if size == 0 {
		return
	}
	return ln, addr, size, true
}

// dasmHasAddr says the text starts with a four digit hex field.
func dasmHasAddr(rest []byte) bool {
	f, _ := nextField(rest)
	if len(f) != 4 {
		return false
	}
	_, ok := parseHex(f)
	return ok
}

// ParseDASMSymbols reads the symbol file DASM writes with -s: one symbol per
// line, the name and its value in hex, such as
//
//	start                    1000
//	border                   d020 (R )
//
// Values over $FFFF and lines of any other shape are skipped.
func (b *Builder) ParseDASMSymbols(data []byte) {
	skipped := eachLine(data, func(_ int, line []byte) bool {
		name, rest := nextField(line)
		val, _ := nextField(rest)
		if len(name) == 0 || len(name) > maxName || len(val) == 0 || len(val) > 5 {
			return true
		}
		if name[0] == '-' || name[0] == '#' || name[0] == ';' {
			return true
		}
		v, ok := parseHex(val)
		if !ok || v > 0xFFFF {
			return true
		}
		b.AddSymbol(Symbol{Name: string(name), Addr: uint16(v)})
		return true
	})
	if skipped > 0 {
		b.Warn("DASM symbols: skipped overlong lines")
	}
}
