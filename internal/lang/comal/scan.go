// Package comal supports COMAL 80 sources (.cml): the structured language of
// the COMAL 80 cartridge for the C64 (revision 2.01), whose interpreter runs
// inside the emulator (see package guest). It has the word table, a scanner,
// the colouring lexer, the block structure of a line (for folding, the
// outline and the checks), light checks, the numbering of the lines that the
// interpreter's ENTER command needs, and the conversion of a source text to
// what the cartridge reads from disk.
//
// A source is written without line numbers, like Structured BASIC; the build
// numbers it (see Number). A source whose lines already carry numbers is
// passed on as it is.
package comal

// Kind is the class of a scanned token.
type Kind uint8

// The kinds of token.
const (
	KWord    Kind = iota // a keyword or a name
	KNumber              // 12, 3.5, .5, 1E3
	KString              // "text", "" inside it stands for a quote
	KComment             // // to the end of the line
	KLineNo              // the line number that starts a numbered line
	KOp                  // an operator or a separator
)

// Token is a run of one line. Start and End are byte offsets in the line.
type Token struct {
	Start, End int
	Kind       Kind
	// Open marks a string that has no closing quote on its line.
	Open bool
}

// Text returns the bytes of the token in its line.
func (t Token) Text(line []byte) []byte { return line[t.Start:t.End] }

// maxLine bounds the line the scanner reads; maxWord is the longest word
// looked up (a longer one is never a keyword).
const (
	maxLine = 4000
	maxWord = 40
)

func isBlank(c byte) bool { return c == ' ' || c == '\t' || c == '\r' }

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// isNameChar says a byte can continue a name: letters, digits, the
// apostrophe that COMAL allows in names (start'graphics) and the $ that ends
// the name of a string.
func isNameChar(c byte) bool { return isLetter(c) || isDigit(c) || c == '\'' || c == '$' }

// lower returns the ASCII lower case of w, or "" for a word over maxWord.
func lower(w []byte) string {
	if len(w) > maxWord {
		return ""
	}
	var buf [maxWord]byte
	for i, c := range w {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		buf[i] = c
	}
	return string(buf[:len(w)])
}

// Lower returns the lower case text of a token ("" for a very long one).
func Lower(line []byte, t Token) string { return lower(line[t.Start:t.End]) }

// LineNumberEnd finds the line number a line starts with (after blanks): the
// offsets of its digits. A statement never starts with a digit in COMAL, so a
// line that does is numbered.
func LineNumberEnd(line []byte) (start, end int, ok bool) {
	i := 0
	for i < len(line) && isBlank(line[i]) {
		i++
	}
	j := i
	for j < len(line) && isDigit(line[j]) {
		j++
	}
	if j == i || j-i > 9 {
		return 0, 0, false
	}
	return i, j, true
}

// ScanLine splits one line into tokens, appending them to dst. Blanks are
// not tokens. It is linear in the line and never reads more than maxLine
// bytes.
func ScanLine(line []byte, dst []Token) []Token {
	if len(line) > maxLine {
		line = line[:maxLine]
	}
	n := len(line)
	i := 0
	if s, e, ok := LineNumberEnd(line); ok {
		dst = append(dst, Token{Start: s, End: e, Kind: KLineNo})
		i = e
	}
	for i < n {
		c := line[i]
		switch {
		case isBlank(c):
			i++
		case c == '/' && i+1 < n && line[i+1] == '/':
			dst = append(dst, Token{Start: i, End: n, Kind: KComment})
			return dst
		case c == '"':
			start := i
			i++
			open := true
			for i < n {
				if line[i] == '"' {
					if i+1 < n && line[i+1] == '"' {
						i += 2
						continue
					}
					i++
					open = false
					break
				}
				i++
			}
			dst = append(dst, Token{Start: start, End: i, Kind: KString, Open: open})
		case isLetter(c):
			start := i
			for i < n && isNameChar(line[i]) {
				i++
			}
			dst = append(dst, Token{Start: start, End: i, Kind: KWord})
		case isDigit(c) || c == '.' && i+1 < n && isDigit(line[i+1]):
			start := i
			for i < n && isDigit(line[i]) {
				i++
			}
			if i < n && line[i] == '.' {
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
			dst = append(dst, Token{Start: start, End: i, Kind: KNumber})
		default:
			start := i
			i++
			if i < n {
				switch d := line[i]; {
				case c == ':' && (d == '=' || d == '+' || d == '-'), c == '<' && (d == '>' || d == '='), c == '>' && d == '=':
					i++
				}
			}
			dst = append(dst, Token{Start: start, End: i, Kind: KOp})
		}
	}
	return dst
}

// Scan calls f for each line of src with its tokens. Lines end with LF or
// CRLF; a lone CR counts as a blank.
func Scan(src []byte, f func(line int, text []byte, toks []Token)) {
	var toks []Token
	for ln, pos := 0, 0; pos <= len(src); ln++ {
		end := indexLF(src[pos:])
		var text []byte
		if end < 0 {
			text, pos = src[pos:], len(src)+1
		} else {
			text, pos = src[pos:pos+end], pos+end+1
		}
		if k := len(text); k > 0 && text[k-1] == '\r' {
			text = text[:k-1]
		}
		toks = ScanLine(text, toks[:0])
		f(ln, text, toks)
	}
}

func indexLF(b []byte) int {
	for i, c := range b {
		if c == '\n' {
			return i
		}
	}
	return -1
}
