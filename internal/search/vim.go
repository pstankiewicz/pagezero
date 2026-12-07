package search

import (
	"regexp"
	"strconv"
	"strings"
)

// Vim patterns.
//
// The Vim mode of the editor takes search patterns in Vim's own syntax ("\(",
// "\|", "\<", "\{-}", "\v" and so on). TranslateVim turns such a pattern into
// RE2 syntax for Compile, so Vim's search and substitute use the same linear
// engine as the find bar. What RE2 cannot do (back references, look-around,
// "\%[" optional sequences, "\&" branches) is refused with a VimError that
// names it, instead of being approximated. The translation is one pass over
// the pattern.

// VimErrorKind says why a Vim pattern was refused.
type VimErrorKind uint8

const (
	// VimBackref is a back reference ("\1") in a pattern: RE2 has none.
	VimBackref VimErrorKind = iota + 1
	// VimLookaround is "\@=", "\@!", "\@<=", "\@<!" or "\@>".
	VimLookaround
	// VimUnsupported is another item RE2 cannot express; Item names it.
	VimUnsupported
	// VimUnmatched is an unmatched "\(" or "\)"; Item names it.
	VimUnmatched
	// VimInvalid is a pattern RE2 rejects after the translation.
	VimInvalid
	// VimTooLong is a pattern over MaxPattern bytes.
	VimTooLong
)

// VimError is the error of TranslateVim.
type VimError struct {
	Kind VimErrorKind
	Item string // the offending item, as typed
}

func (e *VimError) Error() string {
	switch e.Kind {
	case VimBackref:
		return "search: back references are not supported: " + e.Item
	case VimLookaround:
		return "search: look-around is not supported: " + e.Item
	case VimUnmatched:
		return "search: unmatched " + e.Item
	case VimInvalid:
		return "search: invalid pattern: " + e.Item
	case VimTooLong:
		return "search: pattern too long"
	}
	return "search: not supported: " + e.Item
}

// VimCase is the case rule a pattern asks for with "\c" or "\C".
type VimCase uint8

const (
	VimCaseDefault VimCase = iota // as the options say
	VimCaseIgnore                 // \c
	VimCaseMatch                  // \C
)

// VimPattern is a Vim pattern in RE2 syntax.
type VimPattern struct {
	Expr string
	Case VimCase
	// Group is the RE2 group of the part between "\zs" and "\ze", which is
	// what the pattern matches; 0 when the pattern has neither.
	Group int
	// Groups maps Vim's group numbers to RE2's: Groups[n] is the RE2 group
	// of "\n" in a replacement (Groups[0] is 0, the whole match).
	Groups []int
	// Upper reports a capital letter in the pattern outside escapes (for
	// 'smartcase').
	Upper bool
}

type vimMagic uint8

const (
	veryMagic vimMagic = iota
	magic
	noMagic
	veryNoMagic
)

// TranslateVim translates a Vim pattern. lastSub is the replacement of the
// last substitute, which "~" stands for.
func TranslateVim(pat, lastSub string) (VimPattern, error) {
	if len(pat) > MaxPattern {
		return VimPattern{}, &VimError{Kind: VimTooLong}
	}
	t := vimTr{src: pat, mode: magic, lastSub: lastSub}
	if err := t.run(); err != nil {
		return VimPattern{}, err
	}
	return t.result()
}

type vimTr struct {
	src     string
	i       int
	mode    vimMagic
	lastSub string
	out     strings.Builder
	vp      VimPattern

	depth int   // open groups
	opens []int // output offsets of the capture groups, in order
	zs    int   // output offset of \zs, -1 for none
	ze    int   // output offset of \ze, -1 for none
	// atStart: the next item is at the start of a branch, where "^" is an
	// anchor and "*" a literal.
	atStart bool
	// badZ: \zs or \ze inside a group or twice; topAlt: a "\|" outside
	// groups. Either makes \zs and \ze impossible to express with a group.
	badZ, topAlt bool
}

// token is one item of the pattern: a character and whether it carries its
// special meaning in the current magic mode.
func (t *vimTr) next() (c byte, special, ok bool) {
	if t.i >= len(t.src) {
		return 0, false, false
	}
	c = t.src[t.i]
	if c == '\\' && t.i+1 < len(t.src) {
		c = t.src[t.i+1]
		t.i += 2
		return c, t.escapedSpecial(c), true
	}
	t.i++
	return c, t.plainSpecial(c), true
}

// plainSpecial reports whether a character without a backslash is special.
func (t *vimTr) plainSpecial(c byte) bool {
	switch t.mode {
	case veryMagic:
		return !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c >= 0x80)
	case magic:
		return strings.IndexByte("^$.*[~", c) >= 0
	case noMagic:
		return c == '^' || c == '$'
	}
	return false
}

// escapedSpecial reports whether a character after a backslash is special.
func (t *vimTr) escapedSpecial(c byte) bool {
	if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' {
		return true // classes, \zs, \1 ... in every mode
	}
	switch t.mode {
	case veryMagic:
		return false
	case magic:
		return strings.IndexByte("()|{+?=@%<>&", c) >= 0
	}
	return strings.IndexByte("()|{+?=@%<>&.*[~", c) >= 0
}

func (t *vimTr) lit(c byte) {
	t.out.WriteString(regexp.QuoteMeta(string([]byte{c})))
	t.atStart = false
}

func (t *vimTr) emit(s string) {
	t.out.WriteString(s)
	t.atStart = false
}

func (t *vimTr) run() error {
	t.zs, t.ze = -1, -1
	t.atStart = true
	for {
		start := t.i
		c, special, ok := t.next()
		if !ok {
			break
		}
		escaped := t.src[start] == '\\' && t.i-start == 2
		if !special {
			if c >= 'A' && c <= 'Z' && !escaped {
				t.vp.Upper = true
			}
			if c >= 0x80 {
				// Copy a multi-byte character whole.
				j := t.i
				for j < len(t.src) && t.src[j]&0xC0 == 0x80 {
					j++
				}
				t.emit(regexp.QuoteMeta(t.src[t.i-1 : j]))
				t.i = j
				continue
			}
			t.lit(c)
			continue
		}
		if escaped && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			if err := t.class(c, start); err != nil {
				return err
			}
			continue
		}
		if err := t.op(c, start); err != nil {
			return err
		}
	}
	if t.depth > 0 {
		return &VimError{Kind: VimUnmatched, Item: `\(`}
	}
	if t.badZ || t.topAlt && (t.zs >= 0 || t.ze >= 0) {
		return &VimError{Kind: VimUnsupported, Item: `\zs`}
	}
	return nil
}

// op handles a special punctuation character.
func (t *vimTr) op(c byte, start int) error {
	switch c {
	case '^':
		if t.atStart {
			t.out.WriteString("^")
			return nil // still at the start: "^*" is a literal star
		}
		t.lit('^')
	case '$':
		if t.atEnd() {
			t.emit("$")
		} else {
			t.lit('$')
		}
	case '.':
		t.emit(".")
	case '*':
		if t.atStart {
			t.lit('*')
		} else {
			t.out.WriteString("*")
		}
	case '+':
		if t.atStart {
			t.lit('+')
		} else {
			t.out.WriteString("+")
		}
	case '?', '=':
		if t.atStart {
			t.lit(c)
		} else {
			t.out.WriteString("?")
		}
	case '{':
		return t.brace(start)
	case '(':
		t.opens = append(t.opens, t.out.Len())
		t.out.WriteString("(")
		t.depth++
		t.atStart = true
	case ')':
		if t.depth == 0 {
			return &VimError{Kind: VimUnmatched, Item: `\)`}
		}
		t.depth--
		t.emit(")")
	case '|':
		if t.depth == 0 {
			t.topAlt = true
		}
		t.out.WriteString("|")
		t.atStart = true
	case '<', '>':
		t.out.WriteString(`\b`)
	case '[':
		return t.bracket(false, start)
	case '~':
		for i := 0; i < len(t.lastSub); i++ {
			t.lit(t.lastSub[i])
		}
	case '@':
		end := t.i
		for end < len(t.src) && end < t.i+3 && strings.IndexByte("<=!>", t.src[end]) >= 0 {
			end++
		}
		return &VimError{Kind: VimLookaround, Item: t.src[start:end]}
	case '%':
		return t.percent(start)
	case '&':
		return &VimError{Kind: VimUnsupported, Item: t.src[start:t.i]}
	default:
		t.lit(c)
	}
	return nil
}

// atEnd reports whether a "$" just read ends a branch.
func (t *vimTr) atEnd() bool {
	rest := t.src[t.i:]
	if rest == "" {
		return true
	}
	switch t.mode {
	case veryMagic:
		return rest[0] == '|' || rest[0] == ')' || strings.HasPrefix(rest, `\n`)
	default:
		return strings.HasPrefix(rest, `\|`) || strings.HasPrefix(rest, `\)`) || strings.HasPrefix(rest, `\n`)
	}
}

// class handles a backslash and a letter or digit.
func (t *vimTr) class(c byte, start int) error {
	if cl, ok := vimClasses[c]; ok {
		t.emit(cl)
		return nil
	}
	return t.escape(c, start)
}

// vimClasses are the character classes of "\s", "\d" and the like. A negated
// class excludes the line break, which Vim's classes never match.
var vimClasses = map[byte]string{
	's': `[ \t]`, 'S': `[^ \t\n]`,
	'd': `[0-9]`, 'D': `[^0-9\n]`,
	'w': `[0-9A-Za-z_]`, 'W': `[^0-9A-Za-z_\n]`,
	'a': `[A-Za-z]`, 'A': `[^A-Za-z\n]`,
	'l': `[a-z]`, 'L': `[^a-z\n]`,
	'u': `[A-Z]`, 'U': `[^A-Z\n]`,
	'x': `[0-9A-Fa-f]`, 'X': `[^0-9A-Fa-f\n]`,
	'o': `[0-7]`, 'O': `[^0-7\n]`,
	'h': `[A-Za-z_]`, 'H': `[^A-Za-z_\n]`,
	'i': `[0-9A-Za-z_\x{80}-\x{10FFFF}]`, 'I': `[A-Za-z_\x{80}-\x{10FFFF}]`,
	'k': `[0-9A-Za-z_\x{80}-\x{10FFFF}]`, 'K': `[A-Za-z_\x{80}-\x{10FFFF}]`,
	'f': `[0-9A-Za-z_./\\:~+,#$%-]`, 'F': `[A-Za-z_./\\:~+,#$%-]`,
	'p': `[[:print:]\x{80}-\x{10FFFF}]`, 'P': `[[:print:]\x{80}-\x{10FFFF}]`,
}

// escape handles a backslash and a letter or digit that is not a class.
func (t *vimTr) escape(c byte, start int) error {
	switch c {
	case 'n':
		t.emit(`\n`)
	case 't':
		t.emit(`\t`)
	case 'e':
		t.emit(`\x1b`)
	case 'r':
		t.emit(`\r`)
	case 'b':
		t.emit(`\x08`)
	case 'c':
		t.vp.Case = VimCaseIgnore
	case 'C':
		t.vp.Case = VimCaseMatch
	case 'v':
		t.mode = veryMagic
	case 'm':
		t.mode = magic
	case 'M':
		t.mode = noMagic
	case 'V':
		t.mode = veryNoMagic
	case 'z':
		if t.i >= len(t.src) {
			return &VimError{Kind: VimUnsupported, Item: `\z`}
		}
		z := t.src[t.i]
		t.i++
		switch z {
		case 's':
			if t.depth > 0 || t.zs >= 0 {
				t.badZ = true
			}
			t.zs = t.out.Len()
		case 'e':
			if t.depth > 0 || t.ze >= 0 {
				t.badZ = true
			}
			t.ze = t.out.Len()
		default:
			return &VimError{Kind: VimUnsupported, Item: t.src[start:t.i]}
		}
	case '_':
		return t.underscore(start)
	default:
		if c >= '1' && c <= '9' {
			return &VimError{Kind: VimBackref, Item: t.src[start:t.i]}
		}
		if c == '0' {
			return &VimError{Kind: VimUnsupported, Item: t.src[start:t.i]}
		}
		// Any other escaped letter: Vim reserves it; RE2 cannot know it.
		return &VimError{Kind: VimUnsupported, Item: t.src[start:t.i]}
	}
	return nil
}

// vimNLClasses are the bodies of the classes of "\_s", "\_d" and the like.
var vimNLClasses = map[byte]string{
	's': ` \t`, 'S': `^ \t`, 'd': `0-9`, 'D': `^0-9`, 'w': `0-9A-Za-z_`, 'W': `^0-9A-Za-z_`,
	'a': `A-Za-z`, 'A': `^A-Za-z`, 'l': `a-z`, 'L': `^a-z`, 'u': `A-Z`, 'U': `^A-Z`,
	'x': `0-9A-Fa-f`, 'X': `^0-9A-Fa-f`, 'o': `0-7`, 'O': `^0-7`, 'h': `A-Za-z_`, 'H': `^A-Za-z_`,
	'i': `0-9A-Za-z_\x{80}-\x{10FFFF}`, 'k': `0-9A-Za-z_\x{80}-\x{10FFFF}`,
}

// underscore handles "\_x": a class that also matches a line break.
func (t *vimTr) underscore(start int) error {
	if t.i >= len(t.src) {
		return &VimError{Kind: VimUnsupported, Item: `\_`}
	}
	c := t.src[t.i]
	t.i++
	switch c {
	case '.':
		t.emit(`(?s:.)`)
		return nil
	case '^':
		t.emit(`^`)
		return nil
	case '$':
		t.emit(`$`)
		return nil
	case '[':
		return t.bracket(true, start)
	}
	cl, ok := vimNLClasses[c]
	if !ok {
		return &VimError{Kind: VimUnsupported, Item: t.src[start:t.i]}
	}
	if strings.HasPrefix(cl, "^") {
		// A negated class that matches a line break as well: everything but
		// the class, newline included.
		t.emit(`[` + cl + `]`)
		return nil
	}
	t.emit(`[` + cl + `\n]`)
	return nil
}

// brace handles "\{n,m}" and its lazy form "\{-n,m}".
func (t *vimTr) brace(start int) error {
	if t.atStart {
		return &VimError{Kind: VimInvalid, Item: t.src[start:min(t.i+1, len(t.src))]}
	}
	j := t.i
	for j < len(t.src) && t.src[j] != '}' && j-t.i < 24 {
		j++
	}
	if j >= len(t.src) || t.src[j] != '}' {
		return &VimError{Kind: VimInvalid, Item: t.src[start:j]}
	}
	body := t.src[t.i:j]
	body = strings.TrimSuffix(body, `\`) // "\{n,m\}" is allowed too
	t.i = j + 1
	lazy := strings.HasPrefix(body, "-")
	body = strings.TrimPrefix(body, "-")
	var q string
	lo, hi, comma := body, "", false
	if k := strings.IndexByte(body, ','); k >= 0 {
		lo, hi, comma = body[:k], body[k+1:], true
	}
	for _, s := range []string{lo, hi} {
		for k := 0; k < len(s); k++ {
			if s[k] < '0' || s[k] > '9' {
				return &VimError{Kind: VimInvalid, Item: t.src[start:t.i]}
			}
		}
		if n, err := strconv.Atoi(s); s != "" && (err != nil || n > 1000) {
			return &VimError{Kind: VimInvalid, Item: t.src[start:t.i]}
		}
	}
	switch {
	case lo == "" && hi == "":
		q = "*"
	case !comma:
		q = "{" + lo + "}"
	case lo == "":
		q = "{0," + hi + "}"
	default:
		q = "{" + lo + "," + hi + "}"
	}
	if lazy && q != "{"+lo+"}" {
		q += "?"
	}
	t.out.WriteString(q)
	return nil
}

// bracket copies a character class "[...]". Without its closing "]" the "["
// is a literal, as in Vim.
func (t *vimTr) bracket(newline bool, start int) error {
	j := t.i
	if j < len(t.src) && t.src[j] == '^' {
		j++
	}
	if j < len(t.src) && t.src[j] == ']' {
		j++
	}
	end := -1
	for k := j; k < len(t.src); k++ {
		switch t.src[k] {
		case '\\':
			k++
		case '[':
			if k+1 < len(t.src) && t.src[k+1] == ':' {
				if e := strings.Index(t.src[k+2:], ":]"); e >= 0 {
					k += 2 + e + 1
				}
			}
		case ']':
			end = k
		}
		if end >= 0 {
			break
		}
	}
	if end < 0 {
		if newline {
			return &VimError{Kind: VimInvalid, Item: t.src[start:]}
		}
		t.lit('[')
		return nil
	}
	body := t.src[t.i:end]
	t.i = end + 1
	var b strings.Builder
	b.WriteByte('[')
	k := 0
	neg := false
	if strings.HasPrefix(body, "^") {
		b.WriteByte('^')
		k = 1
		neg = true
	}
	for ; k < len(body); k++ {
		c := body[k]
		switch {
		case c == '\\' && k+1 < len(body):
			k++
			switch d := body[k]; d {
			case 'e':
				b.WriteString(`\x1b`)
			case 't':
				b.WriteString(`\t`)
			case 'r':
				b.WriteString(`\r`)
			case 'n':
				b.WriteString(`\n`)
			case 'b':
				b.WriteString(`\x08`)
			case '\\', ']', '^', '-':
				b.WriteByte('\\')
				b.WriteByte(d)
			case 'd', 'o', 'x', 'u', 'U':
				r, n, ok := vimNumChar(body[k:])
				if !ok {
					b.WriteString(`\\`)
					b.WriteString(regexp.QuoteMeta(string(d)))
					continue
				}
				b.WriteString(`\x{` + strconv.FormatInt(int64(r), 16) + `}`)
				k += n - 1
			default:
				// An unknown escape is a backslash and the character.
				b.WriteString(`\\`)
				b.WriteString(regexp.QuoteMeta(string(d)))
			}
		case c == '[' && k+1 < len(body) && body[k+1] == ':':
			e := strings.Index(body[k:], ":]")
			if e < 0 {
				b.WriteString(`\[`)
				continue
			}
			b.WriteString(body[k : k+e+2])
			k += e + 1
		case c == '[' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	// Vim's classes match a line break only when asked for (\_[), and a
	// negated class of RE2 would match one.
	if newline != neg {
		b.WriteString(`\n`)
	}
	b.WriteByte(']')
	t.emit(b.String())
	return nil
}

// vimNumChar reads "d123", "o17", "x2a", "u20ac" or "U0001f600" (the part of
// "\%d123" after the "%") and returns the character and the bytes read.
func vimNumChar(s string) (r rune, n int, ok bool) {
	if s == "" {
		return 0, 0, false
	}
	base, maxDigits := 10, 10
	switch s[0] {
	case 'd':
	case 'o':
		base, maxDigits = 8, 11
	case 'x':
		base, maxDigits = 16, 2
	case 'u':
		base, maxDigits = 16, 4
	case 'U':
		base, maxDigits = 16, 8
	default:
		return 0, 0, false
	}
	j := 1
	for j < len(s) && j-1 < maxDigits && digitIn(s[j], base) {
		j++
	}
	if j == 1 {
		return 0, 0, false
	}
	v, err := strconv.ParseInt(s[1:j], base, 32)
	if err != nil || v > 0x10FFFF || v < 0 {
		return 0, 0, false
	}
	return rune(v), j, true
}

func digitIn(c byte, base int) bool {
	switch {
	case c >= '0' && c <= '7':
		return true
	case c == '8' || c == '9':
		return base >= 10
	case c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F':
		return base == 16
	}
	return false
}

// percent handles the "\%" items.
func (t *vimTr) percent(start int) error {
	if t.i >= len(t.src) {
		return &VimError{Kind: VimUnsupported, Item: t.src[start:]}
	}
	c := t.src[t.i]
	switch c {
	case '(':
		t.i++
		t.out.WriteString("(?:")
		t.depth++
		t.opens = append(t.opens, -1) // not a capture: no number
		t.atStart = true
		return nil
	case '^':
		t.i++
		t.emit(`\A`)
		return nil
	case '$':
		t.i++
		t.emit(`\z`)
		return nil
	case 'd', 'o', 'x', 'u', 'U':
		r, n, ok := vimNumChar(t.src[t.i:])
		if !ok {
			return &VimError{Kind: VimInvalid, Item: t.src[start:min(t.i+1, len(t.src))]}
		}
		t.i += n
		t.emit(`\x{` + strconv.FormatInt(int64(r), 16) + `}`)
		return nil
	}
	end := t.i + 1
	if c >= '0' && c <= '9' || c == '<' || c == '>' {
		// "\%23l", "\%<5c" and the like: the number and its letter.
		for end < len(t.src) && end-t.i < 8 && (t.src[end] >= '0' && t.src[end] <= '9' || t.src[end] == '<' || t.src[end] == '>') {
			end++
		}
		end = min(end+1, len(t.src))
	}
	return &VimError{Kind: VimUnsupported, Item: t.src[start:end]}
}

// result builds the expression with the \zs ... \ze group and the group map.
func (t *vimTr) result() (VimPattern, error) {
	expr := t.out.String()
	vp := t.vp
	// The capture groups by output offset; \(...\) only ("\%(" has -1).
	var caps []int
	for _, o := range t.opens {
		if o >= 0 {
			caps = append(caps, o)
		}
	}
	if len(caps) > 9 {
		return VimPattern{}, &VimError{Kind: VimInvalid, Item: `\(`}
	}
	zsAt := -1
	if t.zs >= 0 || t.ze >= 0 {
		s, e := t.zs, t.ze
		if s < 0 {
			s = 0
		}
		if e < 0 {
			e = len(expr)
		}
		if e < s {
			e = s
		}
		expr = expr[:s] + "(" + expr[s:e] + ")" + expr[e:]
		zsAt = s
	}
	vp.Groups = make([]int, len(caps)+1)
	for k, o := range caps {
		idx := k + 1
		if zsAt >= 0 && o >= zsAt {
			idx++
		}
		vp.Groups[k+1] = idx
	}
	if zsAt >= 0 {
		n := 1
		for _, o := range caps {
			if o < zsAt {
				n++
			}
		}
		vp.Group = n
	}
	if _, err := regexp.Compile("(?m)" + expr); err != nil {
		return VimPattern{}, &VimError{Kind: VimInvalid, Item: t.src}
	}
	vp.Expr = expr
	return vp, nil
}

// EscapeVim quotes text for a Vim pattern in magic mode (for "*" and "#").
func EscapeVim(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if strings.IndexByte(`\^$.*[~/?`, c) >= 0 {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

// Each calls f with the submatch indexes of every match of data that starts
// in [from, to), in order, empty matches included, until f returns false.
// Matches are found as in a search of the whole text, so anchors and word
// boundaries see what is before from. The text is scanned once (with a
// geometric number of restarts), so a call is linear in the text.
func (m *Matcher) Each(data []byte, from, to int, f func(loc []int) bool) {
	from = max(from, 0)
	to = min(to, len(data)+1)
	if from > len(data) || from >= to {
		return
	}
	base := from
	if m.context {
		base = lineStart(data, from)
	}
	done := 0
	for n := 64; ; n *= 4 {
		locs := m.all(data[base:], n, true)
		for i := done; i < len(locs); i++ {
			l := locs[i]
			s := base + l[0]
			if s < from {
				continue
			}
			if s >= to {
				return
			}
			if !f(shifted(l, base)) {
				return
			}
		}
		done = len(locs)
		if len(locs) < n {
			return
		}
	}
}
