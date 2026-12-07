package vim

import (
	"bytes"
	"strings"
)

// objRange is what a text object selects: bytes [start, end) for a
// characterwise object, lines l1..l2 for a linewise one.
type objRange struct {
	start, end int
	l1, l2     int
	kind       RegKind
}

var textObjects = toSet("iw", "aw", "iW", "aW", "is", "as", "ip", "ap",
	"i(", "a(", "i)", "a)", "i{", "a{", "i}", "a}", "iB", "aB",
	"i[", "a[", "i]", "a]", "i<", "a<", "i>", "a>", `i"`, `a"`, "i'", "a'", "i`", "a`",
	"it", "at", "il", "al", "ib", "ab")

func isTextObject(name string) bool { return textObjects[name] }

// textObject selects the object name around off (count times).
func (m *Machine) textObject(name string, count int, off int) (objRange, bool) {
	d := m.data()
	n := max(count, 1)
	inner := name[0] == 'i'
	switch name[1:] {
	case "w", "W":
		return m.wordObject(d, off, n, inner, name[1] == 'W')
	case "s":
		return m.sentenceObject(d, off, inner)
	case "p":
		return m.paragraphObject(d, off, n, inner)
	case "(", ")":
		return bracketObject(d, off, n, '(', ')', inner)
	case "{", "}", "B":
		return bracketObject(d, off, n, '{', '}', inner)
	case "[", "]":
		return bracketObject(d, off, n, '[', ']', inner)
	case "<", ">":
		return bracketObject(d, off, n, '<', '>', inner)
	case `"`, "'", "`":
		return quoteObject(d, off, name[1], inner)
	case "t":
		return tagObject(d, off, n, inner)
	case "l":
		return m.lineObject(d, off, inner)
	case "b":
		return m.dataBlockObject(d, off, inner)
	}
	return objRange{}, false
}

// wordObject is iw, aw, iW and aW, within the line.
func (m *Machine) wordObject(d *text, off, n int, inner, big bool) (objRange, bool) {
	ls, le := lineStart(d, off), lineEnd(d, off)
	if ls == le {
		return objRange{}, false
	}
	off = min(off, prevRune(d, le))
	cls := func(p int) int { return m.charClass(d.At(p), big) }
	runStart := func(p int) int {
		c := cls(p)
		for p > ls && cls(p-1) == c {
			p--
		}
		return p
	}
	runEnd := func(p int) int { // exclusive
		c := cls(p)
		for p < le && cls(p) == c {
			p = nextRune(d, p)
		}
		return p
	}
	start := runStart(off)
	end := off
	if inner {
		for i := 0; i < n && end < le; i++ {
			end = runEnd(end)
		}
		return objRange{start: start, end: end}, true
	}
	onBlank := cls(off) == 0
	end = off
	for i := 0; i < n && end < le; i++ {
		if onBlank {
			end = runEnd(end) // the blanks, then the word
			if end < le {
				end = runEnd(end)
			}
			continue
		}
		end = runEnd(end) // the word, then the blanks after it
		if end < le && cls(end) == 0 {
			end = runEnd(end)
		} else if i == 0 && !onBlank && start > ls && cls(start-1) == 0 {
			// No blanks after the word: take those before it.
			start = runStart(start - 1)
		}
	}
	return objRange{start: start, end: end}, true
}

// sentenceObject is is and as.
func (m *Machine) sentenceObject(d *text, off int, inner bool) (objRange, bool) {
	if d.Len() == 0 {
		return objRange{}, false
	}
	start := m.sentence(d, min(off+1, d.Len()), 1, false)
	if start > off {
		start = off
	}
	end := m.sentence(d, start, 1, true)
	if end <= start {
		end = d.Len()
	}
	if end == clampNormal(d, d.Len()) && end < d.Len() {
		end = d.Len()
	}
	e := end
	for e > start && (isBlank(d.At(e-1)) || d.At(e-1) == '\n') {
		e--
	}
	if inner {
		return objRange{start: start, end: e}, e > start
	}
	return objRange{start: start, end: end}, end > start
}

// paragraphObject is ip and ap: a run of lines that are all empty or all
// not; ap adds the empty lines after (or before) it.
func (m *Machine) paragraphObject(d *text, off, n int, inner bool) (objRange, bool) {
	line := m.lineOf(off)
	last := m.lastLine()
	blank := func(l int) bool { return emptyLine(d, m.buf.LineStart(l)) }
	l1 := line
	kind := blank(line)
	for l1 > 0 && blank(l1-1) == kind {
		l1--
	}
	l2 := line
	for i := 0; i < n; i++ {
		if i > 0 {
			if l2 >= last {
				break
			}
			l2++
			kind = blank(l2)
		}
		for l2 < last && blank(l2+1) == kind {
			l2++
		}
		if !inner && !kind && i == n-1 {
			if l2 < last {
				for l2 < last && blank(l2+1) {
					l2++
				}
			} else {
				for l1 > 0 && blank(l1-1) {
					l1--
				}
			}
		}
	}
	return objRange{l1: l1, l2: l2, kind: Linewise}, true
}

// bracketObject is i( a( and the other bracket pairs: the n-th pair around
// off. The inner object of a block whose brackets stand on lines of their own
// is the lines between them.
func bracketObject(d *text, off, n int, open, close byte, inner bool) (objRange, bool) {
	if off < d.Len() && d.At(off) == close {
		off-- // on the closing bracket: its pair
	}
	o := -1
	depth := 0
	found := 0
	for q := min(off, d.Len()-1); q >= 0; q-- {
		switch d.At(q) {
		case close:
			depth++
		case open:
			if depth == 0 {
				found++
				if found == n {
					o = q
				}
			} else {
				depth--
			}
		}
		if o >= 0 {
			break
		}
	}
	if o < 0 {
		return objRange{}, false
	}
	c := -1
	depth = 0
	for q := o + 1; q < d.Len(); q++ {
		if d.At(q) == open {
			depth++
		} else if d.At(q) == close {
			if depth == 0 {
				c = q
				break
			}
			depth--
		}
	}
	if c < 0 {
		return objRange{}, false
	}
	if !inner {
		return objRange{start: o, end: c + 1}, true
	}
	s, e := o+1, c
	if s < e && d.At(s) == '\n' {
		s++
	}
	if ls := lineStart(d, e); ls > s && len(bytes.Trim(d.Slice(ls, e), " \t")) == 0 {
		e = ls
	}
	return objRange{start: s, end: e}, true
}

// quoteObject is i" a" and the other quotes, within the line. A backslash
// escapes a quote.
func quoteObject(d *text, off int, q byte, inner bool) (objRange, bool) {
	ls, le := lineStart(d, off), lineEnd(d, off)
	var quotes []int
	for i := ls; i < le; i++ {
		if d.At(i) == '\\' {
			i++
			continue
		}
		if d.At(i) == q {
			quotes = append(quotes, i)
		}
	}
	o, c := -1, -1
	for k := 0; k+1 < len(quotes); k += 2 {
		if off >= quotes[k] && off <= quotes[k+1] {
			o, c = quotes[k], quotes[k+1]
			break
		}
	}
	if o < 0 {
		// After the cursor: the first pair that follows it.
		for k := 0; k+1 < len(quotes); k += 2 {
			if quotes[k] > off {
				o, c = quotes[k], quotes[k+1]
				break
			}
		}
	}
	if o < 0 {
		return objRange{}, false
	}
	if inner {
		return objRange{start: o + 1, end: c}, true
	}
	s, e := o, c+1
	if e < le && isBlank(d.At(e)) {
		for e < le && isBlank(d.At(e)) {
			e++
		}
	} else {
		for s > ls && isBlank(d.At(s-1)) {
			s--
		}
	}
	return objRange{start: s, end: e}, true
}

// maxTagScan bounds the text the tag object reads.
const maxTagScan = 1 << 20

// tagObject is it and at: the n-th pair of <tag> and </tag> around off.
func tagObject(d *text, off, n int, inner bool) (objRange, bool) {
	if d.Len() > maxTagScan {
		return objRange{}, false
	}
	type tag struct {
		name       string
		start, end int // the tag's own bytes
	}
	type pair struct{ open, close tag }
	var stack []tag
	var pairs []pair
	for i := 0; i < d.Len(); i++ {
		if d.At(i) != '<' {
			continue
		}
		j := bytes.IndexByte(d.Slice(i, d.Len()), '>')
		if j < 0 {
			break
		}
		body := string(d.Slice(i+1, i+j))
		end := i + j + 1
		switch {
		case body == "" || body[0] == '!' || body[0] == '?' || strings.HasSuffix(body, "/"):
		case body[0] == '/':
			name := strings.TrimSpace(body[1:])
			for k := len(stack) - 1; k >= 0; k-- {
				if strings.EqualFold(stack[k].name, name) {
					pairs = append(pairs, pair{stack[k], tag{name, i, end}})
					stack = stack[:k]
					break
				}
			}
		default:
			name := body
			if k := strings.IndexAny(name, " \t\n"); k >= 0 {
				name = name[:k]
			}
			stack = append(stack, tag{name, i, end})
		}
		i = end - 1
	}
	// The innermost pairs around off, innermost first.
	var around []pair
	for _, p := range pairs {
		if p.open.start <= off && off < p.close.end {
			around = append(around, p)
		}
	}
	if len(around) < n {
		return objRange{}, false
	}
	// Pairs close innermost first, so the order of around is inside out.
	p := around[n-1]
	if inner {
		return objRange{start: p.open.end, end: p.close.start}, true
	}
	return objRange{start: p.open.start, end: p.close.end}, true
}
