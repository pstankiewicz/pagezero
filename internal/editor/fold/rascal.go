package fold

import "bytes"

// Turbo Rascal blocks. A procedure or function region runs from its header to
// the "end;" of its body, so its "begin" does not open a region of its own
// (unless the procedure already has one); every other begin, a case ... of
// and a record or class open a region that the next "end" closes. Words in
// comments are not read; ";" is a statement separator here, not a comment.

// classifyPas reads the structure of a Rascal or Pascal line; strip cuts the
// comments of the dialect.
func classifyPas(line []byte, strip func([]byte) []byte) lineInfo {
	var li lineInfo
	i, ind := 0, 0
	for ; i < len(line); i++ {
		if line[i] == ' ' {
			ind++
		} else if line[i] == '\t' {
			ind += tabStop - ind%tabStop
		} else {
			break
		}
	}
	li.indent = ind
	body := strip(line[i:])
	if len(body) == 0 || body[0] == '@' {
		li.blank = len(body) == 0
		return li
	}
	var b1 [16]byte
	w, rest := word(body, b1[:])
	first := string(trimWord(w))
	last := lastWord(body)
	last = string(bytes.TrimRight([]byte(last), ";"))
	switch first {
	case "procedure", "function":
		li.open = kPasProc
		li.beginSame = last == "begin"
		return li
	case "end", "end;", "end.":
		li.close = kPasEnd
		if last == "begin" || last == "of" {
			li.open, li.reopen = kPasBlock, true
		}
		return li
	case "begin", "record", "class":
		li.open = kPasBlock
		return li
	case "case":
		if last == "of" {
			li.open = kPasBlock
		}
		return li
	}
	_ = rest
	if last == "begin" || last == "record" {
		li.open = kPasBlock
	}
	return li
}

// trimWord cuts a trailing ";" or "." from a lower-cased first word.
func trimWord(w []byte) []byte {
	for len(w) > 0 && (w[len(w)-1] == ';' || w[len(w)-1] == '.') {
		w = w[:len(w)-1]
	}
	return w
}

// stripRascalComment cuts a "//" comment outside strings and the blanks
// around the rest.
func stripRascalComment(b []byte) []byte {
	inStr := false
	for i := 0; i < len(b); i++ {
		switch {
		case b[i] == '"':
			inStr = !inStr
		case !inStr && b[i] == '/' && i+1 < len(b) && b[i+1] == '/':
			b = b[:i]
		}
	}
	return bytes.TrimSpace(b)
}

// closePas ends the innermost Rascal block at line i.
func (m *machine) closePas(i int) {
	if n := len(m.hints); n > 0 {
		e := m.hints[n-1]
		if e.kind == kPasProc || e.kind == kPasBlock {
			m.hints = m.hints[:n-1]
			m.emit(e.start, i-1, e.kind)
		}
	}
}

// beginOfProc marks the begin of the procedure on top of the stack; it
// reports false when the top is not a procedure still without its begin.
func (m *machine) beginOfProc() bool {
	if n := len(m.hints); n > 0 && m.hints[n-1].kind == kPasProc && !m.hints[n-1].begun {
		m.hints[n-1].begun = true
		return true
	}
	return false
}

// dropForward forgets a procedure header that never got a begin (a forward
// declaration): the next procedure starts a new region.
func (m *machine) dropForward() {
	if n := len(m.hints); n > 0 && m.hints[n-1].kind == kPasProc && !m.hints[n-1].begun {
		m.hints = m.hints[:n-1]
	}
}
