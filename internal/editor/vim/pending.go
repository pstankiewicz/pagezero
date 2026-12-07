package vim

// Parts of the machine that later slices fill in: the command line, ex
// commands and mappings.

type cmdLine struct {
	ctrlR bool
	count int
}

type confirmState struct{}

type mapping struct {
	lhs, rhs []Key
	noremap  bool
}

func (m *Machine) matchMap() (*mapping, int, bool) { return nil, 0, false }

func (m *Machine) cmdKey(k Key) bool { return false }

func (m *Machine) confirmKey(k Key) bool { return false }

func (m *Machine) startCmdLine(prefix rune, init string) {}

func (m *Machine) exLine(s string) bool { return false }

func (m *Machine) runEx(s string) bool { return false }
