package vim

import (
	"sort"
	"strconv"
	"strings"
)

// Ex commands: the parser (ranges, abbreviations, "|") and the commands that
// work on the text. Commands of the IDE (":w", ":e", ":build" ...) become a
// Command for the host.

// exCmd is a parsed ex command. Lines are 1-based, as typed; 0 is the line
// before the first (":0put", ":m0").
type exCmd struct {
	name   string // the full name; "" for a bare range (go to the line)
	typed  string // the name as typed
	bang   bool
	arg    string
	l1, l2 int
	addrs  int // how many addresses were typed
}

// exDef is an ex command: its full name and the shortest abbreviation.
type exDef struct {
	name string
	min  int
	// rest means the argument runs to the end of the line ("|" is part of
	// it): :global, :normal.
	rest bool
}

// exCmds are the ex commands in the order abbreviations are tried.
var exCmds = []exDef{
	{"substitute", 1, false}, {"set", 2, false}, {"setlocal", 4, false}, {"setglobal", 4, false},
	{"global", 1, true}, {"vglobal", 1, true}, {"delete", 1, false}, {"delmarks", 4, false},
	{"yank", 1, false}, {"put", 2, false}, {"move", 1, false}, {"mark", 2, false},
	{"marks", 5, false}, {"map", 3, false}, {"copy", 2, false}, {"t", 1, false},
	{"join", 1, false}, {"jumps", 2, false}, {"normal", 4, true}, {"nohlsearch", 3, false},
	{"undo", 1, false}, {"redo", 3, false}, {"registers", 3, false}, {"disassemble", 3, false},
	{"display", 2, false}, {"sort", 3, false}, {"print", 1, false}, {"number", 2, false},
	{"k", 1, false}, {"write", 1, false}, {"wq", 2, false}, {"wall", 2, false},
	{"wqall", 3, false}, {"xall", 2, false}, {"xit", 1, false}, {"exit", 3, false},
	{"update", 2, false}, {"quit", 1, false}, {"qall", 2, false}, {"quitall", 5, false},
	{"edit", 1, false}, {"enew", 3, false}, {"split", 2, false}, {"vsplit", 2, false},
	{"new", 3, false}, {"vnew", 3, false}, {"only", 2, false}, {"close", 3, false},
	{"bnext", 2, false}, {"bNext", 2, false}, {"bprevious", 2, false}, {"bfirst", 2, false},
	{"brewind", 2, false}, {"blast", 2, false}, {"build", 3, false}, {"buffer", 1, false},
	{"buffers", 7, false}, {"ls", 2, false}, {"files", 5, false}, {"bdelete", 2, false},
	{"make", 3, false}, {"run", 3, false}, {"debug", 3, false}, {"renumber", 3, false},
	{"help", 1, false}, {"wincmd", 4, false}, {"changes", 7, false}, {"let", 3, false},
	{"noremap", 2, false}, {"nmap", 2, false}, {"nnoremap", 2, false}, {"vmap", 2, false},
	{"vnoremap", 2, false}, {"xmap", 2, false}, {"xnoremap", 2, false}, {"omap", 2, false},
	{"onoremap", 3, false}, {"imap", 2, false}, {"inoremap", 3, false}, {"cmap", 2, false},
	{"cnoremap", 3, false}, {"unmap", 3, false}, {"nunmap", 3, false}, {"vunmap", 2, false},
	{"xunmap", 2, false}, {"ounmap", 2, false}, {"iunmap", 2, false}, {"cunmap", 2, false},
	{"mapclear", 4, false}, {"nmapclear", 5, false}, {"vmapclear", 5, false},
	{"xmapclear", 5, false}, {"omapclear", 5, false}, {"imapclear", 5, false},
	{"cmapclear", 5, false}, {"retab", 3, false}, {"saveas", 3, false}, {"fold", 2, false},
}

// vimscript are commands of Vim's scripting language and others PageZero
// does not have; they get a clear message instead of "not an editor command".
var vimscript = toSet("source", "so", "call", "cal", "function", "fu", "func", "if", "endif",
	"en", "else", "el", "for", "endfor", "while", "endwhile", "execute", "exe", "echo", "ec",
	"autocmd", "au", "augroup", "aug", "syntax", "sy", "filetype", "filet", "colorscheme",
	"colo", "highlight", "hi", "command", "com", "runtime", "ru", "packadd", "pa",
	"silent", "sil", "abbreviate", "ab", "iabbrev", "iab", "cabbrev", "ca", "shell", "sh",
	"read", "r", "terminal", "ter", "make!", "redir", "redi", "try", "endtry", "lua", "python",
	"py", "python3", "py3", "perl", "ruby", "unlet", "unl", "language", "lan", "digraphs", "dig")

// lookupEx finds the ex command a typed name abbreviates.
func lookupEx(name string) (string, bool) {
	if name == "" {
		return "", false
	}
	for _, e := range exCmds {
		if e.name == name {
			return e.name, true
		}
	}
	for _, e := range exCmds {
		if len(name) >= e.min && strings.HasPrefix(e.name, name) {
			return e.name, true
		}
	}
	return "", false
}

func exDefOf(name string) exDef {
	for _, e := range exCmds {
		if e.name == name {
			return e
		}
	}
	return exDef{}
}

// exLine runs a command line typed after ":"; it becomes the ":" register.
func (m *Machine) exLine(s string) bool {
	if strings.TrimSpace(s) != "" {
		m.sh.regs.lastEx = s
	}
	return m.runEx(s)
}

// maxExDepth bounds ex commands that run others (:g, :normal, @:).
const maxExDepth = 20

// runEx runs ex commands separated by "|".
func (m *Machine) runEx(s string) bool {
	if m.exDepth >= maxExDepth {
		m.message(MsgRecursiveMapping, "")
		return false
	}
	m.exDepth++
	defer func() { m.exDepth-- }()
	for {
		s = strings.TrimLeft(s, " \t:")
		if s == "" || s[0] == '"' {
			return true
		}
		c, rest, ok := m.parseEx(s)
		if !ok {
			return false
		}
		if !m.runCmd(c) {
			return false
		}
		if rest == "" {
			return true
		}
		s = rest
	}
}

// parseEx parses one command at the start of s; rest is what follows a
// "|" after it.
func (m *Machine) parseEx(s string) (c exCmd, rest string, ok bool) {
	i, ok := m.parseRange(s, &c)
	if !ok {
		return c, "", false
	}
	s = strings.TrimLeft(s[i:], " \t")
	// The name: letters, or one of the symbol commands.
	j := 0
	switch {
	case s == "" || s[0] == '|':
	case strings.HasPrefix(s, "&&"):
		j = 2
	case strings.IndexByte("&~<>!=#@*", s[0]) >= 0:
		j = 1
		if s[0] == '<' || s[0] == '>' {
			for j < len(s) && s[j] == s[0] {
				j++
			}
		}
	default:
		for j < len(s) && (s[j] >= 'a' && s[j] <= 'z' || s[j] >= 'A' && s[j] <= 'Z') {
			j++
		}
		// An IDE command: "file.save", "build.run" ...
		k := j
		for k < len(s) && isCmdNameChar(s[k]) {
			k++
		}
		if k > j {
			if id, ok := m.sh.commands[strings.ToLower(s[:k])]; ok {
				c.name, c.typed = "palette:"+id, s[:k]
				j = k
				break
			}
		}
		if j == 0 {
			m.message(MsgNotEditorCommand, clip(s, 40))
			return c, "", false
		}
		// ":s" and ":g" take any delimiter right after them; a name glued to
		// digits is ":d3", ":y2".
	}
	typed := s[:j]
	s = s[j:]
	if c.name == "" {
		c.typed = typed
		switch {
		case typed == "":
		case typed[0] == '<' || typed[0] == '>':
			c.name = typed[:1] // the shift count is len(c.typed)
		case typed == "&" || typed == "&&" || typed == "~" || typed == "!" || typed == "=" ||
			typed == "#" || typed == "@" || typed == "*":
			c.name = typed
		default:
			name, found := lookupEx(typed)
			if !found && len(typed) == 2 && typed[0] == 'k' {
				// ":ka" is ":k a".
				name, found, s = "k", true, typed[1:]+s
			}
			if !found {
				// "sno", "sm", "s" glued to flags like ":sg" are not commands
				// PageZero has; a Vim script command gets its own message.
				if vimscript[typed] || vimscript[strings.ToLower(typed)] {
					m.message(MsgNotSupported, ":"+typed)
				} else if id, ok := m.sh.commands[strings.ToLower(typed)]; ok {
					c.name = "palette:" + id
					break
				} else {
					m.message(MsgNotEditorCommand, clip(typed+s, 40))
				}
				if c.name == "" {
					return c, "", false
				}
			}
			if c.name == "" {
				c.name = name
			}
		}
	}
	if s != "" && s[0] == '!' && c.name != "" && c.name != "!" {
		c.bang = true
		s = s[1:]
	}
	if c.name == "global" && c.bang {
		// ":g!" is ":v".
		c.name, c.bang = "vglobal", false
	}
	if exDefOf(c.name).rest || c.name == "!" {
		c.arg = strings.TrimLeft(s, " \t")
		return c, "", true
	}
	// The argument ends at a "|" that is not escaped.
	end := len(s)
	for k := 0; k < len(s); k++ {
		if s[k] == '\\' || s[k] == 0x16 {
			k++
			continue
		}
		if s[k] == '|' {
			end = k
			break
		}
	}
	c.arg = s[:end]
	if c.name != "substitute" && c.name != "&" && c.name != "&&" && c.name != "~" && !strings.HasSuffix(c.name, "map") &&
		!strings.HasSuffix(c.name, "noremap") {
		c.arg = strings.TrimSpace(c.arg)
	} else {
		c.arg = strings.TrimLeft(c.arg, " \t")
		if strings.HasSuffix(c.name, "map") || strings.HasSuffix(c.name, "noremap") {
			// A map keeps trailing blanks only when escaped.
			c.arg = strings.TrimRight(c.arg, " \t")
		}
	}
	if end < len(s) {
		rest = s[end+1:]
	}
	return c, rest, true
}

// parseRange reads the addresses at the start of s into c. It returns the
// length of the range.
func (m *Machine) parseRange(s string, c *exCmd) (int, bool) {
	cur := m.lineOf(m.cur()) + 1
	last := m.lastLine() + 1
	i := 0
	var lines []int
	for {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i < len(s) && s[i] == '%' {
			lines = append(lines, 1, last)
			i++
		} else if i < len(s) && s[i] == '*' && len(lines) == 0 {
			l1, ok1 := m.markLine('<')
			l2, ok2 := m.markLine('>')
			if !ok1 || !ok2 {
				m.message(MsgMarkNotSet, "")
				return 0, false
			}
			lines = append(lines, l1, l2)
			i++
		} else {
			n, k, ok, given := m.parseAddr(s, i, cur)
			if !ok {
				return 0, false
			}
			i = k
			if given {
				lines = append(lines, n)
			} else if i < len(s) && (s[i] == ',' || s[i] == ';') {
				lines = append(lines, cur) // ",5" is ".,5"
			}
		}
		if i < len(s) && (s[i] == ',' || s[i] == ';') {
			if s[i] == ';' && len(lines) > 0 {
				cur = lines[len(lines)-1]
			}
			i++
			if j := skipBlanks(s, i); j >= len(s) || !isAddrStart(s[j]) {
				lines = append(lines, cur) // "5," is "5,."
				if s[i-1] == ';' {
					lines[len(lines)-1] = lines[len(lines)-2]
				}
				break
			}
			continue
		}
		break
	}
	switch len(lines) {
	case 0:
		c.l1, c.l2 = cur, cur
	case 1:
		c.l1, c.l2 = lines[0], lines[0]
	default:
		c.l1, c.l2 = lines[len(lines)-2], lines[len(lines)-1]
	}
	c.addrs = min(len(lines), 2)
	if c.l1 < 0 || c.l2 < 0 || c.l1 > last || c.l2 > last {
		m.message(MsgInvalidRange, "")
		return 0, false
	}
	if c.l1 > c.l2 {
		c.l1, c.l2 = c.l2, c.l1
	}
	return i, true
}

func skipBlanks(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func isAddrStart(c byte) bool {
	return c >= '0' && c <= '9' || strings.IndexByte(".$'/?\\+-", c) >= 0
}

// markLine returns the 1-based line of a mark.
func (m *Machine) markLine(r rune) (int, bool) {
	off, other, ok := m.mark(r)
	if !ok || other {
		return 0, false
	}
	return m.lineOf(off) + 1, true
}

// parseAddr reads one address and its offsets at s[i:]. given is false
// when there is none.
func (m *Machine) parseAddr(s string, i, cur int) (n, next int, ok, given bool) {
	last := m.lastLine() + 1
	n = cur
	if i < len(s) {
		switch c := s[i]; {
		case c >= '0' && c <= '9':
			k := i
			for k < len(s) && s[k] >= '0' && s[k] <= '9' && k-i < 9 {
				k++
			}
			n, _ = strconv.Atoi(s[i:k])
			i, given = k, true
		case c == '.':
			i, given = i+1, true
		case c == '$':
			n, i, given = last, i+1, true
		case c == '\'':
			if i+1 >= len(s) {
				m.message(MsgInvalidMark, "")
				return 0, 0, false, false
			}
			r := rune(s[i+1])
			l, found := m.markLine(r)
			if !found {
				m.message(MsgMarkNotSet, "")
				return 0, 0, false, false
			}
			n, i, given = l, i+2, true
		case c == '/' || c == '?':
			pat, rest, _ := splitPattern(s[i+1:], c)
			i = len(s) - len(rest)
			l, found := m.addrSearch(pat, c == '/', cur)
			if !found {
				return 0, 0, false, false
			}
			n, given = l, true
		case c == '\\' && i+1 < len(s) && strings.IndexByte("/?&", s[i+1]) >= 0:
			pat := m.sh.lastSearch
			if s[i+1] == '&' {
				pat = m.sh.lastSubPat
			}
			l, found := m.addrSearch(pat, s[i+1] != '?', cur)
			if !found {
				return 0, 0, false, false
			}
			n, i, given = l, i+2, true
		}
	}
	// Offsets: "+3", "-", "++", and a number right after an address.
	for i < len(s) {
		c := s[i]
		if c == ' ' || c == '\t' {
			j := skipBlanks(s, i)
			if j < len(s) && (s[j] == '+' || s[j] == '-') {
				i = j
				continue
			}
			break
		}
		sign := 1
		switch {
		case c == '+':
		case c == '-':
			sign = -1
		case c >= '0' && c <= '9' && given:
			sign = 0
		default:
			return n, i, true, given
		}
		if sign != 0 {
			i++
		} else {
			sign = 1
		}
		k := i
		for k < len(s) && s[k] >= '0' && s[k] <= '9' && k-i < 9 {
			k++
		}
		d := 1
		if k > i {
			d, _ = strconv.Atoi(s[i:k])
		}
		n += sign * d
		i, given = k, true
	}
	return n, i, true, given
}

// addrSearch finds the line of a "/pat/" (forward) or "?pat?" address.
func (m *Machine) addrSearch(pat string, fwd bool, cur int) (int, bool) {
	if pat == "" {
		pat = m.sh.lastSearch
	}
	if pat == "" {
		m.message(MsgNoPrevPattern, "")
		return 0, false
	}
	c, ok := m.compile(pat)
	if !ok {
		return 0, false
	}
	m.sh.lastSearch = pat
	d := m.data()
	line := min(max(cur-1, 0), m.lastLine())
	ls := m.buf.LineStart(line)
	from, dir := lineEnd(d, ls), 1
	if !fwd {
		from, dir = ls, -1
	}
	s, _, _, found := m.findFrom(c, from, dir, m.sh.Opt.WrapScan)
	if !found {
		m.message(MsgPatternNotFound, pat)
		return 0, false
	}
	return m.lineOf(s) + 1, true
}

// lines0 returns the range as 0-based lines, checked to be in the text.
func (m *Machine) lines0(c *exCmd) (int, int, bool) {
	if c.l1 < 1 || c.l2 > m.lastLine()+1 {
		m.message(MsgInvalidRange, "")
		return 0, 0, false
	}
	return c.l1 - 1, c.l2 - 1, true
}

// countArg applies a count after a command (":d 3", ":>3"): the range
// becomes count lines from its last line. It returns the argument left.
func (m *Machine) countArg(c *exCmd, arg string) (string, bool) {
	arg = strings.TrimSpace(arg)
	k := 0
	for k < len(arg) && arg[k] >= '0' && arg[k] <= '9' && k < 9 {
		k++
	}
	if k == 0 {
		return arg, true
	}
	n, _ := strconv.Atoi(arg[:k])
	if n == 0 {
		m.message(MsgInvalidArgument, arg)
		return "", false
	}
	c.l1 = c.l2
	c.l2 = min(c.l1+n-1, m.lastLine()+1)
	return strings.TrimSpace(arg[k:]), true
}

// regArg reads a register name at the start of an argument (":d a",
// ":put +").
func regArg(arg string, writable bool) (byte, string, bool) {
	if arg == "" || arg[0] >= '0' && arg[0] <= '9' {
		return 0, arg, true
	}
	r := rune(arg[0])
	if writable && !writableReg(r) || !writable && !validReg(r) {
		return 0, arg, false
	}
	return arg[0], strings.TrimSpace(arg[1:]), true
}

// ideCommands are the ex commands the IDE carries out, by full name.
var ideCommands = map[string]string{
	"write": "write", "wq": "wq", "wall": "wall", "wqall": "wqall", "xall": "wqall",
	"xit": "xit", "exit": "xit", "update": "update", "quit": "quit", "qall": "qall",
	"quitall": "qall", "edit": "edit", "enew": "enew", "split": "split", "vsplit": "vsplit",
	"new": "new", "vnew": "vnew", "only": "only", "close": "close", "bnext": "bnext",
	"bNext": "bprevious", "bprevious": "bprevious", "bfirst": "bfirst", "brewind": "bfirst",
	"blast": "blast", "buffer": "buffer", "buffers": "buffers", "ls": "buffers",
	"files": "buffers", "bdelete": "bdelete", "make": "build", "build": "build", "run": "run",
	"debug": "debug", "renumber": "renumber", "disassemble": "disassemble", "help": "help",
	"wincmd": "wincmd", "saveas": "saveas",
}

// maxListing bounds the text of a listing (:reg, :marks, :g/x/p).
const maxListing = 64 << 10

// runCmd runs one parsed ex command.
func (m *Machine) runCmd(c exCmd) bool {
	if strings.HasPrefix(c.name, "palette:") {
		m.h.Command(Command{Name: c.name[len("palette:"):], Palette: true, Args: c.arg})
		return true
	}
	if ide, ok := ideCommands[c.name]; ok {
		cmd := Command{Name: ide, Args: c.arg, Bang: c.bang}
		if c.addrs > 0 {
			cmd.Line1, cmd.Line2, cmd.Range = c.l1, c.l2, true
		}
		m.h.Command(cmd)
		return true
	}
	if _, ok := mapCmds[c.name]; ok {
		list, listed, err := m.sh.mapCmd(c.name, c.bang, c.arg)
		if err != nil {
			m.message(err.id, err.arg)
			return false
		}
		switch {
		case list != "":
			m.message(MsgList, list)
		case listed:
			m.message(MsgNoMapping, "")
		}
		return true
	}
	switch c.name {
	case "":
		if c.addrs == 0 {
			return true
		}
		line := min(max(c.l2, 1), m.lastLine()+1) - 1
		m.pushJump(m.cur())
		m.setCur(m.firstNB(line))
		return true
	case "substitute", "&", "&&", "~":
		return m.exSubstitute(&c)
	case "global", "vglobal":
		return m.exGlobal(&c)
	case "normal":
		return m.exNormal(&c)
	case "set", "setlocal", "setglobal":
		return m.exSet(c.arg)
	case "let":
		return m.exLet(c.arg)
	case "nohlsearch":
		m.sh.noHL = true
		m.h.Highlight(nil)
		return true
	case "undo", "redo":
		return m.undoRedo(c.name == "undo", 1)
	case "delete", "yank":
		reg, arg, ok := regArg(c.arg, true)
		if !ok {
			m.message(MsgTrailing, c.arg)
			return false
		}
		if arg, ok = m.countArg(&c, arg); !ok {
			return false
		}
		if arg != "" {
			m.message(MsgTrailing, arg)
			return false
		}
		l1, l2, ok := m.lines0(&c)
		if !ok {
			return false
		}
		if c.name == "delete" {
			if m.readOnly() {
				return false
			}
			return m.opDelete(lineRange(l1, l2), reg)
		}
		cur := m.cur()
		m.store(reg, m.rangeText(lineRange(l1, l2)), true, false)
		if n := l2 - l1 + 1; n > 2 {
			m.message(MsgYankedLines, "", n)
		}
		m.setCur(cur)
		return true
	case "put":
		return m.exPut(&c)
	case "move", "copy", "t":
		return m.exMoveCopy(&c)
	case "join":
		arg, ok := m.countArg(&c, c.arg)
		if !ok {
			return false
		}
		if arg != "" {
			m.message(MsgTrailing, arg)
			return false
		}
		l1, l2, ok := m.lines0(&c)
		if !ok || m.readOnly() {
			return false
		}
		n := l2 - l1 + 1
		if c.addrs < 2 && !strings.ContainsAny(c.arg, "0123456789") {
			n = 2
		} else if c.addrs >= 2 && c.arg != "" {
			n++ // ":1,3j 2" joins 2 lines from line 3
		}
		if n < 2 {
			return true
		}
		if !m.join(l1, n, !c.bang) {
			return false
		}
		m.setCur(m.firstNB(l1))
		return true
	case "<", ">":
		arg, ok := m.countArg(&c, c.arg)
		if !ok {
			return false
		}
		if arg != "" {
			m.message(MsgTrailing, arg)
			return false
		}
		l1, l2, ok := m.lines0(&c)
		if !ok || m.readOnly() {
			return false
		}
		ok = m.opShift(lineRange(l1, l2), c.name[0] == '>', len(c.typed))
		m.setCur(m.firstNB(l2))
		return ok
	case "registers", "display":
		m.message(MsgList, m.listRegisters(c.arg))
		return true
	case "marks":
		m.message(MsgList, m.listMarks())
		return true
	case "delmarks":
		return m.exDelmarks(&c)
	case "mark", "k":
		arg := strings.TrimSpace(c.arg)
		if len(arg) != 1 {
			m.message(MsgInvalidArgument, arg)
			return false
		}
		r := rune(arg[0])
		if r == '`' || r == '\'' || r == '.' || r == '^' {
			m.message(MsgInvalidMark, "")
			return false
		}
		line := min(max(c.l2, 1), m.lastLine()+1) - 1
		if !m.setMark(r, m.buf.LineStart(line)) {
			m.message(MsgInvalidMark, "")
			return false
		}
		return true
	case "jumps":
		m.message(MsgList, m.listJumps())
		return true
	case "changes":
		m.message(MsgList, m.listChanges())
		return true
	case "sort":
		return m.exSort(&c)
	case "print", "number", "#":
		l1, l2, ok := m.lines0(&c)
		if !ok {
			return false
		}
		if m.glob != nil {
			for l := l1; l <= l2; l++ {
				m.glob.print(m.lineText(l), l+1, c.name != "print")
			}
		} else {
			var b strings.Builder
			for l := l1; l <= l2 && b.Len() < maxListing; l++ {
				if b.Len() > 0 {
					b.WriteByte('\n')
				}
				if c.name != "print" {
					b.WriteString(padNum(l + 1))
				}
				b.WriteString(m.lineText(l))
			}
			m.message(MsgPrint, b.String())
		}
		m.setCur(m.firstNB(l2))
		return true
	case "=":
		n := m.lastLine() + 1
		if c.addrs > 0 {
			n = c.l2
		}
		m.message(MsgLineNumber, "", n)
		return true
	case "retab":
		return m.exRetab(&c)
	case "!":
		return m.exBang(&c)
	case "fold":
		l1, l2, ok := m.lines0(&c)
		if !ok {
			return false
		}
		if !m.h.FoldRange(l1, l2) {
			m.message(MsgInvalidRange, "")
			return false
		}
		return true
	case "@", "*":
		arg := strings.TrimSpace(c.arg)
		reg := '@'
		if arg != "" {
			reg = rune(arg[0])
		}
		if c.addrs > 0 {
			m.setCur(m.buf.LineStart(min(max(c.l2, 1), m.lastLine()+1) - 1))
		}
		return m.runMacro(Key{R: reg}, 1)
	}
	m.message(MsgNotEditorCommand, c.typed)
	return false
}

func (m *Machine) lineText(l int) string {
	d := m.data()
	ls := m.buf.LineStart(l)
	return string(d.Slice(ls, lineEnd(d, ls)))
}

func padNum(n int) string {
	s := strconv.Itoa(n)
	for len(s) < 3 {
		s = " " + s
	}
	return s + " "
}

// exSet is :set: options, and "vim"/"novim", which the IDE carries out.
func (m *Machine) exSet(arg string) bool {
	args := setArgs(arg)
	if len(args) == 0 {
		m.message(MsgList, m.sh.Opt.changed())
		return true
	}
	var shows []string
	for _, a := range args {
		switch a {
		case "vim", "novim", "invvim", "vim!":
			m.h.Command(Command{Name: "vim", Args: a})
			continue
		case "vim?":
			shows = append(shows, "  vim")
			continue
		}
		show, err := m.sh.Opt.set(a)
		if err != nil {
			m.message(err.id, err.arg)
			return false
		}
		if show != "" {
			shows = append(shows, show)
		}
	}
	if len(shows) > 0 {
		m.message(MsgOption, strings.Join(shows, "\n"))
	}
	m.restoreHighlight()
	return true
}

// exLet is the one :let PageZero knows: the leader key.
func (m *Machine) exLet(arg string) bool {
	name, val, ok := strings.Cut(arg, "=")
	name = strings.TrimSpace(name)
	if !ok || name != "mapleader" && name != "g:mapleader" && name != "maplocalleader" && name != "g:maplocalleader" {
		m.message(MsgNotSupported, ":let "+clip(name, 30))
		return false
	}
	v, ok := vimString(strings.TrimSpace(val))
	if !ok || v == "" || len(v) > 16 {
		m.message(MsgInvalidArgument, clip(val, 30))
		return false
	}
	if !strings.HasPrefix(name, "maplocal") && !strings.HasPrefix(name, "g:maplocal") {
		m.sh.Opt.Leader = v
	}
	return true
}

// vimString reads a Vim string literal: "..." with backslash escapes
// ("\<Space>" and friends become the key) or '...'.
func vimString(s string) (string, bool) {
	if len(s) < 2 || s[0] != s[len(s)-1] || s[0] != '"' && s[0] != '\'' {
		return "", false
	}
	body := s[1 : len(s)-1]
	if s[0] == '\'' {
		return strings.ReplaceAll(body, "''", "'"), true
	}
	var b strings.Builder
	for i := 0; i < len(body); i++ {
		c := body[i]
		if c != '\\' || i+1 >= len(body) {
			b.WriteByte(c)
			continue
		}
		i++
		switch body[i] {
		case 't':
			b.WriteByte('\t')
		case '<':
			end := strings.IndexByte(body[i:], '>')
			if end < 0 {
				b.WriteByte('<')
				continue
			}
			b.WriteString(KeysString(ParseKeys(body[i:i+end+1], "")))
			i += end
		default:
			b.WriteByte(body[i])
		}
	}
	return b.String(), true
}

// exPut is :put: register text as lines below (above with "!") the line.
func (m *Machine) exPut(c *exCmd) bool {
	reg, arg, ok := regArg(strings.TrimSpace(c.arg), false)
	if !ok || arg != "" {
		m.message(MsgTrailing, c.arg)
		return false
	}
	if m.readOnly() {
		return false
	}
	line := c.l2
	if c.bang {
		line--
	}
	if line < 0 || line > m.lastLine()+1 {
		m.message(MsgInvalidRange, "")
		return false
	}
	return m.readReg(reg, func(rg Register) {
		text := strings.TrimSuffix(rg.Text, "\n")
		m.putLines(line, text)
	})
}

// putLines puts text as whole lines after the 1-based line (0: before the
// first), the cursor on the first non-blank of the last of them.
func (m *Machine) putLines(after int, text string) {
	d := m.data()
	var at int
	var ins string
	if after == 0 {
		at, ins = 0, text+"\n"
	} else {
		at = lineEnd(d, m.buf.LineStart(after-1))
		ins = "\n" + text
	}
	m.h.Edit(at, at, []byte(ins))
	n := strings.Count(text, "\n") + 1
	last := after + n - 1
	m.setMark('[', m.buf.LineStart(after))
	m.setMark(']', m.buf.LineStart(last))
	m.setCur(m.firstNB(last))
	m.noteChange(m.cur())
	if n > 2 {
		m.message(MsgMoreLines, "", n)
	}
}

// exMoveCopy is :m, :co and :t: the lines below the address line.
func (m *Machine) exMoveCopy(c *exCmd) bool {
	arg := strings.TrimSpace(c.arg)
	if arg == "" {
		m.message(MsgInvalidArgument, "")
		return false
	}
	var dc exCmd
	k, ok := m.parseRange(arg, &dc)
	if !ok {
		return false
	}
	if strings.TrimSpace(arg[k:]) != "" {
		m.message(MsgTrailing, arg[k:])
		return false
	}
	dest := dc.l2
	l1, l2, ok := m.lines0(c)
	if !ok || m.readOnly() {
		return false
	}
	lines := m.rangeText(lineRange(l1, l2)).Text
	lines = strings.TrimSuffix(lines, "\n")
	if c.name == "move" {
		if dest >= c.l1 && dest < c.l2 {
			m.message(MsgInvalidRange, "") // into itself
			return false
		}
		if dest == c.l2 || dest == c.l1-1 {
			return true
		}
		n := l2 - l1 + 1
		if mv, ok := m.h.(LineMover); ok {
			to := dest // the first moved line, 0-based
			if dest > l2 {
				to = dest - n
			}
			if !mv.MoveLines(l1, l2, to) {
				return false
			}
			m.setMark('[', m.buf.LineStart(to))
			m.setMark(']', m.buf.LineStart(to+n-1))
			m.setCur(m.firstNB(to + n - 1))
			m.noteChange(m.cur())
			if n > 2 {
				m.message(MsgLinesMoved, "", n)
			}
			return true
		}
		// Put the lines first, then delete the old ones.
		s, e := m.lineSpan(l1, l2)
		if dest > l2 {
			m.putLines(dest, lines)
			m.h.Edit(s, e, nil)
			dest -= n
		} else {
			m.h.Edit(s, e, nil)
			m.putLines(dest, lines)
		}
		m.setCur(m.firstNB(dest + n - 1))
		if n > 2 {
			m.message(MsgLinesMoved, "", n)
		}
		return true
	}
	m.putLines(dest, lines)
	return true
}

// exDelmarks is :delm {marks} and :delm!.
func (m *Machine) exDelmarks(c *exCmd) bool {
	if c.bang {
		for r := range m.bs.marks {
			if r >= 'a' && r <= 'z' {
				delete(m.bs.marks, r)
			}
		}
		return true
	}
	arg := c.arg
	if arg == "" {
		m.message(MsgArgRequired, "")
		return false
	}
	for i := 0; i < len(arg); i++ {
		r := rune(arg[i])
		if r == ' ' {
			continue
		}
		hi := r
		if i+2 < len(arg) && arg[i+1] == '-' {
			hi = rune(arg[i+2])
			i += 2
		}
		if hi < r || hi-r > 26 {
			m.message(MsgInvalidArgument, arg)
			return false
		}
		for x := r; x <= hi; x++ {
			switch {
			case x >= 'A' && x <= 'Z':
				delete(m.sh.marks, x)
			case x >= 'a' && x <= 'z', strings.ContainsRune(`"^.[]<>`, x):
				delete(m.bs.marks, x)
			default:
				m.message(MsgInvalidArgument, string(x))
				return false
			}
		}
	}
	return true
}

// exSort is :sort [!] [b][i][n][o][r][u][x] [/pattern/]: "!" reverses, i
// ignores case, n x o b sort on the first number, u drops repeated lines.
// With a pattern the lines sort on what follows its match (with r on the
// match itself); lines without a match keep their order, before the others
// (after them, reversed, with "!").
func (m *Machine) exSort(c *exCmd) bool {
	if c.addrs == 0 {
		c.l1, c.l2 = 1, m.lastLine()+1
	}
	var ic, uniq, onMatch bool
	base := 0
	pat, hasPat := "", false
	arg := c.arg
	for i := 0; i < len(arg); i++ {
		switch f := arg[i]; f {
		case ' ', '\t':
		case 'i':
			ic = true
		case 'u':
			uniq = true
		case 'r':
			onMatch = true
		case 'n':
			base = 10
		case 'x':
			base = 16
		case 'o':
			base = 8
		case 'b':
			base = 2
		default:
			if f >= 'a' && f <= 'z' || f >= 'A' && f <= 'Z' || f >= '0' && f <= '9' || f == '\\' || f == '"' || hasPat {
				m.message(MsgTrailing, arg[i:])
				return false
			}
			var rest string
			pat, rest, _ = splitPattern(arg[i+1:], f)
			hasPat = true
			i = len(arg) - len(rest) - 1
		}
	}
	var comp *compiled
	if hasPat {
		if pat == "" {
			pat = m.sh.lastSearch
		}
		if pat == "" {
			m.message(MsgNoPrevPattern, "")
			return false
		}
		var ok bool
		if comp, ok = m.compile(pat); !ok {
			return false
		}
	}
	l1, l2, ok := m.lines0(c)
	if !ok || m.readOnly() {
		return false
	}
	type item struct {
		line, key string
		num       sortNum
		ok        bool // the pattern matched (always without one)
	}
	items := make([]item, 0, l2-l1+1)
	for l := l1; l <= l2; l++ {
		it := item{line: m.lineText(l), ok: true}
		it.key = it.line
		if comp != nil {
			b := []byte(it.line)
			it.ok = false
			comp.mt.Each(b, 0, len(b)+1, func(loc []int) bool {
				s, e, good := comp.span(loc)
				if !good {
					return true
				}
				if onMatch {
					it.key = it.line[s:e]
				} else {
					it.key = it.line[e:]
				}
				it.ok = true
				return false
			})
		}
		if ic {
			it.key = strings.ToLower(it.key)
		}
		if base != 0 {
			it.num = parseSortNum(it.key, base)
		}
		items = append(items, it)
	}
	less := func(x, y item) bool {
		if base != 0 {
			if x.num.ok != y.num.ok {
				return !x.num.ok // lines without a number first
			}
			return x.num.ok && x.num.v < y.num.v
		}
		return x.key < y.key
	}
	sort.SliceStable(items, func(a, b int) bool {
		x, y := items[a], items[b]
		if x.ok != y.ok {
			return !x.ok
		}
		if !x.ok {
			return false
		}
		return less(x, y)
	})
	if c.bang {
		for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
			items[i], items[j] = items[j], items[i]
		}
	}
	lines := make([]string, 0, len(items))
	for i, it := range items {
		if uniq && i > 0 && it.ok && items[i-1].ok && !less(it, items[i-1]) && !less(items[i-1], it) {
			continue
		}
		lines = append(lines, it.line)
	}
	s := m.buf.LineStart(l1)
	e := m.buf.LineEnd(l2)
	m.h.Edit(s, e, []byte(strings.Join(lines, "\n")))
	m.setCur(m.firstNB(l1))
	return true
}

type sortNum struct {
	v  int64
	ok bool
	i  int
}

// parseSortNum reads the first number of a line, in base (10 takes a
// minus sign; 16 a "0x" or "$"; 2 a "0b" or "%").
func parseSortNum(s string, base int) sortNum {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if digitVal(c) >= base {
			continue
		}
		neg := base == 10 && i > 0 && s[i-1] == '-'
		var v int64
		j := i
		for j < len(s) && digitVal(s[j]) < base && j-i < 18 {
			v = v*int64(base) + int64(digitVal(s[j]))
			j++
		}
		if base == 16 && j == i+1 && c == '0' && j < len(s) && (s[j] == 'x' || s[j] == 'X') {
			return parseSortNum(s[j+1:], base)
		}
		if neg {
			v = -v
		}
		return sortNum{v: v, ok: true}
	}
	return sortNum{}
}

func digitVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return 99
}

// exRetab is :retab [n]: tabs become spaces ('expandtab') or the other way
// round with "!", in the range.
func (m *Machine) exRetab(c *exCmd) bool {
	if c.addrs == 0 {
		c.l1, c.l2 = 1, m.lastLine()+1
	}
	ts := m.ts()
	if a := strings.TrimSpace(c.arg); a != "" {
		n, err := strconv.Atoi(a)
		if err != nil || n < 1 || n > 32 {
			m.message(MsgInvalidArgument, a)
			return false
		}
		ts = n
		m.sh.Opt.TabStop = n
	}
	l1, l2, ok := m.lines0(c)
	if !ok || m.readOnly() {
		return false
	}
	for l := l2; l >= l1; l-- {
		d := m.data()
		ls := m.buf.LineStart(l)
		le := lineEnd(d, ls)
		e := ls
		for e < le && isBlank(d.At(e)) {
			e++
		}
		if e == ls {
			continue
		}
		w := 0
		for _, b := range d.Slice(ls, e) {
			if b == '\t' {
				w += ts - w%ts
			} else {
				w++
			}
		}
		var ind string
		if m.sh.Opt.ExpandTab && !c.bang {
			ind = strings.Repeat(" ", w)
		} else {
			ind = strings.Repeat("\t", w/ts) + strings.Repeat(" ", w%ts)
		}
		if ind != string(d.Slice(ls, e)) {
			m.h.Edit(ls, e, []byte(ind))
		}
	}
	return true
}

// listRegisters is :registers [names].
func (m *Machine) listRegisters(names string) string {
	var b strings.Builder
	b.WriteString("Type Name Content")
	show := func(name byte, rg Register) {
		if rg.Text == "" || names != "" && strings.IndexByte(names, name) < 0 {
			return
		}
		kind := "  c  \""
		switch rg.Kind {
		case Linewise:
			kind = "  l  \""
		case Blockwise:
			kind = "  b  \""
		}
		b.WriteByte('\n')
		b.WriteString(kind)
		b.WriteByte(name)
		b.WriteString("   ")
		b.WriteString(clip(strings.ReplaceAll(rg.Text, "\n", "^J"), 120))
	}
	r := &m.sh.regs
	if rg, ok := r.get('"', m.sh.lastSearch, m.h.Path()); ok {
		show('"', rg)
	}
	for i := 0; i < 10; i++ {
		show(byte('0'+i), r.numbered[i])
	}
	for i := 0; i < 26; i++ {
		show(byte('a'+i), r.named[i])
	}
	show('-', r.small)
	show('.', Register{Text: r.lastInsert})
	show(':', Register{Text: r.lastEx})
	show('%', Register{Text: m.h.Path()})
	show('/', Register{Text: m.sh.lastSearch})
	return clip(b.String(), maxListing)
}

// listJumps is :jumps.
func (m *Machine) listJumps() string {
	var b strings.Builder
	b.WriteString(" jump line  col text")
	d := m.data()
	for i, off := range m.jumps {
		off = min(off, d.Len())
		ls := lineStart(d, off)
		n := i - m.jumpIdx
		if n < 0 {
			n = -n
		}
		b.WriteString("\n" + padNum(n) + padNum(m.lineOf(off)+1) + padNum(off-ls) +
			clip(string(d.Slice(ls, lineEnd(d, ls))), 60))
	}
	return clip(b.String(), maxListing)
}

// listChanges is :changes.
func (m *Machine) listChanges() string {
	var b strings.Builder
	b.WriteString("change line  col text")
	d := m.data()
	for i, off := range m.bs.changes {
		off = min(off, d.Len())
		ls := lineStart(d, off)
		b.WriteString("\n" + padNum(len(m.bs.changes)-i) + padNum(m.lineOf(off)+1) + padNum(off-ls) +
			clip(string(d.Slice(ls, lineEnd(d, ls))), 60))
	}
	return clip(b.String(), maxListing)
}

// exNormal is :normal[!] {keys}: the keys run as typed (without mappings
// with "!"), on every line of a range. An unfinished command is ended as
// with Esc.
func (m *Machine) exNormal(c *exCmd) bool {
	if c.arg == "" {
		m.message(MsgArgRequired, "")
		return false
	}
	var ks []Key
	for _, r := range c.arg {
		ks = append(ks, charKey(r))
	}
	if c.addrs == 0 {
		m.normalKeys(ks, !c.bang)
		return true
	}
	l1, l2, ok := m.lines0(c)
	if !ok {
		return false
	}
	// Mark the lines first: the keys may add or delete lines.
	g := m.lineMarksRange(l1, l2)
	defer m.dropLineMarks(g)
	for {
		off, ok := g.nextMark()
		if !ok {
			break
		}
		m.setCur(off)
		m.normalKeys(ks, !c.bang)
	}
	return true
}

// normalKeys runs keys now, in normal mode, and ends what they leave
// unfinished.
func (m *Machine) normalKeys(ks []Key, remap bool) {
	savedIn, savedRunning := m.in, m.running
	savedUndo, savedChanged, savedRec := m.undoStart, m.changed, append([]Key(nil), m.rec...)
	savedWaiting := m.waiting
	m.in, m.running = inQueue{}, false
	m.push(ks, !remap, false)
	m.flush = true
	m.run()
	for i := 0; i < 4 && (m.mode != Normal || len(m.pend) > 0 || m.cf != nil); i++ {
		if m.cf != nil {
			m.confirmKey(Key{R: 'q'})
			continue
		}
		m.dispatch(Key{R: KeyEsc})
	}
	m.flush = false
	m.in, m.running, m.waiting = savedIn, savedRunning, savedWaiting
	m.undoStart, m.changed, m.rec = savedUndo, savedChanged, savedRec
}
