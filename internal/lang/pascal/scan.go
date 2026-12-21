package pascal

import "bytes"

// Kind is the class of a scanned token.
type Kind uint8

// The kinds of token.
const (
	KWord    Kind = iota // a name or a reserved word
	KNumber              // 12, 3.5, 1E3, $FF, \0A (an Oxford character constant)
	KString              // 'text' ('' inside it is a quote), or "text" (Pascal 64)
	KComment             // { ... } or (* ... *)
	KLineNo              // the BASIC line number in front of a Pascal 64 line
	KOp                  // an operator or a separator
)

// Token is a run of one line. Start and End are byte offsets in the line.
type Token struct {
	Start, End int
	Kind       Kind
	// Open marks a string with no closing quote on its line, or a comment
	// that goes on in the next line.
	Open bool
}

// Text returns the bytes of the token in its line.
func (t Token) Text(line []byte) []byte { return line[t.Start:t.End] }

// States of the scanner between lines.
const (
	StateCode  uint8 = 0
	StateBrace uint8 = 1 // inside { ... }
	StateParen uint8 = 2 // inside (* ... *)
)

// maxLine bounds the line the scanner reads; maxWord is the longest word
// looked up (a longer one is never a reserved word).
const (
	maxLine = 4000
	maxWord = 40
)

func isBlank(c byte) bool { return c == ' ' || c == '\t' || c == '\r' }

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isHex(c byte) bool { return isDigit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }

// isNameChar says a byte can continue a name; Oxford Pascal allows the
// underscore as a letter.
func isNameChar(c byte) bool { return isLetter(c) || isDigit(c) || c == '_' }

// Lower returns the ASCII lower case of the word token t, or "" for a word
// over maxWord.
func Lower(line []byte, t Token) string {
	w := line[t.Start:t.End]
	if len(w) > maxWord {
		return ""
	}
	var b [maxWord]byte
	for i, c := range w {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b[i] = c
	}
	return string(b[:len(w)])
}

// ScanLine splits one line into tokens, appending to dst. in is the state
// the line starts in (inside a comment of an earlier line); the result is
// the state the next line starts in. The scan is linear in the line; a line
// over maxLine bytes is tokenised up to there, and when a comment is open at
// the cut the rest is only searched for its closer, so the state stays right.
func ScanLine(line []byte, in uint8, dst []Token) ([]Token, uint8) {
	if len(line) <= maxLine {
		return scanLine(line, in, dst)
	}
	dst, st := scanLine(line[:maxLine], in, dst)
	if st == StateCode || len(dst) == 0 {
		return dst, st
	}
	t := &dst[len(dst)-1]
	if t.Kind != KComment || t.End != maxLine {
		return dst, st
	}
	from, closer := maxLine, "}"
	if st == StateParen {
		from, closer = max(maxLine-1, t.Start+2), "*)"
	}
	if k := bytes.Index(line[from:], []byte(closer)); k >= 0 {
		t.End, t.Open = from+k+len(closer), false
		return dst, StateCode
	}
	t.End = len(line)
	return dst, st
}

func scanLine(line []byte, in uint8, dst []Token) ([]Token, uint8) {
	n := len(line)
	i := 0
	state := in
	comment := func(start int) {
		// i is at the start of the comment text; read up to the closer.
		for i < n {
			if state == StateBrace && line[i] == '}' {
				i++
				state = StateCode
				break
			}
			if state == StateParen && line[i] == '*' && i+1 < n && line[i+1] == ')' {
				i += 2
				state = StateCode
				break
			}
			i++
		}
		dst = append(dst, Token{Start: start, End: i, Kind: KComment, Open: state != StateCode})
	}
	if state != StateCode {
		comment(0)
	}
	first := in == StateCode
	for i < n {
		c := line[i]
		switch {
		case isBlank(c):
			i++
			continue
		case c == '{':
			s := i
			i++
			state = StateBrace
			comment(s)
		case c == '(' && i+1 < n && line[i+1] == '*':
			s := i
			i += 2
			state = StateParen
			comment(s)
		case isDigit(c) && first && lineNumberAt(line, i):
			s := i
			for i < n && isDigit(line[i]) {
				i++
			}
			dst = append(dst, Token{Start: s, End: i, Kind: KLineNo})
		case isDigit(c):
			s := i
			for i < n && isDigit(line[i]) {
				i++
			}
			if i+1 < n && line[i] == '.' && isDigit(line[i+1]) {
				i++
				for i < n && isDigit(line[i]) {
					i++
				}
			}
			if i < n && (line[i] == 'e' || line[i] == 'E') {
				j := i + 1
				if j < n && (line[j] == '+' || line[j] == '-') {
					j++
				}
				if j < n && isDigit(line[j]) {
					for j < n && isDigit(line[j]) {
						j++
					}
					i = j
				}
			}
			dst = append(dst, Token{Start: s, End: i, Kind: KNumber})
		case c == '$' && i+1 < n && isHex(line[i+1]), c == '\\' && i+1 < n && isHex(line[i+1]):
			s := i
			i++
			for i < n && isHex(line[i]) {
				i++
			}
			dst = append(dst, Token{Start: s, End: i, Kind: KNumber})
		case c == '\'' || c == '"':
			s := i
			i++
			closed := false
			for i < n {
				if line[i] == c {
					if c == '\'' && i+1 < n && line[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				i++
			}
			dst = append(dst, Token{Start: s, End: i, Kind: KString, Open: !closed})
		case isLetter(c) || c == '_':
			s := i
			for i < n && isNameChar(line[i]) {
				i++
			}
			dst = append(dst, Token{Start: s, End: i, Kind: KWord})
		default:
			s := i
			i++
			// :=  <=  >=  <>  ..
			if i < n && (c == ':' && line[i] == '=' || c == '<' && (line[i] == '=' || line[i] == '>') || c == '>' && line[i] == '=' || c == '.' && line[i] == '.') {
				i++
			}
			dst = append(dst, Token{Start: s, End: i, Kind: KOp})
		}
		first = false
	}
	return dst, state
}

// lineNumberAt says the digits at i, the first thing on a line, are the BASIC
// line number of a Pascal 64 source: blanks follow and then a letter, a
// semicolon or a comment (a case label "1: x" or a number inside a list is
// not one).
func lineNumberAt(line []byte, i int) bool {
	j := i
	for j < len(line) && isDigit(line[j]) {
		j++
	}
	if j >= len(line) || !isBlank(line[j]) {
		return false
	}
	for j < len(line) && isBlank(line[j]) {
		j++
	}
	if j >= len(line) {
		return false
	}
	c := line[j]
	return isLetter(c) || c == ';' || c == '{' || c == '(' && j+1 < len(line) && line[j+1] == '*'
}

// MaxLines bounds the lines of one scan; a file with more is cut.
const MaxLines = 200_000

// Scan reads a source line by line (LF or CRLF), calling fn with the number
// of the line (0-based), its text without the line break, the tokens, and the
// state the line started in. The slice of tokens is reused.
func Scan(src []byte, fn func(ln int, text []byte, toks []Token, in uint8)) {
	var buf [64]Token
	toks := buf[:0]
	state := StateCode
	ln, start := 0, 0
	for start <= len(src) && ln < MaxLines {
		end := start
		for end < len(src) && src[end] != '\n' {
			end++
		}
		text := src[start:end]
		if n := len(text); n > 0 && text[n-1] == '\r' {
			text = text[:n-1]
		}
		var next uint8
		in := state
		toks, next = ScanLine(text, state, toks[:0])
		fn(ln, text, toks, in)
		state = next
		ln++
		if end >= len(src) {
			break
		}
		start = end + 1
	}
}
