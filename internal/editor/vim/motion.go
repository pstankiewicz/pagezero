package vim

import (
	"strings"
)

// mres is where a motion goes and how an operator takes it.
type mres struct {
	pos       int
	linewise  bool
	inclusive bool
	jump      bool // a jump: the jump list remembers where it came from
	keepWant  bool // j and k keep the wanted column
	wantEnd   bool // $ wants the end of every line
}

// charClass sorts bytes for word motions: 0 blank, 1 keyword, 2 other.
// With big (W, B, E) there are only blanks and the rest.
func (m *Machine) charClass(c byte, big bool) int {
	switch {
	case c == ' ' || c == '\t' || c == '\n':
		return 0
	case big:
		return 1
	case m.sh.Opt.isKeyword(c):
		return 1
	}
	return 2
}

// emptyLine reports whether off is on an empty line.
func emptyLine(d []byte, off int) bool {
	return off <= len(d) && (off == len(d) || d[off] == '\n') && (off == 0 || d[off-1] == '\n')
}

// fwdWord is "w": the start of the next word. With eol (an operator's last
// word) it stops at the end of the line the word ends.
func (m *Machine) fwdWord(d []byte, p int, big, eol bool) (int, bool) {
	if p >= len(d) {
		return p, false
	}
	start := p
	if d[p] != '\n' {
		c := m.charClass(d[p], big)
		if c != 0 {
			for p < len(d) && d[p] != '\n' && m.charClass(d[p], big) == c {
				p = nextRune(d, p)
			}
			if eol && (p == len(d) || d[p] == '\n') {
				if p < len(d) {
					p++ // to the start of the next line: the operator stops before it
				}
				return p, true
			}
		}
	}
	for p < len(d) {
		if d[p] == '\n' {
			p++
			if p < len(d) && d[p] == '\n' {
				return p, true // an empty line is a word
			}
			continue
		}
		if isBlank(d[p]) {
			p++
			continue
		}
		break
	}
	return p, p != start
}

// endWord is "e": the end of the word (the next one when already there).
func (m *Machine) endWord(d []byte, p int, big bool) (int, bool) {
	start := p
	if p >= len(d) {
		return p, false
	}
	p = nextRune(d, p)
	for p < len(d) && (isBlank(d[p]) || d[p] == '\n') {
		p++
	}
	if p >= len(d) {
		return prevRune(d, len(d)), start < prevRune(d, len(d))
	}
	c := m.charClass(d[p], big)
	for {
		q := nextRune(d, p)
		if q >= len(d) || d[q] == '\n' || m.charClass(d[q], big) != c {
			break
		}
		p = q
	}
	return p, p != start
}

// backWord is "b": the start of the word (the previous one when already
// there).
func (m *Machine) backWord(d []byte, p int, big bool) (int, bool) {
	if p <= 0 {
		return 0, false
	}
	start := p
	p = prevRune(d, p)
	for p > 0 && (isBlank(d[p]) || d[p] == '\n') && !emptyLine(d, p) {
		p--
	}
	if emptyLine(d, p) || isBlank(d[p]) {
		return p, p != start
	}
	c := m.charClass(d[p], big)
	for p > 0 && d[p-1] != '\n' && m.charClass(d[p-1], big) == c {
		p = prevRune(d, p)
	}
	return p, p != start
}

// backEndWord is "ge": the end of the previous word.
func (m *Machine) backEndWord(d []byte, p int, big bool) (int, bool) {
	start := p
	if p < len(d) && d[p] != '\n' {
		if c := m.charClass(d[p], big); c != 0 {
			for p > 0 && d[p-1] != '\n' && m.charClass(d[p-1], big) == c {
				p--
			}
		}
	}
	if p == 0 {
		return start, false
	}
	p = prevRune(d, p)
	for p > 0 && (isBlank(d[p]) || d[p] == '\n') && !emptyLine(d, p) {
		p--
	}
	return p, p != start
}

// lineOf returns the 0-based line of off.
func (m *Machine) lineOf(off int) int {
	l, _ := m.buf.LineOf(off)
	return l
}

func (m *Machine) lastLine() int { return m.buf.Lines() - 1 }

// lineCol returns the offset in line that is closest to the wanted column.
func (m *Machine) atWant(line int, want int, wantEnd bool, pastEnd bool) int {
	d := m.data()
	ls := m.buf.LineStart(line)
	if wantEnd {
		if pastEnd {
			return lineEnd(d, ls)
		}
		return lastChar(d, ls)
	}
	return offAtCol(d, ls, max(want, 0), m.ts(), pastEnd)
}

// wantCol returns the column j and k keep for the cursor at off.
func (m *Machine) wantCol(off int) int {
	if m.want >= 0 {
		return m.want
	}
	d := m.data()
	return dispCol(d, lineStart(d, off), off, m.ts())
}

// firstNB returns the first non-blank of a line.
func (m *Machine) firstNB(line int) int {
	return firstNonBlank(m.data(), m.buf.LineStart(line))
}

// motion runs a motion from the offset from. op is the operator that waits
// for it ("" in normal and visual mode).
func (m *Machine) motion(name string, arg Key, count int, from int, op string) (mres, bool) {
	d := m.data()
	n := max(count, 1)
	ls := lineStart(d, from)
	le := lineEnd(d, from)
	r := mres{pos: from}
	switch name {
	case "h", "<Left>", "<BS>":
		p := from
		for i := 0; i < n; i++ {
			if p > ls {
				p = prevRune(d, p)
			} else if name == "<BS>" && p > 0 {
				p = clampNormal(d, p-1)
				ls = lineStart(d, p)
			} else {
				break
			}
		}
		if p == from {
			return r, false
		}
		r.pos = p
	case "l", "<Right>", " ":
		p := from
		limit := lastChar(d, from)
		if op != "" || m.isVisual() {
			limit = le
		}
		for i := 0; i < n; i++ {
			switch {
			case p < limit:
				p = nextRune(d, p)
			case name == " " && le < len(d):
				p = le + 1
				le = lineEnd(d, p)
				limit = lastChar(d, p)
				if op != "" {
					limit = le
				}
			default:
				i = n
			}
		}
		if p == from {
			return r, false
		}
		r.pos = p
	case "j", "k", "<Down>", "<Up>", "<C-n>", "<C-p>", "gj", "gk":
		dir := 1
		if name == "k" || name == "<Up>" || name == "<C-p>" || name == "gk" {
			dir = -1
		}
		line := m.lineOf(from)
		target := m.h.StepVisible(line, dir*n)
		if target == line {
			return r, false
		}
		r.pos = m.atWant(target, m.wantCol(from), m.wantEnd, false)
		r.linewise, r.keepWant = true, true
	case "+", "<CR>", "-", "_":
		line := m.lineOf(from)
		var target int
		switch name {
		case "-":
			target = line - n
		case "_":
			target = line + n - 1
		default:
			target = line + n
		}
		if target < 0 || target > m.lastLine() {
			return r, false
		}
		r.pos = m.firstNB(target)
		r.linewise = true
	case "0", "<Home>", "g0":
		r.pos = ls
	case "^", "g^":
		r.pos = firstNonBlank(d, ls)
		if r.pos == le && le > ls {
			r.pos = prevRune(d, le)
		}
	case "$", "<End>", "g$":
		line := m.lineOf(from) + n - 1
		if line > m.lastLine() {
			return r, false
		}
		r.pos = lastChar(d, m.buf.LineStart(line))
		r.inclusive, r.wantEnd = true, true
		if op != "" && emptyLine(d, r.pos) {
			r.inclusive = false
		}
	case "g_":
		line := m.lineOf(from) + n - 1
		if line > m.lastLine() {
			return r, false
		}
		s := m.buf.LineStart(line)
		p := lineEnd(d, s)
		for p > s && isBlank(d[p-1]) {
			p--
		}
		if p > s {
			p = prevRune(d, p)
		}
		r.pos, r.inclusive = p, true
	case "|":
		r.pos = offAtCol(d, ls, n-1, m.ts(), false)
	case "gm":
		r.pos = offAtCol(d, ls, dispCol(d, ls, le, m.ts())/2, m.ts(), false)
	case "go":
		r.pos = clampNormal(d, n-1)
		r.jump = true
	case "w", "W", "e", "E", "b", "B", "ge", "gE":
		big := name == "W" || name == "B" || name == "E" || name == "gE"
		p := from
		for i := 0; i < n; i++ {
			var ok bool
			switch name {
			case "w", "W":
				p, ok = m.fwdWord(d, p, big, op != "" && i == n-1)
			case "e", "E":
				p, ok = m.endWord(d, p, big)
			case "b", "B":
				p, ok = m.backWord(d, p, big)
			default:
				p, ok = m.backEndWord(d, p, big)
			}
			if !ok {
				if i == 0 {
					return r, false
				}
				break
			}
		}
		r.pos = p
		r.inclusive = name == "e" || name == "E" || name == "ge" || name == "gE"
		if (name == "w" || name == "W") && op == "" && !m.isVisual() {
			r.pos = clampNormal(d, p)
		}
	case "f", "F", "t", "T":
		if !arg.IsChar() && !arg.Is(KeyTab) {
			return r, false
		}
		ch := arg.R
		if arg.Is(KeyTab) {
			ch = '\t'
		}
		m.sh.findChar, m.sh.findKind = ch, rune(name[0])
		return m.findInLine(from, rune(name[0]), ch, n, false)
	case ";", ",":
		if m.sh.findKind == 0 {
			return r, false
		}
		kind := m.sh.findKind
		if name == "," {
			kind = map[rune]rune{'f': 'F', 'F': 'f', 't': 'T', 'T': 't'}[kind]
		}
		return m.findInLine(from, kind, m.sh.findChar, n, true)
	case "%":
		if count > 0 {
			if count > 100 {
				return r, false
			}
			line := (count*m.buf.Lines() + 99) / 100
			r.pos = m.firstNB(max(line-1, 0))
			r.linewise, r.jump = true, true
			return r, true
		}
		p, ok := matchPair(d, from)
		if !ok {
			return r, false
		}
		r.pos, r.inclusive, r.jump = p, true, true
	case "gg", "G":
		line := 0
		if name == "G" {
			line = m.lastLine()
		}
		if count > 0 {
			line = min(count-1, m.lastLine())
		}
		r.pos = m.firstNB(line)
		if !m.sh.Opt.StartOfLine {
			r.pos = m.atWant(line, m.wantCol(from), false, false)
		}
		r.linewise, r.jump = true, true
	case "}", "{":
		r.pos = m.paragraph(d, from, n, name == "}")
		if r.pos == from {
			return r, false
		}
		if name == "}" && r.pos == len(d) && op != "" {
			r.inclusive = false
		} else if name == "}" && r.pos == len(d) {
			r.pos = clampNormal(d, r.pos)
		}
		r.jump = true
	case ")", "(":
		r.pos = m.sentence(d, from, n, name == ")")
		if r.pos == from {
			return r, false
		}
		r.jump = true
	case "H", "L", "M":
		top, rows := m.h.View()
		last := min(top+max(rows, 1)-1, m.lastLine())
		var line int
		switch name {
		case "H":
			line = m.h.StepVisible(top, n-1)
		case "L":
			line = m.h.StepVisible(last, -(n - 1))
		default:
			line = (top + last) / 2
		}
		r.pos = m.firstNB(min(max(line, 0), m.lastLine()))
		r.linewise, r.jump = true, true
	case "'", "`", "g'", "g`":
		if arg.Mod != 0 {
			return r, false
		}
		off, other, ok := m.mark(arg.R)
		if !ok {
			m.message(MsgMarkNotSet, "")
			return r, false
		}
		if other {
			return mres{pos: from}, false
		}
		if name == "'" || name == "g'" {
			r.pos = m.firstNB(m.lineOf(off))
			r.linewise = true
		} else {
			r.pos = clampNormal(d, off)
		}
		r.jump = name[0] != 'g'
	case "n", "N", "*", "#", "g*", "g#", "gn", "gN":
		return m.searchMotion(name, count, from)
	case "[l", "]l":
		p, ok := m.labelLine(from, n, name == "]l")
		if !ok {
			return r, false
		}
		r.pos, r.jump = p, true
	case "[[", "]]", "[]", "][":
		p, ok := m.section(d, from, n, name)
		if !ok {
			return r, false
		}
		r.pos, r.jump = p, true
	case "[(", "[{", "])", "]}":
		p, ok := unmatched(d, from, n, rune(name[1]))
		if !ok {
			return r, false
		}
		r.pos, r.inclusive = p, true
		r.jump = true
	default:
		return r, false
	}
	return r, true
}

// findInLine is f, F, t and T: the n-th occurrence of ch on the line. A
// repeated t (";") skips the character it stopped before.
func (m *Machine) findInLine(from int, kind, ch rune, n int, repeat bool) (mres, bool) {
	d := m.data()
	ls, le := lineStart(d, from), lineEnd(d, from)
	r := mres{pos: from}
	p := from
	want := string(ch)
	fwd := kind == 'f' || kind == 't'
	for i := 0; i < n; i++ {
		if fwd {
			q := nextRune(d, p)
			if kind == 't' && (i > 0 || repeat) && q < le && strings.HasPrefix(string(d[q:min(q+4, le)]), want) {
				q = nextRune(d, q)
			}
			j := strings.Index(string(d[min(q, le):le]), want)
			if j < 0 {
				return r, false
			}
			p = min(q, le) + j
		} else {
			q := p
			if kind == 'T' && (i > 0 || repeat) && q > ls {
				if pr := prevRune(d, q); strings.HasPrefix(string(d[pr:q]), want) {
					q = pr
				}
			}
			j := strings.LastIndex(string(d[ls:q]), want)
			if j < 0 {
				return r, false
			}
			p = ls + j
		}
	}
	switch kind {
	case 't':
		p = prevRune(d, p)
	case 'T':
		p = nextRune(d, p)
	}
	// "t" next to the character does not move, but does not fail either (and
	// an operator gets nothing).
	r.pos = p
	r.inclusive = fwd && p != from
	return r, true
}

// matchPair is "%": the bracket that matches the first bracket at or after
// off on its line.
func matchPair(d []byte, off int) (int, bool) {
	le := lineEnd(d, off)
	p := off
	for p < le && strings.IndexByte("()[]{}", d[p]) < 0 {
		p++
	}
	if p >= le {
		return 0, false
	}
	open, close := d[p], byte(0)
	dir := 1
	switch open {
	case '(':
		close = ')'
	case '[':
		close = ']'
	case '{':
		close = '}'
	case ')':
		close, dir = '(', -1
	case ']':
		close, dir = '[', -1
	case '}':
		close, dir = '{', -1
	}
	depth := 0
	for q := p; q >= 0 && q < len(d); q += dir {
		switch d[q] {
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return q, true
			}
		}
	}
	return 0, false
}

// unmatched is "[(", "[{", "])" and "]}": the n-th enclosing unmatched
// bracket.
func unmatched(d []byte, off, n int, which rune) (int, bool) {
	var open, close byte
	dir := -1
	switch which {
	case '(':
		open, close = '(', ')'
	case '{':
		open, close = '{', '}'
	case ')':
		open, close, dir = ')', '(', 1
	case '}':
		open, close, dir = '}', '{', 1
	}
	depth := 0
	found := 0
	for q := off + dir; q >= 0 && q < len(d); q += dir {
		switch d[q] {
		case close:
			depth++
		case open:
			if depth == 0 {
				found++
				if found == n {
					return q, true
				}
				continue
			}
			depth--
		}
	}
	return 0, false
}

// paragraph is "}" and "{": the n-th empty line after (before) off, or the
// end (start) of the text.
func (m *Machine) paragraph(d []byte, off, n int, fwd bool) int {
	p := lineStart(d, off)
	for i := 0; i < n; i++ {
		if fwd {
			// Skip empty lines, then text lines.
			for p < len(d) && emptyLine(d, p) {
				p++
			}
			for p < len(d) && !emptyLine(d, p) {
				p = lineEnd(d, p)
				if p < len(d) {
					p++
				}
			}
			if p >= len(d) {
				return len(d)
			}
		} else {
			for p > 0 && emptyLine(d, p) {
				p = lineStart(d, p-1)
			}
			for p > 0 && !emptyLine(d, p) {
				p = lineStart(d, p-1)
			}
			if p == 0 {
				return 0
			}
		}
	}
	return p
}

// sentence is ")" and "(": a sentence ends at ".", "!" or "?" followed by
// the end of the line or a blank; empty lines are sentence boundaries too.
func (m *Machine) sentence(d []byte, off, n int, fwd bool) int {
	starts := func(p int) bool { // a sentence starts at p
		if p >= len(d) || d[p] == '\n' && !emptyLine(d, p) || isBlank(d[p]) {
			return emptyLine(d, p) && p < len(d)
		}
		if emptyLine(d, p) {
			return true
		}
		q := p
		for q > 0 && (isBlank(d[q-1]) || d[q-1] == '\n') {
			if q-1 > 0 && d[q-1] == '\n' && d[q-2] == '\n' {
				return true // after an empty line
			}
			q--
		}
		if q == 0 {
			return true
		}
		if q == p {
			return false
		}
		for q > 0 && strings.IndexByte(`)]"'`, d[q-1]) >= 0 {
			q--
		}
		return q > 0 && strings.IndexByte(".!?", d[q-1]) >= 0
	}
	p := off
	for i := 0; i < n; i++ {
		if fwd {
			p++
			for p < len(d) && !starts(p) {
				p++
			}
			if p >= len(d) {
				return clampNormal(d, len(d))
			}
		} else {
			p--
			for p > 0 && !starts(p) {
				p--
			}
			if p <= 0 {
				return 0
			}
		}
	}
	return p
}

// section is "]]", "][", "[[" and "[]": lines that start with "{" ("}" for
// "][" and "[]") in the first column.
func (m *Machine) section(d []byte, off, n int, name string) (int, bool) {
	want := byte('{')
	if name == "][" || name == "[]" {
		want = '}'
	}
	fwd := name[0] == ']'
	p := lineStart(d, off)
	for i := 0; i < n; i++ {
		for {
			if fwd {
				e := lineEnd(d, p)
				if e >= len(d) {
					return len(d), p != lineStart(d, off) || i > 0
				}
				p = e + 1
			} else {
				if p == 0 {
					return 0, off != 0
				}
				p = lineStart(d, p-1)
			}
			if p < len(d) && d[p] == want {
				break
			}
		}
	}
	return p, true
}
