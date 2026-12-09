package rascal

import "pagezero/internal/syntax"

// States between lines.
const (
	stateCode    syntax.State = 0
	stateComment syntax.State = 1 // inside /* ... */
	stateString  syntax.State = 2 // inside a "..." that goes on in the next line
)

// Lexer colours Turbo Rascal: keywords and types (any case), @directives,
// numbers ($hex, %binary, decimal, 1.5), strings (they may span lines, as
// the text of asm("...") does), 'c' characters, and // and /* */ comments.
type Lexer struct{}

// Lex implements syntax.Lexer.
func (Lexer) Lex(line []byte, in syntax.State, dst []syntax.Token) ([]syntax.Token, syntax.State) {
	i, n := 0, len(line)
	state := in
	for i < n {
		switch state {
		case stateComment:
			s := i
			for i < n && !(line[i] == '*' && i+1 < n && line[i+1] == '/') {
				i++
			}
			if i < n {
				i += 2
				state = stateCode
			}
			dst = append(dst, syntax.Token{Start: s, End: i, Kind: syntax.Comment})
			continue
		case stateString:
			s := i
			closed := false
			for i < n {
				if line[i] == '\\' && i+1 < n && line[i+1] == '"' {
					i += 2
					continue
				}
				if line[i] == '"' {
					i++
					closed = true
					break
				}
				i++
			}
			dst = append(dst, syntax.Token{Start: s, End: i, Kind: syntax.String})
			if closed {
				state = stateCode
			}
			continue
		}
		c := line[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '/' && i+1 < n && line[i+1] == '/':
			return append(dst, syntax.Token{Start: i, End: n, Kind: syntax.Comment}), state
		case c == '/' && i+1 < n && line[i+1] == '*':
			state = stateComment
			dst = append(dst, syntax.Token{Start: i, End: i + 2, Kind: syntax.Comment})
			i += 2
			s := i
			for i < n && !(line[i] == '*' && i+1 < n && line[i+1] == '/') {
				i++
			}
			if i < n {
				i += 2
				state = stateCode
			}
			if i > s {
				dst = append(dst, syntax.Token{Start: s, End: i, Kind: syntax.Comment})
			}
		case c == '"':
			// Merge with the start: the token is the whole string run.
			start := i
			i++
			closed := false
			for i < n {
				// as TRSE reads it, "\" is a backslash: no escape first
				if line[i] == '\\' && i > start+1 && i+1 < n && line[i+1] == '"' {
					i += 2
					continue
				}
				if line[i] == '"' {
					i++
					closed = true
					break
				}
				i++
			}
			dst = append(dst, syntax.Token{Start: start, End: i, Kind: syntax.String})
			if !closed {
				state = stateString
			}
		case c == '\'' && i+2 < n && line[i+2] == '\'':
			dst = append(dst, syntax.Token{Start: i, End: i + 3, Kind: syntax.String})
			i += 3
		case c == '@' && i+1 < n && isIdentByte(line[i+1]):
			s := i
			i++
			for i < n && isIdentByte(line[i]) {
				i++
			}
			dst = append(dst, syntax.Token{Start: s, End: i, Kind: syntax.Directive})
		case c == '$' && i+1 < n && isHexByte(line[i+1]):
			s := i
			i++
			for i < n && isHexByte(line[i]) {
				i++
			}
			dst = append(dst, syntax.Token{Start: s, End: i, Kind: syntax.Number})
		case c == '%' && i+1 < n && (line[i+1] == '0' || line[i+1] == '1'):
			s := i
			i++
			for i < n && (line[i] == '0' || line[i] == '1') {
				i++
			}
			dst = append(dst, syntax.Token{Start: s, End: i, Kind: syntax.Number})
		case isDigitByte(c):
			s := i
			for i < n && isDigitByte(line[i]) {
				i++
			}
			if i+1 < n && line[i] == '.' && isDigitByte(line[i+1]) {
				i++
				for i < n && isDigitByte(line[i]) {
					i++
				}
			}
			dst = append(dst, syntax.Token{Start: s, End: i, Kind: syntax.Number})
		case isIdentStartByte(c):
			s := i
			for i < n && isIdentByte(line[i]) {
				i++
			}
			kind := syntax.Plain
			if keywords[lower(string(line[s:i]))] {
				kind = syntax.Keyword
			}
			dst = append(dst, syntax.Token{Start: s, End: i, Kind: kind})
		default:
			dst = append(dst, syntax.Token{Start: i, End: i + 1, Kind: syntax.Operator})
			i++
		}
	}
	return dst, state
}
