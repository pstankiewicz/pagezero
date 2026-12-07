package vim

import (
	"strings"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/search"
)

// visState is a visual selection: where it started and the cursor end.
type visState struct {
	start, cur int
	mode       Mode
	eol        bool // "$" in visual block mode: every line to its end
}

// visRegion is the size of a visual selection, for "." after a visual
// operator.
type visRegion struct {
	mode  Mode
	lines int
	cols  int // characters (one line), the end column, or the block width
	eol   bool
}

// VisualCursor returns where the cursor of visual mode is (the host draws
// the selection from its cursors, the cursor block here).
func (m *Machine) VisualCursor() (int, bool) {
	if !m.isVisual() {
		return 0, false
	}
	return min(m.vis.cur, m.buf.Len()), true
}

func (m *Machine) startVisual(mode Mode, at int) {
	sels, prim := m.h.Sels()
	if len(sels) > 1 {
		m.h.SetSels(sels[prim:prim+1], 0)
	}
	m.mode = mode
	m.vis = visState{start: at, cur: at, mode: mode}
}

// showVisual gives the host the selection as cursors.
func (m *Machine) showVisual() {
	d := m.data()
	s, c := m.vis.start, m.vis.cur
	switch m.mode {
	case Visual:
		if c >= s {
			m.h.SetSels([]buffer.Sel{{Anchor: s, Head: min(nextRune(d, c), d.Len())}}, 0)
		} else {
			m.h.SetSels([]buffer.Sel{{Anchor: min(nextRune(d, s), d.Len()), Head: c}}, 0)
		}
	case VisualLine:
		l1, l2 := lineStart(d, min(s, c)), lineEnd(d, max(s, c))
		if l2 < d.Len() {
			l2++
		}
		if c >= s {
			m.h.SetSels([]buffer.Sel{{Anchor: l1, Head: l2}}, 0)
		} else {
			m.h.SetSels([]buffer.Sel{{Anchor: l2, Head: l1}}, 0)
		}
	case VisualBlock:
		rg := m.visualRange()
		var sels []buffer.Sel
		prim := 0
		cl := m.lineOf(c)
		for l := rg.l1; l <= rg.l2; l++ {
			a, b := m.blockCols(d, l, rg)
			if l == cl {
				prim = len(sels)
			}
			sels = append(sels, buffer.Sel{Anchor: a, Head: b})
		}
		m.h.SetSels(sels, prim)
	}
}

// exitVisual leaves visual mode; gv and the '< and '> marks remember it.
func (m *Machine) exitVisual() {
	if !m.isVisual() {
		return
	}
	m.lastVis, m.hasLast = m.vis, true
	m.lastVis.mode = m.mode
	s, e := min(m.vis.start, m.vis.cur), max(m.vis.start, m.vis.cur)
	if m.mode == VisualLine {
		d := m.data()
		s, e = lineStart(d, s), lastChar(d, e)
	}
	m.setMark('<', s)
	m.setMark('>', e)
	cur := m.vis.cur
	m.mode = Normal
	m.setCur(clampNormal(m.data(), cur))
}

// Clicked follows a click or a drag in the text, which moved the host's
// cursor: a selection becomes visual mode, a plain click leaves visual mode
// and puts the cursor on a character. Insert mode stays as it is.
func (m *Machine) Clicked() {
	if m.mode == CmdLine {
		m.cmdLeave()
	}
	if m.cf != nil || m.mode == Insert || m.mode == Replace {
		return
	}
	m.pend = m.pend[:0]
	sels, p := m.h.Sels()
	if len(sels) == 0 {
		return
	}
	s := sels[p]
	if m.isVisual() {
		m.lastVis, m.hasLast = m.vis, true
		m.lastVis.mode = m.mode
		m.mode = Normal
	}
	if s.Anchor == s.Head {
		m.normalizeCursor()
		return
	}
	d := m.data()
	cur := s.Head
	if s.Head > s.Anchor {
		cur = prevRune(d, s.Head)
	}
	m.mode = Visual
	m.vis = visState{start: s.Anchor, cur: cur, mode: Visual}
	m.showVisual()
}

// reselect is gv.
func (m *Machine) reselect() bool {
	if !m.hasLast {
		return false
	}
	last := m.lastVis
	if m.isVisual() {
		m.lastVis = m.vis
		m.lastVis.mode = m.mode
	}
	n := m.buf.Len()
	m.mode = last.mode
	m.vis = visState{start: min(last.start, n), cur: min(last.cur, n), mode: last.mode, eol: last.eol}
	m.showVisual()
	return true
}

// region returns the size of the selection.
func (m *Machine) region() visRegion {
	d := m.data()
	rg := m.visualRange()
	r := visRegion{mode: m.mode, eol: m.vis.eol}
	switch m.mode {
	case Visual:
		s, e := min(m.vis.start, m.vis.cur), max(m.vis.start, m.vis.cur)
		r.lines = m.lineOf(e) - m.lineOf(s) + 1
		if r.lines == 1 {
			r.cols = len([]rune(string(d.Slice(s, min(nextRune(d, e), d.Len())))))
		} else {
			r.cols = dispCol(d, lineStart(d, e), e, m.ts())
		}
	case VisualLine:
		r.lines = rg.l2 - rg.l1 + 1
	default:
		r.lines, r.cols = rg.l2-rg.l1+1, rg.c2-rg.c1+1
	}
	return r
}

// selectRegion selects a region of the same size at the cursor (for ".").
func (m *Machine) selectRegion(r visRegion) {
	d := m.data()
	p := m.cur()
	m.startVisual(r.mode, p)
	line := min(m.lineOf(p)+r.lines-1, m.lastLine())
	switch r.mode {
	case Visual:
		if r.lines == 1 {
			e := p
			for i := 1; i < r.cols && e < lastChar(d, p); i++ {
				e = nextRune(d, e)
			}
			m.vis.cur = e
		} else {
			m.vis.cur = offAtCol(d, m.buf.LineStart(line), r.cols, m.ts(), false)
		}
	case VisualLine:
		m.vis.cur = m.buf.LineStart(line)
	default:
		col := dispCol(d, lineStart(d, p), p, m.ts())
		m.vis.cur = offAtCol(d, m.buf.LineStart(line), col+r.cols-1, m.ts(), false)
		m.vis.eol = r.eol
	}
	m.showVisual()
}

// visualRange returns the selection as an operator range.
func (m *Machine) visualRange() opRange {
	d := m.data()
	s, c := m.vis.start, m.vis.cur
	switch m.mode {
	case VisualLine:
		return lineRange(m.lineOf(s), m.lineOf(c))
	case VisualBlock:
		ts := m.ts()
		sl, cl := lineStart(d, s), lineStart(d, c)
		cs, cc := dispCol(d, sl, s, ts), dispCol(d, cl, c, ts)
		ce := func(ls, p int) int {
			if p < d.Len() && d.At(p) != '\n' {
				return dispCol(d, ls, nextRune(d, p), ts) - 1
			}
			return dispCol(d, ls, p, ts)
		}
		es, ec := ce(sl, s), ce(cl, c)
		return opRange{kind: Blockwise, l1: m.lineOf(min(s, c)), l2: m.lineOf(max(s, c)),
			c1: min(cs, cc), c2: max(es, ec), eol: m.vis.eol}
	}
	lo, hi := min(s, c), max(s, c)
	return opRange{start: lo, end: min(nextRune(d, hi), d.Len())}
}

// execVisual runs a command of visual mode.
func (m *Machine) execVisual(c ncmd) bool {
	d := m.data()
	switch {
	case c.name == "<Esc>" || c.name == "<C-c>":
		m.exitVisual()
		return true
	case c.name == "v" || c.name == "V" || c.name == "<C-v>":
		mode := map[string]Mode{"v": Visual, "V": VisualLine, "<C-v>": VisualBlock}[c.name]
		if mode == m.mode {
			m.exitVisual()
			return true
		}
		m.mode, m.vis.mode = mode, mode
		m.showVisual()
		return true
	case c.name == "gv":
		return m.reselect()
	case c.name == "o" || c.name == "O" && m.mode != VisualBlock:
		m.vis.start, m.vis.cur = m.vis.cur, m.vis.start
		m.showVisual()
		return true
	case c.name == "O":
		// The other corner on the same line.
		ts := m.ts()
		sl, cl := lineStart(d, m.vis.start), lineStart(d, m.vis.cur)
		sc, cc := dispCol(d, sl, m.vis.start, ts), dispCol(d, cl, m.vis.cur, ts)
		m.vis.start = offAtCol(d, sl, cc, ts, false)
		m.vis.cur = offAtCol(d, cl, sc, ts, false)
		m.showVisual()
		return true
	case motionNames[c.name] && c.op == "":
		r, ok := m.motion(c.name, c.arg, c.count, m.vis.cur, "")
		if !ok {
			return false
		}
		if r.jump {
			m.pushJump(m.vis.cur)
		}
		if r.keepWant {
			if m.want < 0 && !m.wantEnd {
				m.want = dispCol(d, lineStart(d, m.vis.cur), m.vis.cur, m.ts())
			}
		} else {
			m.want, m.wantEnd = -1, r.wantEnd
		}
		m.vis.eol = m.mode == VisualBlock && r.wantEnd
		if r.keepWant && m.wantEnd && m.mode == VisualBlock {
			m.vis.eol = true
		}
		m.vis.cur = min(r.pos, d.Len())
		if m.mode == Visual && m.wantEnd && (r.wantEnd || r.keepWant) {
			m.vis.cur = lineEnd(d, m.vis.cur) // v$ takes the line break too
		}
		m.showVisual()
		return true
	case isTextObject(c.name):
		return m.visualObject(c)
	case c.name == "/" || c.name == "?":
		m.startCmdLine(rune(c.name[0]), "")
		m.cl.count = c.count
		return true
	}
	if c.name == "*" || c.name == "#" {
		rg := m.visualRange()
		text := string(d.Slice(rg.start, rg.end))
		if rg.kind != Charwise || text == "" || strings.Contains(text, "\n") {
			return false
		}
		m.exitVisual()
		dir := 1
		if c.name == "#" {
			dir = -1
		}
		m.sh.lastSearch, m.sh.searchDir, m.sh.lastOff = search.EscapeVim(text), dir, searchOffset{}
		m.sh.noHL = false
		r, ok := m.searchMotion2(dir, c.count, rg.start)
		if !ok {
			return false
		}
		m.pushJump(m.cur())
		m.setCur(r.pos)
		return true
	}
	// Commands on the selection.
	rg := m.visualRange()
	region := m.region()
	op := c.op
	reg := c.reg
	n := c.count1()
	from := m.vis.cur
	switch c.name {
	case "x", "<Del>":
		op = "d"
	case "X", "D":
		op = "d"
		if m.mode == VisualBlock && c.name == "D" {
			rg.eol = true
		} else if rg.kind != Blockwise {
			rg = m.linesOf(rg)
		}
	case "Y":
		op = "y"
		if rg.kind != Blockwise {
			rg = m.linesOf(rg)
		}
	case "s":
		op = "c"
	case "C", "S", "R":
		op = "c"
		if m.mode == VisualBlock && c.name == "C" {
			rg.eol = true
		} else if rg.kind != Blockwise || c.name != "C" {
			rg = m.linesOf(rg)
		}
	case "u":
		op = "gu"
	case "U":
		op = "gU"
	case "~":
		op = "g~"
	}
	if op == "" && c.name == "" {
		return false
	}
	m.recVis = &region
	if op != "" {
		m.exitVisual()
		m.visOp = true
		defer func() { m.visOp = false }()
		if op == "c" && rg.kind == Blockwise {
			m.changed = true
			return m.opChange(rg, reg)
		}
		return m.applyOp(op, rg, reg, from, n)
	}
	switch c.name {
	case "J", "gJ":
		m.exitVisual()
		if m.readOnly() {
			return false
		}
		m.changed = true
		l1, l2 := m.lineOf(min(m.vis.start, m.vis.cur)), m.lineOf(max(m.vis.start, m.vis.cur))
		if rg.kind == Charwise {
			l1, l2 = m.lineOf(rg.start), m.lineOf(max(rg.end-1, rg.start))
		} else {
			l1, l2 = rg.l1, rg.l2
		}
		return m.join(l1, max(l2-l1+1, 2), c.name == "J")
	case "r":
		m.exitVisual()
		return m.visualReplace(rg, c.arg)
	case "p", "P":
		m.exitVisual()
		return m.visualPut(rg, reg, n)
	case "I", "A":
		if m.readOnly() {
			return false
		}
		m.exitVisual()
		m.changed = true
		switch rg.kind {
		case Blockwise:
			m.blockCarets(rg, c.name == "A")
			m.enterInsert('b', 1)
		case Linewise:
			if c.name == "I" {
				m.setCur(m.buf.LineStart(rg.l1))
			} else {
				m.setCur(lineEnd(m.data(), m.buf.LineStart(rg.l2)))
			}
			m.enterInsert('i', 1)
		default:
			if c.name == "I" {
				m.setCur(rg.start)
			} else {
				m.setCur(rg.end)
			}
			m.enterInsert('i', 1)
		}
		return true
	case ":":
		m.exitVisual()
		m.startCmdLine(':', "'<,'>")
		return true
	case "<C-a>", "<C-x>", "g<C-a>", "g<C-x>":
		m.exitVisual()
		return m.visualIncrement(rg, n, strings.HasSuffix(c.name, "<C-x>"), c.name[0] == 'g')
	case "K":
		m.exitVisual()
		m.h.Command(Command{Name: "help"})
		return true
	case "gd":
		m.exitVisual()
		m.h.Command(Command{Name: "definition"})
		return true
	}
	return false
}

// linesOf turns a range into the lines it touches.
func (m *Machine) linesOf(rg opRange) opRange {
	if rg.kind == Charwise {
		return lineRange(m.lineOf(rg.start), m.lineOf(max(rg.end-1, rg.start)))
	}
	return lineRange(rg.l1, rg.l2)
}

// visualObject extends the selection with a text object.
func (m *Machine) visualObject(c ncmd) bool {
	d := m.data()
	at := m.vis.cur
	single := m.vis.start == m.vis.cur
	if !single && m.vis.cur >= m.vis.start {
		at = min(nextRune(d, m.vis.cur), d.Len())
	}
	o, ok := m.textObject(c.name, c.count, at)
	if !ok {
		return false
	}
	if o.kind == Linewise {
		if m.mode != VisualLine {
			m.mode, m.vis.mode = VisualLine, VisualLine
		}
		s := m.buf.LineStart(o.l1)
		e := m.buf.LineStart(o.l2)
		if single || o.l1 < m.lineOf(m.vis.start) {
			m.vis.start = s
		}
		m.vis.cur = e
		m.showVisual()
		return true
	}
	if o.end <= o.start {
		return false
	}
	if m.mode == VisualLine {
		m.mode, m.vis.mode = Visual, Visual
	}
	if single || o.start < m.vis.start {
		m.vis.start = o.start
	}
	m.vis.cur = prevRune(d, o.end)
	m.showVisual()
	return true
}

// visualReplace is r in visual mode: every character becomes ch.
func (m *Machine) visualReplace(rg opRange, k Key) bool {
	if m.readOnly() {
		return false
	}
	k = k.Normal()
	ch := string(k.R)
	switch {
	case k.Is(KeyTab):
		ch = "\t"
	case !k.IsChar():
		return false
	}
	m.changed = true
	repl := func(s, e int) {
		d := m.data()
		var b strings.Builder
		for i := s; i < e; {
			if d.At(i) == '\n' {
				b.WriteByte('\n')
				i++
				continue
			}
			b.WriteString(ch)
			i = nextRune(d, i)
		}
		m.h.Edit(s, e, []byte(b.String()))
	}
	switch rg.kind {
	case Blockwise:
		for l := rg.l1; l <= rg.l2; l++ {
			s, e := m.blockCols(m.data(), l, rg)
			repl(s, e)
		}
		d := m.data()
		m.setCur(offAtCol(d, m.buf.LineStart(rg.l1), rg.c1, m.ts(), false))
	case Linewise:
		s := m.buf.LineStart(rg.l1)
		repl(s, lineEnd(m.data(), m.buf.LineStart(rg.l2)))
		m.setCur(s)
	default:
		repl(rg.start, rg.end)
		m.setCur(rg.start)
	}
	return true
}

// visualPut is p and P in visual mode: the register replaces the selection,
// whose text goes to the unnamed register.
func (m *Machine) visualPut(rg opRange, reg byte, n int) bool {
	if m.readOnly() {
		return false
	}
	m.changed = true
	return m.readReg(reg, func(put Register) {
		old := m.rangeText(rg)
		switch rg.kind {
		case Linewise:
			s, e := m.lineSpan(rg.l1, rg.l2)
			text := put.Text
			if put.Kind != Linewise {
				text += "\n"
			}
			text = strings.Repeat(text, max(n, 1))
			if e == m.buf.Len() && s > 0 && s == m.buf.LineStart(rg.l1)-1 {
				// The last lines: their line break was before them.
				m.h.Edit(s, e, []byte("\n"+strings.TrimSuffix(text, "\n")))
				s++
			} else {
				m.h.Edit(s, e, []byte(text))
			}
			m.setCur(firstNonBlank(m.data(), s))
		case Blockwise:
			for l := rg.l2; l >= rg.l1; l-- {
				a, b := m.blockCols(m.data(), l, rg)
				m.h.Edit(a, b, nil)
			}
			d := m.data()
			m.setCur(offAtCol(d, m.buf.LineStart(rg.l1), rg.c1, m.ts(), true))
			m.putText(put, n, true, false)
		default:
			m.h.Edit(rg.start, rg.end, nil)
			m.setCur(rg.start)
			if put.Kind == Linewise {
				// Lines into a line: it is split around them.
				m.h.Edit(rg.start, rg.start, []byte("\n"))
				m.setCur(rg.start + 1)
			}
			m.putText(put, n, true, false)
		}
		if reg != '_' {
			m.store(0, old, false, old.Kind == Charwise && !strings.Contains(old.Text, "\n"))
		}
	})
}

// visualIncrement is Ctrl-A and Ctrl-X on the selection: the first number of
// every line, with g one more on each line.
func (m *Machine) visualIncrement(rg opRange, n int, down, progressive bool) bool {
	if m.readOnly() {
		return false
	}
	l1, l2 := rg.l1, rg.l2
	if rg.kind == Charwise {
		l1, l2 = m.lineOf(rg.start), m.lineOf(max(rg.end-1, rg.start))
	}
	step := n
	if down {
		step = -n
	}
	delta := step
	any := false
	for l := l1; l <= l2; l++ {
		d := m.data()
		ls := m.buf.LineStart(l)
		from, limit := ls, -1
		switch rg.kind {
		case Charwise:
			if l == l1 {
				from = rg.start
			}
			if l == l2 {
				limit = rg.end
			}
		case Blockwise:
			from, limit = m.blockCols(d, l, rg)
		}
		if _, ok := m.increment(from, delta, limit); ok {
			any = true
			if progressive {
				delta += step
			}
		}
	}
	if !any {
		return false
	}
	m.changed = true
	m.setCur(clampNormal(m.data(), m.buf.LineStart(l1)))
	return true
}
