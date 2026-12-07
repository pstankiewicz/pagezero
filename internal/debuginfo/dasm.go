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
// The loader is checked against DASM 2.20.18 built from source (real_dasm_test.go).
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
	dasmSrcCol   = dasmBytesCol + 3*dasmMaxBytes + 1 // after the flag column
	dasmWidth    = 96                                // columns looked at: the fields and the start of the source
)

// ParseDASMListing reads the listing DASM writes with -l into the Builder:
// the bytes of each source line, by file. A line that shows more than four
// bytes ends where the next line of code starts. Lines without bytes (a
// directive, a label alone) produced nothing and are skipped.
//
// A macro call is listed with the line number 0 and the lines of the macro
// body after it, numbered 1, 2, 3 ... within the macro (DASM opens the macro
// as an include of its own). The code of the body is given to the line of the
// call, which is the line after the last numbered line of the file. Macros
// may nest; the numbers of each level count up on their own.
func (b *Builder) ParseDASMListing(data []byte) {
	type frame struct{ call, next int }
	var (
		cur   string
		have  bool
		prev  = -1 // the entry of the last line added, to close a "*" line
		open  bool // the last line had more than four bytes
		last  = map[string]int{}
		stack []frame
	)
	skipped := eachLine(data, func(_ int, line []byte) bool {
		if name, ok := dasmFile(line); ok {
			cur, have = name, true
			return true
		}
		if !have {
			return true
		}
		ln, addr, size, more, data, ok := dasmLine(line)
		if !ok {
			return true
		}
		// Which source line is this?
		src := ln
		switch {
		case ln == 0:
			call := last[cur] + 1
			if len(stack) > 0 {
				call = stack[len(stack)-1].call
			}
			stack = append(stack, frame{call, 1})
			src = call
		default:
			matched := false
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i].next == ln {
					stack = stack[:i+1]
					stack[i].next++
					src, matched = stack[i].call, true
					break
				}
			}
			if !matched {
				stack = stack[:0]
				last[cur] = ln
			}
		}
		if size == 0 || src < 1 {
			return true
		}
		if open && prev >= 0 && addr > b.ents[prev].start && addr <= 0x10000 {
			b.ents[prev].end = addr
		}
		prev, open = -1, false
		if b.AddLine(Line{File: cur, Line: src, Start: addr, End: min(addr+size, 0x10000), Data: data}) {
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

// dasmLine reads a listing line: the source line number (0 for the call of a
// macro), the address and the number of bytes shown, which may be none; more
// says the line has more than the four shown, and data that its source is a
// data directive. ok is false for a line that is not a listing line.
func dasmLine(line []byte) (ln int, addr, size uint32, more, data, ok bool) {
	l := expandTabs(line)
	if len(l) < dasmAddrCol+5 || l[7] != ' ' {
		return
	}
	n, good := parseDec(trimSpace(l[:7]))
	if !good {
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
	return n, a, size, more, size > 0 && dasmIsData(l), true
}

// dasmIsData reports whether the source part of a listing line (after the
// flag column) is a data directive: .byte, .word, ds, hex and the like. The
// label may come first, so the first two words are looked at.
func dasmIsData(l []byte) bool {
	if len(l) <= dasmSrcCol {
		return false
	}
	toks := bytes.Fields(l[dasmSrcCol:])
	for i := 0; i < len(toks) && i < 2; i++ {
		t := bytes.TrimPrefix(bytes.ToLower(toks[i]), []byte("."))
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
