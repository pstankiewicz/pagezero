package symidx

import (
	"strings"

	"pagezero/internal/lang/rascal"
)

// scanRascal lists the program or unit name, procedures and functions, const
// and var declarations (the names before the ":") and the @use / @include
// files of a Turbo Rascal file. Names are matched without case by callers
// that ask FoldsCase.
func scanRascal(s *scanner, src []byte) {
	toks, _ := rascal.Scan(src)
	section := "" // "var", "const" or "" (code)
	depth := 0    // begin/case/record blocks open
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.Kind == rascal.TDirective && t.First {
			d := strings.ToLower(t.Text[1:])
			if (d == "use" || d == "include") && i+1 < len(toks) && toks[i+1].Kind == rascal.TString && toks[i+1].Line == t.Line {
				s.include(strings.Trim(toks[i+1].Text, `"`))
			}
			continue
		}
		if t.Kind != rascal.TIdent || t.Arg {
			continue
		}
		if i > 0 && toks[i-1].Kind == rascal.TOp && toks[i-1].Text == "::" {
			continue
		}
		switch w := strings.ToLower(t.Text); w {
		case "program", "unit":
			if i+1 < len(toks) && toks[i+1].Kind == rascal.TIdent && depth == 0 {
				n := toks[i+1]
				s.add(n.Text, KindBlock, n.Line, n.Col, w)
			}
		case "procedure", "function":
			if i+1 < len(toks) && toks[i+1].Kind == rascal.TIdent {
				n := toks[i+1]
				s.add(n.Text, KindFunc, n.Line, n.Col, rascalSignature(toks, i+2))
			}
			section = "var" // locals follow the header
		case "var", "const":
			section = w
		case "begin", "record", "class":
			depth++
			section = ""
		case "case":
			depth++
		case "end":
			depth = max(depth-1, 0)
		default:
			if section == "" || depth != 0 || !t.First {
				continue
			}
			// "a, b, c : type" or "name = value" at the start of a line
			j := i
			var names []rascal.Tok
			for j < len(toks) && toks[j].Kind == rascal.TIdent && toks[j].Line == t.Line {
				names = append(names, toks[j])
				j++
				if j < len(toks) && toks[j].Kind == rascal.TOp && toks[j].Text == "," {
					j++
					continue
				}
				break
			}
			if len(names) == 0 || j >= len(toks) || toks[j].Kind != rascal.TOp {
				continue
			}
			switch {
			case section == "var" && toks[j].Text == ":":
				typ := ""
				if j+1 < len(toks) && toks[j+1].Kind == rascal.TIdent {
					typ = toks[j+1].Text
				}
				for _, n := range names {
					s.add(n.Text, KindVar, n.Line, n.Col, typ)
				}
			case section == "const" && toks[j].Text == "=" && len(names) == 1:
				s.add(names[0].Text, KindConst, names[0].Line, names[0].Col, "")
			}
		}
	}
}

// rascalSignature is the "(a : byte)" part after a procedure's name, cut to a
// short text.
func rascalSignature(toks []rascal.Tok, i int) string {
	if i >= len(toks) || toks[i].Kind != rascal.TOp || toks[i].Text != "(" {
		return ""
	}
	var b strings.Builder
	for j := i; j < len(toks) && toks[j].Line == toks[i].Line && b.Len() < maxDetail; j++ {
		b.WriteString(toks[j].Text)
		if toks[j].Text == ")" {
			break
		}
		if toks[j].Kind != rascal.TOp || toks[j].Text == ":" {
			b.WriteByte(' ')
		}
	}
	return strings.TrimSpace(b.String())
}
