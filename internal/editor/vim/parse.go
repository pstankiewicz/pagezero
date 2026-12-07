package vim

// The normal mode command parser. The keys of the command typed so far are
// parsed again with every key (a command is a handful of keys): the result
// is a complete command, a prefix of one, or nothing Vim knows.

type pstate uint8

const (
	parseMore pstate = iota // a prefix: wait for more keys
	parseBad                // not a command: drop the keys
	parseDone
)

// ncmd is a parsed normal or visual mode command.
type ncmd struct {
	reg      byte
	count    int // the product of the counts; 0 when none was typed
	op       string
	force    string // "v", "V" or "<C-v>": a forced motion type
	name     string // the motion, text object or command
	arg      Key    // the character argument of f, t, r, m, ', q, @ ...
	linewise bool   // dd, cc, >> ... (the operator typed twice)
	core     []Key  // the keys without register and counts, for "."
}

func (c ncmd) count1() int { return max(c.count, 1) }

// Commands by name. The name of a key is its Vim notation; two-key commands
// are both keys' names ("gg", "zz", "<C-w>s").
var (
	motionNames = toSet("h", "j", "k", "l", "w", "W", "b", "B", "e", "E", "ge", "gE",
		"0", "^", "$", "g_", "|", "f", "F", "t", "T", ";", ",", "%", "gg", "G",
		"{", "}", "(", ")", "H", "M", "L", "n", "N", "*", "#", "g*", "g#",
		"'", "`", "g'", "g`", "+", "-", "_", "<CR>", "<BS>", " ", "<Left>", "<Right>",
		"<Up>", "<Down>", "<Home>", "<End>", "<C-n>", "<C-p>", "gj", "gk", "g0",
		"g^", "g$", "gm", "go", "[l", "]l", "[[", "]]", "[]", "][", "[(", "[{", "])", "]}",
		"gn", "gN")
	opNames  = toSet("d", "c", "y", "<", ">", "=", "!", "g~", "gu", "gU", "g?", "gq", "gw", "zf")
	argNames = toSet("f", "F", "t", "T", "r", "m", "'", "`", "g'", "g`", "q", "@", "gr")
	cmdNames = toSet("x", "X", "D", "C", "s", "S", "Y", "p", "P", "gp", "gP", "J", "gJ",
		"r", "~", "u", "<C-r>", "U", ".", "i", "a", "I", "A", "o", "O", "R", "gi", "gI",
		"v", "V", "<C-v>", "gv", ":", "/", "?", "&", "g&", "m", "q", "@", "<C-o>",
		"<Tab>", "<C-d>", "<C-u>", "<C-f>", "<C-b>", "<C-e>", "<C-y>", "<PageUp>", "<PageDown>",
		"zz", "zt", "zb", "z.", "z<CR>", "z-", "zo", "zO", "zc", "zC", "za", "zA", "zR", "zM", "zv",
		"zd", "zE", "zF",
		"<C-a>", "<C-x>", "g<C-a>", "g<C-x>", "K", "gd", "gD", "g;", "g,", "ZZ", "ZQ",
		"<C-w>s", "<C-w>v", "<C-w>w", "<C-w>W", "<C-w>p", "<C-w>h", "<C-w>j", "<C-w>k", "<C-w>l",
		"<C-w>q", "<C-w>c", "<C-w>o", "<C-w>n", "<C-w><C-w>", "<C-w><C-s>", "<C-w><C-v>",
		"<C-g>", "<Esc>", "<C-c>", "<Del>", "<Insert>", "gx", "<C-l>", "<C-]>", "gr")
	// Visual mode commands that act on the selection at once.
	visualNames = toSet("o", "O", "I", "A", "c", "s", "C", "S", "R", "x", "X", "D", "Y",
		"r", "J", "gJ", "u", "U", "~", "p", "P", "gv", ":", "<C-a>", "<C-x>",
		"g<C-a>", "g<C-x>", "v", "V", "<C-v>", "<Esc>", "<C-c>", "K", "gd", "*", "#", "<Del>")
	// Prefix keys of two-key commands.
	prefixNames = toSet("g", "z", "Z", "[", "]", "<C-w>")
)

func toSet(names ...string) map[string]bool {
	s := make(map[string]bool, len(names))
	for _, n := range names {
		s[n] = true
	}
	return s
}

// keyName returns the name of a key in commands.
func keyNameOf(k Key) string {
	k = k.Normal()
	if k.Mod == 0 && !k.special() {
		return string(k.R)
	}
	return k.String()
}

// parseNormal parses a normal (visual with visual) mode command. needArg
// reports that the next key is the character argument of the command (which
// mappings leave alone).
func parseNormal(ks []Key, visual, tildeOp, recording bool) (c ncmd, st pstate, needArg bool) {
	i := 0
	if len(ks) == 0 {
		return c, parseMore, false
	}
	if ks[0].Is('"') {
		if len(ks) == 1 {
			return c, parseMore, true
		}
		r := ks[1].R
		if ks[1].Mod != 0 || !validReg(r) || r > 0x7f {
			return c, parseBad, false
		}
		c.reg = byte(r)
		i = 2
	}
	n1, i := readCount(ks, i)
	if i == len(ks) {
		return c, parseMore, false
	}
	name, arg, j, st, needArg := readWord(ks, i, false, visual, recording)
	if st != parseDone {
		return c, st, needArg
	}
	c.core = append(c.core, ks[i:j]...)
	i = j
	if name == "<Esc>" || name == "<C-c>" {
		if visual || len(ks) == 1 {
			c.name = name
			c.count = n1
			return c, parseDone, false
		}
		return c, parseBad, false
	}
	isOp := opNames[name] || name == "~" && tildeOp
	if isOp && !visual {
		c.op = name
		n2, k := readCount(ks, i)
		i = k
		if i == len(ks) {
			return c, parseMore, false
		}
		if f := keyNameOf(ks[i]); f == "v" || f == "V" || f == "<C-v>" {
			c.force = f
			c.core = append(c.core, ks[i])
			i++
			if i == len(ks) {
				return c, parseMore, false
			}
		}
		mname, marg, k, st, needArg := readWord(ks, i, true, false, recording)
		if st != parseDone {
			return c, st, needArg
		}
		c.core = append(c.core, ks[i:k]...)
		if k != len(ks) {
			return c, parseBad, false
		}
		c.count = mulCount(n1, n2)
		switch {
		case mname == name || len(name) == 2 && mname == name[1:] && name[0] == 'g' || name == "~" && mname == "~":
			c.linewise = true
		case motionNames[mname] || isTextObject(mname) || mname == "/" || mname == "?":
			c.name, c.arg = mname, marg
		default:
			return c, parseBad, false
		}
		return c, parseDone, false
	}
	if j != len(ks) {
		return c, parseBad, false
	}
	c.count, c.name, c.arg = n1, name, arg
	switch {
	case visual && (isOp || visualNames[name] || motionNames[name] || isTextObject(name) || cmdNames[name]):
		if isOp {
			c.op, c.name = name, ""
		}
		return c, parseDone, false
	case !visual && (motionNames[name] || cmdNames[name]):
		return c, parseDone, false
	}
	return c, parseBad, false
}

// opPending reports whether keys are an operator waiting for its motion.
func opPending(ks []Key) bool {
	if len(ks) == 0 {
		return false
	}
	i := 0
	if ks[0].Is('"') {
		i = 2
	}
	_, i = readCount(ks, i)
	if i >= len(ks) {
		return false
	}
	name, _, j, st, _ := readWord(ks, i, false, false, false)
	return st == parseDone && opNames[name] && j <= len(ks)
}

// mulCount multiplies two counts, 0 meaning none; it never overflows.
func mulCount(a, b int) int {
	switch {
	case a == 0:
		return b
	case b == 0:
		return a
	}
	if a > maxCount/b {
		return maxCount
	}
	return a * b
}

// maxCount bounds counts.
const maxCount = 99999999

// readCount reads a count at ks[i:]; a leading 0 is not a count.
func readCount(ks []Key, i int) (n, next int) {
	for i < len(ks) && ks[i].Mod == 0 && ks[i].R >= '0' && ks[i].R <= '9' && !(n == 0 && ks[i].R == '0') {
		n = min(n*10+int(ks[i].R-'0'), maxCount)
		i++
	}
	return n, i
}

// readWord reads one command word at ks[i:]: a key, a prefix key and its
// second key, a text object, with its character argument. It returns the
// word's name and the index after it.
func readWord(ks []Key, i int, inOp, visual, recording bool) (name string, arg Key, next int, st pstate, needArg bool) {
	k := ks[i]
	name = keyNameOf(k)
	next = i + 1
	if (inOp || visual) && (name == "i" || name == "a") {
		if next == len(ks) {
			return "", arg, next, parseMore, false
		}
		name += keyNameOf(ks[next])
		next++
		if !isTextObject(name) {
			if visual {
				// "i" and "a" are no commands in visual mode, but "I" and "A" are.
				return "", arg, next, parseBad, false
			}
			return "", arg, next, parseBad, false
		}
		return name, arg, next, parseDone, false
	}
	if prefixNames[name] {
		if next == len(ks) {
			return "", arg, next, parseMore, false
		}
		name += keyNameOf(ks[next])
		next++
	}
	if argNames[name] && !(name == "q" && (recording || inOp)) {
		if next == len(ks) {
			return "", arg, next, parseMore, true
		}
		arg = ks[next]
		next++
		if a := arg.Normal(); a.R == KeyEsc || a.Ctrl('c') {
			return "", arg, next, parseBad, false
		}
	}
	return name, arg, next, parseDone, false
}

// argPending reports whether the next key is a character argument, which
// mappings do not touch.
func (m *Machine) argPending() bool {
	switch m.mode {
	case Insert, Replace:
		return m.ins.ctrlR || m.ins.ctrlV
	case CmdLine:
		return m.cl.ctrlR || m.cl.ctrlV
	}
	if m.cf != nil {
		return true
	}
	if len(m.pend) == 0 {
		return false
	}
	_, st, need := parseNormal(m.pend, m.isVisual(), m.sh.Opt.TildeOp, m.macro != 0)
	return st == parseMore && need
}
