package sbasic

import "pagezero/internal/lang/basic"

// TokenKind is the class of a Token.
type TokenKind uint8

// Token kinds.
const (
	TokKeyword TokenKind = iota // BASIC V2 keyword, lower case ("print#", "tab(" include the ending)
	TokName                     // a variable, constant, label or sub name, lower case
	TokNumber                   // a number; $hex and %binary are turned into decimal in Text
	TokString                   // a string with its quotes
	TokOp                       // an operator or separator
	TokColon                    // :
	TokWord                     // a structured word: do, loop, sub, ...
	TokRaw                      // REM text or DATA items
	TokComment                  // a ' comment
	TokError                    // a byte that cannot be used here
)

// Token is a piece of a source line; Col and End are byte columns.
type Token struct {
	Kind     TokenKind
	Text     string
	Col, End int
}

// maxScanLine bounds the line ScanLine reads.
const maxScanLine = 4000

// ScanLine splits one source line into tokens the way the compiler sees it.
// It reads at most 4000 bytes of the line.
func ScanLine(line string) []Token { return ScanLineDialect(line, nil) }

// ScanLineDialect is ScanLine for a program in a BASIC dialect (nil is BASIC
// V2): the words of the dialect are keywords too.
func ScanLineDialect(line string, d *basic.Dialect) []Token {
	if len(line) > maxScanLine {
		line = line[:maxScanLine]
	}
	toks, _ := scanLine(nil, line, 0, 0, false, infoFor(d))
	promote(toks)
	out := make([]Token, 0, len(toks))
	for _, t := range toks {
		k := TokError
		switch t.kind {
		case kKw:
			k = TokKeyword
		case kName:
			k = TokName
		case kNum:
			k = TokNumber
		case kStr:
			k = TokString
		case kOp:
			k = TokOp
		case kColon:
			k = TokColon
		case kWord:
			k = TokWord
		case kRaw:
			k = TokRaw
		case kComment:
			k = TokComment
		}
		out = append(out, Token{Kind: k, Text: t.text, Col: t.col, End: t.end})
	}
	return out
}
