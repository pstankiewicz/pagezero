package forth

import "strings"

// Def is a name a file defines.
type Def struct {
	Name      string // as written
	Kind      string // "word" for : and code, "var" for the data words
	Line, Col int    // 0-based; Col is a byte offset
	Detail    string // the stack comment that follows the name, "( n -- )"
}

// MaxDefs bounds the definitions of one file.
const MaxDefs = 5000

// Definitions lists the names a source defines, in order. Includes are the
// names after include and require, as written.
func Definitions(src []byte) (defs []Def, includes []string) {
	prevDef := ""
	Scan(src, func(ln int, text []byte, toks []Token) {
		for i, t := range toks {
			switch t.Kind {
			case KFile:
				if len(includes) < 256 {
					includes = append(includes, string(t.Text(text)))
				}
			case KWord:
				prevDef = Lower(text, t)
			case KName:
				if len(defs) >= MaxDefs {
					return
				}
				d := Def{Name: string(t.Text(text)), Kind: "var", Line: ln, Col: t.Start}
				if prevDef == ":" || prevDef == "code" || prevDef == "defcode" || prevDef == "define" {
					d.Kind = "word"
				}
				if i+1 < len(toks) && toks[i+1].Kind == KComment {
					c := strings.TrimSpace(string(toks[i+1].Text(text)))
					if strings.HasPrefix(c, "(") && len(c) <= 80 {
						d.Detail = c
					}
				}
				defs = append(defs, d)
			}
		}
	})
	return defs, includes
}
