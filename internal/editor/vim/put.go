package vim

import (
	"strings"
)

// readReg gets a register for a put; a clipboard register is read through
// the host and f runs when the text is there (maybe later).
func (m *Machine) readReg(reg byte, f func(Register)) bool {
	clip := isClipboard(reg) || reg == 0 && m.sh.Opt.Clipboard != ""
	if clip {
		m.h.ReadClipboard(func(text string) {
			text = strings.ReplaceAll(text, "\r\n", "\n")
			rg := Register{Text: text}
			if c := m.sh.regs.clip; c.Text == text {
				rg.Kind = c.Kind // our own yank: keep linewise or block
			} else if strings.HasSuffix(text, "\n") {
				rg.Kind = Linewise
			}
			f(rg)
		})
		return true
	}
	rg, ok := m.sh.regs.get(reg, m.sh.lastSearch, m.h.Path())
	if !ok {
		if reg == 0 {
			reg = '"'
		}
		m.message(MsgNothingInRegister, string(rune(reg)))
		return false
	}
	f(rg)
	return true
}

// put is p, P, gp and gP.
func (m *Machine) put(reg byte, n int, before, after bool) bool {
	if m.readOnly() {
		return false
	}
	m.changed = true
	undo := m.undoStart
	running := m.running
	return m.readReg(reg, func(rg Register) {
		m.putText(rg, n, before, after)
		if !running {
			// The clipboard answered after the command ended.
			if m.buf.UndoLen() > undo {
				m.buf.JoinSince(undo)
			}
			m.normalizeCursor()
		}
	})
}

// putText inserts a register's text n times at the cursor.
func (m *Machine) putText(rg Register, n int, before, after bool) {
	d := m.data()
	p := m.cur()
	n = max(n, 1)
	if len(rg.Text)*n > maxRegister {
		return
	}
	switch rg.Kind {
	case Linewise:
		text := rg.Text
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		text = strings.Repeat(text, n)
		var at int
		if before {
			at = lineStart(d, p)
			m.h.Edit(at, at, []byte(text))
		} else {
			le := lineEnd(d, p)
			if le == len(d) {
				// After the last line: the line break goes first.
				m.h.Edit(le, le, []byte("\n"+strings.TrimSuffix(text, "\n")))
				at = le + 1
			} else {
				at = le + 1
				m.h.Edit(at, at, []byte(text))
			}
		}
		m.setMark('[', at)
		m.setMark(']', at+len(text)-1)
		if after {
			m.setCur(min(at+len(text), m.buf.Len()))
		} else {
			m.setCur(firstNonBlank(m.data(), at))
		}
		if lines := strings.Count(text, "\n"); lines > 2 {
			m.message(MsgMoreLines, "", lines)
		}
	case Blockwise:
		m.putBlock(rg, n, before)
	default:
		text := strings.Repeat(rg.Text, n)
		at := p
		if !before && p < len(d) && d[p] != '\n' {
			at = nextRune(d, p)
		}
		m.h.Edit(at, at, []byte(text))
		end := at + len(text)
		m.setMark('[', at)
		m.setMark(']', max(end-1, at))
		switch {
		case after:
			m.setCur(end)
		case strings.Contains(text, "\n"):
			m.setCur(at)
		default:
			m.setCur(max(prevRune(m.data(), end), at))
		}
	}
	m.noteChange(m.cur())
}

// putBlock puts a block: each of its lines at the cursor's column on
// successive lines, padding short lines and adding lines at the end.
func (m *Machine) putBlock(rg Register, n int, before bool) {
	d := m.data()
	p := m.cur()
	ls := lineStart(d, p)
	col := dispCol(d, ls, p, m.ts())
	if !before && p < len(d) && d[p] != '\n' {
		col = dispCol(d, ls, nextRune(d, p), m.ts())
	}
	lines := strings.Split(rg.Text, "\n")
	width := 0
	for _, l := range lines {
		width = max(width, dispCol([]byte(l), 0, len(l), m.ts()))
	}
	line := m.lineOf(p)
	for i, part := range lines {
		l := line + i
		if l > m.lastLine() {
			m.h.Edit(m.buf.Len(), m.buf.Len(), []byte("\n"))
		}
		d = m.data()
		ls := m.buf.LineStart(l)
		le := lineEnd(d, ls)
		w := dispCol(d, ls, le, m.ts())
		text := strings.Repeat(part+strings.Repeat(" ", width-dispCol([]byte(part), 0, len(part), m.ts())), n)
		at := offAtCol(d, ls, col, m.ts(), true)
		if w < col {
			text = strings.Repeat(" ", col-w) + text
			at = le
		}
		if at >= le {
			// Nothing follows: no padding at the end of the line.
			text = strings.TrimRight(text, " ")
		}
		m.h.Edit(at, at, []byte(text))
	}
	d = m.data()
	m.setCur(offAtCol(d, m.buf.LineStart(line), col, m.ts(), true))
}
