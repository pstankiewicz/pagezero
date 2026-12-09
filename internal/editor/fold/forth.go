package fold

import "bytes"

// forthHints finds the words that start and end a definition on a line: ":"
// or ":noname" opens a region, "code" or "defcode" opens another, ";" and
// "end-code" close them. A definition that ends on its line is no region. The
// line comment \ and a ( comment on the line are skipped.
func forthHints(body []byte, li *lineInfo) {
	open := kNone
	i := 0
	for i < len(body) {
		for i < len(body) && (body[i] == ' ' || body[i] == '\t') {
			i++
		}
		j := i
		for j < len(body) && body[j] != ' ' && body[j] != '\t' {
			j++
		}
		w := body[i:j]
		i = j
		switch {
		case len(w) == 0:
		case len(w) == 1 && w[0] == '\\':
			i = len(body)
		case len(w) == 1 && w[0] == '(':
			if k := bytes.IndexByte(body[i:], ')'); k >= 0 {
				i += k + 1
			} else {
				i = len(body)
			}
		case bytes.EqualFold(w, []byte(":")) || bytes.EqualFold(w, []byte(":noname")):
			if open == kNone {
				open = kSub
			}
		case bytes.EqualFold(w, []byte("code")) || bytes.EqualFold(w, []byte("defcode")):
			if open == kNone {
				open = kAsm
			}
		case len(w) == 1 && w[0] == ';':
			if open == kSub {
				open = kNone
			} else {
				li.close = kSub
			}
		case bytes.EqualFold(w, []byte("end-code")):
			if open == kAsm {
				open = kNone
			} else {
				li.close = kAsm
			}
		}
	}
	li.open = open
}
