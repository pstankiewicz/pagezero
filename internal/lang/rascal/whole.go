package rascal

// wholeProgram says the file is a program or unit on its own, whose blocks
// can be counted: it starts with program or unit (after directive lines), and
// no directive line or macro holds begin/end words (a @define may hold half a
// block).
func wholeProgram(toks []Tok) bool {
	k := 0
	for k < len(toks) && (toks[k].Kind == TDirective || toks[k].Arg) {
		k++
	}
	if k >= len(toks) || toks[k].Kind != TIdent {
		return false
	}
	if w := lower(toks[k].Text); w != "program" && w != "unit" {
		return false
	}
	for _, t := range toks {
		if t.Kind == TDirective {
			switch lower(t.Text[1:]) {
			case "macro", "endmacro", "startassembler":
				return false
			}
		}
		if t.Kind == TIdent && t.Arg {
			switch lower(t.Text) {
			case "begin", "end", "case", "record":
				return false
			}
		}
	}
	return true
}

// lineStartsWithDirective reports whether the line of toks[i] starts with a
// directive: "@name(...)" calls a macro, which needs no ";".
func lineStartsWithDirective(toks []Tok, i int) bool {
	for i > 0 && toks[i-1].Line == toks[i].Line {
		i--
	}
	return toks[i].Kind == TDirective
}
