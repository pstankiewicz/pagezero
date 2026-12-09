package prgimport

// maxBasicLines bounds the walk over BASIC lines: a program cannot hold more
// than 64 KB of them.
const maxBasicLines = 1 << 14

// basicLines is what the walk over the BASIC lines at the start of a program
// found.
type basicLines struct {
	// End is the number of bytes the lines and their end marker take; 0 when
	// the chain of lines is not well formed.
	End int
	// Lines is the number of lines.
	Lines int
	// Sys are the targets of the SYS statements, in program order.
	Sys []int
	// HighTokens is set when a token above $CB (BASIC 3.5, 7.0 and others)
	// is outside a string or a REM.
	HighTokens bool
}

// scanBasic walks the BASIC lines of data, which loads at load, by their
// link pointers. It reads defensively: a link that does not move forward
// inside the data ends the walk with End 0.
func scanBasic(data []byte, load int) basicLines {
	var r basicLines
	off := 0
	for n := 0; n < maxBasicLines; n++ {
		if off+2 > len(data) {
			return basicLines{} // no end marker
		}
		link := int(data[off]) | int(data[off+1])<<8
		if link == 0 {
			r.End = off + 2
			return r
		}
		next := link - load
		if next <= off+4 || next > len(data) {
			return basicLines{}
		}
		if off+4 > len(data) {
			return basicLines{}
		}
		text := data[off+4 : next]
		z := -1
		for i, b := range text {
			if b == 0 {
				z = i
				break
			}
		}
		if z < 0 {
			return basicLines{}
		}
		scanLine(&r, text[:z])
		r.Lines++
		off = next
	}
	return basicLines{}
}

// scanLine looks at the tokens of one line.
func scanLine(r *basicLines, text []byte) {
	quote := false
	for i := 0; i < len(text); i++ {
		b := text[i]
		switch {
		case b == '"':
			quote = !quote
		case quote:
		case b == 0x8F: // REM: the rest of the line is text
			return
		case b == 0x9E: // SYS
			j := i + 1
			for j < len(text) && (text[j] == ' ' || text[j] == '(') {
				j++
			}
			n, digits := 0, 0
			for j < len(text) && digits < 5 && text[j] >= '0' && text[j] <= '9' {
				n = n*10 + int(text[j]-'0')
				j++
				digits++
			}
			if digits > 0 && n <= 0xFFFF {
				r.Sys = append(r.Sys, n)
			}
			i = j - 1
		case b > 0xCB && b != 0xFF:
			r.HighTokens = true
		}
	}
}
