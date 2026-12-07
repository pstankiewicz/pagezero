package vim

import (
	"sort"
	"strconv"
	"strings"

	"pagezero/internal/editor/buffer"
)

// bufState is the Vim state of one buffer, shared by its views: the marks
// a-z and the special ones, and the change list.
type bufState struct {
	refs     int
	marks    map[rune]int // offsets
	changes  []int        // the change list (g; and g,), oldest first
	chIdx    int
	unlisten func()
}

// globalMark is a mark A-Z: a place in a file.
type globalMark struct {
	buf  *buffer.Buffer
	path string
	off  int
	line int // for a file that is not open
}

// maxChanges bounds the change list.
const maxChanges = 100

func (sh *Shared) attach(b *buffer.Buffer) *bufState {
	bs := sh.bufs[b]
	if bs == nil {
		bs = &bufState{marks: map[rune]int{}}
		bs.unlisten = b.AddOnChange(func(ed buffer.Edit) { sh.shiftMarks(b, bs, ed) })
		sh.bufs[b] = bs
	}
	bs.refs++
	return bs
}

func (sh *Shared) detach(b *buffer.Buffer) {
	bs := sh.bufs[b]
	if bs == nil {
		return
	}
	bs.refs--
	if bs.refs > 0 {
		return
	}
	bs.unlisten()
	delete(sh.bufs, b)
	// Global marks of the buffer keep their line for when it opens again.
	for r, gm := range sh.marks {
		if gm.buf == b {
			line, _ := b.LineOf(gm.off)
			gm.buf, gm.line = nil, line
			sh.marks[r] = gm
		}
	}
}

func (sh *Shared) shiftMarks(b *buffer.Buffer, bs *bufState, ed buffer.Edit) {
	for r, off := range bs.marks {
		bs.marks[r] = shiftOff(off, ed)
	}
	for i := range bs.changes {
		bs.changes[i] = shiftOff(bs.changes[i], ed)
	}
	for r, gm := range sh.marks {
		if gm.buf == b {
			gm.off = shiftOff(gm.off, ed)
			sh.marks[r] = gm
		}
	}
}

// setMark sets a mark at off. It reports false for a name that is not a
// mark.
func (m *Machine) setMark(r rune, off int) bool {
	switch {
	case r >= 'a' && r <= 'z', r == '[', r == ']', r == '<', r == '>', r == '.', r == '^', r == '"':
		m.bs.marks[r] = off
	case r == '\'' || r == '`':
		m.bs.marks['\''] = off
	case r >= 'A' && r <= 'Z':
		m.sh.marks[r] = globalMark{buf: m.buf, path: m.hostPath(), off: off}
	default:
		return false
	}
	return true
}

// mark returns the offset of a mark in this buffer. A mark A-Z of another
// file is opened through the IDE (other reports that).
func (m *Machine) mark(r rune) (off int, other bool, ok bool) {
	switch {
	case r == '`':
		r = '\''
	case r >= 'A' && r <= 'Z':
		gm, ok := m.sh.marks[r]
		if !ok {
			return 0, false, false
		}
		if gm.buf == m.buf {
			return min(gm.off, m.buf.Len()), false, true
		}
		if gm.path == "" {
			return 0, false, false
		}
		line := gm.line
		if gm.buf != nil {
			line, _ = gm.buf.LineOf(gm.off)
		}
		m.h.Command(Command{Name: "edit", Args: gm.path, Line1: line + 1, Range: true})
		return 0, true, true
	}
	off, ok = m.bs.marks[r]
	if r == '\'' && !ok {
		return 0, false, true // the start of the file, as in Vim
	}
	return min(off, m.buf.Len()), false, ok
}

func (m *Machine) hostPath() string { return m.h.Path() }

// noteChange records a change at off: the "." mark and the change list.
func (m *Machine) noteChange(off int) {
	m.bs.marks['.'] = off
	cs := m.bs.changes
	if n := len(cs); n > 0 {
		d := m.data()
		if lineStart(d, cs[n-1]) == lineStart(d, off) {
			cs[n-1] = off
			m.bs.chIdx = n
			return
		}
	}
	if len(cs) >= maxChanges {
		cs = append(cs[:0], cs[1:]...)
	}
	m.bs.changes = append(cs, off)
	m.bs.chIdx = len(m.bs.changes)
}

// maxJumps bounds the jump list.
const maxJumps = 100

// pushJump records the cursor in the jump list before a jump.
func (m *Machine) pushJump(off int) {
	d := m.data()
	line := lineStart(d, off)
	// A jump from the same line replaces the older entry.
	keep := m.jumps[:0]
	for _, j := range m.jumps[:min(m.jumpIdx, len(m.jumps))] {
		if lineStart(d, min(j, len(d))) != line {
			keep = append(keep, j)
		}
	}
	m.jumps = append(keep, off)
	if len(m.jumps) > maxJumps {
		m.jumps = append(m.jumps[:0], m.jumps[len(m.jumps)-maxJumps:]...)
	}
	m.jumpIdx = len(m.jumps)
	m.setMark('\'', off)
}

// jumpOlder moves n entries back (Ctrl-O) or forward (Ctrl-I) in the jump
// list.
func (m *Machine) jumpOlder(n int) bool {
	if n > 0 && m.jumpIdx == len(m.jumps) {
		// Leaving the newest position: remember it, so Ctrl-I comes back.
		cur := m.cur()
		m.pushJump(cur)
		m.jumpIdx = len(m.jumps) - 1
	}
	idx := m.jumpIdx - n
	if idx < 0 || idx >= len(m.jumps) {
		return false
	}
	m.jumpIdx = idx
	m.setCur(clampNormal(m.data(), m.jumps[idx]))
	return true
}

// listMarks returns the ":marks" listing.
func (m *Machine) listMarks() string {
	d := m.data()
	var names []rune
	for r := range m.bs.marks {
		names = append(names, r)
	}
	for r, gm := range m.sh.marks {
		if gm.buf == m.buf {
			names = append(names, r)
		}
	}
	sort.Slice(names, func(i, j int) bool { return names[i] < names[j] })
	var b strings.Builder
	for _, r := range names {
		off, _, ok := m.mark(r)
		if !ok {
			continue
		}
		line, col := m.buf.LineOf(off)
		if b.Len() > 0 {
			b.WriteString(" | ")
		}
		b.WriteString(string(r) + " " + strconv.Itoa(line+1) + ":" + strconv.Itoa(col) + " " + clip(string(d[lineStart(d, off):lineEnd(d, off)]), 30))
	}
	return b.String()
}

// clip shortens s to n bytes on a character boundary.
func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n] + "…"
}
