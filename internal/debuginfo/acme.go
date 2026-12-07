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
func (b *Builder) ParseACMEReport(data []byte) {
	cur := ""
	have := false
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
