package vim

import (
	"bytes"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"pagezero/internal/editor/buffer"
)

// :substitute, :global and the line marks they keep while the text changes.

// subMatch is one substitution: the bytes [s, e) of the text and what
// replaces them.
type subMatch struct {
	s, e int
	text string
	line int
}

// subFlags are the flags of :s.
type subFlags struct {
	g, c, e, n bool
	ic         int // 1 for i, -1 for I
	keep       bool
}

// maxSubEdits is the number of substitutions done one by one; more become
// one change of the whole span, which keeps a big :%s linear.
const maxSubEdits = 256

// exSubstitute is :s, :&, :&& and :~.
func (m *Machine) exSubstitute(c *exCmd) bool {
	sh := m.sh
	arg := c.arg
	pat, rep, flagText := "", "", ""
	repeat := false // the pattern of the last :s again
	switch {
	case c.name == "&" || c.name == "&&" || c.name == "~":
		if c.name == "&&" {
			arg = "&" + arg
		}
		if sh.lastSubPat == "" && c.name != "~" {
			m.message(MsgNoPrevSubstitute, "")
			return false
		}
		pat, rep, flagText = sh.lastSubPat, sh.lastSub, arg
		repeat = c.name != "~"
		if c.name == "~" {
			pat = sh.lastSearch
		}
	case arg == "" || strings.IndexByte("&cegriIp\"0123456789 \t", arg[0]) >= 0:
		// ":s" and ":s g": the last substitution again.
		if sh.lastSubPat == "" {
			m.message(MsgNoPrevSubstitute, "")
			return false
		}
		pat, rep, flagText, repeat = sh.lastSubPat, sh.lastSub, arg, true
	default:
		delim := arg[0]
		if delim >= 'a' && delim <= 'z' || delim >= 'A' && delim <= 'Z' || delim >= '0' && delim <= '9' ||
			delim == '\\' || delim == '"' || delim == '|' || delim >= 0x80 {
			m.message(MsgInvalidArgument, clip(arg, 40))
			return false
		}
		var rest string
		var closed bool
		pat, rest, closed = splitPattern(arg[1:], delim)
		if closed {
			var end int
			rep, end = splitReplacement(rest, delim)
			if end < len(rest) {
				flagText = rest[end+1:]
			}
		}
		if strings.Contains(rep, `\=`) {
			m.message(MsgNotSupported, `\=`)
			return false
		}
		rep = expandTilde(rep, sh.lastSub)
		if pat == "" {
			pat = sh.lastSearch
			if pat == "" {
				m.message(MsgNoPrevPattern, "")
				return false
			}
		}
	}
	// Flags and count.
	var fl subFlags
	flagText = strings.TrimLeft(flagText, " ")
	if strings.HasPrefix(flagText, "&") {
		flagText = sh.lastSubFlag + flagText[1:]
	}
	saveFlags := ""
	i := 0
	for ; i < len(flagText); i++ {
		switch f := flagText[i]; f {
		case 'g':
			fl.g = !fl.g
		case 'c':
			fl.c = true
		case 'e':
			fl.e = true
		case 'n':
			fl.n = true
		case 'i':
			fl.ic = 1
		case 'I':
			fl.ic = -1
		case 'p', '#', 'l':
		case 'r':
			if repeat {
				pat = sh.lastSearch
			}
		case '&':
			continue
		default:
			goto done
		}
		saveFlags += string(flagText[i])
	}
done:
	if sh.Opt.GDefault {
		fl.g = !fl.g
	}
	if rest := strings.TrimSpace(flagText[i:]); rest != "" {
		r, ok := m.countArg(c, rest)
		if !ok {
			return false
		}
		if r != "" {
			m.message(MsgTrailing, r)
			return false
		}
	}
	if pat == "" {
		m.message(MsgNoPrevPattern, "")
		return false
	}
	switch fl.ic {
	case 1:
		pat = `\c` + pat
	case -1:
		pat = `\C` + pat
	}
	comp, ok := m.compile(pat)
	if !ok {
		return false
	}
	if fl.ic != 0 {
		pat = pat[2:]
	}
	sh.lastSubPat, sh.lastSub, sh.lastSubFlag = pat, rep, saveFlags
	sh.lastSearch, sh.noHL = pat, false
	l1, l2, ok := m.lines0(c)
	if !ok {
		return false
	}
	subs := m.findSubs(comp, rep, l1, l2, fl.g)
	if len(subs) == 0 {
		if m.glob == nil && !fl.e {
			m.message(MsgPatternNotFound, pat)
			return false
		}
		return true
	}
	lines := countLines(subs)
	if fl.n {
		if m.glob != nil {
			m.glob.subs += len(subs)
			m.glob.subLines += lines
		} else {
			m.message(MsgMatches, "", len(subs), lines)
		}
		return true
	}
	if m.readOnly() {
		return false
	}
	if fl.c {
		if m.glob != nil {
			m.message(MsgNotSupported, ":g with :s///c")
			return false
		}
		m.cf = &confirmState{subs: subs, undo: m.buf.UndoLen()}
		m.highlight(comp)
		m.confirmShow()
		return true
	}
	last := m.applySubs(subs)
	m.setCur(m.firstNB(m.lineOf(last)))
	m.noteChange(m.cur())
	if m.glob != nil {
		m.glob.subs += len(subs)
		m.glob.subLines += lines
	} else if len(subs) > 2 {
		m.message(MsgSubstitutions, "", len(subs), lines)
	}
	return true
}

// splitReplacement returns the replacement before the closing delimiter
// and the delimiter's index (len(s) when there is none). A backslash keeps
// the delimiter.
func splitReplacement(s string, delim byte) (string, int) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s) && s[i+1] == delim:
			b.WriteByte(delim)
			i++
		case s[i] == '\\' && i+1 < len(s):
			b.WriteByte('\\')
			b.WriteByte(s[i+1])
			i++
		case s[i] == delim:
			return b.String(), i
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String(), len(s)
}

// expandTilde puts the previous replacement where the replacement has "~"
// ("\~" is a tilde).
func expandTilde(rep, prev string) string {
	if !strings.Contains(rep, "~") {
		return rep
	}
	var b strings.Builder
	for i := 0; i < len(rep); i++ {
		switch {
		case rep[i] == '\\' && i+1 < len(rep):
			b.WriteByte('\\')
			b.WriteByte(rep[i+1])
			i++
		case rep[i] == '~':
			b.WriteString(prev)
		default:
			b.WriteByte(rep[i])
		}
	}
	return b.String()
}

// findSubs finds the matches that start on lines l1..l2 (all with g, the
// first of each line without) and their replacements.
func (m *Machine) findSubs(c *compiled, rep string, l1, l2 int, all bool) []subMatch {
	b, base, to := m.lineBytes(l1, l2)
	var subs []subMatch
	line, lp := l1, 0
	lastLine := -1
	c.mt.Each(b, 0, to+1, func(loc []int) bool {
		s, e, ok := c.span(loc)
		if !ok || s < 0 {
			return true
		}
		if s > to {
			return false
		}
		for lp < s {
			if b[lp] == '\n' {
				line++
			}
			lp++
		}
		if !all && line == lastLine {
			return true
		}
		lastLine = line
		subs = append(subs, subMatch{s: base + s, e: base + e, line: line, text: expandSub(rep, b, loc, c)})
		return true
	})
	return subs
}

// lineBytes returns the text of lines l1..l2 and two lines after them (for
// patterns that match line breaks), where it starts and where line l2
// ends in it. :s and :g read only these, so a :g that runs :s on every
// line stays linear.
func (m *Machine) lineBytes(l1, l2 int) (b []byte, base, to int) {
	base = m.buf.LineStart(l1)
	end := m.buf.LineEnd(min(l2+2, m.lastLine()))
	b = m.buf.Slice(base, end, nil)
	return b, base, m.buf.LineEnd(l2) - base
}

func countLines(subs []subMatch) int {
	n, last := 0, -1
	for _, s := range subs {
		if s.line != last {
			n++
			last = s.line
		}
	}
	return n
}

// applySubs makes the substitutions and returns where the last one is now.
func (m *Machine) applySubs(subs []subMatch) int {
	delta := 0
	for _, s := range subs[:len(subs)-1] {
		delta += len(s.text) - (s.e - s.s)
	}
	// The cursor goes to the line the last replacement ends on.
	last := subs[len(subs)-1].s + delta + len(subs[len(subs)-1].text)
	if len(subs) > maxSubEdits {
		d := m.data()
		var b strings.Builder
		p := subs[0].s
		for _, s := range subs {
			b.Write(d.Slice(p, s.s))
			b.WriteString(s.text)
			p = s.e
		}
		m.h.Edit(subs[0].s, subs[len(subs)-1].e, []byte(b.String()))
		return last
	}
	for i := len(subs) - 1; i >= 0; i-- {
		s := subs[i]
		m.h.Edit(s.s, s.e, []byte(s.text))
	}
	return last
}

// expandSub builds the replacement of one match: "&" and "\0" the match,
// "\1".."\9" groups, "\r" (and "\n", which in Vim is a NUL) a line break,
// "\t" a tab, "\u" "\l" "\U" "\L" "\e" "\E" change case.
func expandSub(rep string, d []byte, loc []int, c *compiled) string {
	var b strings.Builder
	var one byte    // 'u' or 'l' for the next character
	var always byte // 'U' or 'L' until \e
	write := func(s string) {
		for _, r := range s {
			switch {
			case one == 'u':
				r = unicode.ToUpper(r)
				one = 0
			case one == 'l':
				r = unicode.ToLower(r)
				one = 0
			case always == 'U':
				r = unicode.ToUpper(r)
			case always == 'L':
				r = unicode.ToLower(r)
			}
			b.WriteRune(r)
		}
	}
	group := func(n int) string {
		if n == 0 {
			s, e, ok := c.span(loc)
			if !ok {
				return ""
			}
			return string(d[s:e])
		}
		if n >= len(c.vp.Groups) {
			return ""
		}
		g := c.vp.Groups[n]
		if 2*g+1 >= len(loc) || loc[2*g] < 0 {
			return ""
		}
		return string(d[loc[2*g]:loc[2*g+1]])
	}
	for i := 0; i < len(rep); i++ {
		ch := rep[i]
		switch {
		case ch == '&':
			write(group(0))
		case ch == '\r':
			write("\n")
		case ch == '\\' && i+1 < len(rep):
			i++
			switch x := rep[i]; {
			case x >= '0' && x <= '9':
				write(group(int(x - '0')))
			case x == 'n' || x == 'r':
				write("\n")
			case x == 't':
				write("\t")
			case x == 'u' || x == 'l':
				one = x
			case x == 'U' || x == 'L':
				always = x
			case x == 'e' || x == 'E':
				always, one = 0, 0
			default:
				write(string(x))
			}
		default:
			r, n := utf8.DecodeRuneInString(rep[i:])
			write(string(r))
			i += n - 1
		}
	}
	return b.String()
}

// confirmState is :s///c asking about each match.
type confirmState struct {
	subs  []subMatch
	idx   int
	delta int // how much the changes so far moved the text
	done  int
	lines int
	last  int // the line of the last change
	undo  int
}

// Confirming reports whether :s///c is asking about a match.
func (m *Machine) Confirming() bool { return m.cf != nil }

func (m *Machine) confirmShow() {
	cf := m.cf
	s := cf.subs[cf.idx]
	m.setCur(s.s + cf.delta)
	m.message(MsgConfirm, clip(s.text, 60))
}

// confirmKey answers the question of :s///c: y, n, a, q, l, Esc.
func (m *Machine) confirmKey(k Key) bool {
	cf := m.cf
	apply := func() {
		s := cf.subs[cf.idx]
		m.h.Edit(s.s+cf.delta, s.e+cf.delta, []byte(s.text))
		cf.delta += len(s.text) - (s.e - s.s)
		if cf.done == 0 || s.line != cf.last {
			cf.lines++
		}
		cf.last = s.line
		cf.done++
	}
	finish := false
	switch n := k.Normal(); {
	case n.Is('y'):
		apply()
	case n.Is('l'):
		apply()
		finish = true
	case n.Is('n'):
	case n.Is('a'):
		for ; cf.idx < len(cf.subs); cf.idx++ {
			apply()
		}
		finish = true
	case n.Is('q'), n.R == KeyEsc && n.Mod == 0, n.Ctrl('c'):
		finish = true
	case n.Ctrl('e'), n.Ctrl('y'):
		return true
	default:
		m.confirmShow()
		return false
	}
	if !finish {
		cf.idx++
		if cf.idx < len(cf.subs) {
			m.confirmShow()
			return true
		}
	}
	m.cf = nil
	m.msg, m.hasMsg = Msg{}, false
	if m.buf.UndoLen() > cf.undo {
		m.buf.JoinSince(cf.undo)
	}
	if cf.done > 0 {
		m.setCur(m.firstNB(m.lineOf(m.cur())))
		m.noteChange(m.cur())
		if cf.done > 2 {
			m.message(MsgSubstitutions, "", cf.done, cf.lines)
		}
	}
	m.normalizeCursor()
	return true
}

// globalState collects what the commands of :g report.
type globalState struct {
	out        strings.Builder
	printed    int
	subs       int
	subLines   int
	truncated  bool
	maxPrinted int
}

func (g *globalState) print(text string, line int, number bool) {
	if g.out.Len() >= maxListing {
		g.truncated = true
		return
	}
	if g.out.Len() > 0 {
		g.out.WriteByte('\n')
	}
	if number {
		g.out.WriteString(padNum(line))
	}
	g.out.WriteString(text)
	g.printed++
}

// exGlobal is :g/pat/cmd and :v/pat/cmd: the lines that match (do not
// match) are marked, then cmd runs on each that is still there.
func (m *Machine) exGlobal(c *exCmd) bool {
	if m.glob != nil {
		m.message(MsgNotSupported, ":g in :g")
		return false
	}
	arg := c.arg
	if arg == "" {
		m.message(MsgArgRequired, "")
		return false
	}
	delim := arg[0]
	if delim >= 'a' && delim <= 'z' || delim >= 'A' && delim <= 'Z' || delim >= '0' && delim <= '9' ||
		delim == '\\' || delim == '"' || delim == '|' || delim == ' ' {
		m.message(MsgInvalidArgument, clip(arg, 40))
		return false
	}
	pat, cmd, _ := splitPattern(arg[1:], delim)
	if pat == "" {
		pat = m.sh.lastSearch
		if pat == "" {
			m.message(MsgNoPrevPattern, "")
			return false
		}
	}
	if strings.TrimSpace(cmd) == "" {
		cmd = "p"
	}
	comp, ok := m.compile(pat)
	if !ok {
		return false
	}
	m.sh.lastSearch, m.sh.noHL = pat, false
	if c.addrs == 0 {
		c.l1, c.l2 = 1, m.lastLine()+1
	}
	l1, l2, ok := m.lines0(c)
	if !ok {
		return false
	}
	// The lines that match.
	b, base, to := m.lineBytes(l1, l2)
	hit := make([]bool, l2-l1+1)
	line, lp := l1, 0
	comp.mt.Each(b, 0, to+1, func(loc []int) bool {
		s, _, ok := comp.span(loc)
		if !ok || s < 0 {
			return true
		}
		if s > to {
			return false
		}
		for lp < s {
			if b[lp] == '\n' {
				line++
			}
			lp++
		}
		hit[line-l1] = true
		return true
	})
	invert := c.name == "vglobal"
	var offs []int
	lp = 0
	for i := range hit {
		if hit[i] != invert {
			offs = append(offs, base+lp)
		}
		if n := bytes.IndexByte(b[lp:], '\n'); n >= 0 {
			lp += n + 1
		}
	}
	if len(offs) == 0 {
		if invert {
			m.message(MsgPatternEveryLine, pat)
		} else {
			m.message(MsgPatternNotFound, pat)
		}
		return true
	}
	g := m.newLineMarks(offs)
	defer m.dropLineMarks(g)
	m.glob = &globalState{}
	defer func() { m.glob = nil }()
	for {
		off, ok := g.nextMark()
		if !ok {
			break
		}
		m.setCur(off)
		if !m.runEx(cmd) && m.msg.Error() && m.msg.ID != MsgPatternNotFound {
			break
		}
	}
	gs := m.glob
	switch {
	case gs.out.Len() > 0:
		m.message(MsgList, gs.out.String())
	case gs.subs > 2:
		m.message(MsgSubstitutions, "", gs.subs, gs.subLines)
	}
	m.normalizeCursor()
	return true
}

// lineMarks are lines a command visits one by one (:g, :normal with a
// range) while the text changes: the offsets of their starts, kept up to
// date with every change. A line that is deleted is dropped.
//
// Changes mostly happen near the line being visited, so the marks after a
// change are shifted lazily: off[j] + delta for every j >= lazy. A change
// costs the marks it passes over, which keeps a :g linear in practice.
type lineMarks struct {
	off   []int
	dead  []bool
	next  int // the next mark to visit
	lazy  int
	delta int
}

func (m *Machine) newLineMarks(offs []int) *lineMarks {
	g := &lineMarks{off: offs, dead: make([]bool, len(offs))}
	m.lms = append(m.lms, g)
	return g
}

func (m *Machine) dropLineMarks(g *lineMarks) {
	for i, x := range m.lms {
		if x == g {
			m.lms = append(m.lms[:i], m.lms[i+1:]...)
			return
		}
	}
}

// lineMarksRange marks lines l1..l2 (0-based).
func (m *Machine) lineMarksRange(l1, l2 int) *lineMarks {
	offs := make([]int, 0, l2-l1+1)
	for l := l1; l <= l2; l++ {
		offs = append(offs, m.buf.LineStart(l))
	}
	return m.newLineMarks(offs)
}

func (g *lineMarks) get(j int) int {
	if j >= g.lazy {
		return g.off[j] + g.delta
	}
	return g.off[j]
}

// nextMark returns the next line that is still there.
func (g *lineMarks) nextMark() (int, bool) {
	for g.next < len(g.off) {
		j := g.next
		g.next++
		if j >= g.lazy {
			g.off[j] += g.delta
			g.lazy = j + 1
		}
		if !g.dead[j] {
			return g.off[j], true
		}
	}
	return 0, false
}

// shift moves one mark with a change; a line whose start the change took
// away (or that it deleted from its start) is dead.
func (g *lineMarks) shift(j, p int, ed buffer.Edit) int {
	end := ed.Start + ed.Deleted
	if ed.Deleted > 0 && (p > ed.Start && p < end || p == ed.Start && ed.Removed > ed.Inserted) {
		g.dead[j] = true
		return ed.Start
	}
	return shiftOff(p, ed)
}

// edit follows a change of the text.
func (g *lineMarks) edit(ed buffer.Edit) {
	end := ed.Start + ed.Deleted
	// The marks held one by one, [next, lazy): those at or after the change
	// move; those after it all go back to the lazy part.
	lo := g.next + sort.Search(max(g.lazy-g.next, 0), func(x int) bool { return g.off[g.next+x] >= ed.Start })
	hi := lo
	for hi < g.lazy && g.off[hi] < end {
		g.off[hi] = g.shift(hi, g.off[hi], ed)
		hi++
	}
	if hi < g.lazy {
		for j := hi; j < g.lazy; j++ {
			g.off[j] -= g.delta
		}
		g.lazy = hi
	} else {
		// The lazy marks before the end of the change are taken one by one.
		for g.lazy < len(g.off) {
			p := g.off[g.lazy] + g.delta
			if p >= end {
				break
			}
			g.off[g.lazy] = g.shift(g.lazy, p, ed)
			g.lazy++
		}
	}
	g.delta += ed.Added - ed.Deleted
}

// optionsChanged lists the options that differ from the defaults (":set").
func (o *Options) changed() string {
	d := DefaultOptions()
	var out []string
	for i := range optDefs {
		def := &optDefs[i]
		same := false
		switch def.kind {
		case optBool:
			same = *def.b(o) == *def.b(&d)
		case optInt:
			same = *def.n(o) == *def.n(&d)
		default:
			same = *def.s(o) == *def.s(&d)
		}
		if !same {
			out = append(out, o.show(def))
		}
	}
	if len(out) == 0 {
		return "--- Options ---"
	}
	return "--- Options ---\n" + strings.Join(out, "\n")
}
