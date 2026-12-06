package debuginfo

import "bytes"

// DASM listing and symbol files.
//
// The formats are those of DASM 2.20 (github.com/dasm-assembler/dasm,
// src/main.c): outlistfile writes each listing line, sftos formats an
// address with its flags and tabit turns runs of blanks into tabs at 8
// column stops. A listing line is
//
//	"%7ld %c" line number, 'U' in a BSS segment else ' '
//	"%04lx "  the program counter of the line
//	"???? " or 5 blanks (the value is not known yet)
//	"str " or 4 blanks, "eqm " or 4 blanks
//	"(" or " ", "R" or " ", "S" or " ", ")" or " "   (symbol flags)
//	"%02x " for each of the first 4 bytes, blanks for the missing ones
//	one flag column: ' ', '-' (a line of a false IF) or '*' (more than 4
//	bytes: the listing shows the first four only), then the label, the
//	mnemonic and the operand
//
// so the fields are at fixed columns once the tabs are expanded: the line
// number in 0-6, the address in 9-12, the bytes from column 31 in groups of
// three. The listing is written in the last pass only (unless -p asks for
// all). The file a line belongs to comes from the lines
//
//	------- FILE name LEVEL n PASS m   (an include is opened)
//	------- FILE name                   (back in an including file)
//
// The symbol file (-s) has the lines "--- Symbol List ..." and then, for each
// symbol, "%-24s " followed by the address and flags in the same sftos form.

// Column positions of a DASM listing line (see the format above).
const (
	dasmAddrCol  = 9
	dasmBytesCol = 31
	dasmMaxBytes = 4
	dasmWidth    = dasmBytesCol + 3*dasmMaxBytes
)

// ParseDASMListing reads the listing DASM writes with -l into the Builder:
// the bytes of each source line, by file. A line that shows more than four
// bytes ends where the next line of code starts. Lines without bytes (a
// directive, a label alone) produced nothing and are skipped.
func (b *Builder) ParseDASMListing(data []byte) {
	cur := ""
	have := false
	prev := -1    // the entry of the last line added, to close a "*" line
	open := false // the last line had more than four bytes
	skipped := eachLine(data, func(_ int, line []byte) bool {
		if name, ok := dasmFile(line); ok {
			cur, have = name, true
			return true
		}
		if !have {
			return true
		}
		ln, addr, size, more, ok := dasmLine(line)
		if !ok {
			return true
		}
		if open && prev >= 0 && addr > b.ents[prev].start && addr <= 0x10000 {
			b.ents[prev].end = addr
		}
		prev, open = -1, false
		if b.AddLine(Line{File: cur, Line: ln, Start: addr, End: min(addr+size, 0x10000)}) {
			prev, open = len(b.ents)-1, more
		}
		return true
	})
	if skipped > 0 {
		b.Warn("DASM listing: skipped overlong lines")
	}
}

// dasmFile recognizes "------- FILE name [LEVEL n PASS m]".
func dasmFile(line []byte) (string, bool) {
	if len(line) == 0 || line[0] != '-' {
		return "", false
	}
	rest, ok := bytes.CutPrefix(bytes.TrimLeft(line, "-"), []byte(" FILE "))
	if !ok {
		return "", false
	}
	rest = trimSpace(rest)
	if i := bytes.Index(rest, []byte(" LEVEL ")); i >= 0 {
		rest = trimSpace(rest[:i])
	}
	return string(rest), len(rest) > 0 && len(rest) <= maxName
}

// expandTabs returns the first dasmWidth+1 columns of a line with tabs
// replaced by blanks up to the next multiple of 8.
func expandTabs(line []byte) []byte {
	out := make([]byte, 0, dasmWidth+8)
	for _, c := range line {
		if len(out) > dasmWidth {
			break
		}
		if c == '\t' {
			out = append(out, ' ')
			for len(out)%8 != 0 {
				out = append(out, ' ')
			}
			continue
		}
		out = append(out, c)
	}
	return out
}

// dasmLine reads a listing line that has bytes: the source line number, the
// address and the number of bytes shown; more says the line has more than the
// four shown.
func dasmLine(line []byte) (ln int, addr, size uint32, more, ok bool) {
	l := expandTabs(line)
	if len(l) < dasmBytesCol+2 || l[7] != ' ' {
		return
	}
	n, good := parseDec(trimSpace(l[:7]))
	if !good || n < 1 {
		return
	}
	a, good := parseHex(l[dasmAddrCol : dasmAddrCol+4])
	if !good || l[dasmAddrCol+4] != ' ' {
		return
	}
	for k := 0; k < dasmMaxBytes; k++ {
		at := dasmBytesCol + 3*k
		if at+1 >= len(l) || hexVal(l[at]) < 0 || hexVal(l[at+1]) < 0 {
			break
		}
		// The byte is followed by a blank, or by the flag column of the last.
		if at+2 < len(l) && l[at+2] != ' ' && !(k == dasmMaxBytes-1 && (l[at+2] == '*' || l[at+2] == '-')) {
			break
		}
		size++
		if k == dasmMaxBytes-1 && at+2 < len(l) && l[at+2] == '*' {
			more = true
		}
	}
	if size == 0 {
		return
	}
	return n, a, size, more, true
}

// ParseDASMSymbols reads the symbol file DASM writes with -s: one symbol per
// line, the name and then its value in hex (see the format above), such as
//
//	start                    1000
//	border                   d020 (R )
//
// Macros and strings, values over $FFFF and lines of any other shape are
// skipped.
func (b *Builder) ParseDASMSymbols(data []byte) {
	skipped := eachLine(data, func(_ int, line []byte) bool {
		name, rest := nextField(line)
		val, flags := nextField(rest)
		if len(name) == 0 || len(name) > maxName || len(val) == 0 || len(val) > 5 {
			return true
		}
		if name[0] == '-' || bytes.Contains(flags, []byte("eqm")) || bytes.Contains(flags, []byte("str")) {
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
