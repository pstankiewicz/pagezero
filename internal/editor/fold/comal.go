package fold

// comalWords returns the words of a COMAL line in lower case, up to a //
// comment; a string stands for the word "\"". A line number in front is
// skipped.
func comalWords(body []byte) []string {
	var out []string
	i := 0
	for i < len(body) && body[i] >= '0' && body[i] <= '9' {
		i++
	}
	for i < len(body) && len(out) < 64 {
		c := body[i]
		switch {
		case c == '/' && i+1 < len(body) && body[i+1] == '/':
			return out
		case c == '"':
			i++
			for i < len(body) {
				if body[i] == '"' {
					if i+1 < len(body) && body[i+1] == '"' {
						i += 2
						continue
					}
					break
				}
				i++
			}
			i++
			out = append(out, "\"")
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			j := i
			var w []byte
			for j < len(body) && (body[j] >= 'a' && body[j] <= 'z' || body[j] >= 'A' && body[j] <= 'Z' || body[j] >= '0' && body[j] <= '9' || body[j] == '\'' || body[j] == '$') {
				ch := body[j]
				if ch >= 'A' && ch <= 'Z' {
					ch += 'a' - 'A'
				}
				w = append(w, ch)
				j++
			}
			out = append(out, string(w))
			i = j
		default:
			i++
		}
	}
	return out
}

// comalHints finds the block words of a COMAL line (the first word decides):
// PROC and FUNC to ENDPROC and ENDFUNC (not when EXTERNAL), the block forms of
// IF, FOR and WHILE (nothing after THEN or DO), REPEAT, LOOP, CASE and TRAP.
func comalHints(body []byte, li *lineInfo) {
	w := comalWords(body)
	if len(w) == 0 {
		li.blank = true
		return
	}
	has := func(x string) bool {
		for _, v := range w[1:] {
			if v == x {
				return true
			}
		}
		return false
	}
	// blockForm: the word x is missing or the last word of the line.
	blockForm := func(x string) bool { return !has(x) || w[len(w)-1] == x }
	switch w[0] {
	case "proc", "func":
		if !has("external") {
			li.open = kProc
			if w[0] == "func" {
				li.open = kSub
			}
		}
	case "endproc":
		li.close = kProc
	case "endfunc":
		li.close = kSub
	case "if":
		if blockForm("then") {
			li.open = kIf
		}
	case "elif", "else":
		li.close, li.open, li.reopen = kIf, kIf, true
	case "endif":
		li.close = kIf
	case "for":
		if blockForm("do") {
			li.open = kFor
		}
	case "endfor":
		li.close = kFor
	case "while":
		if blockForm("do") {
			li.open = kWhile
		}
	case "endwhile":
		li.close = kWhile
	case "repeat":
		li.open = kRepeat
	case "until":
		li.close = kRepeat
	case "loop":
		li.open = kDo
	case "endloop":
		li.close = kDo
	case "case":
		li.open = kSelect
	case "when", "otherwise":
		li.close, li.open, li.reopen = kSelect, kSelect, true
	case "endcase":
		li.close = kSelect
	case "trap":
		if len(w) < 2 || w[1] != "esc" {
			li.open = kBlock
		}
	case "handler":
		li.close, li.open, li.reopen = kBlock, kBlock, true
	case "endtrap":
		li.close = kBlock
	}
}
