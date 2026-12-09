package pascal

import "pagezero/internal/syntax"

// Lexer colours Pascal: reserved words and operator words (Keyword), the
// standard types, constants, procedures and functions (Directive), numbers
// ($hex too), strings (an open one is an Error), the comments { } and (* *)
// that may go over lines (the state is the kind of comment still open), and
// the line numbers of a Pascal 64 source.
type Lexer struct{}

// Lex implements syntax.Lexer.
func (Lexer) Lex(line []byte, in syntax.State, dst []syntax.Token) ([]syntax.Token, syntax.State) {
	var buf [64]Token
	toks, out := ScanLine(line, uint8(in), buf[:0])
	for _, t := range toks {
		if t.End <= t.Start {
			continue
		}
		k := syntax.Plain
		switch t.Kind {
		case KLineNo:
			k = syntax.LineNumber
		case KNumber:
			k = syntax.Number
		case KString:
			k = syntax.String
			if t.Open {
				k = syntax.Error
			}
		case KComment:
			k = syntax.Comment
		case KWord:
			if w, ok := Lookup(Lower(line, t)); ok {
				switch w.Group {
				case GroupStructure, GroupOperator:
					k = syntax.Keyword
				default:
					k = syntax.Directive
				}
			}
		}
		if k != syntax.Plain {
			dst = append(dst, syntax.Token{Start: t.Start, End: t.End, Kind: k})
		}
	}
	return dst, syntax.State(out)
}
