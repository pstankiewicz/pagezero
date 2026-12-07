package vim

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"pagezero/internal/editor/buffer"
)

// cmdStart begins a normal mode command: where the undo history is, and the
// keys for ".".
func (m *Machine) cmdStart() {
	m.undoStart = m.buf.UndoLen()
	m.changed = false
	m.rec = m.rec[:0]
	m.recVis = nil
	m.recCount, m.recReg = 0, 0
}

// normalKey adds a key to the command being typed and runs it when complete.
func (m *Machine) normalKey(k Key) bool {
	if len(m.pend) == 0 && !m.ins.oneShot {
		m.cmdStart()
	}
	m.pend = append(m.pend, k)
	c, st, _ := parseNormal(m.pend, m.isVisual(), m.sh.Opt.TildeOp, m.macro != 0)
	switch st {
	case parseMore:
		return true
	case parseBad:
		m.pend = m.pend[:0]
		m.afterCmd()
		return false
	}
	m.pend = m.pend[:0]
	m.rec = append(m.rec[:0], c.core...)
	m.recCount, m.recReg = c.count, c.reg
	var ok bool
	if m.isVisual() {
		ok = m.execVisual(c)
	} else {
		ok = m.exec(c)
	}
	m.afterCmd()
	return ok
}

// afterCmd ends a command unless it went on to insert mode or the command
// line: the undo step, ".", the cursor on a character.
func (m *Machine) afterCmd() {
	switch m.mode {
	case Insert, Replace, CmdLine:
		return
	}
	if m.ins.oneShot {
		// Ctrl-O ran its command: back to insert mode.
		m.ins.oneShot = false
		m.mode = Insert
		if m.ins.replace {
			m.mode = Replace
		}
		return
	}
	m.finishChange(m.changed)
	if !m.isVisual() {
		m.normalizeCursor()
	}
}

// finishChange makes the command one undo step and, when it changed the
// text, the command "." repeats.
func (m *Machine) finishChange(changed bool) {
	if m.buf.UndoLen() > m.undoStart {
		m.buf.JoinSince(m.undoStart)
	}
	if changed && m.repeating == 0 {
		m.sh.dot = dotCmd{keys: append([]Key(nil), m.rec...), count: m.recCount, reg: m.recReg, vis: m.recVis}
	}
	m.changed = false
}

// exec runs a normal mode command.
func (m *Machine) exec(c ncmd) bool {
	if c.op != "" {
		return m.execOperator(c)
	}
	if motionNames[c.name] {
		return m.execMotion(c)
	}
	return m.execCommand(c)
}

// execMotion moves every cursor (a jump only the primary one).
func (m *Machine) execMotion(c ncmd) bool {
	if c.name == "gn" || c.name == "gN" {
		dir := 1
		if c.name == "gN" {
			dir = -1
		}
		s, e, ok := m.gnRange(dir, m.cur())
		if !ok {
			return false
		}
		m.startVisual(Visual, s)
		m.vis.cur = prevRune(m.data(), e)
		if dir < 0 {
			m.vis.start, m.vis.cur = m.vis.cur, s
		}
		m.showVisual()
		return true
	}
	sels, prim := m.h.Sels()
	from := m.cur()
	r, ok := m.motion(c.name, c.arg, c.count, from, "")
	if !ok {
		return false
	}
	if r.jump {
		m.pushJump(from)
		sels, prim = sels[prim:prim+1], 0
	}
	d := m.data()
	want, wantEnd := m.want, m.wantEnd
	if r.keepWant && want < 0 && !wantEnd {
		want = dispCol(d, lineStart(d, from), from, m.ts())
	}
	for i := range sels {
		p := r.pos
		if i != prim {
			m.want = -1
			rr, ok := m.motion(c.name, c.arg, c.count, sels[i].Head, "")
			if !ok {
				continue
			}
			p = rr.pos
		}
		p = clampNormal(d, p)
		sels[i] = buffer.Sel{Anchor: p, Head: p}
	}
	if r.keepWant {
		m.want, m.wantEnd = want, wantEnd
	} else {
		m.want, m.wantEnd = -1, r.wantEnd
	}
	m.h.SetSels(sels, prim)
	return true
}

// opRange is the text an operator works on.
type opRange struct {
	start, end int // bytes, for a characterwise range
	kind       RegKind
	l1, l2     int // lines, for linewise and block ranges
	c1, c2     int // display columns of a block, inclusive
	eol        bool
	name       string // the motion, for the "small delete" rule
}

// lines makes a linewise range.
func lineRange(l1, l2 int) opRange {
	return opRange{kind: Linewise, l1: min(l1, l2), l2: max(l1, l2)}
}

// motionRange is the range of an operator's motion or text object.
func (m *Machine) motionRange(c ncmd, from int) (opRange, bool) {
	d := m.data()
	if c.linewise {
		l1 := m.lineOf(from)
		l2 := l1 + c.count1() - 1
		if l2 > m.lastLine() {
			if c.count > 1 && l1 == m.lastLine() {
				return opRange{}, false
			}
			l2 = m.lastLine()
		}
		return m.forced(c, lineRange(l1, l2), from, from), true
	}
	if isTextObject(c.name) {
		o, ok := m.textObject(c.name, c.count, from)
		if !ok {
			return opRange{}, false
		}
		if o.kind == Linewise {
			return m.forced(c, lineRange(o.l1, o.l2), from, from), true
		}
		return m.forced(c, opRange{start: o.start, end: o.end, name: c.name}, o.start, o.end), true
	}
	name := c.name
	var r mres
	var ok bool
	if c.op == "c" && (name == "w" || name == "W") && from < d.Len() && !isBlank(d.At(from)) && d.At(from) != '\n' {
		// "cw" is "ce", without the blanks after the word.
		big := name == "W"
		p := from
		if q := nextRune(d, p); q < d.Len() && d.At(q) != '\n' && m.charClass(d.At(q), big) == m.charClass(d.At(p), big) {
			p, _ = m.endWord(d, p, big)
		}
		for i := 1; i < c.count1(); i++ {
			p, _ = m.endWord(d, p, big)
		}
		r, ok = mres{pos: p, inclusive: true}, true
	} else {
		r, ok = m.motion(name, c.arg, c.count, from, c.op)
	}
	if !ok {
		return opRange{}, false
	}
	if r.jump {
		m.setMark('\'', from)
	}
	if r.linewise {
		return m.forced(c, lineRange(m.lineOf(from), m.lineOf(r.pos)), from, r.pos), true
	}
	s, e := min(from, r.pos), max(from, r.pos)
	if r.inclusive && e < d.Len() {
		e = nextRune(d, e)
	}
	rg := opRange{start: s, end: e, name: name}
	if c.force == "" && !r.inclusive && e > s && e == lineStart(d, e) && m.lineOf(s) < m.lineOf(e) && name != "j" {
		// The exclusive rule: an end in the first column moves to the end of
		// the line before, and a start before the text makes it linewise.
		rg.end = e - 1
		if s <= firstNonBlank(d, lineStart(d, s)) {
			return lineRange(m.lineOf(s), m.lineOf(e-1)), true
		}
	}
	return m.forced(c, rg, from, r.pos), true
}

// forced applies "v", "V" and Ctrl-V between the operator and the motion.
func (m *Machine) forced(c ncmd, rg opRange, from, to int) opRange {
	d := m.data()
	switch c.force {
	case "v":
		if rg.kind == Linewise {
			s, e := min(from, to), max(from, to)
			return opRange{start: s, end: e}
		}
		if rg.end > rg.start && rg.end == nextRune(d, max(from, to)) {
			rg.end = max(from, to) // inclusive becomes exclusive
		} else if rg.end < d.Len() {
			rg.end = nextRune(d, rg.end)
		}
	case "V":
		if rg.kind != Linewise {
			return lineRange(m.lineOf(rg.start), m.lineOf(max(rg.end-1, rg.start)))
		}
	case "<C-v>":
		l1, l2 := m.lineOf(from), m.lineOf(to)
		c1 := dispCol(d, lineStart(d, from), from, m.ts())
		c2 := dispCol(d, lineStart(d, to), to, m.ts())
		return opRange{kind: Blockwise, l1: min(l1, l2), l2: max(l1, l2), c1: min(c1, c2), c2: max(c1, c2)}
	}
	return rg
}

// execOperator runs an operator on its motion.
func (m *Machine) execOperator(c ncmd) bool {
	if c.name == "/" || c.name == "?" {
		// The motion is a search typed on the command line.
		m.startCmdLine(rune(c.name[0]), "")
		op := c
		m.cl.op = &op
		return true
	}
	from := m.cur()
	rg, ok := m.motionRange(c, from)
	if !ok {
		return false
	}
	return m.applyOp(c.op, rg, c.reg, from, c.count1())
}

// readOnly refuses a change of a read-only buffer.
func (m *Machine) readOnly() bool {
	if m.buf.ReadOnly() {
		m.message(MsgReadOnly, "")
		return true
	}
	return false
}

// applyOp runs an operator on a range.
func (m *Machine) applyOp(op string, rg opRange, reg byte, from, count int) bool {
	if op != "y" && op != "zf" && m.readOnly() {
		return false
	}
	switch op {
	case "d":
		m.changed = true
		return m.opDelete(rg, reg)
	case "y":
		return m.opYank(rg, reg, from)
	case "c":
		m.changed = true
		return m.opChange(rg, reg)
	case "<", ">":
		m.changed = true
		times := 1
		if m.visOp {
			times = count
		}
		return m.opShift(rg, op == ">", times)
	case "=":
		m.changed = true
		return m.opIndent(rg)
	case "g~", "gu", "gU", "g?", "~":
		m.changed = true
		return m.opCase(rg, op)
	case "gq", "gw":
		m.changed = true
		l1, l2 := m.rangeLines(rg)
		return m.opFormat(l1, l2, op == "gw", from)
	case "zf":
		l1, l2 := m.rangeLines(rg)
		if !m.h.FoldRange(l1, l2) {
			return false
		}
		m.setCur(m.firstNB(l1))
		return true
	case "!":
		l1, l2 := m.rangeLines(rg)
		return m.opFilter(l1, l2)
	}
	m.message(MsgNotSupported, op)
	return false
}

// rangeLines returns the first and last line an operator range touches.
func (m *Machine) rangeLines(rg opRange) (int, int) {
	if rg.kind == Charwise {
		return m.lineOf(rg.start), m.lineOf(max(rg.end-1, rg.start))
	}
	return rg.l1, rg.l2
}

// rangeText returns the text of a range, as a register holds it.
func (m *Machine) rangeText(rg opRange) Register {
	d := m.data()
	switch rg.kind {
	case Linewise:
		s := m.buf.LineStart(rg.l1)
		e := lineEnd(d, m.buf.LineStart(rg.l2))
		return Register{Text: string(d.Slice(s, e)) + "\n", Kind: Linewise}
	case Blockwise:
		var b strings.Builder
		for l := rg.l1; l <= rg.l2; l++ {
			s, e := m.blockCols(d, l, rg)
			if l > rg.l1 {
				b.WriteByte('\n')
			}
			b.Write(d.Slice(s, e))
		}
		return Register{Text: b.String(), Kind: Blockwise}
	}
	return Register{Text: string(d.Slice(rg.start, rg.end)), Kind: Charwise}
}

// blockCols returns the bytes of line l that a block covers.
func (m *Machine) blockCols(d *text, l int, rg opRange) (int, int) {
	ls := m.buf.LineStart(l)
	le := lineEnd(d, ls)
	s := offAtCol(d, ls, rg.c1, m.ts(), true)
	if rg.eol {
		return s, le
	}
	e := offAtCol(d, ls, rg.c2, m.ts(), true)
	if e < le {
		e = nextRune(d, e)
	}
	return min(s, le), min(e, le)
}

// lineSpan returns the bytes linewise lines take, with the line break that
// goes with them (the one before them for the last lines of the text).
func (m *Machine) lineSpan(l1, l2 int) (int, int) {
	s := m.buf.LineStart(l1)
	if l2 < m.lastLine() {
		return s, m.buf.LineStart(l2 + 1)
	}
	if l1 > 0 {
		return s - 1, m.buf.Len()
	}
	return s, m.buf.Len()
}

// bigMotions are the motions whose deletes go to "1 even within a line.
var bigMotions = toSet("%", "(", ")", "`", "/", "?", "n", "N", "{", "}")

// storeDelete puts deleted text in the registers.
func (m *Machine) storeDelete(reg byte, rg opRange, text Register) {
	small := rg.kind == Charwise && !strings.Contains(text.Text, "\n") && !bigMotions[rg.name]
	m.store(reg, text, false, small)
}

// store writes a register, and the clipboard for "+, "* and 'clipboard'.
func (m *Machine) store(reg byte, rg Register, yank, small bool) {
	m.sh.regs.store(reg, rg, yank, small)
	if isClipboard(reg) || reg == 0 && m.sh.Opt.Clipboard != "" {
		m.sh.regs.clip = rg
		m.h.SetClipboard(rg.Text)
	}
}

func (m *Machine) opDelete(rg opRange, reg byte) bool {
	text := m.rangeText(rg)
	m.storeDelete(reg, rg, text)
	switch rg.kind {
	case Linewise:
		s, e := m.lineSpan(rg.l1, rg.l2)
		m.h.Edit(s, e, nil)
		line := min(rg.l1, m.lastLine())
		m.setCur(m.firstNB(line))
		if n := rg.l2 - rg.l1 + 1; n > 2 {
			m.message(MsgFewerLines, "", n)
		}
	case Blockwise:
		d := m.data()
		for l := rg.l2; l >= rg.l1; l-- {
			s, e := m.blockCols(d, l, rg)
			if e > s {
				m.h.Edit(s, e, nil)
			}
		}
		d = m.data()
		ls := m.buf.LineStart(rg.l1)
		m.setCur(clampNormal(d, offAtCol(d, ls, rg.c1, m.ts(), true)))
	default:
		if rg.end > rg.start {
			m.h.Edit(rg.start, rg.end, nil)
		}
		m.setCur(rg.start)
	}
	m.noteChange(m.cur())
	m.setMark('[', m.cur())
	m.setMark(']', m.cur())
	return true
}

func (m *Machine) opYank(rg opRange, reg byte, from int) bool {
	text := m.rangeText(rg)
	m.store(reg, text, true, false)
	d := m.data()
	switch rg.kind {
	case Linewise:
		m.setMark('[', m.buf.LineStart(rg.l1))
		m.setMark(']', lineEnd(d, m.buf.LineStart(rg.l2)))
		if line := m.lineOf(from); rg.l1 < line {
			m.setCur(m.atWant(rg.l1, m.wantCol(from), false, false))
		} else if m.visOp {
			m.setCur(m.firstNB(rg.l1))
		}
		if n := rg.l2 - rg.l1 + 1; n > 2 {
			m.message(MsgYankedLines, "", n)
		}
	case Blockwise:
		ls := m.buf.LineStart(rg.l1)
		m.setCur(clampNormal(d, offAtCol(d, ls, rg.c1, m.ts(), true)))
	default:
		m.setMark('[', rg.start)
		m.setMark(']', max(rg.end-1, rg.start))
		m.setCur(rg.start)
	}
	return true
}

func (m *Machine) opChange(rg opRange, reg byte) bool {
	text := m.rangeText(rg)
	m.storeDelete(reg, rg, text)
	d := m.data()
	switch rg.kind {
	case Linewise:
		s := m.buf.LineStart(rg.l1)
		e := lineEnd(d, m.buf.LineStart(rg.l2))
		ind := ""
		if m.sh.Opt.AutoIndent {
			ind = string(d.Slice(s, firstNonBlank(d, s)))
			if strings.ContainsRune(ind, '\n') {
				ind = ""
			}
		}
		m.h.Edit(s, e, []byte(ind))
		m.setCur(s + len(ind))
		m.enterInsert('c', 1)
	case Blockwise:
		for l := rg.l2; l >= rg.l1; l-- {
			s, e := m.blockCols(m.data(), l, rg)
			if e > s {
				m.h.Edit(s, e, nil)
			}
		}
		m.blockCarets(rg, false)
		m.enterInsert('b', 1)
	default:
		if rg.end > rg.start {
			m.h.Edit(rg.start, rg.end, nil)
		}
		m.setCur(rg.start)
		m.enterInsert('c', 1)
	}
	return true
}

// blockCarets puts a cursor on every line of a block, at its left edge (its
// right edge with right), for insert and change of visual block mode. Lines
// too short for the left edge get none unless right pads them.
func (m *Machine) blockCarets(rg opRange, right bool) {
	var sels []buffer.Sel
	for l := rg.l1; l <= rg.l2; l++ {
		d := m.data()
		ls := m.buf.LineStart(l)
		le := lineEnd(d, ls)
		col := rg.c1
		if right {
			col = rg.c2 + 1
		}
		if right && rg.eol {
			sels = append(sels, buffer.Sel{Anchor: le, Head: le})
			continue
		}
		w := dispCol(d, ls, le, m.ts())
		if w < col {
			if !right {
				continue
			}
			pad := strings.Repeat(" ", col-w)
			m.h.Edit(le, le, []byte(pad))
			le += len(pad)
			sels = append(sels, buffer.Sel{Anchor: le, Head: le})
			continue
		}
		p := offAtCol(m.data(), ls, col, m.ts(), true)
		sels = append(sels, buffer.Sel{Anchor: p, Head: p})
	}
	if len(sels) == 0 {
		return
	}
	m.h.SetSels(sels, 0)
}

// opShift is > and <: every line of the range by 'shiftwidth', times times.
func (m *Machine) opShift(rg opRange, right bool, times int) bool {
	l1, l2 := rg.l1, rg.l2
	if rg.kind == Charwise {
		l1, l2 = m.lineOf(rg.start), m.lineOf(max(rg.end-1, rg.start))
	}
	sw := m.sh.Opt.SW()
	for l := l2; l >= l1; l-- {
		d := m.data()
		ls := m.buf.LineStart(l)
		nb := firstNonBlank(d, ls)
		if nb == d.Len() || d.At(nb) == '\n' {
			if right || nb == ls {
				continue // empty lines are not shifted
			}
		}
		w := dispCol(d, ls, nb, m.ts())
		for i := 0; i < times; i++ {
			switch {
			case right && m.sh.Opt.ShiftRound:
				w = (w/sw + 1) * sw
			case right:
				w += sw
			case m.sh.Opt.ShiftRound && w%sw != 0:
				w = w / sw * sw
			default:
				w = max(w-sw, 0)
			}
		}
		m.h.Edit(ls, nb, []byte(m.indentText(w)))
	}
	m.setCur(m.firstNB(l1))
	m.noteChange(m.cur())
	return true
}

// opIndent is =: the IDE's formatter when the language has one, else each
// line gets the indent of the line above, one 'shiftwidth' more after an
// opening brace and one less before a closing one.
func (m *Machine) opIndent(rg opRange) bool {
	l1, l2 := rg.l1, rg.l2
	if rg.kind != Linewise {
		l1, l2 = m.lineOf(rg.start), m.lineOf(max(rg.end-1, rg.start))
	}
	d := m.data()
	s := m.buf.LineStart(l1)
	e := lineEnd(d, m.buf.LineStart(l2))
	if out, ok := m.h.Format(d.Slice(s, e)); ok {
		if string(out) != string(d.Slice(s, e)) {
			m.h.Edit(s, e, out)
		}
		m.setCur(m.firstNB(l1))
		return true
	}
	sw := m.sh.Opt.SW()
	prev := -1 // the indent of the line above, -1 when unknown
	prevOpen := false
	for l := l1 - 1; l >= 0; l-- {
		ls := m.buf.LineStart(l)
		nb := firstNonBlank(d, ls)
		if nb < d.Len() && d.At(nb) != '\n' {
			prev = dispCol(d, ls, nb, m.ts())
			t := strings.TrimRight(string(d.Slice(nb, lineEnd(d, ls))), " \t")
			prevOpen = strings.HasSuffix(t, "{")
			break
		}
	}
	for l := l1; l <= l2; l++ {
		d = m.data()
		ls := m.buf.LineStart(l)
		nb := firstNonBlank(d, ls)
		if nb == d.Len() || d.At(nb) == '\n' {
			if nb > ls {
				m.h.Edit(ls, nb, nil)
			}
			continue
		}
		w := dispCol(d, ls, nb, m.ts())
		if prev >= 0 {
			w = prev
			if prevOpen {
				w += sw
			}
		}
		if d.At(nb) == '}' {
			w = max(w-sw, 0)
		}
		t := strings.TrimRight(string(d.Slice(nb, lineEnd(d, ls))), " \t")
		prev, prevOpen = w, strings.HasSuffix(t, "{")
		if ind := m.indentText(w); ind != string(d.Slice(ls, nb)) {
			m.h.Edit(ls, nb, []byte(ind))
		}
	}
	m.setCur(m.firstNB(l1))
	return true
}

// convertCase changes the case of s for g~, gu, gU and g?.
func convertCase(s []byte, op string) []byte {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRune(s[i:])
		if r == utf8.RuneError && n <= 1 {
			out = append(out, s[i])
			i++
			continue
		}
		switch op {
		case "gu":
			r = unicode.ToLower(r)
		case "gU":
			r = unicode.ToUpper(r)
		case "g?":
			switch {
			case r >= 'a' && r <= 'z':
				r = 'a' + (r-'a'+13)%26
			case r >= 'A' && r <= 'Z':
				r = 'A' + (r-'A'+13)%26
			}
		default:
			if unicode.IsUpper(r) {
				r = unicode.ToLower(r)
			} else {
				r = unicode.ToUpper(r)
			}
		}
		out = utf8.AppendRune(out, r)
		i += n
	}
	return out
}

func (m *Machine) opCase(rg opRange, op string) bool {
	d := m.data()
	switch rg.kind {
	case Blockwise:
		for l := rg.l1; l <= rg.l2; l++ {
			s, e := m.blockCols(m.data(), l, rg)
			if e > s {
				m.h.Edit(s, e, convertCase(m.data().Slice(s, e), op))
			}
		}
		ls := m.buf.LineStart(rg.l1)
		m.setCur(clampNormal(m.data(), offAtCol(m.data(), ls, rg.c1, m.ts(), true)))
	case Linewise:
		s := m.buf.LineStart(rg.l1)
		e := lineEnd(d, m.buf.LineStart(rg.l2))
		cur := m.cur()
		m.h.Edit(s, e, convertCase(d.Slice(s, e), op))
		if m.visOp {
			m.setCur(s)
		} else {
			m.setCur(cur)
		}
	default:
		if rg.end > rg.start {
			m.h.Edit(rg.start, rg.end, convertCase(d.Slice(rg.start, rg.end), op))
		}
		m.setCur(rg.start)
	}
	m.noteChange(m.cur())
	return true
}

// execCommand runs a normal mode command that is no motion or operator.
func (m *Machine) execCommand(c ncmd) bool {
	d := m.data()
	from := m.cur()
	n := c.count1()
	switch c.name {
	case "x", "<Del>", "X", "D", "C", "s", "S", "Y":
		alias := map[string]ncmd{
			"x": {op: "d", name: "l"}, "<Del>": {op: "d", name: "l"}, "X": {op: "d", name: "h"},
			"D": {op: "d", name: "$"}, "C": {op: "c", name: "$"}, "s": {op: "c", name: "l"},
			"S": {op: "c", linewise: true}, "Y": {op: "y", linewise: true},
		}[c.name]
		alias.count, alias.reg = c.count, c.reg
		if (c.name == "x" || c.name == "<Del>" || c.name == "s") && (from >= d.Len() || d.At(from) == '\n') {
			if c.name == "s" {
				m.changed = true
				m.enterInsert('c', 1)
				return true
			}
			return false
		}
		if c.name == "S" {
			alias.op = "c"
		}
		return m.execOperator(alias)
	case "p", "P", "gp", "gP":
		return m.put(c.reg, n, c.name == "P" || c.name == "gP", c.name[0] == 'g')
	case "J", "gJ":
		if m.readOnly() {
			return false
		}
		m.changed = true
		return m.join(m.lineOf(from), max(n, 2), c.name == "J")
	case "r":
		return m.replaceChars(c.arg, n)
	case "~":
		if m.readOnly() {
			return false
		}
		if from >= d.Len() || d.At(from) == '\n' {
			return false
		}
		e := from
		le := lineEnd(d, from)
		for i := 0; i < n && e < le; i++ {
			e = nextRune(d, e)
		}
		m.changed = true
		m.h.Edit(from, e, convertCase(d.Slice(from, e), "~"))
		m.setCur(clampNormal(m.data(), e))
		return true
	case "u", "<C-r>":
		return m.undoRedo(c.name == "u", n)
	case "U":
		return m.undoRedo(true, 1)
	case ".":
		return m.repeatDot(c.count)
	case "i", "a", "I", "A", "gi", "gI", "<Insert>":
		if m.readOnly() {
			return false
		}
		m.changed = true
		m.insertAt(c.name, from)
		m.enterInsert(map[bool]byte{true: 'i', false: 'a'}[c.name != "a" && c.name != "A"], n)
		return true
	case "o", "O":
		if m.readOnly() {
			return false
		}
		m.changed = true
		m.openLine(c.name == "O")
		m.enterInsert(c.name[0], n)
		return true
	case "R":
		if m.readOnly() {
			return false
		}
		m.changed = true
		m.enterInsert('R', n)
		return true
	case "v", "V", "<C-v>":
		mode := map[string]Mode{"v": Visual, "V": VisualLine, "<C-v>": VisualBlock}[c.name]
		m.startVisual(mode, from)
		if c.count > 1 && mode == Visual {
			e := from
			for i := 1; i < c.count && e < lastChar(d, from); i++ {
				e = nextRune(d, e)
			}
			m.vis.cur = e
		}
		m.showVisual()
		return true
	case "gv":
		return m.reselect()
	case ":":
		init := ""
		if c.count > 0 {
			init = ".,.+" + itoa(c.count-1)
		}
		m.startCmdLine(':', init)
		return true
	case "/", "?":
		m.startCmdLine(rune(c.name[0]), "")
		m.cl.count = c.count
		return true
	case "&":
		m.changed = true
		return m.runEx("s")
	case "g&":
		m.changed = true
		return m.runEx("%s//~/&")
	case "m":
		if c.arg.Mod != 0 || !m.setMark(c.arg.R, from) {
			m.message(MsgInvalidMark, "")
			return false
		}
		return true
	case "q":
		if m.macro != 0 {
			m.stopRecording()
			return true
		}
		r := c.arg.R
		if c.arg.Mod != 0 || !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '"') {
			return false
		}
		m.macro = byte(r)
		m.macroKeys = m.macroKeys[:0]
		return true
	case "@":
		return m.runMacro(c.arg, n)
	case "<C-o>":
		return m.jumpOlder(n)
	case "<Tab>":
		return m.jumpOlder(-n)
	case "g;", "g,":
		return m.changeList(c.name == "g;", n)
	case "<C-d>", "<C-u>", "<C-f>", "<C-b>", "<PageDown>", "<PageUp>", "<C-e>", "<C-y>",
		"zz", "zt", "zb", "z.", "z<CR>", "z-":
		return m.scroll(c.name, c.count)
	case "zo", "zO", "zv":
		m.h.Fold(FoldOpen, m.lineOf(from))
		return true
	case "zc", "zC":
		m.h.Fold(FoldClose, m.lineOf(from))
		return true
	case "za", "zA":
		m.h.Fold(FoldToggle, m.lineOf(from))
		return true
	case "zd":
		m.h.Fold(FoldDelete, m.lineOf(from))
		return true
	case "zE":
		m.h.Fold(FoldDeleteAll, 0)
		return true
	case "zF":
		l1 := m.lineOf(from)
		if !m.h.FoldRange(l1, min(l1+n-1, m.lastLine())) {
			return false
		}
		m.setCur(m.firstNB(l1))
		return true
	case "zR":
		m.h.Fold(FoldOpenAll, 0)
		return true
	case "zM":
		m.h.Fold(FoldCloseAll, 0)
		return true
	case "<C-a>", "<C-x>":
		if m.readOnly() {
			return false
		}
		delta := n
		if c.name == "<C-x>" {
			delta = -n
		}
		p, ok := m.increment(from, delta, -1)
		if !ok {
			return false
		}
		m.changed = true
		m.setCur(p)
		return true
	case "K":
		m.h.Command(Command{Name: "help"})
		return true
	case "gd", "gD", "<C-]>":
		m.h.Command(Command{Name: "definition"})
		return true
	case "gr":
		m.h.Command(Command{Name: "references"})
		return true
	case "gx":
		return false
	case "ZZ":
		m.h.Command(Command{Name: "xit"})
		return true
	case "ZQ":
		m.h.Command(Command{Name: "quit", Bang: true})
		return true
	case "<C-g>":
		m.message(MsgPrint, m.h.Path(), m.buf.Lines())
		return true
	case "<C-l>":
		m.h.Highlight(nil)
		return true
	case "<Esc>", "<C-c>":
		sels, prim := m.h.Sels()
		if len(sels) > 1 {
			m.h.SetSels(sels[prim:prim+1], 0)
			return true
		}
		m.h.Command(Command{Name: "escape"})
		return true
	}
	if strings.HasPrefix(c.name, "<C-w>") {
		w := strings.TrimPrefix(c.name, "<C-w>")
		w = strings.TrimSuffix(strings.TrimPrefix(w, "<C-"), ">")
		m.h.Command(Command{Name: "wincmd", Args: w})
		return true
	}
	return false
}

// insertAt puts the cursor where i, a, I, A, gi and gI start typing.
func (m *Machine) insertAt(name string, from int) {
	d := m.data()
	p := from
	switch name {
	case "a":
		if p < d.Len() && d.At(p) != '\n' {
			p = nextRune(d, p)
		}
	case "I":
		p = firstNonBlank(d, lineStart(d, p))
	case "gI":
		p = lineStart(d, p)
	case "A":
		p = lineEnd(d, p)
	case "gi":
		if off, ok := m.bs.marks['^']; ok {
			p = min(off, d.Len())
		}
	}
	sels, prim := m.h.Sels()
	if len(sels) > 1 && (name == "i" || name == "a" || name == "A" || name == "I") {
		// Every cursor starts typing.
		for i := range sels {
			q := sels[i].Head
			switch name {
			case "a":
				if q < d.Len() && d.At(q) != '\n' {
					q = nextRune(d, q)
				}
			case "A":
				q = lineEnd(d, q)
			case "I":
				q = firstNonBlank(d, lineStart(d, q))
			}
			sels[i] = buffer.Sel{Anchor: q, Head: q}
		}
		m.h.SetSels(sels, prim)
		return
	}
	m.setCur(p)
}

// join is J and gJ: n lines from line joined into one.
func (m *Machine) join(line, n int, spaces bool) bool {
	if line >= m.lastLine() {
		return false
	}
	last := min(line+n-1, m.lastLine())
	cur := 0
	for l := line; l < last; l++ {
		d := m.data()
		ls := m.buf.LineStart(line)
		le := lineEnd(d, ls)
		next := le + 1
		nb := next
		if spaces {
			nb = firstNonBlank(d, next)
		}
		sep := ""
		if spaces {
			nextEmpty := nb >= d.Len() || d.At(nb) == '\n'
			endsBlank := le > ls && isBlank(d.At(le-1))
			switch {
			case nextEmpty || endsBlank || le == ls:
			case d.At(nb) == ')':
			case m.sh.Opt.JoinSpaces && le > ls && strings.IndexByte(".!?", d.At(le-1)) >= 0:
				sep = "  "
			default:
				sep = " "
			}
		}
		m.h.Edit(le, nb, []byte(sep))
		cur = le // the join point, as in Vim
	}
	m.setCur(clampNormal(m.data(), cur))
	m.noteChange(m.cur())
	return true
}

// replaceChars is r: count characters become ch (one line break for Enter).
func (m *Machine) replaceChars(k Key, n int) bool {
	if m.readOnly() {
		return false
	}
	d := m.data()
	p := m.cur()
	le := lineEnd(d, p)
	e := p
	for i := 0; i < n; i++ {
		if e >= le {
			return false
		}
		e = nextRune(d, e)
	}
	k = k.Normal()
	m.changed = true
	switch {
	case k.Is(KeyEnter):
		m.h.Edit(p, e, []byte("\n"))
		m.setCur(p + 1)
	case k.Is(KeyTab) || k.IsChar():
		ch := string(k.R)
		if k.Is(KeyTab) {
			ch = "\t"
		}
		m.h.Edit(p, e, []byte(strings.Repeat(ch, n)))
		m.setCur(p + len(ch)*(n-1))
	default:
		return false
	}
	m.noteChange(m.cur())
	return true
}

// undoRedo is u and Ctrl-R: the cursor goes to the start of what changed.
func (m *Machine) undoRedo(undo bool, n int) bool {
	m.track, m.trackMin = true, m.buf.Len()+1
	did := 0
	for i := 0; i < n; i++ {
		var ok bool
		if undo {
			ok = m.h.Undo()
		} else {
			ok = m.h.Redo()
		}
		if !ok {
			break
		}
		did++
	}
	m.track = false
	if did == 0 {
		if undo {
			m.message(MsgOldestChange, "")
		} else {
			m.message(MsgNewestChange, "")
		}
		return false
	}
	if m.trackMin <= m.buf.Len() {
		m.setCur(clampNormal(m.data(), m.trackMin))
	}
	m.undoStart = m.buf.UndoLen() // nothing to join
	return true
}

// repeatDot is ".": the last change again, with a new count if given.
func (m *Machine) repeatDot(count int) bool {
	dot := m.sh.dot
	if len(dot.keys) == 0 {
		return false
	}
	var ks []Key
	if dot.reg != 0 {
		reg := dot.reg
		if reg >= '1' && reg < '9' {
			reg++ // "1p... repeats with "2p, "3p, as in Vim
			m.sh.dot.reg = reg
		}
		ks = append(ks, Key{R: '"'}, Key{R: rune(reg)})
	}
	n := dot.count
	if count > 0 {
		n = count
		m.sh.dot.count = count
	}
	if n > 0 {
		for _, r := range itoa(n) {
			ks = append(ks, Key{R: r})
		}
	}
	if dot.vis != nil {
		m.selectRegion(*dot.vis)
	}
	ks = append(ks, dot.keys...)
	ks = append(ks, Key{R: keyEndRepeat})
	m.repeating++
	m.push(ks, true, false)
	return true
}

// changeList is g; and g,.
func (m *Machine) changeList(older bool, n int) bool {
	cs := m.bs.changes
	if len(cs) == 0 {
		return false
	}
	idx := m.bs.chIdx
	if older {
		idx -= n
	} else {
		idx += n
	}
	if idx < 0 || idx >= len(cs) {
		return false
	}
	m.bs.chIdx = idx
	m.setCur(clampNormal(m.data(), cs[idx]))
	return true
}

// scroll is Ctrl-D, Ctrl-U, Ctrl-F, Ctrl-B, Ctrl-E, Ctrl-Y and zz, zt, zb.
func (m *Machine) scroll(name string, count int) bool {
	top, rows := m.h.View()
	rows = max(rows, 1)
	cur := m.lineOf(m.cur())
	last := m.lastLine()
	n := max(count, 1)
	switch name {
	case "<C-d>", "<C-u>":
		half := max(rows/2, 1)
		if count > 0 {
			half = count
		}
		dir := 1
		if name == "<C-u>" {
			dir = -1
		}
		if dir > 0 && cur >= last || dir < 0 && cur == 0 {
			return false
		}
		m.h.SetTop(max(m.h.StepVisible(top, dir*half), 0))
		m.setCur(m.firstNB(m.h.StepVisible(cur, dir*half)))
	case "<C-f>", "<PageDown>", "<C-b>", "<PageUp>":
		dir := 1
		if name == "<C-b>" || name == "<PageUp>" {
			dir = -1
		}
		step := max(rows-2, 1) * n
		nt := m.h.StepVisible(top, dir*step)
		if nt == top && (dir < 0 || cur >= last) {
			return false
		}
		m.h.SetTop(nt)
		target := nt
		if dir < 0 {
			target = m.h.StepVisible(nt, rows-1)
			target = min(target, cur)
		} else {
			target = max(nt, min(cur, last))
			target = max(target, nt)
		}
		m.setCur(m.firstNB(target))
	case "<C-e>", "<C-y>":
		dir := 1
		if name == "<C-y>" {
			dir = -1
		}
		nt := m.h.StepVisible(top, dir*n)
		m.h.SetTop(nt)
		bottom := m.h.StepVisible(nt, rows-1)
		if cur < nt {
			m.setCur(m.firstNB(nt))
		} else if cur > bottom {
			m.setCur(m.firstNB(bottom))
		}
	case "zt", "z<CR>":
		m.h.SetTop(cur)
	case "zz", "z.":
		m.h.SetTop(max(m.h.StepVisible(cur, -(rows/2)), 0))
	case "zb", "z-":
		m.h.SetTop(max(m.h.StepVisible(cur, -(rows-1)), 0))
	}
	if name == "z<CR>" || name == "z." || name == "z-" {
		m.setCur(m.firstNB(cur))
	}
	return true
}

// stopRecording ends "q": the keys go to the register (without the final q).
func (m *Machine) stopRecording() {
	ks := m.macroKeys
	if n := len(ks); n > 0 && ks[n-1].Is('q') {
		ks = ks[:n-1]
	}
	reg := m.macro
	m.macro = 0
	text := EncodeKeys(ks)
	if reg >= 'A' && reg <= 'Z' {
		m.sh.regs.store(reg, Register{Text: text}, false, false)
	} else {
		m.sh.regs.store(reg, Register{Text: text}, false, false)
	}
	m.macroKeys = nil
}

// runMacro is @{reg}: the register's text as typed keys, count times. "@@"
// runs the last one again and "@:" the last command line.
func (m *Machine) runMacro(arg Key, n int) bool {
	if arg.Mod != 0 {
		return false
	}
	reg := arg.R
	if reg == '@' {
		reg = rune(m.lastMacro)
		if reg == 0 {
			return false
		}
	}
	if reg == ':' {
		if m.sh.regs.lastEx == "" {
			return false
		}
		m.lastMacro = ':'
		for i := 0; i < n; i++ {
			m.runEx(m.sh.regs.lastEx)
		}
		return true
	}
	if reg > 0x7f || !validReg(reg) {
		return false
	}
	if isClipboard(byte(reg)) {
		m.h.ReadClipboard(func(text string) { m.runMacroText(text, n) })
		m.lastMacro = byte(reg)
		return true
	}
	rg, ok := m.sh.regs.get(byte(reg), m.sh.lastSearch, m.h.Path())
	if !ok {
		m.message(MsgNothingInRegister, string(reg))
		return false
	}
	m.lastMacro = byte(reg)
	text := rg.Text
	if rg.Kind == Linewise && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	m.runMacroText(text, n)
	return true
}

func (m *Machine) runMacroText(text string, n int) {
	ks := DecodeKeys(text)
	all := make([]Key, 0, len(ks)*min(n, 100))
	for i := 0; i < n && len(all)+len(ks) <= maxQueue; i++ {
		all = append(all, ks...)
	}
	m.push(all, false, true)
	m.run()
}
