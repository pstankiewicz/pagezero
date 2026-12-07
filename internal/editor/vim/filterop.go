package vim

import (
	"path/filepath"
	"strings"
)

// opFilter is the operator "!": the command line opens with the range of
// the motion and a "!", where the user types the command. A "." repeats the
// operator with the last command at once.
func (m *Machine) opFilter(l1, l2 int) bool {
	if m.repeating > 0 && m.sh.lastFilter != "" {
		return m.filterLines(l1, l2, m.sh.lastFilter)
	}
	cur := m.lineOf(m.cur())
	var rng string
	switch {
	case l1 == cur && l2 == cur:
		rng = "."
	case l1 == cur:
		rng = ".,.+" + itoa(l2-l1)
	default:
		rng = itoa(l1+1) + "," + itoa(l2+1)
	}
	m.startCmdLine(':', rng+"!")
	m.cl.bang = true
	return true
}

// exBang is ":!cmd" (the output is shown) and ":{range}!cmd" (the lines are
// replaced by the output of the command, which gets them on its stdin).
func (m *Machine) exBang(c *exCmd) bool {
	cmd, ok := expandBang(c.arg, m.sh.lastFilter)
	if !ok {
		m.message(MsgNoPrevCommand, "")
		return false
	}
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		m.message(MsgArgRequired, "")
		return false
	}
	if len(cmd) > maxShellCmd {
		m.message(MsgInvalidArgument, clip(cmd, 40))
		return false
	}
	if c.addrs == 0 {
		return m.shellMessage(cmd)
	}
	l1, l2, ok := m.lines0(c)
	if !ok || m.readOnly() {
		return false
	}
	return m.filterLines(l1, l2, cmd)
}

// shellDir is where commands run: the folder of the file.
func (m *Machine) shellDir() string {
	if p := m.h.Path(); p != "" {
		return filepath.Dir(p)
	}
	return ""
}

// shellMessage runs a command without input and shows what it wrote.
func (m *Machine) shellMessage(cmd string) bool {
	m.sh.lastFilter = cmd
	out, fail := m.sh.Shell(cmd, m.shellDir(), nil, ShellTimeout)
	if fail != nil {
		m.message(fail.ID, fail.S, fail.N)
		return false
	}
	text, ok := filterText(out)
	if !ok {
		m.message(MsgFilterNotText, "")
		return false
	}
	text = strings.TrimRight(text, "\n")
	if text != "" {
		m.message(MsgList, clip(text, maxShellMsg))
	}
	return true
}

// filterLines replaces the lines l1 to l2 with the output of the command
// that got them as its input; the text is left alone when the command fails
// or writes something that is not text. The change is one undo step.
func (m *Machine) filterLines(l1, l2 int, cmd string) bool {
	d := m.data()
	s := m.buf.LineStart(l1)
	e := lineEnd(d, m.buf.LineStart(l2))
	in := append(append(make([]byte, 0, e-s+1), d.Slice(s, e)...), '\n')
	m.sh.lastFilter = cmd
	out, fail := m.sh.Shell(cmd, m.shellDir(), in, ShellTimeout)
	if fail != nil {
		m.message(fail.ID, fail.S, fail.N)
		return false
	}
	text, ok := filterText(out)
	if !ok {
		m.message(MsgFilterNotText, "")
		return false
	}
	switch {
	case text == "":
		// No output: the lines go.
		switch {
		case l2 < m.lastLine():
			m.h.Edit(s, m.buf.LineStart(l2+1), nil)
		case l1 > 0:
			m.h.Edit(m.buf.LineEnd(l1-1), e, nil)
		default:
			m.h.Edit(s, e, nil)
		}
	default:
		text = strings.TrimSuffix(text, "\n")
		if text != string(d.Slice(s, e)) {
			m.h.Edit(s, e, []byte(text))
		}
	}
	m.changed = true
	if n := l2 - l1 + 1; n > 2 {
		m.message(MsgFiltered, "", n)
	}
	m.setCur(m.firstNB(min(l1, m.lastLine())))
	return true
}
