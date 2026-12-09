package debuginfo

import "bytes"

// acmeAddrMaxCol is the latest column an address can start in an ACME report
// line. ACME prints the line number in 6 columns and the address after two
// spaces; a source line without code has only spaces there and its text
// starts much further right, so a hex-looking label is not taken for one.
const acmeAddrMaxCol = 14

// ParseACMEReport reads the report ACME writes with --report: sections
// introduced by "; ******** Source: FILE" and lines such as
//
//	5  0810 ee20d0             loop    inc $d020
//
// (line number, address, bytes; ACME cuts a long byte run to 8 bytes and "...").
// Every line that has code or data bytes becomes a range. For a cut run the
// end is the address of the next line with bytes when that is further on, so
// !fill and !text lines cover all their bytes; ACME does not say which
// lines are data, so Data is never set.
//
// ACME prints the real address of code in a "!pseudopc $0500 { ... }"
// block, but the CPU runs it at the block's address (code uploaded to a disk
// drive, code copied elsewhere before it runs). The parser follows the
// blocks in the source text of the report and records such lines at their
// logical addresses, as the other assemblers' maps do. A block whose address
// is not a plain number ($hex, decimal, %binary) keeps the real addresses.
func (b *Builder) ParseACMEReport(data []byte) {
	cur := ""
	have := false
	pc := acmePseudo{}
	type pending struct {
		line  Line
		shown uint32
	}
	var open *pending
	flush := func(next uint32, hasNext bool) {
		if open == nil {
			return
		}
		l := open.line
		l.End = l.Start + open.shown
		if hasNext && next > l.Start+open.shown && next <= 0x10000 {
			l.End = next
		}
		b.AddLine(l)
		open = nil
	}
	skipped := eachLine(data, func(_ int, line []byte) bool {
		if rest, ok := bytes.CutPrefix(line, []byte("; ")); ok {
			stars := bytes.TrimLeft(rest, "*")
			if name, ok := bytes.CutPrefix(stars, []byte(" Source: ")); ok && len(stars) < len(rest) {
				flush(0, false)
				cur, have = string(trimSpace(name)), true
				return true
			}
		}
		if !have {
			return true
		}
		ln, addr, shown, truncated, ok := acmeLine(line)
		if ok {
			addr = pc.logical(addr)
		}
		pc.scan(line)
		if !ok {
			return true
		}
		flush(addr, true)
		l := Line{File: cur, Line: ln, Start: addr, End: addr + shown}
		if truncated {
			open = &pending{l, shown}
		} else {
			b.AddLine(l)
		}
		return true
	})
	flush(0, false)
	if skipped > 0 {
		b.Warn("ACME report: skipped overlong lines")
	}
}

// acmeLine parses one report line with bytes. shown is the number of bytes
// printed; truncated is set when ACME cut the run with "...".
func acmeLine(line []byte) (ln int, addr, shown uint32, truncated, ok bool) {
	i := 0
	for i < len(line) && line[i] == ' ' {
		i++
	}
	j := i
	for j < len(line) && isDigit(line[j]) {
		j++
	}
	n, good := parseDec(line[i:j])
	if !good || j >= len(line) || line[j] != ' ' {
		return
	}
	for j < len(line) && line[j] == ' ' {
		j++
	}
	if j > acmeAddrMaxCol || j+4 > len(line) {
		return
	}
	a, good := parseHex(line[j : j+4])
	if !good {
		return
	}
	j += 4
	if j >= len(line) || line[j] != ' ' { // a label-only line shows no bytes
		return
	}
	j++
	k := j
	for k < len(line) && hexVal(line[k]) >= 0 {
		k++
	}
	if k-j < 2 {
		return
	}
	shown = uint32((k - j) / 2)
	truncated = bytes.HasPrefix(line[k:], []byte("..."))
	return n, a, shown, truncated, true
}

// acmeMaxBlocks bounds the nesting of { } blocks the parser follows.
const acmeMaxBlocks = 256

// acmePseudo follows the { } blocks of ACME source text in a report and the
// !pseudopc ones among them.
type acmePseudo struct {
	// blocks has one entry per open block: -1 for a plain one, the logical
	// address of a !pseudopc one until its first code line, then the
	// offset (logical minus real, modulo 64 KiB) plus 0x10000.
	blocks []int64
}

// logical maps a real address of a code line to the logical one.
func (p *acmePseudo) logical(addr uint32) uint32 {
	for i := len(p.blocks) - 1; i >= 0; i-- {
		v := p.blocks[i]
		switch {
		case v < 0:
			continue
		case v < 0x10000: // first code line of the block
			p.blocks[i] = (v-int64(addr))&0xFFFF + 0x10000
			return uint32(v)
		default:
			return (addr + uint32(v-0x10000)) & 0xFFFF
		}
	}
	return addr
}

// scan follows the braces and !pseudopc in the source text of a report line
// (after the line number, address and bytes columns). Linear in the line.
func (p *acmePseudo) scan(line []byte) {
	text := line[acmeTextStart(line):]
	// The code, without a comment; strings are skipped.
	var quote byte
	end := len(text)
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == ';':
			end = i
			i = len(text)
		}
	}
	code := text[:end]
	pseudo := int64(-1)
	if i := indexFold(code, "!pseudopc"); i >= 0 {
		if v, ok := acmeNumber(trimSpace(code[i+len("!pseudopc"):])); ok {
			pseudo = v
		} else {
			pseudo = -2 // a block, but its address is not known
		}
	}
	quote = 0
	for _, c := range code {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '{':
			if len(p.blocks) < acmeMaxBlocks {
				v := int64(-1)
				if pseudo >= 0 {
					v = pseudo
				}
				p.blocks = append(p.blocks, v)
			}
			pseudo = -1
		case c == '}':
			if n := len(p.blocks); n > 0 {
				p.blocks = p.blocks[:n-1]
			}
		}
	}
}

// acmeTextStart is where the source text of a report line starts: after the
// line number and, on a line with code, the address and the bytes.
func acmeTextStart(line []byte) int {
	i := 0
	for i < len(line) && line[i] == ' ' {
		i++
	}
	for i < len(line) && isDigit(line[i]) {
		i++
	}
	for i < len(line) && line[i] == ' ' {
		i++
	}
	if i <= acmeAddrMaxCol && i+5 <= len(line) && line[i+4] == ' ' {
		if _, ok := parseHex(line[i : i+4]); ok {
			i += 5
			for i < len(line) && (hexVal(line[i]) >= 0 || line[i] == '.') {
				i++
			}
		}
	}
	return i
}

// acmeNumber reads the number at the start of s: $hex, %binary or decimal.
func acmeNumber(s []byte) (int64, bool) {
	base, i := int64(10), 0
	if len(s) > 0 && s[0] == '$' {
		base, i = 16, 1
	} else if len(s) > 0 && s[0] == '%' {
		base, i = 2, 1
	}
	var v int64
	n := 0
	for ; i < len(s) && n < 8; i++ {
		d := int64(hexVal(s[i]))
		if d < 0 || d >= base {
			break
		}
		v = v*base + d
		n++
	}
	if n == 0 || v > 0xFFFF {
		return 0, false
	}
	// Only a plain number: an expression ($0500+x) is not followed.
	for ; i < len(s) && (s[i] == ' ' || s[i] == '\t'); i++ {
	}
	if i < len(s) && s[i] != '{' {
		return 0, false
	}
	return v, true
}

// indexFold is the index of the ASCII word w in s, ignoring case; -1 if none.
func indexFold(s []byte, w string) int {
	for i := 0; i+len(w) <= len(s); i++ {
		if bytes.EqualFold(s[i:i+len(w)], []byte(w)) {
			return i
		}
	}
	return -1
}
