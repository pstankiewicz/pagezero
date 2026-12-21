package forth

import (
	"bytes"

	"pagezero/internal/syntax"
)

// Kind is the class of a scanned token.
type Kind uint8

// The kinds of token.
const (
	KWord    Kind = iota // a word (known or not)
	KNumber              // a number in the current base, or 'c'
	KString              // the text of s" ." abort" .( up to and with the closing delimiter
	KComment             // \ to the end of the line, or ( ... )
	KName                // the name a defining word defines
	KFile                // the file name after include
	KChar                // the character after char or [char]
)

// Token is a run of one line. Start and End are byte offsets in the line.
type Token struct {
	Start, End int
	Kind       Kind
	// Open marks a string that has no closing delimiter on its line, and a
	// ( comment that goes on in the next line.
	Open bool
}

// Text returns the bytes of the token in its line.
func (t Token) Text(line []byte) []byte { return line[t.Start:t.End] }

// State is the scanner's state between lines (a syntax.State, so a lexer can
// hand it on): inside a ( comment, inside a colon definition, and the number
// base of the text so far.
type State = syntax.State

const (
	stParen State = 1 << 0 // inside ( ... ), which a text file may continue over lines
	stColon State = 1 << 1 // between : and ;
	stCode  State = 1 << 2 // between code and end-code
	// The base lives in bits 8 to 13; 0 stands for decimal.
	baseShift = 8
	baseMask  = 0x3f
)

// BaseOf returns the number base of a state.
func BaseOf(st State) int {
	b := int(st>>baseShift) & baseMask
	if b < 2 {
		return 10
	}
	return b
}

func withBase(st State, b int) State {
	st &^= baseMask << baseShift
	if b != 10 {
		st |= State(b) << baseShift
	}
	return st
}

// InParen reports a state inside a ( comment.
func InParen(st State) bool { return st&stParen != 0 }

// maxWord is the longest word looked up; a longer one is never a word of the
// system.
const maxWord = 48

// maxLine bounds the line the scanner reads.
const maxLine = 4000

func isBlank(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == 0xA0 }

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

// ParseNumber reads a number the way durexForth does: an optional prefix
// (# decimal, $ hex, % binary), an optional minus, then digits of the base;
// or a character in single quotes. The value is limited to 16 bits.
func ParseNumber(w []byte, base int) (int, bool) {
	if len(w) == 3 && w[0] == '\'' && w[2] == '\'' {
		return int(w[1]), true
	}
	i := 0
	if len(w) > 0 {
		switch w[0] {
		case '#':
			base, i = 10, 1
		case '$':
			base, i = 16, 1
		case '%':
			base, i = 2, 1
		}
	}
	neg := false
	if i < len(w) && w[i] == '-' {
		neg = true
		i++
	}
	if i >= len(w) {
		return 0, false
	}
	v := 0
	for ; i < len(w); i++ {
		c := w[i]
		d := 99
		switch {
		case c >= '0' && c <= '9':
			d = int(c - '0')
		case c >= 'a' && c <= 'z':
			d = int(c-'a') + 10
		case c >= 'A' && c <= 'Z':
			d = int(c-'A') + 10
		}
		if d >= base {
			return 0, false
		}
		v = v*base + d
		if v > 0xFFFF {
			return 0, false
		}
	}
	if neg {
		v = -v
	}
	return v, true
}

const (
	expNone = iota
	expName
	expFile
	expChar
)

// ScanLine splits one line into tokens, appending them to dst, and returns
// the state at the end of the line. Blanks between tokens are not tokens.
// It is linear in the line and tokenises at most maxLine bytes; when a
// parenthesis comment is open at the cut the rest is only searched for its
// closing parenthesis, so the state stays right.
func ScanLine(line []byte, st State, dst []Token) ([]Token, State) {
	if len(line) <= maxLine {
		return scanLine(line, st, dst)
	}
	dst, out := scanLine(line[:maxLine], st, dst)
	if out&stParen == 0 || len(dst) == 0 {
		return dst, out
	}
	t := &dst[len(dst)-1]
	if t.Kind != KComment || t.End != maxLine {
		return dst, out
	}
	if k := bytes.IndexByte(line[maxLine:], ')'); k >= 0 {
		t.End, t.Open = maxLine+k+1, false
		return dst, out &^ stParen
	}
	t.End = len(line)
	return dst, out
}

func scanLine(line []byte, st State, dst []Token) ([]Token, State) {
	n := len(line)
	i := 0
	expect := expNone
	lastNum, prevNum, pend := 0, false, false
	if st&stParen != 0 {
		k := bytes.IndexByte(line, ')')
		if k < 0 {
			if n > 0 {
				dst = append(dst, Token{Start: 0, End: n, Kind: KComment, Open: true})
			}
			return dst, st
		}
		if k+1 > 0 {
			dst = append(dst, Token{Start: 0, End: k + 1, Kind: KComment})
		}
		st &^= stParen
		i = k + 1
	}
	for i < n {
		if isBlank(line[i]) {
			i++
			continue
		}
		start := i
		for i < n && !isBlank(line[i]) {
			i++
		}
		w := line[start:i]
		lw := lower(w)
		wasNum, wasNumVal, wasPend := prevNum, lastNum, pend
		prevNum, pend = false, false
		switch expect {
		case expFile:
			expect = expNone
			dst = append(dst, Token{Start: start, End: i, Kind: KFile})
			continue
		case expName:
			expect = expNone
			dst = append(dst, Token{Start: start, End: i, Kind: KName})
			continue
		case expChar:
			expect = expNone
			dst = append(dst, Token{Start: start, End: i, Kind: KChar})
			continue
		}
		switch lw {
		case `\`, "\xc2\xa3":
			return append(dst, Token{Start: start, End: n, Kind: KComment}), st
		case "(":
			k := bytes.IndexByte(line[i:], ')')
			if k < 0 {
				return append(dst, Token{Start: start, End: n, Kind: KComment, Open: true}), st | stParen
			}
			i += k + 1
			dst = append(dst, Token{Start: start, End: i, Kind: KComment})
			continue
		}
		delim := byte(0)
		if lw == ".(" {
			delim = ')'
		} else if stringWords[lw] {
			delim = '"'
		}
		if delim != 0 {
			dst = append(dst, Token{Start: start, End: i, Kind: KWord})
			body := i + 1 // one blank follows the word
			if i >= n {
				dst = append(dst, Token{Start: n, End: n, Kind: KString, Open: true})
				return dst, st
			}
			k := bytes.IndexByte(line[body:], delim)
			if k < 0 {
				return append(dst, Token{Start: body, End: n, Kind: KString, Open: true}), st
			}
			i = body + k + 1
			dst = append(dst, Token{Start: body, End: i, Kind: KString})
			continue
		}
		if lw != "" && !Known(lw) {
			if v, ok := ParseNumber(w, BaseOf(st)); ok {
				dst = append(dst, Token{Start: start, End: i, Kind: KNumber})
				prevNum, lastNum = true, v
				continue
			}
		}
		dst = append(dst, Token{Start: start, End: i, Kind: KWord})
		switch {
		case lw == "hex":
			st = withBase(st, 16)
		case lw == "decimal":
			st = withBase(st, 10)
		case lw == "base" && wasNum:
			pend, lastNum = true, wasNumVal
		case lw == "!" && wasPend && lastNum >= 2 && lastNum <= 36:
			st = withBase(st, lastNum)
		case lw == ":" || lw == ":noname":
			st |= stColon
			if lw == ":" {
				expect = expName
			}
		case lw == ";":
			st &^= stColon
		case lw == "end-code":
			st &^= stCode
		case lw == "code" || lw == "defcode":
			st |= stCode
			expect = expName
		case defining[lw] && st&(stColon|stCode) == 0:
			expect = expName
		case fileWords[lw]:
			expect = expFile
		case lw == "char" || lw == "[char]":
			expect = expChar
		}
	}
	return dst, st
}

// Scan scans a whole text: it calls f for every line with its 0-based
// number, the line (without its line break) and its tokens. The slices are
// reused between calls. A line over maxLine is cut.
func Scan(src []byte, f func(line int, text []byte, toks []Token)) {
	var toks []Token
	st := State(0)
	for ln, pos := 0, 0; pos <= len(src); ln++ {
		end := bytes.IndexByte(src[pos:], '\n')
		var text []byte
		if end < 0 {
			text, pos = src[pos:], len(src)+1
		} else {
			text, pos = src[pos:pos+end], pos+end+1
		}
		if k := len(text); k > 0 && text[k-1] == '\r' {
			text = text[:k-1]
		}
		toks, st = ScanLine(text, st, toks[:0])
		f(ln, text, toks)
	}
}
