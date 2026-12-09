// Package logo supports Commodore 64 Logo sources (.lgo, .logo): the
// Terrapin implementation of 1983 whose interpreter runs inside the emulator
// (see internal/guest). It has a line scanner, the colouring lexer, the
// primitive table, light checks, the procedures of a file, and the
// conversion of a source text to the command lines typed into Logo.
//
// The primitive list follows the Commodore 64 Logo tutorial and reference
// guide (Terrapin, 1983); the descriptions are our own.
package logo

import (
	"strings"

	"pagezero/internal/syntax"
)

// Kind is the class of a scanned token.
type Kind uint8

// The kinds of token.
const (
	KWord    Kind = iota // a primitive, a procedure or a bare word
	KNumber              // 12, -3, 4.5
	KQuote               // "word
	KVar                 // :name
	KComment             // ; to the end of the line
	KName                // the name after TO
	KOpen                // [
	KClose               // ]
)

// Token is a run of one line (byte offsets).
type Token struct {
	Start, End int
	Kind       Kind
}

// Text returns the bytes of the token in its line.
func (t Token) Text(line []byte) []byte { return line[t.Start:t.End] }

const (
	maxLine = 4000
	maxWord = 48
)

func isBlank(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == 0xA0 }

func isDelim(c byte) bool {
	switch c {
	case '[', ']', '(', ')', '+', '*', '/', '=', '<', '>', ';', '"', '-':
		return true
	}
	return isBlank(c)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// Lower returns the lower case text of a token ("" for a very long one).
func Lower(line []byte, t Token) string {
	if t.End-t.Start > maxWord {
		return ""
	}
	return strings.ToLower(string(line[t.Start:t.End]))
}

func isNumber(w []byte) bool {
	i := 0
	if len(w) > 0 && w[0] == '-' {
		i = 1
	}
	dots, digits := 0, 0
	for ; i < len(w); i++ {
		switch {
		case isDigit(w[i]):
			digits++
		case w[i] == '.':
			dots++
		default:
			return false
		}
	}
	return digits > 0 && dots <= 1
}

// ScanLine splits one line into tokens, appending to dst. Operators and
// parentheses give no token. A line over maxLine bytes is cut. The word after
// a leading TO is a KName.
func ScanLine(line []byte, dst []Token) []Token {
	if len(line) > maxLine {
		line = line[:maxLine]
	}
	first, afterTo := true, false
	i := 0
	for i < len(line) {
		c := line[i]
		if isBlank(c) {
			i++
			continue
		}
		switch {
		case c == ';':
			return append(dst, Token{i, len(line), KComment})
		case c == '[':
			dst = append(dst, Token{i, i + 1, KOpen})
			i++
		case c == ']':
			dst = append(dst, Token{i, i + 1, KClose})
			i++
		case c == '"':
			j := i + 1
			for j < len(line) && !isBlank(line[j]) && line[j] != '[' && line[j] != ']' {
				j++
			}
			dst = append(dst, Token{i, j, KQuote})
			i = j
		case c == ':':
			j := i + 1
			for j < len(line) && !isDelim(line[j]) {
				j++
			}
			dst = append(dst, Token{i, j, KVar})
			i = j
		case c == '(' || c == ')' || c == '+' || c == '*' || c == '/' || c == '=' || c == '<' || c == '>':
			i++
		case c == '-' && !(i+1 < len(line) && isDigit(line[i+1]) && (i == 0 || isBlank(line[i-1]) || line[i-1] == '[' || line[i-1] == '(')):
			i++
		default:
			j := i + 1
			for j < len(line) && !isDelim(line[j]) {
				j++
			}
			w := line[i:j]
			switch {
			case afterTo:
				dst = append(dst, Token{i, j, KName})
				afterTo = false
			case isNumber(w):
				dst = append(dst, Token{i, j, KNumber})
			default:
				dst = append(dst, Token{i, j, KWord})
				if first && len(w) == 2 && strings.EqualFold(string(w), "to") {
					afterTo = true
				}
			}
			i = j
		}
		first = false
	}
	return dst
}

// Scan calls fn for every line of src (LF, CRLF or CR breaks) with its
// tokens.
func Scan(src []byte, fn func(ln int, line []byte, toks []Token)) {
	var buf [64]Token
	ln, start := 0, 0
	for i := 0; i <= len(src); i++ {
		if i < len(src) && src[i] != '\n' && src[i] != '\r' {
			continue
		}
		line := src[start:i]
		fn(ln, line, ScanLine(line, buf[:0]))
		ln++
		if i < len(src) && src[i] == '\r' && i+1 < len(src) && src[i+1] == '\n' {
			i++
		}
		start = i + 1
	}
}

// Lexer colours Logo: TO and END (Keyword), the procedure name after TO
// (Label), primitives (Directive), numbers, :variables (Data), quoted words
// (String) and ; comments.
type Lexer struct{}

// Lex implements syntax.Lexer. Logo has no state between lines.
func (Lexer) Lex(line []byte, in syntax.State, dst []syntax.Token) ([]syntax.Token, syntax.State) {
	var buf [64]Token
	for _, t := range ScanLine(line, buf[:0]) {
		k := syntax.Plain
		switch t.Kind {
		case KNumber:
			k = syntax.Number
		case KQuote:
			k = syntax.String
		case KVar:
			k = syntax.Data
		case KComment:
			k = syntax.Comment
		case KName:
			k = syntax.Label
		case KWord:
			lw := Lower(line, t)
			if lw == "to" || lw == "end" {
				k = syntax.Keyword
			} else if Known(lw) {
				k = syntax.Directive
			}
		}
		if k != syntax.Plain {
			dst = append(dst, syntax.Token{Start: t.Start, End: t.End, Kind: k})
		}
	}
	return dst, in
}
