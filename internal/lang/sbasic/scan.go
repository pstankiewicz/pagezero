package sbasic

import (
	"strconv"
	"strings"

	"pagezero/internal/lang/basic"
)

// kind is the class of a token.
type kind uint8

const (
	kKw      kind = iota // BASIC keyword (lower case; "print#", "tab(" include the suffix)
	kName                // variable or label name, lower case, with $ or % suffix
	kNum                 // number; $hex and %binary are turned into decimal
	kStr                 // string with its quotes
	kOp                  // operator or separator
	kColon               // :
	kWord                // structured word: do, loop, sub, …
	kRaw                 // REM text or DATA items, kept as written
	kComment             // ' comment (scanner only; the compiler never sees it)
	kErr                 // a byte that cannot be used here (scanner only)
	kRef                 // generated: line number of a label
	kAddr                // generated: low or high byte of the address of a label's line
)

// tok is a token with its place. line is 0-based, col and end are byte
// columns in the source line.
type tok struct {
	kind  kind
	text  string
	file  int
	line  int
	col   int
	end   int
	label string // kRef, kAddr
	hi    bool   // kAddr: high byte
}

// reserved are the words that only structured BASIC knows.
var reserved = map[string]bool{
	"do": true, "loop": true, "while": true, "until": true, "wend": true,
	"exit": true, "else": true, "elseif": true, "endif": true, "const": true,
	"sub": true, "call": true, "include": true, "asm": true,
}

// keywords holds the BASIC V2 words that are made of letters, with their
// "$", "(" and "#" endings.
var keywords = func() map[string]bool {
	m := make(map[string]bool, len(basic.Keywords))
	for _, k := range basic.Keywords {
		if isLetter(k.Text[0]) {
			m[k.Text] = true
		}
	}
	return m
}()

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isDigit(c byte) bool  { return c >= '0' && c <= '9' }
func isIdent(c byte) bool  { return isLetter(c) || isDigit(c) || c == '_' }
func isHexDigit(c byte) bool {
	return isDigit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// codeEnd finds where the code of a source line ends: at a ' outside a
// string, or at a REM word (its text runs to the end). rem tells whether
// the line ends in REM text, which a backslash does not continue.
func codeEnd(src string) (end int, rem bool) {
	quote := false
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '"':
			quote = !quote
		case quote:
		case c == '\'':
			return i, false
		case (c == 'r' || c == 'R') && wordAt(src, i, "rem"):
			return len(src), true
		}
	}
	return len(src), false
}

// wordAt reports whether the lower-case word w stands at i as a whole
// word (ASCII case ignored).
func wordAt(src string, i int, w string) bool {
	if i > 0 && isIdent(src[i-1]) || len(src)-i < len(w) {
		return false
	}
	for k := 0; k < len(w); k++ {
		c := src[i+k]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != w[k] {
			return false
		}
	}
	return i+len(w) >= len(src) || !isIdent(src[i+len(w)])
}

// scanLine splits one source line into tokens, appending to dst. data says
// that the line starts inside DATA items (a continued DATA line); the
// returned value says the same for the next line.
func scanLine(dst []tok, src string, file, line int, data bool, dw *dialectInfo) ([]tok, bool) {
	n := len(src)
	i := 0
	add := func(k kind, text string, a, b int) {
		dst = append(dst, tok{kind: k, text: text, file: file, line: line, col: a, end: b})
	}
	for i < n {
		c := src[i]
		if data {
			j := i
			quote := false
			for j < n && (quote || src[j] != ':' && src[j] != '\'') {
				if src[j] == '"' {
					quote = !quote
				}
				j++
			}
			add(kRaw, strings.TrimRight(src[i:j], " \t"), i, j)
			i = j
			if j >= n {
				break
			}
			if src[j] == '\'' {
				add(kComment, src[j:], j, n)
				return dst, true
			}
			data = false
			continue
		}
		switch {
		case c == ' ' || c == '\t':
			i++
		case c == '\'':
			add(kComment, src[i:], i, n)
			return dst, false
		case c == '"':
			j := strings.IndexByte(src[i+1:], '"')
			if j < 0 {
				j = n
			} else {
				j += i + 2
			}
			add(kStr, src[i:j], i, j)
			i = j
		case isDigit(c) || c == '.' && i+1 < n && isDigit(src[i+1]):
			j := i
			for j < n && (isDigit(src[j]) || src[j] == '.') {
				j++
			}
			if j < n && (src[j] == 'e' || src[j] == 'E') {
				k := j + 1
				if k < n && (src[k] == '+' || src[k] == '-') {
					k++
				}
				if k < n && isDigit(src[k]) {
					j = k
					for j < n && isDigit(src[j]) {
						j++
					}
				}
			}
			add(kNum, strings.ToLower(src[i:j]), i, j)
			i = j
		case c == '$' && i+1 < n && isHexDigit(src[i+1]), c == '%' && i+1 < n && (src[i+1] == '0' || src[i+1] == '1'):
			j := i + 1
			base := uint64(2)
			if c == '$' {
				base = 16
			}
			var v uint64
			for j < n && (c == '$' && isHexDigit(src[j]) || c == '%' && (src[j] == '0' || src[j] == '1')) {
				d, _ := strconv.ParseUint(src[j:j+1], 16, 8)
				if v < 1<<24 {
					v = v*base + d
				}
				j++
			}
			add(kNum, strconv.FormatUint(v, 10), i, j)
			i = j
		case isLetter(c) || c == '_':
			j := i
			for j < n && isIdent(src[j]) {
				j++
			}
			low := strings.ToLower(src[i:j])
			var next byte
			if j < n {
				next = src[j]
			}
			var multi string
			var multiEnd int
			if dw != nil {
				multi, multiEnd = dw.multiWord(src, low, j)
			}
			switch {
			case multi != "":
				add(kKw, multi, i, multiEnd)
				i = multiEnd
			case dw != nil && next == '!' && dw.single[low+"!"]:
				add(kKw, low+"!", i, j+1)
				i = j + 1
			case dw != nil && next == '(' && dw.single[low+"("]:
				add(kKw, low+"(", i, j+1)
				i = j + 1
			case (next == '$' || next == '(' || next == '#') && keywords[low+string(next)]:
				add(kKw, low+string(next), i, j+1)
				i = j + 1
			case keywords[low] || dw != nil && dw.single[low]:
				add(kKw, low, i, j)
				i = j
				switch low {
				case "rem":
					add(kRaw, src[j:], j, n)
					i = n
				case "data":
					data = true
				}
			case reserved[low]:
				add(kWord, low, i, j)
				i = j
			default:
				if next == '$' || next == '%' {
					low += string(next)
					j++
				}
				add(kName, low, i, j)
				i = j
			}
		case c == '?':
			add(kKw, "print", i, i+1)
			i++
		case c == ':':
			add(kColon, ":", i, i+1)
			i++
		case (c == '<' || c == '>' || c == '=') && i+1 < n && (src[i+1] == '<' || src[i+1] == '>' || src[i+1] == '=') && c != src[i+1]:
			add(kOp, src[i:i+2], i, i+2)
			i += 2
		case strings.IndexByte("+-*/^(),;#<>=@&.[]!\\|~", c) >= 0:
			add(kOp, src[i:i+1], i, i+1)
			i++
		default:
			j := i + 1
			for j < n && src[j] >= 0x80 {
				j++
			}
			add(kErr, src[i:j], i, j)
			i = j
		}
	}
	return dst, data
}

// softWords are the words of structured BASIC 2 that are names everywhere
// except at the start of a line, in their own form (see promote). A 1.x
// program with a variable called case or local compiles as before.
var softWords = map[string]bool{
	"proc": true, "function": true, "local": true, "select": true, "case": true, "repeat": true,
}

// promote turns the soft words of a logical line into words where they
// start it (after an optional label): proc NAME, function NAME, local NAME,
// select case, case (not followed by "=" or an array assignment), repeat
// alone; end proc, end function, end select; exit proc, exit function, exit
// repeat. A dialect's own PROC, END PROC and LOCAL stay its keywords; a
// dialect's REPEAT alone on its line is structured BASIC's.
func promote(toks []tok) {
	for i := 0; i+1 < len(toks); i++ {
		if n := &toks[i+1]; isWord(toks[i], "exit") && n.kind == kName &&
			(n.text == "proc" || n.text == "function" || n.text == "repeat") {
			n.kind = kWord
		}
	}
	s := 0
	if len(toks) >= 2 && toks[0].kind == kName && toks[1].kind == kColon {
		s = 2
	}
	if s >= len(toks) {
		return
	}
	t := &toks[s]
	var n1 *tok
	if s+1 < len(toks) {
		n1 = &toks[s+1]
	}
	if t.kind == kName && t.text == "var" && n1 != nil && isWord(*n1, "const") {
		t.kind = kWord // var const NAME = value
		return
	}
	switch {
	case t.kind == kName && softWords[t.text]:
		switch t.text {
		case "proc", "function", "local":
			if n1 != nil && n1.kind == kName {
				t.kind = kWord
			}
		case "select":
			if n1 != nil && n1.kind == kName && n1.text == "case" {
				t.kind, n1.kind = kWord, kWord
			}
		case "case":
			if !assignsTo(toks[s+1:]) {
				t.kind = kWord
			}
		case "repeat":
			if n1 == nil {
				t.kind = kWord
			}
		}
	case isKw(*t, "repeat") && n1 == nil:
		t.kind = kWord
	case isKw(*t, "end") && n1 != nil && n1.kind == kName && s+2 == len(toks) &&
		(n1.text == "proc" || n1.text == "function" || n1.text == "select"):
		n1.kind = kWord
	}
}

// assignsTo reports whether the tokens after a name make an assignment to
// it: "= …" or "(…) = …".
func assignsTo(rest []tok) bool {
	if len(rest) == 0 {
		return false
	}
	if isOp(rest[0], "=") {
		return true
	}
	if !isOp(rest[0], "(") {
		return false
	}
	depth := 0
	for i, t := range rest {
		switch {
		case isOp(t, "("):
			depth++
		case isOp(t, ")"):
			depth--
			if depth == 0 {
				return i+1 < len(rest) && isOp(rest[i+1], "=")
			}
		}
	}
	return false
}
