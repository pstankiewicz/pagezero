package basic

import "pagezero/internal/syntax"

// Lexer colours BASIC V2 in petcat text format, with the words of a dialect
// when Dialect is set. Every line stands alone, except that a #dialect line
// sets the dialect of the lines below it: the state it returns is the
// dialect's number (1 for the first dialect after V2, see Dialects), 0 means
// the Lexer's own Dialect.
type Lexer struct {
	Dialect *Dialect
}

// Lex implements syntax.Lexer. Keywords are found the way the ROM
// tokenizer finds them: anywhere outside strings, REM and DATA, even
// inside a variable name ("fortune" holds FOR), so the colours show what
// the C64 will see.
func (lx Lexer) Lex(line []byte, state syntax.State, dst []syntax.Token) ([]syntax.Token, syntax.State) {
	d := lx.Dialect.orV2()
	if state > 0 && int(state) <= len(Dialects()) {
		d = Dialects()[state-1]
	}
	if name, c, e, ok := parseDirective(line); ok {
		dst = append(dst, syntax.Token{Start: c, End: c + len(directiveWord), Kind: syntax.Keyword})
		if e > c+len(directiveWord) {
			kind := syntax.String
			if _, known := DialectByID(name); !known {
				kind = syntax.Plain
			}
			dst = append(dst, syntax.Token{Start: e - len(name), End: e, Kind: kind})
		}
		if nd, known := DialectByID(name); known && state == 0 {
			for i, x := range Dialects() {
				if x == nd {
					return dst, syntax.State(i + 1)
				}
			}
		}
		return dst, state
	}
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
			if k, ok := matchKeywordIn(d, line[i:]); ok {
				kind := syntax.Keyword
				if !syntax.IsIdentStart(k.text[0]) {
					kind = syntax.Operator
				}
				end := i + len(k.text)
				dst = append(dst, syntax.Token{Start: i, End: end, Kind: kind})
				i = end
				switch k.tok {
				case tokenRem:
					if i < len(line) {
						dst = append(dst, syntax.Token{Start: i, End: len(line), Kind: syntax.Comment})
					}
					return dst, state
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
					if _, ok := matchKeywordIn(d, line[i:]); ok && i > s {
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
	return dst, state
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

// found is a keyword of BASIC V2 or of a dialect found in text.
type found struct {
	text string
	tok  uint16 // the byte of BASIC V2, or $64 and the second byte of a dialect
}

// matchKeywordIn is MatchKeyword for a dialect: its words come first, as
// they do in the tokenizers of Simons' BASIC and TSB.
func matchKeywordIn(d *Dialect, s []byte) (found, bool) {
	if d.IsMachine() { // BASIC 3.5, 7.0: one table, in the ROM's order
		if w, ok := d.mt.match(s, true); ok {
			return found{w.text, w.tok}, true
		}
		return found{}, false
	}
	if w, ok := d.matchWord(s, true); ok {
		return found{w.Text, PrefixToken<<8 | uint16(w.Sub)}, true
	}
	if k, ok := MatchKeyword(s); ok {
		return found{k.Text, uint16(k.Token)}, true
	}
	return found{}, false
}
