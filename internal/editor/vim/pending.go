package vim

// Parts of the machine that later slices fill in: visual mode, insert mode,
// the command line, mappings and operators. Until then normal mode runs
// motions only.

type visState struct {
	start, cur int
	mode       Mode
	eol        bool
}

type visRegion struct {
	mode  Mode
	lines int
	cols  int
	eol   bool
}

type insState struct {
	start   int
	oneShot bool
	ctrlR   bool
	ctrlV   bool
}

type cmdLine struct {
	ctrlR bool
}

type confirmState struct{}

type mapping struct {
	lhs, rhs []Key
	noremap  bool
}

func (m *Machine) matchMap() (*mapping, int, bool) { return nil, 0, false }

func (m *Machine) exitVisual() { m.mode = Normal }

func (m *Machine) insertKey(k Key) bool { return false }

func (m *Machine) cmdKey(k Key) bool { return false }

func (m *Machine) confirmKey(k Key) bool { return false }

// normalKey adds a key to the command being typed and runs it when complete.
func (m *Machine) normalKey(k Key) bool {
	m.pend = append(m.pend, k)
	c, st, _ := parseNormal(m.pend, m.isVisual(), m.sh.Opt.TildeOp, m.macro != 0)
	switch st {
	case parseMore:
		return true
	case parseBad:
		m.pend = m.pend[:0]
		return false
	}
	m.pend = m.pend[:0]
	if c.op != "" || !motionNames[c.name] {
		return false
	}
	from := m.cur()
	r, ok := m.motion(c.name, c.arg, c.count, from, "")
	if !ok {
		return false
	}
	if r.jump {
		m.pushJump(from)
	}
	if !r.keepWant {
		m.want = -1
		m.wantEnd = r.wantEnd
	}
	if r.keepWant && m.want < 0 {
		d := m.data()
		m.want = dispCol(d, lineStart(d, from), from, m.ts())
	}
	m.setCur(clampNormal(m.data(), r.pos))
	return true
}
