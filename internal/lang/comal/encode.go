package comal

import "bytes"

// The COMAL 80 cartridge keeps a program as ASCII text: the LIST command
// writes it to disk as a sequential file (not a program file) with one line
// per carriage return, and ENTER reads it back. The file has no load
// address. Text is converted as it is, in the case it was written (COMAL
// reads keywords and names in either case).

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
	return out, bad
}

// Decode converts the contents of a disk file back to text with LF line
// breaks.
func Decode(file []byte) []byte {
	return bytes.ReplaceAll(file, []byte{0x0D}, []byte{'\n'})
}
