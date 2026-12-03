package basic

import "pagezero/internal/syntax"

// Lexer colours BASIC V2 in petcat text format. Every line stands alone,
// so the state is always 0.
type Lexer struct{}

// Lex implements syntax.Lexer. Keywords are found the way the ROM
// tokenizer finds them: anywhere outside strings, REM and DATA, even
// inside a variable name ("fortune" holds FOR), so the colours show what
// the C64 will see.
func (Lexer) Lex(line []byte, _ syntax.State, dst []syntax.Token) ([]syntax.Token, syntax.State) {
	i := 0
	for i < len(line) && line[i] == ' ' {
		i++
	}
	if s := i; i < len(line) && syntax.IsDigit(line[i]) {
		for i < len(line) && syntax.IsDigit(line[i]) {
			i++
		}
		dst = append(dst, syntax.Token{Start: s, End: i, Kind: syntax.LineNumber})
	}
	for i < len(line) {
		c := line[i]
		switch {
		case c == ' ':
			i++
		case c == '"':
			dst, i = lexString(line, i, dst)
		case c == ':':
			dst = append(dst, syntax.Token{Start: i, End: i + 1, Kind: syntax.Operator})
			i++
		default:
			if k, ok := MatchKeyword(line[i:]); ok {
				kind := syntax.Keyword
				if !syntax.IsIdentStart(k.Text[0]) {
					kind = syntax.Operator
				}
				end := i + len(k.Text)
				dst = append(dst, syntax.Token{Start: i, End: end, Kind: kind})
				i = end
				switch k.Token {
				case tokenRem:
					if i < len(line) {
						dst = append(dst, syntax.Token{Start: i, End: len(line), Kind: syntax.Comment})
					}
					return dst, 0
				case tokenData:
					dst, i = lexData(line, i, dst)
				}
				continue
			}
			switch {
			case syntax.IsDigit(c) || c == '.' && i+1 < len(line) && syntax.IsDigit(line[i+1]):
				dst, i = lexNumber(line, i, dst)
			case syntax.IsIdentStart(c):
				// A variable: letters and digits up to the next keyword.
				s := i
				for i < len(line) && (syntax.IsIdentStart(line[i]) || syntax.IsDigit(line[i])) {
					if _, ok := MatchKeyword(line[i:]); ok && i > s {
						break
					}
					i++
				}
				if i < len(line) && (line[i] == '$' || line[i] == '%') {
					i++
				}
				dst = append(dst, syntax.Token{Start: s, End: i, Kind: syntax.Plain})
			default:
				dst = append(dst, syntax.Token{Start: i, End: i + 1, Kind: syntax.Operator})
				i++
			}
		}
	}
	return dst, 0
}

// lexString colours a string from the quote at i, with {…} control codes.
// A string runs to the closing quote or to the end of the line.
func lexString(line []byte, i int, dst []syntax.Token) ([]syntax.Token, int) {
	s := i
	i++
	for i < len(line) && line[i] != '"' {
		if line[i] == '{' {
			j := i + 1
			for j < len(line) && line[j] != '}' && line[j] != '"' {
				j++
			}
			if j < len(line) && line[j] == '}' {
				if i > s {
					dst = append(dst, syntax.Token{Start: s, End: i, Kind: syntax.String})
				}
				dst = append(dst, syntax.Token{Start: i, End: j + 1, Kind: syntax.ControlCode})
				i = j + 1
				s = i
				continue
			}
		}
		i++
	}
	if i < len(line) {
		i++ // closing quote
	}
	if i > s {
		dst = append(dst, syntax.Token{Start: s, End: i, Kind: syntax.String})
	}
	return dst, i
}

// lexData colours DATA items up to the next colon outside quotes.
func lexData(line []byte, i int, dst []syntax.Token) ([]syntax.Token, int) {
	s := i
	for i < len(line) && line[i] != ':' {
		if line[i] == '"' {
			if i > s {
				dst = append(dst, syntax.Token{Start: s, End: i, Kind: syntax.Data})
			}
			dst, i = lexString(line, i, dst)
			s = i
			continue
		}
		i++
	}
	if i > s {
		dst = append(dst, syntax.Token{Start: s, End: i, Kind: syntax.Data})
	}
	return dst, i
}

// lexNumber colours a decimal number with an optional fraction and
// exponent (1.5E-3).
func lexNumber(line []byte, i int, dst []syntax.Token) ([]syntax.Token, int) {
	s := i
	for i < len(line) && (syntax.IsDigit(line[i]) || line[i] == '.') {
		i++
	}
	if i < len(line) && (line[i] == 'e' || line[i] == 'E') {
		j := i + 1
		if j < len(line) && (line[j] == '+' || line[j] == '-') {
			j++
		}
		if j < len(line) && syntax.IsDigit(line[j]) {
			for j < len(line) && syntax.IsDigit(line[j]) {
				j++
			}
			i = j
		}
	}
	return append(dst, syntax.Token{Start: s, End: i, Kind: syntax.Number}), i
}
