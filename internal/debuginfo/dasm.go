package debuginfo

import "bytes"

// DASM listing layout (columns after tab expansion, tabs every 8):
//
//	cols 0-5   line number, then the address as four hex digits
//	col 31..   up to four bytes as "xx xx xx xx", then "*" when more follow
//	col 42..   label, mnemonic or directive and operand
const (
	dasmBytesCol = 31
	dasmSrcCol   = 42
	dasmMaxCols  = 96
)

// ParseDasmListing reads the listing DASM writes with -l. The file names
// come from the lines
//
//	------- FILE main.asm LEVEL 1 PASS 2
//
// and the code from lines like
//
//	3  1000   bd 10 20    loop   lda $2010,x
//	8  100c   01 02 03 04*        .byte.b 1,2,3,4,5
//
// DASM lists at most four bytes per line and marks a longer line with "*";
// the end of such a line is taken from the address of the next listed line.
// Data directives are marked in Loc.Data.
func (b *Builder) ParseDasmListing(data []byte) {
	cur := ""
	have := false
	pend := -1 // index in b.ents of a line whose bytes were cut off
	skipped := eachLine(data, func(_ int, line []byte) bool {
		if name, ok := dasmFile(line); ok {
			cur, have, pend = name, true, -1
			return true
		}
		if !have {
			return true
		}
		ln, addr, ok := dasmHead(line)
		if !ok {
			return true
		}
		if pend >= 0 {
			if e := &b.ents[pend]; addr > e.start && addr <= 0x10000 {
				e.end = addr
			}
			pend = -1
		}
		cols := expandTabs(line, dasmMaxCols)
		size, cut := dasmBytes(cols)
		if size == 0 || ln < 1 {
			return true
		}
		if b.AddLine(Line{File: cur, Line: ln, Start: addr, End: addr + size, Data: dasmIsData(cols)}) && cut {
			pend = len(b.ents) - 1
		}
		return true
	})
	if skipped > 0 {
		b.Warn("DASM listing: skipped overlong lines")
	}
}

// ParseDasmSymbols reads the symbol file DASM writes with -s:
//
//	loop                     1000              (R )
func (b *Builder) ParseDasmSymbols(data []byte) {
	skipped := eachLine(data, func(_ int, line []byte) bool {
		line = trimSpace(line)
		if len(line) == 0 || line[0] == '-' {
			return true
		}
		name, rest, _ := bytes.Cut(line, []byte(" "))
		rest = trimSpace(rest)
		f, _, _ := bytes.Cut(rest, []byte(" "))
		if len(f) == 0 || len(f) > 4 {
			return true
		}
		a, ok := parseHex(f)
		if !ok || a > 0xFFFF {
			return true
		}
		b.AddSymbol(Symbol{Name: string(name), Addr: uint16(a)})
		return true
	})
	if skipped > 0 {
		b.Warn("DASM symbols: skipped overlong lines")
	}
}

// dasmFile recognizes the header that names the file the following lines
// are from.
func dasmFile(line []byte) (string, bool) {
	rest, ok := bytes.CutPrefix(line, []byte("------- FILE "))
	if !ok {
		return "", false
	}
	if i := bytes.Index(rest, []byte(" LEVEL ")); i >= 0 {
		rest = rest[:i]
	}
	rest = trimSpace(rest)
	return string(rest), len(rest) > 0
}

// dasmHead reads the line number and address that start a listing line.
func dasmHead(line []byte) (ln int, addr uint32, ok bool) {
	i := 0
	for i < len(line) && isSpace(line[i]) {
		i++
	}
	j := i
	for j < len(line) && isDigit(line[j]) {
		j++
	}
	n, good := parseDec(line[i:j])
	if !good {
		return
	}
	for j < len(line) && isSpace(line[j]) {
		j++
	}
	k := j
	for k < len(line) && hexVal(line[k]) >= 0 {
		k++
	}
	if k-j != 4 || (k < len(line) && !isSpace(line[k])) {
		return
	}
	a, good := parseHex(line[j:k])
	if !good {
		return
	}
	return n, a, true
}

// expandTabs returns the first max columns of line with tabs expanded to
// multiples of 8.
func expandTabs(line []byte, max int) []byte {
	out := make([]byte, 0, max)
	for _, c := range line {
		if len(out) >= max {
			break
		}
		if c == '\t' {
			for n := 8 - len(out)%8; n > 0 && len(out) < max; n-- {
				out = append(out, ' ')
			}
			continue
		}
		out = append(out, c)
	}
	return out
}

// dasmBytes counts the listed bytes; cut reports a "*" after them.
func dasmBytes(cols []byte) (n uint32, cut bool) {
	i := dasmBytesCol
	for k := 0; k < 4; k++ {
		if i+1 >= len(cols) || hexVal(cols[i]) < 0 || hexVal(cols[i+1]) < 0 {
			break
		}
		if i+2 < len(cols) && cols[i+2] != ' ' && cols[i+2] != '*' {
			break
		}
		n++
		i += 3
	}
	return n, n == 4 && i-1 < len(cols) && cols[i-1] == '*'
}

// dasmIsData reports whether the source part of a listing line is a data
// directive.
func dasmIsData(cols []byte) bool {
	if len(cols) <= dasmSrcCol {
		return false
	}
	toks := bytes.Fields(cols[dasmSrcCol:])
	for i := 0; i < len(toks) && i < 2; i++ {
		t := bytes.ToLower(toks[i])
		t = bytes.TrimPrefix(t, []byte("."))
		if k := bytes.IndexByte(t, '.'); k >= 0 {
			t = t[:k]
		}
		switch string(t) {
		case "byte", "word", "long", "dc", "ds", "hex", "dv", "fill", "res":
			return true
		}
	}
	return false
}
