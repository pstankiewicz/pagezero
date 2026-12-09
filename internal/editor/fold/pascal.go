package fold

import "bytes"

// maskPascal blanks the comments of a line, following a comment that goes
// over lines (state kept in the machine), so that begin and end inside it do
// not count. Strings are skipped.
func (m *machine) maskPascal(line []byte) []byte {
	out := make([]byte, len(line))
	copy(out, line)
	var q byte
	for i := 0; i < len(out); i++ {
		c := out[i]
		switch {
		case m.pasState == 1:
			out[i] = ' '
			if c == '}' {
				m.pasState = 0
			}
		case m.pasState == 2:
			out[i] = ' '
			if c == '*' && i+1 < len(out) && out[i+1] == ')' {
				out[i+1] = ' '
				i++
				m.pasState = 0
			}
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '\'' || c == '"':
			q = c
		case c == '{':
			out[i] = ' '
			m.pasState = 1
		case c == '(' && i+1 < len(out) && out[i+1] == '*':
			out[i], out[i+1] = ' ', ' '
			i++
			m.pasState = 2
		}
	}
	return out
}

// stripPascalComment cuts the leading BASIC line number of a Pascal 64
// source, the { } and (* *) comments that sit on the line (an open one to
// the end of the line) outside strings, and the blanks around the rest.
// A comment that goes over lines is not followed: its inner lines are read
// as code.
func stripPascalComment(b []byte) []byte {
	i := 0
	for i < len(b) && b[i] >= '0' && b[i] <= '9' {
		i++
	}
	if i > 0 && i < len(b) && (b[i] == ' ' || b[i] == '\t') {
		b = b[i:]
	}
	var out []byte
	var q byte
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case q != 0:
			if c == q {
				q = 0
			}
			out = append(out, c)
		case c == '\'' || c == '"':
			q = c
			out = append(out, c)
		case c == '{':
			for i < len(b) && b[i] != '}' {
				i++
			}
		case c == '(' && i+1 < len(b) && b[i+1] == '*':
			i += 2
			for i+1 < len(b) && !(b[i] == '*' && b[i+1] == ')') {
				i++
			}
			i++
		default:
			out = append(out, c)
		}
	}
	return bytes.TrimSpace(out)
}
