package vim

import (
	"context"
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

// shellJob is a command running in the background. Its goroutine puts the
// result in done and calls Shared.Wake; the view calls PollShell on its
// frame to apply it.
type shellJob struct {
	cancel  context.CancelFunc
	done    chan shellResult
	version uint64 // the buffer version the input came from
	// l1 and l2 are the lines filtered and s and e their byte range at the
	// start; show says the output goes to a message (":!cmd").
	l1, l2, s, e int
	show         bool
}

type shellResult struct {
	out  []byte
	fail *ShellFail
}

// ShellBusy reports whether a command runs in the background.
func (m *Machine) ShellBusy() bool { return m.job != nil }

// startShell runs the command: at once when Shared.Wake is nil (tests,
// headless use), otherwise on a goroutine. It reports false when a message
// says why nothing started; true means the command runs or has finished.
func (m *Machine) startShell(cmd string, in []byte, j *shellJob) (*shellResult, bool) {
	if m.job != nil {
		m.message(MsgFilterBusy, "")
		return nil, false
	}
	m.sh.lastFilter = cmd
	run, wake, dir := m.sh.Shell, m.sh.Wake, m.shellDir()
	if wake == nil {
		out, fail := run(context.Background(), cmd, dir, in, ShellTimeout)
		return &shellResult{out, fail}, true
	}
	ctx, cancel := context.WithCancel(context.Background())
	j.cancel, j.done, j.version = cancel, make(chan shellResult, 1), m.buf.Version()
	m.job = j
	go func() {
		out, fail := run(ctx, cmd, dir, in, ShellTimeout)
		j.done <- shellResult{out, fail}
		wake()
	}()
	m.message(MsgFilterRunning, clip(cmd, 60))
	return nil, true
}

// CancelShell stops the command running in the background and drops what it
// writes. It reports whether there was one.
func (m *Machine) CancelShell() bool {
	j := m.job
	if j == nil {
		return false
	}
	m.job = nil
	j.cancel()
	m.message(MsgFilterCancelled, "")
	return true
}

// PollShell applies the result of the command in the background if it is
// there, and reports whether it was. It runs on the goroutine of the UI.
func (m *Machine) PollShell() bool {
	j := m.job
	if j == nil {
		return false
	}
	select {
	case r := <-j.done:
		m.job = nil
		j.cancel()
		if j.show {
			m.showShell(r)
			return true
		}
		if r.fail == nil && m.buf.Version() != j.version {
			m.message(MsgFilterStale, "")
			return true
		}
		if m.applyFilter(j.l1, j.l2, j.s, j.e, r) && m.mode == Normal && len(m.pend) == 0 {
			m.setCur(m.firstNB(min(j.l1, m.lastLine())))
		}
		return true
	default:
		return false
	}
}

// shellMessage runs a command without input and shows what it wrote.
func (m *Machine) shellMessage(cmd string) bool {
	r, ok := m.startShell(cmd, nil, &shellJob{show: true})
	if r != nil {
		return m.showShell(*r)
	}
	return ok
}

func (m *Machine) showShell(r shellResult) bool {
	if r.fail != nil {
		m.message(r.fail.ID, r.fail.S, r.fail.N)
		return false
	}
	text, ok := filterText(r.out)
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
// or writes something that is not text. The change is one undo step. The
// command runs in the background (see startShell); its output is dropped
// when the text changed meanwhile.
func (m *Machine) filterLines(l1, l2 int, cmd string) bool {
	d := m.data()
	s := m.buf.LineStart(l1)
	e := lineEnd(d, m.buf.LineStart(l2))
	in := append(append(make([]byte, 0, e-s+1), d.Slice(s, e)...), '\n')
	r, ok := m.startShell(cmd, in, &shellJob{l1: l1, l2: l2, s: s, e: e})
	if r == nil {
		// Started in the background (the "." that repeats the operator
		// counts as a change), or refused.
		if ok {
			m.changed = true
		}
		return ok
	}
	if !m.applyFilter(l1, l2, s, e, *r) {
		return false
	}
	m.setCur(m.firstNB(min(l1, m.lastLine())))
	return true
}

// applyFilter puts the output of a filter in place of the bytes [s, e) of
// the lines l1 to l2.
func (m *Machine) applyFilter(l1, l2, s, e int, r shellResult) bool {
	if r.fail != nil {
		m.message(r.fail.ID, r.fail.S, r.fail.N)
		return false
	}
	text, ok := filterText(r.out)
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
		if text != string(m.data().Slice(s, e)) {
			m.h.Edit(s, e, []byte(text))
		}
	}
	m.changed = true
	if n := l2 - l1 + 1; n > 2 {
		m.message(MsgFiltered, "", n)
	}
	return true
}
