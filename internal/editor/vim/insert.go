package vim

import (
	"strings"
	"unicode/utf8"

	"pagezero/internal/editor/buffer"
)

// insState is the state of insert and replace mode.
type insState struct {
	start   int   // where typing began; moves with the text
	count   int   // the count of the command: the text is typed count times
	kind    byte  // 'i', 'a', 'o', 'O', 'R', 'c', 'b' (visual block)
	keys    []Key // the keys typed, for the count
	repl    []string
	text    []byte // the text typed, for the "." register and Ctrl-A
	oneShot bool   // Ctrl-O: one normal mode command, then back
	ctrlR   bool
	ctrlV   bool
	replace bool // replace mode (kept while Ctrl-O runs a command)
	replay  bool // typing the text again for the count
}

// enterInsert starts insert (or replace) mode at the cursors the host has.
func (m *Machine) enterInsert(kind byte, count int) {
	m.mode = Insert
	if kind == 'R' {
		m.mode = Replace
	}
	m.ins = insState{start: m.cur(), count: max(count, 1), kind: kind, replace: kind == 'R'}
	m.buf.Seal()
	m.want = -1
}

// insertKey handles a key of insert and replace mode.
func (m *Machine) insertKey(k Key) bool {
	k = k.Normal()
	if m.ins.ctrlV {
		m.ins.ctrlV = false
		switch {
		case k.IsChar():
			m.insType(string(k.R))
		case k.Is(KeyTab):
			m.insType("\t")
		case k.Is(KeyEnter):
			m.insType("\r")
		case k.Is(KeyEsc):
			m.insType("\x1b")
		case k.Mod == ModCtrl && k.R >= 'a' && k.R <= 'z':
			m.insType(string(k.R - 'a' + 1))
		}
		m.insRecord(k)
		return true
	}
	if m.ins.ctrlR {
		m.ins.ctrlR = false
		m.insRecord(k)
		if k.Mod != 0 || !validReg(k.R) || k.R > 0x7f {
			return false
		}
		return m.insertRegister(byte(k.R))
	}
	popup := m.h.CompletionOpen()
	switch {
	case k.Is(KeyEsc) || k.Ctrl('c'):
		if popup {
			m.h.CompletionKey(Key{R: KeyEsc})
		}
		m.leaveInsert()
		return true
	case popup && (k.Ctrl('n') || k.Is(KeyDown)):
		m.h.CompletionKey(Key{R: KeyDown})
		return true
	case popup && (k.Ctrl('p') || k.Is(KeyUp)):
		m.h.CompletionKey(Key{R: KeyUp})
		return true
	case popup && (k.Ctrl('y') || k.Is(KeyEnter) || k.Is(KeyTab)):
		m.h.CompletionKey(Key{R: KeyEnter})
		m.insRecord(k)
		return true
	case popup && k.Ctrl('e'):
		m.h.CompletionKey(Key{R: KeyEsc})
		return true
	case k.Ctrl('n') || k.Ctrl('p'):
		m.h.Complete()
		return true
	}
	m.insRecord(k)
	switch {
	case k.IsChar():
		if m.mode == Replace {
			m.replaceChar(string(k.R))
		} else {
			m.insType(string(k.R))
		}
	case k.Is(KeyEnter):
		m.h.Newline()
		m.ins.text = append(m.ins.text, '\n')
	case k.Is(KeyBS):
		m.insBackspace()
	case k.Is(KeyDel):
		m.h.DeleteForward()
	case k.Is(KeyTab):
		m.insTab()
	case k.Ctrl('w'):
		m.deleteBackEach(m.wordBack)
	case k.Ctrl('u'):
		m.deleteBackEach(m.lineBack)
	case k.Ctrl('t'), k.Ctrl('d'):
		m.insShift(k.Ctrl('t'))
	case k.Ctrl('r'):
		m.ins.ctrlR = true
	case k.Ctrl('v'), k.Ctrl('q'):
		m.ins.ctrlV = true
	case k.Ctrl('a'):
		if m.sh.regs.lastInsert != "" {
			m.insType(m.sh.regs.lastInsert)
		}
	case k.Ctrl('y'), k.Ctrl('e'):
		m.insCopyLine(k.Ctrl('y'))
	case k.Ctrl('o'):
		m.ins.oneShot = true
		m.mode = Normal
	case k.Is(KeyInsert):
		if m.mode == Insert {
			m.mode = Replace
		} else {
			m.mode = Insert
		}
		m.ins.replace = m.mode == Replace
	case k.Is(KeyLeft), k.Is(KeyRight), k.Is(KeyUp), k.Is(KeyDown), k.Is(KeyHome), k.Is(KeyEnd):
		m.insMove(k)
	default:
		return false
	}
	return true
}

// insRecord keeps a typed key for the count (and so for ".").
func (m *Machine) insRecord(k Key) {
	if !m.ins.replay && len(m.ins.keys) < 1<<16 {
		m.ins.keys = append(m.ins.keys, k)
	}
}

// insType types text at every cursor.
func (m *Machine) insType(s string) {
	m.h.Type(s)
	if len(m.ins.text) < maxRegister {
		m.ins.text = append(m.ins.text, s...)
	}
}

// replaceChar overwrites the character under the cursor (replace mode).
func (m *Machine) replaceChar(s string) {
	sels, _ := m.h.Sels()
	if len(sels) != 1 {
		m.insType(s)
		return
	}
	d := m.data()
	p := m.cur()
	if p < d.Len() && d.At(p) != '\n' {
		n := nextRune(d, p)
		m.ins.repl = append(m.ins.repl, string(d.Slice(p, n)))
		m.h.Edit(p, n, []byte(s))
		m.setCur(p + len(s))
	} else {
		m.ins.repl = append(m.ins.repl, "")
		m.h.Type(s)
	}
	m.ins.text = append(m.ins.text, s...)
}

// insBackspace is Backspace: in replace mode it puts back what was replaced.
func (m *Machine) insBackspace() {
	if m.mode == Replace {
		p := m.cur()
		if len(m.ins.repl) == 0 || p <= m.ins.start {
			if p > 0 && m.data().At(p-1) != '\n' {
				m.setCur(prevRune(m.data(), p))
			}
			return
		}
		orig := m.ins.repl[len(m.ins.repl)-1]
		m.ins.repl = m.ins.repl[:len(m.ins.repl)-1]
		q := prevRune(m.data(), p)
		if orig == "" {
			m.h.Edit(q, p, nil)
		} else {
			m.h.Edit(q, p, []byte(orig))
		}
		m.setCur(q)
		m.trimText()
		return
	}
	m.h.DeleteBack()
	m.trimText()
}

func (m *Machine) trimText() {
	if n := len(m.ins.text); n > 0 {
		_, w := utf8.DecodeLastRune(m.ins.text)
		m.ins.text = m.ins.text[:n-max(w, 1)]
	}
}

// insTab is Tab: a tab, or spaces to the next stop with 'expandtab'.
func (m *Machine) insTab() {
	o := &m.sh.Opt
	if !o.ExpandTab {
		m.insType("\t")
		return
	}
	stop := o.SoftTabStop
	switch {
	case stop < 0:
		stop = o.SW()
	case stop == 0:
		stop = o.TabStop
	}
	d := m.data()
	p := m.cur()
	col := dispCol(d, lineStart(d, p), p, m.ts())
	m.insType(strings.Repeat(" ", stop-col%stop))
}

// deleteBackEach deletes, at every cursor, back to where from says.
func (m *Machine) deleteBackEach(from func(d *text, p int) int) {
	sels, prim := m.h.Sels()
	d := m.data()
	out := make([]buffer.Sel, len(sels))
	for i := len(sels) - 1; i >= 0; i-- {
		p := sels[i].Head
		q := from(d, p)
		if q < p {
			m.h.Edit(q, p, nil)
			for j := i + 1; j < len(sels); j++ {
				out[j].Anchor -= p - q
				out[j].Head -= p - q
			}
		}
		out[i] = buffer.Sel{Anchor: q, Head: q}
	}
	m.h.SetSels(out, prim)
}

// wordBack is where Ctrl-W deletes to: the start of the word before p.
func (m *Machine) wordBack(d *text, p int) int {
	ls := lineStart(d, p)
	if p == ls {
		return max(p-1, 0)
	}
	q := p
	for q > ls && isBlank(d.At(q-1)) {
		q--
	}
	if q > ls {
		c := m.charClass(d.At(q-1), false)
		for q > ls && m.charClass(d.At(q-1), false) == c {
			q--
		}
	}
	if m.ins.start < p && m.ins.start > q && lineStart(d, m.ins.start) == ls {
		q = m.ins.start // stop once at the start of the insert, as Vim does
	}
	return q
}

// lineBack is where Ctrl-U deletes to.
func (m *Machine) lineBack(d *text, p int) int {
	ls := lineStart(d, p)
	if p == ls {
		return max(p-1, 0)
	}
	if s := m.ins.start; s < p && s > ls && lineStart(d, s) == ls {
		return s
	}
	if nb := firstNonBlank(d, ls); nb < p {
		return nb
	}
	return ls
}

// insShift is Ctrl-T and Ctrl-D: the line's indent by one 'shiftwidth'.
func (m *Machine) insShift(right bool) {
	d := m.data()
	p := m.cur()
	ls := lineStart(d, p)
	nb := firstNonBlank(d, ls)
	w := dispCol(d, ls, nb, m.ts())
	sw := m.sh.Opt.SW()
	if right {
		w = (w/sw + 1) * sw
	} else {
		w = max((w-1)/sw*sw, 0)
	}
	ind := m.indentText(w)
	m.h.Edit(ls, nb, []byte(ind))
	m.setCur(max(p+len(ind)-(nb-ls), ls+len(ind)))
}

// indentText returns an indent of width w with tabs and spaces (spaces only
// with 'expandtab').
func (m *Machine) indentText(w int) string {
	if m.sh.Opt.ExpandTab {
		return strings.Repeat(" ", w)
	}
	ts := m.ts()
	return strings.Repeat("\t", w/ts) + strings.Repeat(" ", w%ts)
}

// insCopyLine is Ctrl-Y and Ctrl-E: the character above or below the cursor.
func (m *Machine) insCopyLine(above bool) {
	d := m.data()
	p := m.cur()
	line := m.lineOf(p)
	other := line + 1
	if above {
		other = line - 1
	}
	if other < 0 || other > m.lastLine() {
		return
	}
	col := dispCol(d, lineStart(d, p), p, m.ts())
	ols := m.buf.LineStart(other)
	q := offAtCol(d, ols, col, m.ts(), true)
	if q >= d.Len() || d.At(q) == '\n' {
		return
	}
	m.insType(string(d.Slice(q, nextRune(d, q))))
}

// insMove is an arrow key, Home or End in insert mode.
func (m *Machine) insMove(k Key) {
	d := m.data()
	p := m.cur()
	ls, le := lineStart(d, p), lineEnd(d, p)
	switch k.R {
	case KeyLeft:
		if p > ls {
			p = prevRune(d, p)
		}
	case KeyRight:
		if p < le {
			p = nextRune(d, p)
		}
	case KeyHome:
		p = ls
	case KeyEnd:
		p = le
	case KeyUp, KeyDown:
		dir := 1
		if k.R == KeyUp {
			dir = -1
		}
		line := m.lineOf(p)
		t := m.h.StepVisible(line, dir)
		p = m.atWant(t, dispCol(d, ls, p, m.ts()), false, true)
	}
	m.setCur(p)
	m.ins.start = p
}

// insertRegister is Ctrl-R {reg}.
func (m *Machine) insertRegister(reg byte) bool {
	if isClipboard(reg) {
		m.h.ReadClipboard(func(text string) { m.insType(text) })
		return true
	}
	rg, ok := m.sh.regs.get(reg, m.sh.lastSearch, m.h.Path())
	if !ok {
		return false
	}
	m.insType(rg.Text)
	return true
}

// leaveInsert is Esc in insert mode: the count, the "." register, the marks,
// the cursor one to the left and the end of the undo step.
func (m *Machine) leaveInsert() {
	if m.ins.count > 1 && !m.ins.replay {
		keys := m.ins.keys
		m.ins.replay = true
		for i := 1; i < m.ins.count; i++ {
			switch m.ins.kind {
			case 'o', 'O':
				m.openLine(m.ins.kind == 'O')
			}
			for _, k := range keys {
				m.insertKey(k)
			}
		}
		m.ins.replay = false
	}
	if len(m.ins.text) > 0 || m.ins.kind != 'i' {
		m.sh.regs.lastInsert = string(m.ins.text)
	}
	d := m.data()
	sels, prim := m.h.Sels()
	p := m.cur()
	m.setMark('^', p)
	m.setMark('[', min(m.ins.start, p))
	m.setMark(']', p)
	if m.buf.UndoLen() > m.undoStart {
		m.noteChange(p)
	}
	if m.ins.kind == 'b' && len(sels) > 1 {
		// A visual block insert ends at its top left corner.
		sels, prim = sels[:1], 0
	}
	for i := range sels {
		h := sels[i].Head
		if h > lineStart(d, h) {
			h = prevRune(d, h)
		}
		sels[i] = buffer.Sel{Anchor: h, Head: h}
	}
	m.h.SetSels(sels, prim)
	m.mode = Normal
	m.ins.oneShot = false
	m.finishChange(true)
}

// openLine opens a line below (above with above) the cursor, with the
// indent of the cursor's line, and puts the cursor on it.
func (m *Machine) openLine(above bool) {
	d := m.data()
	p := m.cur()
	ls := lineStart(d, p)
	ind := ""
	if m.sh.Opt.AutoIndent {
		ind = string(d.Slice(ls, firstNonBlank(d, ls)))
		if fnb := firstNonBlank(d, ls); fnb < d.Len() && d.At(fnb) == '\n' {
			ind = string(d.Slice(ls, fnb))
		}
	}
	if an, ok := m.h.(AutoNumberHost); ok {
		ind += an.AutoNumber(ls, above)
	}
	if above {
		m.h.Edit(ls, ls, []byte(ind+"\n"))
		m.setCur(ls + len(ind))
		return
	}
	le := lineEnd(d, p)
	m.h.Edit(le, le, []byte("\n"+ind))
	m.setCur(le + 1 + len(ind))
}
