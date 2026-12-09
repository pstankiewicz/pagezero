package rascal

// TokKind is the class of a token of a whole-file scan.
type TokKind uint8

// The token kinds.
const (
	TIdent     TokKind = iota // a name or reserved word; "Unit::name" is three tokens
	TNumber                   // 12, $ff, %1010, 1.5
	TString                   // "text", may span lines; Text includes the quotes
	TChar                     // 'a'
	TDirective                // @name; Text includes the "@"
	TOp                       // an operator or separator, one or two bytes
)

// Tok is one token with its place. Line and Col are 0-based; Col is a byte
// offset in the line. EndLine and EndCol are where the token stops (they
// differ from Line for a string over several lines).
type Tok struct {
	Kind    TokKind
	Text    string
	Line    int
	Col     int
	EndLine int
	EndCol  int
	// First says the token is the first on its line.
	First bool
	// Arg says the token is a directive or follows a line directive on its
	// line: it is part of the directive, not code.
	Arg bool
}

// ScanError is a scan problem: a string or block comment that is never
// closed.
type ScanError struct {
	Line, Col int
	Kind      ErrKind
}

// ErrKind says what is wrong.
type ErrKind uint8

// The scan errors.
const (
	ErrString  ErrKind = iota + 1 // a string that is never closed
	ErrComment                    // a /* comment that is never closed
)

// MaxTokens bounds one scan; a file with more is cut.
const MaxTokens = 400_000

// Scan splits a source text into tokens, skipping blanks and comments ("//"
// to the end of the line and "/* ... */"). It is linear in the text. CRLF
// line breaks read like LF.
func Scan(src []byte) ([]Tok, []ScanError) {
	var toks []Tok
	var errs []ScanError
	line, ls := 0, 0 // current line and the offset where it starts
	first := true
	argLine := -1 // line that holds a line directive
	i, n := 0, len(src)
	push := func(k TokKind, s, e, l, lstart int) {
		if len(toks) >= MaxTokens {
			return
		}
		toks = append(toks, Tok{Kind: k, Text: string(src[s:e]), Line: l, Col: s - lstart, EndLine: l, EndCol: e - lstart, First: first, Arg: argLine == l})
		first = false
	}
	for i < n {
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
			ls = i
			first = true
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '/' && i+1 < n && src[i+1] == '/':
			for i < n && src[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < n && src[i+1] == '*':
			sl, sc := line, i-ls
			i += 2
			closed := false
			for i < n {
				if src[i] == '*' && i+1 < n && src[i+1] == '/' {
					i += 2
					closed = true
					break
				}
				if src[i] == '\n' {
					line++
					ls = i + 1
				}
				i++
			}
			if !closed {
				errs = append(errs, ScanError{Line: sl, Col: sc, Kind: ErrComment})
			}
		case c == '"':
			sl, sc, s := line, i-ls, i
			i++
			closed := false
			for i < n {
				// \" is an escape unless the backslash is the first byte of
				// the string, as TRSE reads it ("\" is a backslash).
				if src[i] == '\\' && i > s+1 && i+1 < n && src[i+1] == '"' {
					i += 2
					continue
				}
				if src[i] == '"' {
					i++
					closed = true
					break
				}
				if src[i] == '\n' {
					line++
					ls = i + 1
				}
				i++
			}
			if !closed {
				errs = append(errs, ScanError{Line: sl, Col: sc, Kind: ErrString})
			}
			if len(toks) < MaxTokens {
				toks = append(toks, Tok{Kind: TString, Text: string(src[s:i]), Line: sl, Col: sc, EndLine: line, EndCol: i - ls, First: first, Arg: argLine == sl})
				first = false
			}
		case c == '\'' && i+2 < n && src[i+2] == '\'' && src[i+1] != '\n':
			push(TChar, i, i+3, line, ls)
			i += 3
		case c == '@' && i+1 < n && isIdentByte(src[i+1]):
			s := i
			i++
			for i < n && isIdentByte(src[i]) {
				i++
			}
			wasFirst := first
			if wasFirst && isLineDirective(lower(string(src[s+1:i]))) {
				argLine = line
			}
			push(TDirective, s, i, line, ls)
		case c == '$' && i+1 < n && isHexByte(src[i+1]):
			s := i
			i++
			for i < n && isHexByte(src[i]) {
				i++
			}
			push(TNumber, s, i, line, ls)
		case c == '%' && i+1 < n && (src[i+1] == '0' || src[i+1] == '1'):
			s := i
			i++
			for i < n && (src[i] == '0' || src[i] == '1') {
				i++
			}
			push(TNumber, s, i, line, ls)
		case isDigitByte(c):
			s := i
			for i < n && isDigitByte(src[i]) {
				i++
			}
			if i+1 < n && src[i] == '.' && isDigitByte(src[i+1]) {
				i++
				for i < n && isDigitByte(src[i]) {
					i++
				}
			}
			push(TNumber, s, i, line, ls)
		case isIdentStartByte(c):
			s := i
			for i < n && isIdentByte(src[i]) {
				i++
			}
			push(TIdent, s, i, line, ls)
			if i-s == 3 && lower(string(src[s:i])) == "asm" {
				// "asm" without "(" opens a block of raw assembly up to its
				// "end": it is not Rascal and is skipped.
				j := i
				for j < n && (src[j] == ' ' || src[j] == '\t' || src[j] == '\r' || src[j] == '\n') {
					j++
				}
				if j < n && src[j] != '(' {
					for i < n {
						if src[i] == '\n' {
							line++
							ls = i + 1
							first = true
						}
						if (src[i] == 'e' || src[i] == 'E') && i+3 <= n && lower(string(src[i:i+3])) == "end" &&
							(i+3 == n || !isIdentByte(src[i+3])) && (i == 0 || !isIdentByte(src[i-1])) && endsWithSemicolon(src, i+3) {
							i += 3 // the end of the asm block is not a Rascal end
							break
						}
						i++
					}
				}
			}
		default:
			s := i
			i++
			if i < n {
				switch string(src[s : i+1]) {
				case ":=", "<=", ">=", "<>", "<<", ">>", "::", "+=", "-=", "*=", "/=", "&=", "|=", "^=", "~=":
					i++
				}
			}
			push(TOp, s, i, line, ls)
		}
	}
	return toks, errs
}

func isDigitByte(c byte) bool { return c >= '0' && c <= '9' }
func isHexByte(c byte) bool {
	return isDigitByte(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}
func isIdentStartByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
}
func isIdentByte(c byte) bool { return isIdentStartByte(c) || isDigitByte(c) }

// endsWithSemicolon reports whether the next byte after blanks is ";", which
// is how the "end;" of an asm block differs from the word "end" in its text.
func endsWithSemicolon(src []byte, i int) bool {
	for i < len(src) && (src[i] == ' ' || src[i] == '\t' || src[i] == '\r') {
		i++
	}
	return i < len(src) && src[i] == ';'
}
