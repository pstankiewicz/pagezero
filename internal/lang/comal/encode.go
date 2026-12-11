package comal

import "bytes"

// The COMAL 80 cartridge keeps a program as PETSCII text: the LIST command
// writes it to disk as a sequential file (not a program file) with one line
// per carriage return, and ENTER reads it back. The file has no load
// address. PETSCII has its letters the other way round from ASCII: the
// unshifted keys, which the screen shows as lower case letters (the
// character set COMAL uses), are $41 to $5A, the shifted ones are $C1 to
// $DA. So a name or a keyword is written with the ASCII capitals (the
// cartridge reads keywords in either case, but a name in ASCII lower case,
// $61 to $7A, is garbled when ENTER reads it: "count" arrives as "runnt" and
// the next use of it is an ILLEGAL CHARACTER; all names of a source become
// one case, as COMAL does not tell them apart). The letters of a string or
// of a comment swap case, so that "Table" shows as Table on the screen.
// Everything else is converted as it is.

// MaxSource is the largest source converted for a disk.
const MaxSource = 1 << 20

// Encode converts a numbered listing (the text of Number) to the contents of
// a disk file: line breaks (LF, CRLF, CR) become one $0D, a tab becomes a
// blank, other control characters become blanks, and a character outside
// ASCII becomes "?"; bad is the number of those. The text ends with a line
// break.
func Encode(src []byte) (out []byte, bad int) {
	out = make([]byte, 0, len(src)+1)
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '\r':
			if i+1 < len(src) && src[i+1] == '\n' {
				i++
			}
			out = append(out, 0x0D)
		case c == '\n':
			out = append(out, 0x0D)
		case c == '\t' || c < 0x20 || c == 0x7F:
			out = append(out, ' ')
		case c >= 0x80:
			// skip the rest of a UTF-8 sequence
			for i+1 < len(src) && src[i+1]&0xC0 == 0x80 {
				i++
			}
			out = append(out, '?')
			bad++
		default:
			out = append(out, c)
		}
	}
	if n := len(out); n > 0 && out[n-1] != 0x0D {
		out = append(out, 0x0D)
	}
	petscii(out)
	return out, bad
}

// petscii converts the letters of every line of text in place: the words
// and numbers (keywords, names, the E of 1e3) become ASCII capitals, the
// letters of strings and comments swap case into PETSCII.
func petscii(text []byte) {
	var toks []Token
	for start := 0; start < len(text); {
		end := bytes.IndexByte(text[start:], 0x0D)
		if end < 0 {
			end = len(text)
		} else {
			end += start
		}
		line := text[start:end]
		toks = ScanLine(line, toks[:0])
		for _, t := range toks {
			switch t.Kind {
			case KWord, KNumber:
				for i := t.Start; i < t.End; i++ {
					if c := line[i]; c >= 'a' && c <= 'z' {
						line[i] = c - 'a' + 'A'
					}
				}
			case KString, KComment:
				for i := t.Start; i < t.End; i++ {
					switch c := line[i]; {
					case c >= 'a' && c <= 'z':
						line[i] = c - 'a' + 'A'
					case c >= 'A' && c <= 'Z':
						line[i] = c - 'A' + 0xC1
					}
				}
			}
		}
		start = end + 1
	}
}

// Decode converts the contents of a disk file back to text with LF line
// breaks.
// The letters are converted back to ASCII ($41 to $5A become lower case,
// $C1 to $DA capitals).
func Decode(file []byte) []byte {
	out := bytes.ReplaceAll(file, []byte{0x0D}, []byte{'\n'})
	for i, c := range out {
		switch {
		case c >= 'A' && c <= 'Z':
			out[i] = c - 'A' + 'a'
		case c >= 0xC1 && c <= 0xDA:
			out[i] = c - 0xC1 + 'A'
		}
	}
	return out
}
