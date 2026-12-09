package fold

import "bytes"

// logoHints finds TO (opens a region) and END (closes it) as the first word
// of a line. A definition that ends on its line is no region. A line
// comment starts with ;.
func logoHints(body []byte, li *lineInfo) {
	if i := bytes.IndexByte(body, ';'); i >= 0 {
		body = body[:i]
	}
	w := bytes.Fields(body)
	if len(w) == 0 {
		return
	}
	switch {
	case bytes.EqualFold(w[0], []byte("to")):
		li.open = kSub
		for _, x := range w[1:] {
			if bytes.EqualFold(x, []byte("end")) {
				li.open = kNone
			}
		}
	case bytes.EqualFold(w[0], []byte("end")):
		li.close = kSub
	}
}
