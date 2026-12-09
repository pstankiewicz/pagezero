package comal

// Def is a procedure or function a file defines.
type Def struct {
	Name      string // as written
	Kind      string // "proc" or "func"
	Line, Col int    // 0-based; Col is a byte offset
	Detail    string // the parameter list, "(a, b)"
}

// MaxDefs bounds the definitions of one file.
const MaxDefs = 5000

// Definitions lists the PROC and FUNC definitions of a source, in order. A
// PROC or FUNC declared EXTERNAL counts too (it is a name the file can call).
func Definitions(src []byte) []Def {
	var defs []Def
	Scan(src, func(ln int, text []byte, toks []Token) {
		if len(defs) >= MaxDefs {
			return
		}
		i := 0
		for i < len(toks) && toks[i].Kind == KLineNo {
			i++
		}
		if i+1 >= len(toks) || toks[i].Kind != KWord || toks[i+1].Kind != KWord {
			return
		}
		kw := Lower(text, toks[i])
		if kw != "proc" && kw != "func" {
			return
		}
		d := Def{Name: string(toks[i+1].Text(text)), Kind: kw, Line: ln, Col: toks[i+1].Start}
		if j := i + 2; j < len(toks) && toks[j].Kind == KOp && text[toks[j].Start] == '(' {
			end := toks[j].End
			for k := j; k < len(toks); k++ {
				end = toks[k].End
				if toks[k].Kind == KOp && text[toks[k].Start] == ')' {
					break
				}
			}
			if end-toks[j].Start <= 80 {
				d.Detail = string(text[toks[j].Start:end])
			}
		}
		defs = append(defs, d)
	})
	return defs
}
