package fold

import (
	"bytes"
	"sort"
	"unicode/utf8"
)

// Scopes: the named blocks of a text that sticky scroll pins and the
// breadcrumbs list. They come from the same machine as the fold regions, so
// every language the folding knows has its scopes: the global labels,
// !zone, .proc, .block, .scope, .struct and macros of the assemblers, sub,
// proc and function of structured BASIC, procedures and functions of Pascal,
// Rascal and COMAL, Forth words, Logo's TO, and the functions and types of C
// style braces. Local and cheap labels are not scopes.

// Scope is a named block: its header line, the last line and its name.
type Scope struct {
	Start, End int // 0-based lines; End >= Start
	Name       string
	Parent     int // index of the enclosing scope in the list, -1 for none
}

// MaxScopeLines is the longest text Scopes looks at; a longer one has none.
const MaxScopeLines = 40000

// Scopes returns the scopes of t ordered by start line and, for equal
// starts, outermost first. It is linear in the number of lines.
func Scopes(t Text, r Rules) []Scope {
	r &^= Indent
	if r == 0 || t.Lines() > MaxScopeLines {
		return nil
	}
	m := newMachine(r, -1)
	var buf []byte
	for i, n := 0, t.Lines(); i < n; i++ {
		buf = t.Line(i, buf[:0])
		m.feed(i, buf)
	}
	m.finish()
	var out []Scope
	for i, rg := range m.out {
		k := m.kinds[i]
		if !scopeKind(k, r) {
			continue
		}
		start := rg.Start
		buf = t.Line(start, buf[:0])
		if k == kBrace {
			if len(bytes.TrimSpace(buf)) == 1 && start > 0 {
				// A brace on a line of its own belongs to the line above.
				for p := start - 1; p >= 0 && p >= start-3; p-- {
					buf = t.Line(p, buf[:0])
					if len(bytes.TrimSpace(buf)) > 0 {
						start = p
						break
					}
				}
			}
			if !braceScope(buf) {
				continue
			}
		}
		out = append(out, Scope{Start: start, End: rg.End, Name: scopeName(buf, k), Parent: -1})
	}
	sort.SliceStable(out, func(a, b int) bool {
		x, y := out[a], out[b]
		if x.Start != y.Start {
			return x.Start < y.Start
		}
		return x.End > y.End
	})
	var stack []int
	for i := range out {
		for len(stack) > 0 && out[stack[len(stack)-1]].End < out[i].Start {
			stack = stack[:len(stack)-1]
		}
		if len(stack) > 0 {
			out[i].Parent = stack[len(stack)-1]
		}
		stack = append(stack, i)
	}
	return out
}

// ScopeChain returns the indexes of the scopes of list that hold line,
// outermost first. list comes from Scopes.
func ScopeChain(list []Scope, line int, dst []int) []int {
	dst = dst[:0]
	j := sort.Search(len(list), func(i int) bool { return list[i].Start > line }) - 1
	for j >= 0 && list[j].End < line {
		j = list[j].Parent
	}
	for ; j >= 0; j = list[j].Parent {
		dst = append(dst, j)
	}
	for a, b := 0, len(dst)-1; a < b; a, b = a+1, b-1 {
		dst[a], dst[b] = dst[b], dst[a]
	}
	return dst
}

// scopeKind says whether a block of kind k names a scope. COMAL's TRAP
// (kBlock) and the asm blocks of BASIC are not scopes; Forth's code words are.
func scopeKind(k kind, r Rules) bool {
	switch k {
	case kLabel, kZone, kProc, kMacro, kScope, kStruct, kSub, kPasProc, kBrace:
		return true
	case kBlock:
		return r&Comal == 0
	case kAsm:
		return r&Forth != 0
	}
	return false
}

// braceScope tells whether the header of a brace region names something: a
// function (a call-like "name(...)" before the brace), a type (struct,
// class, namespace, enum, union), a block that is one word (Prog8's "main {")
// or one of the assembler directives with braces. A control statement (if,
// else, for, while, switch) is not a scope.
func braceScope(header []byte) bool {
	h := bytes.TrimSpace(header)
	h = stripLineComment(h)
	h = bytes.TrimSpace(bytes.TrimSuffix(h, []byte("{")))
	if len(h) == 0 {
		return false
	}
	w := fieldsN(h, 12)
	first := lower(w[0])
	switch first {
	case "if", "else", "for", "while", "do", "switch", "try", "catch", "finally", "case", "default", "return", "when", "repeat", "until", "forever", "unroll", "!if", "!ifdef", "!ifndef", "!for", "!while", "!do", "!else":
		return false
	case ".macro", ".function", ".namespace", ".pseudocommand", "!macro", "!zone", "!zn", ".proc", ".scope", ".block":
		return true
	}
	if h[0] == '}' || h[0] == '!' || h[0] == '.' || h[0] == '#' {
		return false
	}
	for _, x := range w {
		switch lower(x) {
		case "struct", "class", "namespace", "enum", "union", "interface", "trait", "impl", "module":
			return true
		}
	}
	if h[len(h)-1] == ')' && bytes.IndexByte(h, '(') > 0 {
		return true
	}
	// "sub name(args) -> type {" (Prog8) and "fn name() -> int {"
	if i := bytes.IndexByte(h, '('); i > 0 && bytes.Contains(h[i:], []byte(")")) {
		return true
	}
	return len(w) == 1 && isNameWord(w[0])
}

func isNameWord(b []byte) bool {
	for i, c := range b {
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9') {
			return false
		}
	}
	return len(b) > 0
}

// stripLineComment cuts a trailing ; or // comment (outside quotes).
func stripLineComment(b []byte) []byte {
	return stripComment(b, false)
}

// fieldsN splits b at blanks into at most n words.
func fieldsN(b []byte, n int) [][]byte {
	var out [][]byte
	i := 0
	for i < len(b) && len(out) < n {
		for i < len(b) && (b[i] == ' ' || b[i] == '\t') {
			i++
		}
		j := i
		for j < len(b) && b[j] != ' ' && b[j] != '\t' {
			j++
		}
		if j > i {
			out = append(out, b[i:j])
		}
		i = j
	}
	return out
}

func lower(b []byte) string {
	out := make([]byte, len(b))
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		out[i] = c
	}
	return string(out)
}

// nameWords are the words that come before the name of a scope.
var nameWords = map[string]bool{
	"sub": true, "proc": true, "function": true, "func": true, "procedure": true,
	"constructor": true, "destructor": true, "to": true, ":": true, ":noname": true,
	"code": true, "defcode": true, "fn": true, "def": true,
	"!zone": true, "!zn": true, "!macro": true, ".macro": true, ".proc": true,
	".block": true, ".scope": true, ".struct": true, ".function": true,
	".namespace": true, ".pseudocommand": true, ".segment": true,
	"class": true, "struct": true, "namespace": true, "enum": true, "union": true,
	"interface": true, "module": true, "trait": true, "impl": true,
}

// maxName bounds the length of a name taken from a header.
const maxName = 48

// scopeName finds the name of the scope whose header line is line.
func scopeName(line []byte, k kind) string {
	h := bytes.TrimSpace(stripLineComment(bytes.TrimSpace(line)))
	h = bytes.TrimSpace(bytes.TrimSuffix(h, []byte("{")))
	w := fieldsN(h, 16)
	// A COMAL or BASIC line number in front.
	for len(w) > 1 && allDigits(w[0]) {
		w = w[1:]
	}
	if len(w) == 0 {
		return ""
	}
	if k == kLabel {
		return nameOf(w[0])
	}
	for i, x := range w {
		kw := lower(x)
		if !nameWords[kw] {
			continue
		}
		// "name .proc" and "name: .proc": the label is the name.
		if i > 0 && (k == kProc || k == kBlock || k == kScope || k == kStruct || k == kMacro) && !nameWords[lower(w[0])] {
			return nameOf(w[0])
		}
		if i+1 < len(w) {
			return nameOf(w[i+1])
		}
		return kw
	}
	// A function: the words before the first "(".
	if p := bytes.IndexByte(h, '('); p > 0 {
		if n := nameOf(lastWordOf(h[:p])); n != "" {
			return n
		}
	}
	if len(w) > 0 {
		return nameOf(w[0])
	}
	return ""
}

func allDigits(b []byte) bool {
	for _, c := range b {
		if c < '0' || c > '9' {
			return false
		}
	}
	return len(b) > 0
}

// lastWordOf returns the last blank-separated word of b.
func lastWordOf(b []byte) []byte {
	b = bytes.TrimRight(b, " \t")
	i := bytes.LastIndexAny(b, " \t*&")
	return b[i+1:]
}

// nameOf takes the leading name characters of w: letters, digits and the
// characters that assemblers and languages allow inside names.
func nameOf(w []byte) string {
	n := 0
	for n < len(w) {
		c := w[n]
		if c == '_' || c == '.' || c == '@' || c == '$' || c == '~' || c == '#' || c == '%' || c == ':' || c == '\'' || c == '-' && n > 0 ||
			c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80 {
			n++
			continue
		}
		break
	}
	s := bytes.TrimRight(w[:n], ":")
	if len(s) > maxName {
		s = s[:maxName]
		for len(s) > 0 && !utf8.Valid(s) { // do not cut a character
			s = s[:len(s)-1]
		}
	}
	return string(s)
}
