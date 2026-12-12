package zpasm

import (
	"math"
	"strconv"
	"strings"
	"unsafe"
)

type tokKind uint8

const (
	tEOL tokKind = iota
	tIdent
	tNum
	tFloat
	tStr
	tOp
	tMacroArg // 64tass \1, \name, \@
	tBad
)

// Token flags.
const (
	fBOL    uint8 = 1 << iota // first token of a line, starting in column 1
	fSpace                    // whitespace before the token
	fWide                     // a number literal with leading zeros (ACME 16-bit hint)
	fSingle                   // a string written with single quotes
	fBadEsc                   // a string with an unknown backslash sequence (ACME)
	fRawBS                    // a string whose source text has a backslash, see raw
)

// Token is a lexical token. Text is a substring of the source for
// identifiers and operators, and the decoded content for strings.
type Token struct {
	Kind  tokKind
	Flags uint8
	Col   uint16 // 1-based, at most 65535
	Line  int32
	Text  string
	// Num is the value of a number; for a float the bits of the float64
	// (see flt).
	Num int64
}

// col16 converts a column to the 16 bits of a token (very long lines are
// clamped: only the place of a diagnostic is affected).
func col16(col int) uint16 {
	if col > 0xffff {
		return 0xffff
	}
	return uint16(col)
}

// raw returns, for a string token with fRawBS set, the text between the
// quotes as written (a Windows path such as "sub\file.asm" has a backslash).
// When it differs from the decoded Text, the lexer put both in one string:
// Text is its first part and Num the length of the second part, the raw one.
func (t *Token) raw() string {
	if t.Num == 0 {
		return t.Text
	}
	n := len(t.Text)
	return unsafe.String(unsafe.StringData(t.Text), n+int(t.Num))[n:]
}

// flt returns the value of a tFloat token.
func (t *Token) flt() float64 { return math.Float64frombits(uint64(t.Num)) }

func (t *Token) is(op string) bool { return t.Kind == tOp && t.Text == op }

func (t *Token) bol() bool { return t.Flags&fBOL != 0 }

// lexer turns a source text into tokens.
type lexer struct {
	src     string
	dialect Dialect
	toks    []Token
	errs    []lexErr
	pos     int
	line    int32
	lineBeg int
	prev    tokKind // kind of the previous token on this line, tEOL at the start
	prevTok *Token
	cmos    bool // the 65C02's mnemonics are mnemonics
	first   bool
	nTok    int
	space   bool
}

type lexErr struct {
	line, col int32
	msg       string
}

func isLetter(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isHex(c byte) bool {
	return isDigit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func hexVal(c byte) int {
	switch {
	case isDigit(c):
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	}
	return int(c-'A') + 10
}

// estimateTokens counts the tokens of src roughly, in one fast scan, so that
// the token slice is allocated once with about the right size (growing it by
// append would leave much garbage behind). Words and numbers count once, every
// other visible byte counts once, a comment counts nothing and a line end
// counts once. Strings and some operators make it a little off: it errs on the
// high side.
func estimateTokens(src string) int {
	n := 8
	word := false
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '\n':
			n++
			word = false
		case c == ' ' || c == '\t' || c == '\r':
			word = false
		case c == ';':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			i--
			word = false
		case isLetter(c) || isDigit(c) || c == '.' || c == '$' || c == '!' && i+1 < len(src) && isLetter(src[i+1]):
			if !word {
				n++
			}
			word = true
		default:
			n++
			word = false
		}
	}
	return n + n/16
}

// lex tokenizes src. It never fails: bad input becomes tBad tokens plus
// entries in the error list.
func lex(src string, d Dialect) ([]Token, []lexErr) { return lexCPU(src, d, false) }

// lexCPU is lex for a file that may hold 65C02 mnemonics (cmos).
func lexCPU(src string, d Dialect, cmos bool) ([]Token, []lexErr) {
	lx := &lexer{src: src, dialect: d, line: 1, first: true, cmos: cmos}
	lx.toks = make([]Token, 0, estimateTokens(src))
	lx.run()
	return lx.toks, lx.errs
}

func (lx *lexer) err(col int, msg string) {
	lx.errs = append(lx.errs, lexErr{lx.line, int32(col), msg})
}

func (lx *lexer) emit(t Token) {
	t.Line = lx.line
	if lx.first && t.Col == 1 {
		t.Flags |= fBOL
	}
	if lx.space {
		t.Flags |= fSpace
	}
	lx.first, lx.space = false, false
	lx.toks = append(lx.toks, t)
	lx.prev = t.Kind
	lx.nTok++
	lx.prevTok = &lx.toks[len(lx.toks)-1]
}

func (lx *lexer) eol() {
	lx.toks = append(lx.toks, Token{Kind: tEOL, Line: lx.line, Col: col16(lx.pos - lx.lineBeg + 1)})
	lx.first, lx.space = true, false
	lx.prev = tEOL
	lx.nTok = 0
	lx.prevTok = nil
}

// valueEnd reports whether the previous token ends a value, so that a
// following '%', '&' or '!' is a binary operator and not a prefix.
func (lx *lexer) valueEnd() bool {
	if lx.prevTok == nil {
		return false
	}
	switch lx.prev {
	case tIdent:
		// a directive or a mnemonic is followed by an operand, not an operator
		t := lx.prevTok.Text
		if len(t) > 1 && (lx.dialect == ACME && t[0] == '!' || lx.dialect == Tass64 && t[0] == '.' && isDirectiveName(t)) {
			return false
		}
		if isMnemonicCPU(t, lx.cmos) && lx.instrPosition() {
			return false
		}
		return true
	case tNum, tFloat, tStr, tMacroArg:
		return true
	case tOp:
		t := lx.prevTok.Text
		return t == ")" || t == "]"
	}
	return false
}

// instrPosition reports whether the last token, a mnemonic, stands where an
// instruction starts: first on the line, after ':', '{' or '}', or after a
// label. Anywhere else it is a symbol named like a mnemonic ("lda top %2").
func (lx *lexer) instrPosition() bool {
	if lx.nTok < 2 {
		return true
	}
	pp := &lx.toks[len(lx.toks)-2]
	if pp.is(":") || pp.is("{") || pp.is("}") {
		return true
	}
	return lx.nTok == 2 && pp.Kind == tIdent && pp.bol() && !isMnemonicCPU(pp.Text, lx.cmos) &&
		!(len(pp.Text) > 1 && (lx.dialect == ACME && pp.Text[0] == '!' || lx.dialect == Tass64 && pp.Text[0] == '.'))
}

func (lx *lexer) run() {
	src := lx.src
	n := len(src)
	for lx.pos < n {
		c := src[lx.pos]
		col := lx.pos - lx.lineBeg + 1
		switch {
		case c == '\n':
			lx.eol()
			lx.pos++
			lx.line++
			lx.lineBeg = lx.pos
		case c == '\r':
			if lx.pos+1 < n && src[lx.pos+1] == '\n' {
				lx.pos++ // CRLF: the LF ends the line
				continue
			}
			lx.eol() // a lone CR ends a line too
			lx.pos++
			lx.line++
			lx.lineBeg = lx.pos
		case c == ' ' || c == '\t' || c == 0x0c || c == 0xa0 && false:
			lx.space = true
			lx.pos++
		case c == ';':
			for lx.pos < n && src[lx.pos] != '\n' && src[lx.pos] != '\r' {
				lx.pos++
			}
		case c == '/' && lx.dialect == Tass64 && lx.pos+1 < n && src[lx.pos+1] == '*':
			lx.blockComment(col)
		case c == '"' || c == '\'':
			lx.str(c, col)
		case isDigit(c):
			lx.number(col)
		case c == '$':
			lx.hex(col)
		case c == '%' && !lx.valueEnd() && lx.pos+1 < n && (src[lx.pos+1] == '0' || src[lx.pos+1] == '1' || lx.dialect == ACME && (src[lx.pos+1] == '.' || src[lx.pos+1] == '#')):
			lx.binary(col)
		case c == '&' && lx.dialect == ACME && !lx.valueEnd() && lx.pos+1 < n && src[lx.pos+1] >= '0' && src[lx.pos+1] <= '7':
			lx.octal(col)
		case c == '\\' && lx.dialect == Tass64:
			lx.macroArg(col)
		case isLetter(c):
			lx.ident(col, 0)
		case c == '.' && lx.pos+1 < n && (isLetter(src[lx.pos+1]) || lx.dialect == Tass64 && isDigit(src[lx.pos+1]) && false):
			lx.ident(col, 1)
		case c == '@' && lx.dialect == ACME && lx.pos+1 < n && isLetter(src[lx.pos+1]):
			lx.ident(col, 1)
		case c == '!' && lx.dialect == ACME && lx.pos+1 < n && (isLetter(src[lx.pos+1]) || isDigit(src[lx.pos+1])) && (lx.prevTok == nil || lx.nTok == 1 && lx.prevTok.Kind == tIdent && lx.prevTok.bol() && lx.prevTok.Text[0] != 0x21 || lx.prevTok.is(":") || lx.prevTok.is("{") || lx.prevTok.is("}")):
			lx.ident(col, 1)
		default:
			lx.operator(col)
		}
	}
	if !lx.first || lx.pos > lx.lineBeg {
		lx.eol()
	}
}

func (lx *lexer) blockComment(col int) {
	src := lx.src
	startLine := lx.line
	lx.pos += 2
	for lx.pos < len(src) {
		if src[lx.pos] == '*' && lx.pos+1 < len(src) && src[lx.pos+1] == '/' {
			lx.pos += 2
			lx.space = true
			return
		}
		if src[lx.pos] == '\n' {
			lx.line++
			lx.lineBeg = lx.pos + 1
		}
		lx.pos++
	}
	lx.errs = append(lx.errs, lexErr{startLine, int32(col), "unterminated /* comment"})
}

// ident lexes an identifier; skip is the number of prefix characters
// ('.', '@', '!') that belong to it.
func (lx *lexer) ident(col, skip int) {
	src := lx.src
	start := lx.pos
	lx.pos += skip
	for lx.pos < len(src) {
		c := src[lx.pos]
		if isLetter(c) || isDigit(c) {
			lx.pos++
			continue
		}
		// 64tass: name.sub scope paths
		if c == '.' && lx.dialect == Tass64 && skip == 0 && lx.pos+1 < len(src) && isLetter(src[lx.pos+1]) {
			lx.pos++
			continue
		}
		break
	}
	lx.emit(Token{Kind: tIdent, Col: col16(col), Text: src[start:lx.pos]})
}

func (lx *lexer) macroArg(col int) {
	src := lx.src
	start := lx.pos
	lx.pos++
	switch {
	case lx.pos < len(src) && (isLetter(src[lx.pos]) || isDigit(src[lx.pos]) || src[lx.pos] == '@'):
		if src[lx.pos] == '@' {
			lx.pos++
		} else {
			for lx.pos < len(src) && (isLetter(src[lx.pos]) || isDigit(src[lx.pos])) {
				lx.pos++
			}
		}
		lx.emit(Token{Kind: tMacroArg, Col: col16(col), Text: src[start+1 : lx.pos]})
	default:
		lx.err(col, "unexpected '\\'")
		lx.emit(Token{Kind: tBad, Col: col16(col), Text: "\\"})
	}
}

func (lx *lexer) hex(col int) {
	src := lx.src
	start := lx.pos
	lx.pos++
	ds := lx.pos
	var v uint64
	over := false
	for lx.pos < len(src) && isHex(src[lx.pos]) {
		if v>>60 != 0 {
			over = true
		}
		v = v<<4 | uint64(hexVal(src[lx.pos]))
		lx.pos++
	}
	nd := lx.pos - ds
	if nd == 0 {
		lx.err(col, "'$' must be followed by hexadecimal digits")
		lx.emit(Token{Kind: tBad, Col: col16(col), Text: "$"})
		return
	}
	if over {
		lx.err(col, "number out of range")
	}
	t := Token{Kind: tNum, Col: col16(col), Num: int64(v), Text: src[start:lx.pos]}
	if nd > 2 && lx.dialect == ACME && src[ds] == '0' || nd > 4 && src[ds] == '0' {
		t.Flags |= fWide
	}
	lx.emit(t)
}

func (lx *lexer) binary(col int) {
	src := lx.src
	start := lx.pos
	lx.pos++
	ds := lx.pos
	var v uint64
	over := false
	for lx.pos < len(src) {
		c := src[lx.pos]
		var bit uint64
		switch {
		case c == '0' || c == '.' && lx.dialect == ACME:
		case c == '1' || c == '#' && lx.dialect == ACME:
			bit = 1
		default:
			goto done
		}
		if v>>63 != 0 {
			over = true
		}
		v = v<<1 | bit
		lx.pos++
	}
done:
	if over {
		lx.err(col, "number out of range")
	}
	t := Token{Kind: tNum, Col: col16(col), Num: int64(v), Text: src[start:lx.pos]}
	if lx.pos-ds > 8 && src[ds] != '1' && src[ds] != '#' {
		t.Flags |= fWide
	}
	lx.emit(t)
}

func (lx *lexer) octal(col int) {
	src := lx.src
	start := lx.pos
	lx.pos++
	var v uint64
	for lx.pos < len(src) && src[lx.pos] >= '0' && src[lx.pos] <= '7' {
		v = v<<3 | uint64(src[lx.pos]-'0')
		lx.pos++
	}
	lx.emit(Token{Kind: tNum, Col: col16(col), Num: int64(v), Text: src[start:lx.pos]})
}

func (lx *lexer) number(col int) {
	src := lx.src
	start := lx.pos
	if lx.dialect == ACME && src[lx.pos] == '0' && lx.pos+2 < len(src) && (src[lx.pos+1] == 'x' || src[lx.pos+1] == 'X') && isHex(src[lx.pos+2]) {
		lx.pos += 2
		var v uint64
		ds := lx.pos
		for lx.pos < len(src) && isHex(src[lx.pos]) {
			v = v<<4 | uint64(hexVal(src[lx.pos]))
			lx.pos++
		}
		t := Token{Kind: tNum, Col: col16(col), Num: int64(v), Text: src[start:lx.pos]}
		if lx.pos-ds > 2 && src[ds] == '0' {
			t.Flags |= fWide
		}
		lx.emit(t)
		return
	}
	for lx.pos < len(src) && isDigit(src[lx.pos]) {
		lx.pos++
	}
	isFloat := false
	if lx.pos+1 < len(src) && src[lx.pos] == '.' && isDigit(src[lx.pos+1]) {
		isFloat = true
		lx.pos++
		for lx.pos < len(src) && isDigit(src[lx.pos]) {
			lx.pos++
		}
	}
	if lx.pos < len(src) && (src[lx.pos] == 'e' || src[lx.pos] == 'E') && lx.dialect == Tass64 {
		p := lx.pos + 1
		if p < len(src) && (src[p] == '+' || src[p] == '-') {
			p++
		}
		if p < len(src) && isDigit(src[p]) {
			isFloat = true
			for p < len(src) && isDigit(src[p]) {
				p++
			}
			lx.pos = p
		}
	}
	text := src[start:lx.pos]
	if isFloat {
		f, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsInf(f, 0) {
			lx.err(col, "number out of range")
		}
		lx.emit(Token{Kind: tFloat, Col: col16(col), Num: int64(math.Float64bits(f)), Text: text})
		return
	}
	v, err := strconv.ParseUint(text, 10, 63)
	if err != nil {
		lx.err(col, "number out of range")
	}
	lx.emit(Token{Kind: tNum, Col: col16(col), Num: int64(v), Text: text})
}

func (lx *lexer) str(q byte, col int) {
	src := lx.src
	start := lx.pos
	lx.pos++
	var sb []byte
	badEsc := false
	simple := true
	segStart := lx.pos
	for {
		if lx.pos >= len(src) || src[lx.pos] == '\n' || src[lx.pos] == '\r' {
			lx.err(col, "unterminated string")
			lx.emit(Token{Kind: tBad, Col: col16(col), Text: src[start:lx.pos]})
			return
		}
		c := src[lx.pos]
		if c == q {
			if lx.dialect == Tass64 && lx.pos+1 < len(src) && src[lx.pos+1] == q {
				if simple {
					sb = append(sb, src[segStart:lx.pos]...)
					simple = false
				} else {
					sb = append(sb, src[segStart:lx.pos]...)
				}
				sb = append(sb, q)
				lx.pos += 2
				segStart = lx.pos
				continue
			}
			break
		}
		if c == '\\' && lx.dialect == ACME && lx.pos+1 < len(src) {
			if simple {
				simple = false
			}
			sb = append(sb, src[segStart:lx.pos]...)
			e := src[lx.pos+1]
			lx.pos += 2
			switch e {
			case '\\', '"', '\'':
				sb = append(sb, e)
			case '0':
				sb = append(sb, 0)
			case 'n':
				sb = append(sb, 10)
			case 'r':
				sb = append(sb, 13)
			case 't':
				sb = append(sb, 9)
			case 'a':
				sb = append(sb, 7)
			case 'b':
				sb = append(sb, 8)
			case 'e':
				sb = append(sb, 27)
			case 'f':
				sb = append(sb, 12)
			case 'v':
				sb = append(sb, 11)
			default:
				sb = append(sb, '\\', e)
				badEsc = true
			}
			segStart = lx.pos
			continue
		}
		lx.pos++
	}
	var text string
	if simple {
		text = src[start+1 : lx.pos]
	} else {
		sb = append(sb, src[segStart:lx.pos]...)
		text = string(sb)
	}
	raw := src[start+1 : lx.pos]
	lx.pos++ // closing quote
	t := Token{Kind: tStr, Col: col16(col), Text: text}
	if strings.IndexByte(raw, '\\') >= 0 {
		t.Flags |= fRawBS
		if raw != text {
			comb := text + raw
			t.Text, t.Num = comb[:len(text)], int64(len(raw))
		}
	}
	if q == '\'' {
		t.Flags |= fSingle
	}
	if badEsc {
		t.Flags |= fBadEsc
	}
	lx.emit(t)
}

var threeOps = []string{">>>", "<<="}

var twoOps = []string{"<<", ">>", "<=", ">=", "!=", "==", "&&", "||", "**", "//", ":=", "+=", "-=", "*=", "/=", "|=", "&=", "^=", "%="}

func (lx *lexer) operator(col int) {
	src := lx.src
	rest := src[lx.pos:]
	n := 1
	if strings.HasPrefix(rest, ">>>") {
		n = 3
	} else if len(rest) >= 2 {
		for _, op := range twoOps {
			if rest[:2] == op {
				n = 2
				break
			}
		}
	}
	// "**" and "*=" and ">>" interplay is resolved by the parsers. In ACME
	// "!=" is the only two-character operator starting with '!'.
	text := rest[:n]
	c := text[0]
	switch c {
	case '+', '-', '*', '/', '%', '&', '|', '^', '~', '!', '<', '>', '=', '(', ')', '[', ']', '{', '}', ',', ':', '#', '.', '?', '`', '@':
	default:
		lx.err(col, "unexpected character "+strconv.QuoteRune(rune(c)))
		lx.pos++
		lx.emit(Token{Kind: tBad, Col: col16(col), Text: text[:1]})
		return
	}
	lx.pos += n
	lx.emit(Token{Kind: tOp, Col: col16(col), Text: text})
}
