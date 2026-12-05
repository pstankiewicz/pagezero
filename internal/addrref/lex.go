package addrref

// A small lexer for the expressions of address operands. It is written by
// hand, runs in one pass over the bytes it is given and never backtracks, so
// it is linear in the length of the line (which the callers cap).

type tokKind uint8

const (
	tNum tokKind = iota + 1
	tIdent
	tOp
	tStr
	tBad
)

// token is a piece of a line; s and e are byte offsets in the line.
type token struct {
	kind tokKind
	s, e int
	text string
	num  float64
	kw   bool // a BASIC keyword (PEEK, POKE ...), made by the BASIC reader
}

// isOp reports whether the token is the operator op.
func (t token) isOp(op string) bool { return t.kind == tOp && t.text == op }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}
func isLetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c >= 0x80
}

func hexVal(c byte) float64 {
	switch {
	case c >= 'a':
		return float64(c-'a') + 10
	case c >= 'A':
		return float64(c-'A') + 10
	}
	return float64(c - '0')
}

// Lexical rules that depend on the language.
type rules struct {
	basic bool // BASIC: names end in $ or %, '^' is a power, numbers may have a fraction
	c     bool // C: suffixes u and l, leading 0 is octal, '.' only inside names
	asm   bool // assembly: names may start with '.', '@' or '!'
	under bool // digits may be separated by '_'
}

func rulesFor(lang string) rules {
	switch lang {
	case LangBasic, LangSBasic:
		return rules{basic: true}
	case LangC:
		return rules{c: true}
	case LangProg8:
		return rules{under: true}
	}
	return rules{asm: true}
}

// Languages the resolver knows (the IDs of package lang, where there is one).
const (
	LangAsm    = "asm"
	LangBasic  = "basic"
	LangSBasic = "sbasic"
	LangC      = "c"
	LangProg8  = "prog8"
)

// maxTokens bounds the tokens of one line.
const maxTokens = 600

// lex reads line[from:to] into tokens. A number it cannot read becomes a
// tBad token, which stops every evaluation that reaches it.
func lex(line []byte, from, to int, r rules) []token {
	if to > len(line) {
		to = len(line)
	}
	var out []token
	prevOperand := false // the previous token ends an operand: '%' is then an operator
	for i := from; i < to && len(out) < maxTokens; {
		c := line[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			i++
			continue
		case c == '"' || c == '\'' && !r.asm:
			j := i + 1
			for j < to && line[j] != c {
				if line[j] == '\\' && !r.basic && !r.asm {
					j++
				}
				j++
			}
			if j < to {
				j++
			}
			out = append(out, token{kind: tStr, s: i, e: min(j, to), text: string(line[i:min(j, to)])})
			prevOperand = true
			i = min(j, to)
			continue
		case c == '\'' && r.asm:
			// A character constant: 'a'.
			if i+2 < to && line[i+2] == '\'' {
				out = append(out, token{kind: tNum, s: i, e: i + 3, text: string(line[i : i+3]), num: float64(line[i+1])})
				prevOperand = true
				i += 3
				continue
			}
		case isDigit(c) || c == '.' && i+1 < to && isDigit(line[i+1]) && r.basic:
			t, n := lexDecimalOrPrefixed(line, i, to, r)
			out = append(out, t)
			prevOperand = t.kind == tNum
			i += n
			continue
		case c == '$' && i+1 < to && isHex(line[i+1]):
			j := i + 1
			v := 0.0
			for j < to && (isHex(line[j]) || line[j] == '_' && r.under || line[j] == '_' && r.asm) {
				if line[j] != '_' {
					v = v*16 + hexVal(line[j])
				}
				j++
			}
			out = append(out, token{kind: tNum, s: i, e: j, text: string(line[i:j]), num: v})
			prevOperand = true
			i = j
			continue
		case c == '%' && !r.c && (!prevOperand || prefixAfterWord(line, i, from, out)) && i+1 < to && (line[i+1] == '0' || line[i+1] == '1' || line[i+1] == '.' && r.asm):
			j := i + 1
			v := 0.0
			for j < to && (line[j] == '0' || line[j] == '1' || line[j] == '_' || line[j] == '.' && r.asm) {
				if line[j] == '0' || line[j] == '1' {
					v = v*2 + float64(line[j]-'0')
				} else if line[j] == '.' {
					v = v * 2
				}
				j++
			}
			out = append(out, token{kind: tNum, s: i, e: j, text: string(line[i:j]), num: v})
			prevOperand = true
			i = j
			continue
		case c == '&' && (!prevOperand || prefixAfterWord(line, i, from, out)) && i+2 < to && (line[i+1] == 'H' || line[i+1] == 'h' || line[i+1] == 'B' || line[i+1] == 'b' || line[i+1] == 'O' || line[i+1] == 'o'):
			t, n := lexAmp(line, i, to)
			out = append(out, t)
			prevOperand = t.kind == tNum
			i += n
			continue
		case isLetter(c) || (r.asm && (c == '.' || c == '@' || c == '!') && i+1 < to && (isLetter(line[i+1]) || isDigit(line[i+1]))) ||
			(c == '.' && !r.basic && !r.c && i+1 < to && isLetter(line[i+1])):
			j := i + 1
			for j < to && identChar(line[j], r) {
				j++
			}
			// A name that ends in a dot is the name and an operator.
			for j > i+1 && line[j-1] == '.' {
				j--
			}
			if r.basic && j < to && (line[j] == '$' || line[j] == '%') {
				j++
			}
			out = append(out, token{kind: tIdent, s: i, e: j, text: string(line[i:j])})
			prevOperand = true
			i = j
			continue
		}
		// An operator.
		n := 1
		if i+1 < to {
			two := string(line[i : i+2])
			switch two {
			case "<<", ">>", "<=", ">=", "==", "!=", "&&", "||", "->", "<>":
				n = 2
			}
		}
		t := token{kind: tOp, s: i, e: i + n, text: string(line[i : i+n])}
		out = append(out, t)
		prevOperand = t.text == ")" || t.text == "]"
		i += n
	}
	return out
}

// prefixAfterWord reports whether the character at i, which follows a name
// after white space ("lda %101", "POKE &HD020"), starts a number and not an
// operator: a '%' or '&' glued to the name before it is an operator.
func prefixAfterWord(line []byte, i, from int, out []token) bool {
	if i <= from || (line[i-1] != ' ' && line[i-1] != '\t') || len(out) == 0 {
		return false
	}
	return out[len(out)-1].kind == tIdent
}

func identChar(c byte, r rules) bool {
	if isLetter(c) || isDigit(c) {
		return true
	}
	switch c {
	case '.':
		return !r.basic
	case '@':
		return r.asm
	}
	return false
}

// lexAmp reads &H1F, &B101 and &O17.
func lexAmp(line []byte, i, to int) (token, int) {
	base := 16.0
	switch line[i+1] {
	case 'B', 'b':
		base = 2
	case 'O', 'o':
		base = 8
	}
	j := i + 2
	v := 0.0
	ok := false
	for j < to {
		c := line[j]
		if !isHex(c) || hexVal(c) >= base {
			break
		}
		v = v*base + hexVal(c)
		ok = true
		j++
	}
	if !ok {
		return token{kind: tOp, s: i, e: i + 1, text: "&"}, 1
	}
	return token{kind: tNum, s: i, e: j, text: string(line[i:j]), num: v}, j - i
}

// lexDecimalOrPrefixed reads a number that starts with a digit: 0x1F, 0b101,
// 53280, 53280.5, 1E3, and in C the u and l suffixes and octal.
func lexDecimalOrPrefixed(line []byte, i, to int, r rules) (token, int) {
	if line[i] == '0' && i+1 < to {
		switch line[i+1] {
		case 'x', 'X':
			j := i + 2
			v := 0.0
			for j < to && (isHex(line[j]) || line[j] == '_' && (r.under || r.c)) {
				if line[j] != '_' {
					v = v*16 + hexVal(line[j])
				}
				j++
			}
			if j > i+2 {
				j = skipSuffix(line, j, to, r)
				return token{kind: tNum, s: i, e: j, text: string(line[i:j]), num: v}, j - i
			}
		case 'b', 'B':
			j := i + 2
			v := 0.0
			for j < to && (line[j] == '0' || line[j] == '1' || line[j] == '_') {
				if line[j] != '_' {
					v = v*2 + float64(line[j]-'0')
				}
				j++
			}
			if j > i+2 && (j >= to || !isHex(line[j])) {
				j = skipSuffix(line, j, to, r)
				return token{kind: tNum, s: i, e: j, text: string(line[i:j]), num: v}, j - i
			}
		}
	}
	j := i
	v := 0.0
	for j < to && (isDigit(line[j]) || line[j] == '_' && (r.under || r.c)) {
		if line[j] != '_' {
			v = v*10 + float64(line[j]-'0')
		}
		j++
	}
	digitsEnd := j
	if r.basic {
		// A fraction and an exponent: 53280.0, 5.328E4.
		if j < to && line[j] == '.' {
			j++
			scale := 0.1
			for j < to && isDigit(line[j]) {
				v += float64(line[j]-'0') * scale
				scale /= 10
				j++
			}
		}
		if j+1 < to && (line[j] == 'E' || line[j] == 'e') {
			k := j + 1
			neg := false
			if k < to && (line[k] == '+' || line[k] == '-') {
				neg = line[k] == '-'
				k++
			}
			if k < to && isDigit(line[k]) {
				e := 0
				for k < to && isDigit(line[k]) && e < 100 {
					e = e*10 + int(line[k]-'0')
					k++
				}
				for ; e > 0; e-- {
					if neg {
						v /= 10
					} else {
						v *= 10
					}
				}
				j = k
			}
		}
	}
	if r.c && digitsEnd-i > 1 && line[i] == '0' {
		// Octal: 0777.
		ov, ok := 0.0, true
		for k := i; k < digitsEnd; k++ {
			if line[k] == '_' {
				continue
			}
			if line[k] > '7' {
				ok = false
				break
			}
			ov = ov*8 + float64(line[k]-'0')
		}
		if ok {
			v = ov
		}
	}
	j = skipSuffix(line, j, to, r)
	// A number glued to letters (a name that begins with a digit, 5abc) is not a number.
	if j < to && (isLetter(line[j]) || isDigit(line[j])) && !r.basic {
		return token{kind: tBad, s: i, e: j, text: string(line[i:j])}, j - i
	}
	return token{kind: tNum, s: i, e: j, text: string(line[i:j]), num: v}, j - i
}

// skipSuffix skips the integer suffixes of C: u, l, ul, ull and so on.
func skipSuffix(line []byte, j, to int, r rules) int {
	if !r.c {
		return j
	}
	for k := 0; k < 3 && j < to; k++ {
		switch line[j] {
		case 'u', 'U', 'l', 'L':
			j++
		default:
			return j
		}
	}
	return j
}
