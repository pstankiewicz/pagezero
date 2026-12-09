package forth

import "bytes"

// durexForth reads a source file from the disk as a PRG file: it skips the
// first two bytes (the load address), then reads PETSCII text, one line per
// carriage return ($0D). The manual's own build converts with petcat -text:
// ASCII a-z becomes $41-$5A, A-Z becomes $C1-$DA (durexForth folds both to
// lower case when it looks a word up), a line feed becomes $0D. The pound
// sign and the backslash are both $5C, the word that starts a comment.

// LoadAddress is the two bytes written in front of the text. durexForth
// skips them; the value is not used.
var LoadAddress = [2]byte{0x01, 0x08}

// MaxSource is the largest source file converted for a disk.
const MaxSource = 1 << 20

// Encode converts a source text to the contents of a durexForth disk file:
// the two byte header and the PETSCII text. Line breaks (LF, CRLF, CR) become
// one $0D, a tab becomes a space, and a character outside ASCII (except the
// pound sign) becomes "?"; bad is the number of those. The text ends with a
// line break.
func Encode(src []byte) (out []byte, bad int) {
	out = make([]byte, 0, len(src)+4)
	out = append(out, LoadAddress[:]...)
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
		case c >= 'a' && c <= 'z':
			out = append(out, c-'a'+0x41)
		case c >= 'A' && c <= 'Z':
			out = append(out, c-'A'+0xC1)
		case c == 0xC2 && i+1 < len(src) && src[i+1] == 0xA3: // £
			out = append(out, 0x5C)
			i++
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
	if n := len(out); n > 2 && out[n-1] != 0x0D {
		out = append(out, 0x0D)
	}
	return out, bad
}

// Decode converts the contents of a disk file back to text with LF line
// breaks (the inverse of Encode up to line breaks, tabs and non-ASCII text).
func Decode(file []byte) []byte {
	if len(file) < 2 {
		return nil
	}
	body := file[2:]
	out := make([]byte, 0, len(body))
	for _, c := range body {
		switch {
		case c == 0x0D:
			out = append(out, '\n')
		case c >= 0x41 && c <= 0x5A:
			out = append(out, c-0x41+'a')
		case c >= 0xC1 && c <= 0xDA:
			out = append(out, c-0xC1+'A')
		default:
			out = append(out, c)
		}
	}
	return bytes.TrimRight(out, "\x00")
}
