package forth

import "pagezero/internal/syntax"

// Lexer colours durexForth: definitions and control words (Keyword), the
// names being defined (Label), other words of the system (Directive),
// assembler mnemonics (Opcode), numbers in the current base, strings and file
// names, and comments (\ and ( ), also over several lines.
type Lexer struct{}

// Lex implements syntax.Lexer.
func (Lexer) Lex(line []byte, in syntax.State, dst []syntax.Token) ([]syntax.Token, syntax.State) {
	var buf [64]Token
	toks, st := ScanLine(line, in, buf[:0])
	for _, t := range toks {
		if t.End <= t.Start {
			continue
		}
		k := syntax.Plain
		switch t.Kind {
		case KNumber, KChar:
			k = syntax.Number
		case KString, KFile:
			k = syntax.String
			if t.Open {
				k = syntax.Error
			}
		case KComment:
			k = syntax.Comment
		case KName:
			k = syntax.Label
		case KWord:
			lw := Lower(line, t)
			switch {
			case lw == "":
			case IsStructure(lw):
				k = syntax.Keyword
			default:
				if w, ok := Lookup(lw); ok {
					k = syntax.Directive
					if w.Group == GroupMnemonic {
						k = syntax.Opcode
					}
				}
			}
		}
		if k != syntax.Plain {
			dst = append(dst, syntax.Token{Start: t.Start, End: t.End, Kind: k})
		}
	}
	return dst, st
}
