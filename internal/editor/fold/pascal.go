package fold

import "bytes"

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
