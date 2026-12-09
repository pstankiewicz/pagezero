package debuginfo

import "bytes"

// ParseTass64Listing reads the listing 64tass writes with -L and
// --line-numbers. The file names come from the lines
//
//	:1	;******  Processing input file: main.asm
//	:2	;******  Processing file: inc/lib.asm
//	:1	;******  Return to file: main.asm
//
// and the code from tab separated lines
//
//	5	.080d	ee 20 d0	inc $d020	start   inc $d020
//	8	>0816	01 02 03 04 05 06 07 08		tbl     .byte 1,2,3
//	 	>081e	09 0a
//
// where "." marks code and ">" data, and a line without a line number
// continues the previous one. The data bytes are marked in Loc.Data.
func (b *Builder) ParseTass64Listing(data []byte) {
	cur := ""
	have := false
	prev := -1 // index in b.ents of the last line added, for continuation lines
	skipped := eachLine(data, func(_ int, line []byte) bool {
		if name, ok := tassFile(line); ok {
			cur, have, prev = name, true, -1
			return true
		}
		if !have {
			return true
		}
		ln, kind, addr, size, ok := tassLine(line)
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
		if b.AddLine(Line{File: cur, Line: ln, Start: addr, End: addr + size, Data: kind == '>'}) {
			prev = len(b.ents) - 1
		}
		return true
	})
	if skipped > 0 {
		b.Warn("64tass listing: skipped overlong lines")
	}
}

// tassFile recognizes the lines that name the file the following lines are
// from.
func tassFile(line []byte) (string, bool) {
	if len(line) == 0 || line[0] != ':' {
		return "", false
	}
	_, rest, ok := bytes.Cut(line, []byte(";"))
	if !ok {
		return "", false
	}
	stars := bytes.TrimLeft(rest, "*")
	if len(stars) == len(rest) {
		return "", false
	}
	stars = bytes.TrimLeft(stars, " ")
	for _, p := range []string{"Processing input file: ", "Processing file: ", "Return to file: "} {
		if name, ok := bytes.CutPrefix(stars, []byte(p)); ok {
			name = trimSpace(name)
			return string(name), len(name) > 0
		}
	}
	return "", false
}

// tassLine parses a listing line with bytes: line number (0 for a
// continuation), the marker, the address and the number of bytes.
func tassLine(line []byte) (ln int, kind byte, addr, size uint32, ok bool) {
	f0, rest, found := bytes.Cut(line, []byte("\t"))
	if !found {
		return
	}
	f0 = trimSpace(f0)
	if len(f0) > 0 {
		n, good := parseDec(f0)
		if !good || n < 1 {
			return
		}
		ln = n
	}
	f1, rest, _ := bytes.Cut(rest, []byte("\t"))
	if len(f1) < 5 || (f1[0] != '.' && f1[0] != '>') {
		return
	}
	a, good := parseHex(f1[1:])
	if !good || a > 0xFFFF {
		return
	}
	f2, rest, _ := bytes.Cut(rest, []byte("\t"))
	// With a .logical block in the source 64tass adds a PC column after the
	// offset: empty outside the blocks, the logical address inside, where
	// the CPU runs the code (drive code, code copied before it runs).
	if len(f2) == 0 || len(f2) == 4 && hexVal(f2[2]) >= 0 && hexVal(f2[3]) >= 0 {
		if len(f2) == 4 {
			pc, good := parseHex(f2)
			if !good {
				return
			}
			a = pc
		}
		f2, _, _ = bytes.Cut(rest, []byte("\t"))
	}
	// hex pairs separated by single spaces
	n := uint32(0)
	for i := 0; i+1 < len(f2); i += 3 {
		if hexVal(f2[i]) < 0 || hexVal(f2[i+1]) < 0 || (i+2 < len(f2) && f2[i+2] != ' ') {
			break
		}
		n++
	}
	if n == 0 {
		return
	}
	return ln, f1[0], a, n, true
}
