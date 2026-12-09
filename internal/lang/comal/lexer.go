package comal

import "pagezero/internal/syntax"

// Lexer colours COMAL: the words that steer the program (Keyword), the
// other orders, functions and package procedures (Directive), operators that
// are words (Operator), numbers, strings (an open one is an Error), the
// comments that start with //, and the line numbers of a numbered source.
// COMAL has nothing that continues over lines, so the state is always 0.
type Lexer struct{}

// Lex implements syntax.Lexer.
func (Lexer) Lex(line []byte, in syntax.State, dst []syntax.Token) ([]syntax.Token, syntax.State) {
	var buf [64]Token
	toks := ScanLine(line, buf[:0])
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
				switch {
				case w.Group == GroupStructure:
					k = syntax.Keyword
				case w.Group == GroupOperator:
					k = syntax.Operator
				default:
					k = syntax.Directive
				}
			}
		}
		if k != syntax.Plain {
			dst = append(dst, syntax.Token{Start: t.Start, End: t.End, Kind: k})
		}
	}
	return dst, 0
}
