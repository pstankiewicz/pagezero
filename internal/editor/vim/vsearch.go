package vim

import (
	"errors"
	"strconv"
	"strings"

	"pagezero/internal/search"
)

// compiled is a Vim pattern ready for the search engine.
type compiled struct {
	pat string
	ic  bool // the options it was compiled with
	scs bool
	sub string
	mt  *search.Matcher
	vp  search.VimPattern
}

// compile translates and compiles a Vim pattern with the case options. The
// last result is kept, so "n" does not compile again.
func (m *Machine) compile(pat string) (*compiled, bool) {
	o := &m.sh.Opt
	if c := m.lastComp; c != nil && c.pat == pat && c.ic == o.IgnoreCase && c.scs == o.SmartCase && c.sub == m.sh.lastSub {
		return c, true
	}
	vp, err := search.TranslateVim(pat, m.sh.lastSub)
	if err != nil {
		m.patternError(err, pat)
		return nil, false
	}
	if vp.Expr == "" {
		m.message(MsgPatternInvalid, pat)
		return nil, false
	}
	match := !o.IgnoreCase || o.SmartCase && vp.Upper
	switch vp.Case {
	case search.VimCaseIgnore:
		match = false
	case search.VimCaseMatch:
		match = true
	}
	mt, err := search.Compile(vp.Expr, search.Options{Regex: true, Case: match})
	if err != nil {
		m.message(MsgPatternInvalid, pat)
		return nil, false
	}
	c := &compiled{pat: pat, ic: o.IgnoreCase, scs: o.SmartCase, sub: m.sh.lastSub, mt: mt, vp: vp}
	m.lastComp = c
	return c, true
}

// patternError reports why a pattern cannot be used.
func (m *Machine) patternError(err error, pat string) {
	var ve *search.VimError
	if !errors.As(err, &ve) {
		m.message(MsgPatternInvalid, pat)
		return
	}
	switch ve.Kind {
	case search.VimBackref:
		m.message(MsgPatternBackref, ve.Item)
	case search.VimLookaround:
		m.message(MsgPatternLookaround, ve.Item)
	case search.VimUnsupported:
		m.message(MsgPatternUnsupported, ve.Item)
	case search.VimUnmatched:
		m.message(MsgPatternUnmatched, ve.Item)
	case search.VimTooLong:
		m.message(MsgPatternTooLong, "")
	default:
		m.message(MsgPatternInvalid, pat)
	}
}

// span returns the part of a match the pattern means (\zs ... \ze).
func (c *compiled) span(loc []int) (int, int, bool) {
	g := c.vp.Group
	if g == 0 {
		return loc[0], loc[1], true
	}
	if 2*g+1 >= len(loc) || loc[2*g] < 0 {
		return 0, 0, false
	}
	return loc[2*g], loc[2*g+1], true
}

// searchWindow is the first stretch of text a backward search reads; it
// grows four times with every round.
const searchWindow = 64 << 10

// findFrom finds the next match after from (dir 1) or before it (dir -1),
// wrapping around the text when wrap is set. Empty matches count, so "^"
// finds the starts of lines.
func (m *Machine) findFrom(c *compiled, from, dir int, wrap bool) (s, e int, wrapped, ok bool) {
	d := m.data()
	if dir > 0 {
		if s, e, ok := m.firstAfter(c, d, from, d.Len()+1); ok {
			return s, e, false, true
		}
		if !wrap {
			return 0, 0, false, false
		}
		if s, e, ok := m.firstAfter(c, d, -1, from+1); ok {
			return s, e, true, true
		}
		return 0, 0, false, false
	}
	if s, e, ok := m.lastBefore(c, d, from, 0); ok {
		return s, e, false, true
	}
	if !wrap {
		return 0, 0, false, false
	}
	if s, e, ok := m.lastBefore(c, d, d.Len()+1, from); ok {
		return s, e, true, true
	}
	return 0, 0, false, false
}

// firstAfter returns the first match whose start is after from and before to.
func (m *Machine) firstAfter(c *compiled, d *text, from, to int) (s, e int, ok bool) {
	base := 0
	if from >= 0 {
		base = lineStart(d, min(from, d.Len()))
	}
	c.mt.Each(d.Bytes(), base, to, func(loc []int) bool {
		ms, me, good := c.span(loc)
		if good && ms > from && ms < to {
			s, e, ok = ms, me, true
			return false
		}
		return true
	})
	return
}

// lastBefore returns the last match whose start is before `before` and at or
// after floor.
func (m *Machine) lastBefore(c *compiled, d *text, before, floor int) (s, e int, ok bool) {
	for win := searchWindow; ; win *= 4 {
		base := lineStart(d, max(min(before, d.Len())-win, floor, 0))
		c.mt.Each(d.Bytes(), base, min(before, d.Len()+1), func(loc []int) bool {
			ms, me, good := c.span(loc)
			if good && ms < before && ms >= floor {
				s, e, ok = ms, me, true
			}
			return true
		})
		if ok || base <= floor || base == 0 {
			return
		}
	}
}

// searchOffset is the offset of a search ("/foo/e+1"): line, end, start.
type searchOffset struct {
	kind  byte // 0 for a line offset, 'e', 's'
	n     int
	valid bool
}

func parseSearchOffset(s string) (searchOffset, bool) {
	if s == "" {
		return searchOffset{}, true
	}
	o := searchOffset{valid: true}
	if s[0] == 'e' || s[0] == 's' || s[0] == 'b' {
		o.kind = s[0]
		if o.kind == 'b' {
			o.kind = 's'
		}
		s = s[1:]
	}
	if s == "" {
		return o, true
	}
	sign := 1
	switch s[0] {
	case '+':
		s = s[1:]
	case '-':
		sign, s = -1, s[1:]
	default:
		if o.kind != 0 {
			return o, false
		}
	}
	if s == "" {
		o.n = sign
		return o, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || len(s) > 6 {
		return o, false
	}
	o.n = sign * n
	return o, true
}

// splitPattern splits "pat/offset" at the first delimiter that is not
// escaped (or inside a [] class).
func splitPattern(s string, delim byte) (pat, rest string, closed bool) {
	inClass := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && i+1 < len(s):
			i++
		case c == '[':
			inClass = true
		case c == ']':
			inClass = false
		case c == delim && !inClass:
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

// doSearch runs a search typed on the command line ("/pat/e", "?pat").
func (m *Machine) doSearch(text string, dir int, count int) bool {
	delim := byte('/')
	if dir < 0 {
		delim = '?'
	}
	pat, rest, _ := splitPattern(text, delim)
	off, ok := parseSearchOffset(rest)
	if !ok {
		m.message(MsgTrailing, rest)
		return false
	}
	if pat == "" {
		if m.sh.lastSearch == "" {
			m.message(MsgNoPrevPattern, "")
			return false
		}
		pat = m.sh.lastSearch
		if rest == "" {
			off = m.sh.lastOff
		}
	}
	m.sh.lastSearch, m.sh.searchDir, m.sh.lastOff = pat, dir, off
	m.sh.noHL = false
	m.addHist(&m.sh.searchHist, text)
	return m.searchMove(dir, count)
}

// searchMove moves the cursor to the count-th match of the last search in
// direction dir, as a jump.
func (m *Machine) searchMove(dir, count int) bool {
	r, ok := m.searchMotion2(dir, count, m.cur())
	if !ok {
		return false
	}
	m.pushJump(m.cur())
	if r.linewise {
		r.pos = m.firstNB(m.lineOf(r.pos))
	}
	if m.isVisual() {
		m.vis.cur = min(r.pos, m.buf.Len())
		m.showVisual()
		return true
	}
	m.setCur(clampNormal(m.data(), r.pos))
	return true
}

// searchMotion2 is n and N as motions.
func (m *Machine) searchMotion2(dir, count int, from int) (mres, bool) {
	r := mres{pos: from, jump: true}
	if m.sh.lastSearch == "" {
		m.message(MsgNoPrevPattern, "")
		return r, false
	}
	c, ok := m.compile(m.sh.lastSearch)
	if !ok {
		return r, false
	}
	m.highlight(c)
	d := m.data()
	off := m.sh.lastOff
	p := from
	if off.valid && off.kind == 0 && off.n != 0 {
		// A line offset: search from the line the last match was on.
		p = lineStart(d, from)
		if dir > 0 {
			p = lineEnd(d, from)
		}
	} else if off.kind == 'e' {
		p = from - off.n
	} else if off.kind == 's' {
		p = from - off.n
	}
	p = min(max(p, -1), d.Len())
	wrappedAny := false
	var s, e int
	for i := 0; i < max(count, 1); i++ {
		var wrapped bool
		s, e, wrapped, ok = m.findFrom(c, p, dir, m.sh.Opt.WrapScan)
		if !ok {
			m.message(MsgPatternNotFound, m.sh.lastSearch)
			return r, false
		}
		wrappedAny = wrappedAny || wrapped
		p = s
		if off.kind == 'e' && dir > 0 {
			p = max(s, prevRune(d, e))
		}
	}
	if wrappedAny {
		if dir > 0 {
			m.message(MsgSearchHitBottom, "")
		} else {
			m.message(MsgSearchHitTop, "")
		}
	}
	r.pos = s
	switch {
	case off.kind == 'e':
		r.pos = max(s, prevRune(d, e))
		r.inclusive = true
		r.pos = moveChars(d, r.pos, off.n)
	case off.kind == 's':
		r.pos = moveChars(d, s, off.n)
	case off.valid && off.n != 0:
		line := min(max(m.lineOf(s)+off.n, 0), m.lastLine())
		r.pos = m.firstNB(line)
		r.linewise = true
	}
	return r, true
}

// moveChars moves n characters (negative: back) from off.
func moveChars(d *text, off, n int) int {
	for ; n > 0 && off < d.Len(); n-- {
		off = nextRune(d, off)
	}
	for ; n < 0 && off > 0; n++ {
		off = prevRune(d, off)
	}
	return off
}

// highlight shows the matches of the last search when 'hlsearch' is on.
func (m *Machine) highlight(c *compiled) {
	if m.sh.Opt.HLSearch && !m.sh.noHL && c != nil {
		m.h.Highlight(c.mt)
	} else {
		m.h.Highlight(nil)
	}
}

// searchMotion is n, N, *, #, g* and g#.
func (m *Machine) searchMotion(name string, count, from int) (mres, bool) {
	switch name {
	case "n":
		return m.searchMotion2(m.sh.searchDir, count, from)
	case "N":
		return m.searchMotion2(-m.sh.searchDir, count, from)
	case "*", "#", "g*", "g#":
		d := m.data()
		s, e, ok := m.keywordAt(d, from)
		if !ok {
			m.message(MsgPatternNotFound, "")
			return mres{pos: from}, false
		}
		word := string(d.Slice(s, e))
		pat := search.EscapeVim(word)
		if name[0] != 'g' && m.sh.Opt.isKeyword(d.At(s)) && m.sh.Opt.isKeyword(d.At(e-1)) {
			pat = `\<` + pat + `\>`
		}
		dir := 1
		if strings.HasSuffix(name, "#") {
			dir = -1
		}
		m.sh.lastSearch, m.sh.searchDir, m.sh.lastOff = pat, dir, searchOffset{}
		m.sh.noHL = false
		m.addHist(&m.sh.searchHist, pat)
		// Start at the word's start, so a backward search skips the word.
		start := from
		if dir < 0 {
			start = s
		}
		return m.searchMotion2(dir, count, start)
	}
	return mres{pos: from}, false
}

// keywordAt returns the keyword under or after off on its line (or the
// non-blank run when there is no keyword), for * and #.
func (m *Machine) keywordAt(d *text, off int) (int, int, bool) {
	le := lineEnd(d, off)
	p := off
	for p < le && !m.sh.Opt.isKeyword(d.At(p)) {
		p++
	}
	if p < le {
		s := p
		if p == off {
			for s > 0 && d.At(s-1) != '\n' && m.sh.Opt.isKeyword(d.At(s-1)) {
				s--
			}
		}
		e := p
		for e < le && m.sh.Opt.isKeyword(d.At(e)) {
			e++
		}
		return s, e, true
	}
	p = off
	for p < le && isBlank(d.At(p)) {
		p++
	}
	if p >= le {
		return 0, 0, false
	}
	e := p
	for e < le && !isBlank(d.At(e)) {
		e++
	}
	return p, e, true
}

// gnRange is the match gn and gN work on: at or after the cursor (before
// it for gN).
func (m *Machine) gnRange(dir int, from int) (int, int, bool) {
	if m.sh.lastSearch == "" {
		m.message(MsgNoPrevPattern, "")
		return 0, 0, false
	}
	c, ok := m.compile(m.sh.lastSearch)
	if !ok {
		return 0, 0, false
	}
	m.highlight(c)
	p := from - 1
	if dir < 0 {
		p = from + 1
	}
	s, e, _, ok := m.findFrom(c, p, dir, m.sh.Opt.WrapScan)
	if !ok || e <= s {
		m.message(MsgPatternNotFound, m.sh.lastSearch)
		return 0, 0, false
	}
	return s, e, true
}

// maxHist bounds the command line histories.
const maxHist = 100

func (m *Machine) addHist(h *[]string, s string) {
	if s == "" {
		return
	}
	for i, x := range *h {
		if x == s {
			*h = append((*h)[:i], (*h)[i+1:]...)
			break
		}
	}
	*h = append(*h, s)
	if len(*h) > maxHist {
		*h = (*h)[len(*h)-maxHist:]
	}
}
