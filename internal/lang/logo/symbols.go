package logo

import "strings"

// Def is a procedure or a global variable a file defines.
type Def struct {
	Name      string // as written
	Kind      string // "proc" or "var"
	Line, Col int    // 0-based; Col is a byte offset
	End       int    // line of END (procedures), -1 when missing
	Detail    string // the inputs of a procedure, ":a :b"
}

// MaxDefs bounds the definitions of one file.
const MaxDefs = 5000

// Definitions lists the procedures (TO name inputs ... END) and the global
// variables made outside any procedure (MAKE "name ...), in order.
func Definitions(src []byte) []Def {
	var defs []Def
	open := -1
	Scan(src, func(ln int, text []byte, toks []Token) {
		if len(toks) == 0 || len(defs) >= MaxDefs {
			return
		}
		w := ""
		if toks[0].Kind == KWord {
			w = Lower(text, toks[0])
		}
		switch {
		case w == "to" && len(toks) > 1 && toks[1].Kind == KName:
			d := Def{Name: string(toks[1].Text(text)), Kind: "proc", Line: ln, Col: toks[1].Start, End: -1}
			var in []string
			for _, t := range toks[2:] {
				if t.Kind == KVar {
					in = append(in, string(t.Text(text)))
				}
			}
			d.Detail = strings.Join(in, " ")
			defs = append(defs, d)
			open = len(defs) - 1
		case w == "end":
			if open >= 0 {
				defs[open].End = ln
				open = -1
			}
		case w == "make" && open < 0 && len(toks) > 1 && toks[1].Kind == KQuote:
			n := string(toks[1].Text(text))
			defs = append(defs, Def{Name: strings.TrimPrefix(n, "\""), Kind: "var", Line: ln, Col: toks[1].Start + 1, End: -1})
		}
	})
	return defs
}
