package vim

import (
	"math/big"
	"strconv"
	"strings"
)

// The C64 objects and motions of the spec: il and al (a BASIC line with its
// number), ib and ab (a block of data lines), ]l and [l (labels), and Ctrl-A
// and Ctrl-X on $hex and %bin numbers.

// lineNumber returns the end of a BASIC line number at the start of the line
// starting at ls (after blanks), or ls when there is none.
func lineNumberEnd(d *text, ls int) int {
	p := firstNonBlank(d, ls)
	q := p
	for q < d.Len() && d.At(q) >= '0' && d.At(q) <= '9' {
		q++
	}
	if q == p {
		return ls
	}
	return q
}

// lineObject is il and al. il is the text of the line without its BASIC
// line number and the blanks around it; al is the whole line.
func (m *Machine) lineObject(d *text, off int, inner bool) (objRange, bool) {
	line := m.lineOf(off)
	if !inner {
		return objRange{l1: line, l2: line, kind: Linewise}, true
	}
	ls, le := lineStart(d, off), lineEnd(d, off)
	s := lineNumberEnd(d, ls)
	for s < le && isBlank(d.At(s)) {
		s++
	}
	e := le
	for e > s && isBlank(d.At(e-1)) {
		e--
	}
	return objRange{start: s, end: e}, true
}

// dataWords are the directives (and the BASIC statement) that make a line a
// data line, in lower case.
var dataWords = toSet("!byte", "!by", "!8", "!08", "!word", "!wo", "!16", "!24", "!32",
	"!text", "!tx", "!scr", "!pet", "!raw", "!fill", "!fi", "!hex", "!h",
	".byte", ".by", ".word", ".text", ".null", ".ptext", ".shift", ".char", ".addr",
	".rta", ".dword", ".long", ".fill", ".db", ".dw", ".dc.b", ".dc.w", ".dc", ".hex",
	".res", ".asciiz", ".dbyt", ".lobytes", ".hibytes", ".enc", ".screen",
	"byte", "word", "dc.b", "dc.w", "dc", "hex", ".bytes", "data")

// isDataLine reports whether the line starting at ls holds data: after an
// optional BASIC line number and label, a data directive or DATA.
func isDataLine(d *text, ls int) bool {
	basic := lineNumberEnd(d, ls) > ls
	le := lineEnd(d, ls)
	word := func(p int) (w string, end int) {
		for p < le && isBlank(d.At(p)) {
			p++
		}
		q := p
		for q < le && !isBlank(d.At(q)) && d.At(q) != ':' && d.At(q) != ';' {
			q++
		}
		return strings.ToLower(string(d.Slice(p, q))), q
	}
	p := lineNumberEnd(d, ls)
	w, q := word(p)
	switch {
	case w == "":
		return false
	case dataWords[w]:
		return true
	case basic && strings.HasPrefix(w, "data"):
		return true // DATA glued to its values, as petcat allows
	}
	// The first word may be a label: in the first column or with a colon.
	if basic || !(d.At(ls) != ' ' && d.At(ls) != '\t' || q < le && d.At(q) == ':') {
		return false
	}
	if q < le && d.At(q) == ':' {
		q++
	}
	w, _ = word(q)
	return dataWords[w]
}

// dataBlockObject is ib and ab: the data lines around off; ab adds the empty
// lines after the block.
func (m *Machine) dataBlockObject(d *text, off int, inner bool) (objRange, bool) {
	line := m.lineOf(off)
	is := func(l int) bool { return isDataLine(d, m.buf.LineStart(l)) }
	if !is(line) {
		return objRange{}, false
	}
	l1, l2 := line, line
	for l1 > 0 && is(l1-1) {
		l1--
	}
	last := m.lastLine()
	for l2 < last && is(l2+1) {
		l2++
	}
	if !inner {
		for l2 < last && emptyLine(d, m.buf.LineStart(l2+1)) {
			l2++
		}
	}
	return objRange{l1: l1, l2: l2, kind: Linewise}, true
}

// isLabelLine reports whether the line starting at ls defines a label: an
// identifier in the first column (ACME, 64tass, BASIC labels of .sbas) or a
// first word that ends with a colon (KickAssembler, ca65, C).
func isLabelLine(d *text, ls int) bool {
	le := lineEnd(d, ls)
	if ls >= le {
		return false
	}
	ident := func(c byte) bool {
		return c == '_' || c == '@' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.'
	}
	if c := d.At(ls); c == '_' || c == '@' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
		return true
	}
	p := firstNonBlank(d, ls)
	if p < le && d.At(p) == '.' {
		p++ // a local label of 64tass or ca65
	}
	q := p
	for q < le && ident(d.At(q)) {
		q++
	}
	return q > p && q < le && d.At(q) == ':' && !(q+1 < le && d.At(q+1) == ':')
}

// labelLine is ]l and [l: the n-th label line after (before) off.
func (m *Machine) labelLine(off, n int, fwd bool) (int, bool) {
	d := m.data()
	line := m.lineOf(off)
	last := m.lastLine()
	for i := 0; i < n; i++ {
		for {
			if fwd {
				line++
			} else {
				line--
			}
			if line < 0 || line > last {
				return 0, false
			}
			if isLabelLine(d, m.buf.LineStart(line)) {
				break
			}
		}
	}
	return m.buf.LineStart(line), true
}

// numToken is a number found by Ctrl-A: its bytes, its base and the length
// of its prefix ("$", "%", "0x", "0b" or the minus sign).
type numToken struct {
	start, end int
	base       int
	prefix     int
	neg        bool
}

// findNumber finds the number at or after off on its line.
func (m *Machine) findNumber(d *text, off, limit int) (numToken, bool) {
	ls, le := lineStart(d, off), lineEnd(d, off)
	if limit >= 0 {
		le = min(le, limit)
	}
	isHex := func(c byte) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }
	isBin := func(c byte) bool { return c == '0' || c == '1' }
	for p := ls; p < le; p++ {
		var t numToken
		c := d.At(p)
		switch {
		case c == '$' && p+1 < le && isHex(d.At(p+1)):
			t = numToken{start: p, base: 16, prefix: 1}
			t.end = p + 1
			for t.end < le && isHex(d.At(t.end)) {
				t.end++
			}
		case c == '%' && p+1 < le && isBin(d.At(p+1)) && (p == ls || !m.sh.Opt.isKeyword(d.At(p-1))):
			t = numToken{start: p, base: 2, prefix: 1}
			t.end = p + 1
			for t.end < le && isBin(d.At(t.end)) {
				t.end++
			}
		case c == '0' && p+2 < le && (d.At(p+1) == 'x' || d.At(p+1) == 'X') && isHex(d.At(p+2)):
			t = numToken{start: p, base: 16, prefix: 2}
			t.end = p + 2
			for t.end < le && isHex(d.At(t.end)) {
				t.end++
			}
		case c == '0' && p+2 < le && (d.At(p+1) == 'b' || d.At(p+1) == 'B') && isBin(d.At(p+2)):
			t = numToken{start: p, base: 2, prefix: 2}
			t.end = p + 2
			for t.end < le && isBin(d.At(t.end)) {
				t.end++
			}
		case c >= '0' && c <= '9':
			t = numToken{start: p, base: 10}
			if p > ls && d.At(p-1) == '-' && (p-1 == ls || !m.sh.Opt.isKeyword(d.At(p-2))) {
				t.start, t.prefix, t.neg = p-1, 1, true
			}
			t.end = p
			for t.end < le && d.At(t.end) >= '0' && d.At(t.end) <= '9' {
				t.end++
			}
		default:
			continue
		}
		if t.end > off {
			return t, true
		}
		p = t.end - 1
	}
	return numToken{}, false
}

// maxDigits bounds the digits Ctrl-A works on.
const maxDigits = 64

// addToNumber adds delta to the number t and returns its new text.
func addToNumber(d *text, t numToken, delta int) (string, bool) {
	digits := string(d.Slice(t.start+t.prefix, t.end))
	if len(digits) > maxDigits {
		return "", false
	}
	v, ok := new(big.Int).SetString(digits, t.base)
	if !ok {
		return "", false
	}
	if t.neg {
		v.Neg(v)
	}
	v.Add(v, big.NewInt(int64(delta)))
	prefix := string(d.Slice(t.start, t.start+t.prefix))
	switch t.base {
	case 10:
		s := v.String()
		neg := strings.HasPrefix(s, "-")
		s = strings.TrimPrefix(s, "-")
		if len(digits) > 1 && digits[0] == '0' && len(s) < len(digits) {
			s = strings.Repeat("0", len(digits)-len(s)) + s
		}
		if neg {
			s = "-" + s
		}
		return s, true
	}
	// $hex and %bin are unsigned and keep their width: below zero they wrap
	// within it, as a byte or word does on the C64.
	if v.Sign() < 0 {
		mod := new(big.Int).Exp(big.NewInt(int64(t.base)), big.NewInt(int64(len(digits))), nil)
		v.Mod(v, mod)
	}
	s := v.Text(t.base)
	if t.base == 16 && strings.ToUpper(digits) == digits && strings.ToLower(digits) != digits {
		s = strings.ToUpper(s)
	}
	if len(s) < len(digits) {
		s = strings.Repeat("0", len(digits)-len(s)) + s
	}
	return prefix + s, true
}

// increment is Ctrl-A (delta > 0) and Ctrl-X at off; it returns the offset of
// the last character of the new number.
func (m *Machine) increment(off, delta, limit int) (int, bool) {
	d := m.data()
	t, ok := m.findNumber(d, off, limit)
	if !ok {
		return off, false
	}
	text, ok := addToNumber(d, t, delta)
	if !ok {
		return off, false
	}
	m.h.Edit(t.start, t.end, []byte(text))
	return t.start + len(text) - 1, true
}

// itoa is strconv.Itoa, short.
func itoa(n int) string { return strconv.Itoa(n) }
