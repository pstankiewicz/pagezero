package vim

import (
	"sort"
	"strings"

	"pagezero/internal/editor/buffer"
)

// The command line: ":" for ex commands, "/" and "?" for searches.

// maxCmdLine bounds the text of the command line.
const maxCmdLine = 4096

type cmdLine struct {
	kind  rune // ':', '/' or '?'
	text  []rune
	pos   int // the caret, in runes
	ctrlR bool
	ctrlV bool
	rw    bool // Ctrl-R waits for its second key (Ctrl-W, Ctrl-A, Ctrl-L)
	count int
	prev  Mode  // the mode to go back to
	op    *ncmd // an operator waiting for a search motion
	bang  bool  // the line belongs to the operator "!": its change is the operator's
	start int   // the cursor when the line opened (incsearch moves it)
	top   int
	moved bool // incsearch moved the cursor

	hist       int // the history entry shown, -1 for none
	histPrefix string

	comp      []string // Tab completion: the candidates, the one shown
	compIdx   int
	compStart int // where the completed word starts, in runes
	compOrig  string
}

// CmdLine returns the command line being typed: its first character (':',
// '/', '?'), the text after it and the caret in runes.
func (m *Machine) CmdLine() (kind rune, text string, caret int, ok bool) {
	if m.mode != CmdLine {
		return 0, "", 0, false
	}
	return m.cl.kind, string(m.cl.text), m.cl.pos, true
}

func (m *Machine) startCmdLine(kind rune, init string) {
	start := m.cur()
	top, _ := m.h.View()
	m.cl = cmdLine{kind: kind, text: []rune(init), prev: m.mode, hist: -1, start: start, top: top}
	m.cl.pos = len(m.cl.text)
	m.mode = CmdLine
}

// cmdKey is a key on the command line.
func (m *Machine) cmdKey(k Key) bool {
	cl := &m.cl
	if cl.op != nil {
		m.recKey(k)
	}
	if cl.ctrlV {
		cl.ctrlV = false
		if k.IsChar() {
			m.cmdInsert(string(k.R))
		} else if k.Mod == ModCtrl && k.R >= '@' && k.R <= '_' || k.Mod == ModCtrl && k.R >= 'a' && k.R <= 'z' {
			m.cmdInsert(string(rune(k.R & 0x1f)))
		} else {
			m.cmdInsert(k.String())
		}
		m.cmdChanged()
		return true
	}
	if cl.ctrlR {
		return m.cmdRegister(k)
	}
	n := k.Normal()
	keepComp := false
	switch {
	case n.R == KeyEsc && n.Mod == 0, n.Ctrl('c'):
		m.cmdCancel()
		return true
	case n.R == KeyEnter && n.Mod == 0:
		return m.cmdFinish()
	case n.R == KeyBS && n.Mod == 0:
		if len(cl.text) == 0 {
			m.cmdCancel()
			return true
		}
		if cl.pos > 0 {
			cl.text = append(cl.text[:cl.pos-1], cl.text[cl.pos:]...)
			cl.pos--
		}
	case n.R == KeyDel && n.Mod == 0:
		if cl.pos < len(cl.text) {
			cl.text = append(cl.text[:cl.pos], cl.text[cl.pos+1:]...)
		} else if cl.pos > 0 {
			cl.text = cl.text[:cl.pos-1]
			cl.pos--
		}
	case n.Ctrl('w'):
		p := cl.pos
		for p > 0 && (cl.text[p-1] == ' ' || cl.text[p-1] == '\t') {
			p--
		}
		if p > 0 && isWordRune(cl.text[p-1]) {
			for p > 0 && isWordRune(cl.text[p-1]) {
				p--
			}
		} else if p > 0 {
			p--
		}
		cl.text = append(cl.text[:p], cl.text[cl.pos:]...)
		cl.pos = p
	case n.Ctrl('u'):
		cl.text = append([]rune(nil), cl.text[cl.pos:]...)
		cl.pos = 0
	case n.R == KeyLeft && n.Mod == 0:
		cl.pos = max(cl.pos-1, 0)
		return true
	case n.R == KeyRight && n.Mod == 0:
		cl.pos = min(cl.pos+1, len(cl.text))
		return true
	case n.R == KeyLeft:
		for cl.pos > 0 && cl.text[cl.pos-1] == ' ' {
			cl.pos--
		}
		for cl.pos > 0 && cl.text[cl.pos-1] != ' ' {
			cl.pos--
		}
		return true
	case n.R == KeyRight:
		for cl.pos < len(cl.text) && cl.text[cl.pos] != ' ' {
			cl.pos++
		}
		for cl.pos < len(cl.text) && cl.text[cl.pos] == ' ' {
			cl.pos++
		}
		return true
	case n.R == KeyHome, n.Ctrl('b'):
		cl.pos = 0
		return true
	case n.R == KeyEnd, n.Ctrl('e'):
		cl.pos = len(cl.text)
		return true
	case n.R == KeyUp, n.R == KeyDown:
		m.cmdHistory(n.R == KeyUp, true)
	case n.Ctrl('p'), n.Ctrl('n'):
		if len(cl.comp) > 0 {
			m.cmdComplete(n.Ctrl('p'))
			keepComp = true
		} else {
			m.cmdHistory(n.Ctrl('p'), false)
		}
	case n.R == KeyTab && cl.kind == ':':
		m.cmdComplete(n.Mod == ModShift)
		keepComp = true
	case n.Ctrl('r'):
		cl.ctrlR = true
		return true
	case n.Ctrl('v'), n.Ctrl('q'):
		cl.ctrlV = true
		return true
	case n.R == KeyTab && n.Mod == 0:
		m.cmdInsert("\t")
	case k.IsChar():
		m.cmdInsert(string(k.R))
	default:
		return true
	}
	if !keepComp {
		cl.comp = nil
	}
	m.cmdChanged()
	return true
}

func isWordRune(r rune) bool {
	return r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 0x7f
}

// cmdInsert types text at the caret.
func (m *Machine) cmdInsert(s string) {
	cl := &m.cl
	rs := []rune(s)
	if len(cl.text)+len(rs) > maxCmdLine {
		rs = rs[:max(maxCmdLine-len(cl.text), 0)]
	}
	text := make([]rune, 0, len(cl.text)+len(rs))
	text = append(text, cl.text[:cl.pos]...)
	text = append(text, rs...)
	text = append(text, cl.text[cl.pos:]...)
	cl.text = text
	cl.pos += len(rs)
}

// cmdRegister is the key after Ctrl-R: a register, or Ctrl-W, Ctrl-A, Ctrl-L
// for the word, WORD or line under the cursor.
func (m *Machine) cmdRegister(k Key) bool {
	m.cl.ctrlR = false
	d := m.data()
	p := min(m.cl.start, d.Len())
	switch {
	case k.Ctrl('w'):
		if s, e, ok := m.keywordAt(d, p); ok {
			m.cmdInsert(string(d.Slice(s, e)))
		}
	case k.Ctrl('a'):
		s, e := p, p
		for s > 0 && !isBlank(d.At(s-1)) && d.At(s-1) != '\n' {
			s--
		}
		for e < d.Len() && !isBlank(d.At(e)) && d.At(e) != '\n' {
			e++
		}
		m.cmdInsert(string(d.Slice(s, e)))
	case k.Ctrl('l'):
		m.cmdInsert(string(d.Slice(lineStart(d, p), lineEnd(d, p))))
	case k.Mod == 0 && k.R < 0x80 && validReg(k.R):
		reg := byte(k.R)
		if isClipboard(reg) {
			m.h.ReadClipboard(func(text string) {
				if m.mode == CmdLine {
					m.cmdInsert(cmdRegText(text))
					m.cmdChanged()
				}
			})
			return true
		}
		rg, ok := m.sh.regs.get(reg, m.sh.lastSearch, m.h.Path())
		if !ok {
			return false
		}
		m.cmdInsert(cmdRegText(rg.Text))
	default:
		return false
	}
	m.cmdChanged()
	return true
}

// cmdRegText is register text on the command line: a final line break
// dropped, the others as carriage returns, as Vim shows them.
func cmdRegText(s string) string {
	s = strings.TrimSuffix(s, "\n")
	return strings.ReplaceAll(s, "\n", "\r")
}

// cmdHistory steps through the history (older with up); with prefix only
// the entries that start with what was typed.
func (m *Machine) cmdHistory(older, prefix bool) {
	cl := &m.cl
	h := m.sh.exHist
	if cl.kind != ':' {
		h = m.sh.searchHist
	}
	if cl.hist < 0 {
		cl.histPrefix = ""
		if prefix {
			cl.histPrefix = string(cl.text)
		}
	}
	i := cl.hist
	if i < 0 {
		i = len(h)
	}
	for {
		if older {
			i--
		} else {
			i++
		}
		if i < 0 {
			return
		}
		if i >= len(h) {
			cl.hist = -1
			cl.text = []rune(cl.histPrefix)
			cl.pos = len(cl.text)
			return
		}
		if strings.HasPrefix(h[i], cl.histPrefix) {
			break
		}
	}
	cl.hist = i
	cl.text = []rune(h[i])
	cl.pos = len(cl.text)
}

// cmdChanged follows an edit of the command line: incsearch.
func (m *Machine) cmdChanged() {
	cl := &m.cl
	if cl.kind == ':' || !m.sh.Opt.IncSearch {
		return
	}
	delim := byte('/')
	dir := 1
	if cl.kind == '?' {
		delim, dir = '?', -1
	}
	pat, _, _ := splitPattern(string(cl.text), delim)
	if pat == "" {
		m.incRestore()
		return
	}
	msg, has := m.msg, m.hasMsg
	c, ok := m.compile(pat)
	m.msg, m.hasMsg = msg, has
	if !ok {
		m.incRestore()
		return
	}
	s, _, _, found := m.findFrom(c, cl.start, dir, m.sh.Opt.WrapScan)
	m.h.Highlight(c.mt)
	if !found {
		m.incRestore()
		return
	}
	m.h.SetSels([]buffer.Sel{{Anchor: s, Head: s}}, 0)
	cl.moved = true
}

// incRestore puts the cursor back where the search began.
func (m *Machine) incRestore() {
	cl := &m.cl
	if !cl.moved {
		return
	}
	cl.moved = false
	m.h.SetSels([]buffer.Sel{{Anchor: cl.start, Head: cl.start}}, 0)
	m.h.SetTop(cl.top)
}

// cmdLeave closes the command line, back in the mode it was opened from.
func (m *Machine) cmdLeave() cmdLine {
	m.incRestore()
	cl := m.cl
	m.cl = cmdLine{}
	m.mode = cl.prev
	if m.isVisual() {
		m.showVisual()
	}
	return cl
}

func (m *Machine) cmdCancel() {
	cl := m.cmdLeave()
	if cl.kind != ':' {
		m.restoreHighlight()
	}
	m.changed = false
	if cl.op != nil {
		m.pend = m.pend[:0]
	}
	m.afterCmd()
}

// restoreHighlight shows the matches of the last search again (incsearch
// showed others).
func (m *Machine) restoreHighlight() {
	if m.sh.lastSearch == "" || !m.sh.Opt.HLSearch || m.sh.noHL {
		m.h.Highlight(nil)
		return
	}
	msg, has := m.msg, m.hasMsg
	c, _ := m.compile(m.sh.lastSearch)
	m.msg, m.hasMsg = msg, has
	m.highlight(c)
}

// cmdFinish is Enter: the command runs.
func (m *Machine) cmdFinish() bool {
	cl := m.cmdLeave()
	text := string(cl.text)
	switch cl.kind {
	case ':':
		m.addHist(&m.sh.exHist, text)
		ok := m.exLine(text)
		if !cl.bang {
			m.changed = false
		}
		m.afterCmd()
		return ok
	}
	dir := 1
	if cl.kind == '?' {
		dir = -1
	}
	if cl.op == nil {
		ok := m.doSearch(text, dir, cl.count)
		if !ok {
			m.restoreHighlight()
		}
		m.afterCmd()
		return ok
	}
	// An operator with a search as its motion: "d/foo<CR>".
	ok := m.setSearch(text, dir)
	if ok {
		c := *cl.op
		c.name = "n"
		ok = m.execOperator(c)
	}
	m.afterCmd()
	return ok
}

// setSearch makes a typed search ("pat/e+1") the last search.
func (m *Machine) setSearch(text string, dir int) bool {
	delim := byte('/')
	if dir < 0 {
		delim = '?'
	}
	pat, rest, _ := splitPattern(text, delim)
	off, ok := parseSearchOffset(rest)
	if !ok {
		m.message(MsgTrailing, rest)
		return false
	}
	if pat == "" {
		if m.sh.lastSearch == "" {
			m.message(MsgNoPrevPattern, "")
			return false
		}
		pat = m.sh.lastSearch
		if rest == "" {
			off = m.sh.lastOff
		}
	}
	m.sh.lastSearch, m.sh.searchDir, m.sh.lastOff = pat, dir, off
	m.sh.noHL = false
	m.addHist(&m.sh.searchHist, text)
	return true
}

// maxCompletions bounds the candidates of Tab.
const maxCompletions = 1000

// cmdComplete is Tab (back with Shift-Tab): the command name, or an option
// name after ":set".
func (m *Machine) cmdComplete(back bool) {
	cl := &m.cl
	if len(cl.comp) == 0 {
		before := string(cl.text[:cl.pos])
		start, cands := m.completions(before)
		if len(cands) == 0 {
			return
		}
		cl.comp, cl.compStart = cands, len([]rune(before[:start]))
		cl.compOrig = string(cl.text[cl.compStart:cl.pos])
		cl.compIdx = -1
		if back {
			cl.compIdx = 0
		}
	}
	n := len(cl.comp)
	if back {
		cl.compIdx = (cl.compIdx - 1 + n) % n
	} else {
		cl.compIdx = (cl.compIdx + 1) % n
	}
	word := []rune(cl.comp[cl.compIdx])
	end := cl.pos
	text := append([]rune(nil), cl.text[:cl.compStart]...)
	text = append(text, word...)
	text = append(text, cl.text[end:]...)
	cl.text = text
	cl.pos = cl.compStart + len(word)
}

// completions returns where the word to complete starts in before (bytes)
// and the candidates.
func (m *Machine) completions(before string) (int, []string) {
	p := skipRange(before)
	rest := before[p:]
	i := 0
	for i < len(rest) && isCmdNameChar(rest[i]) {
		i++
	}
	if i == len(rest) {
		return p, m.commandNames(rest)
	}
	name := rest[:i]
	full, ok := lookupEx(name)
	if !ok || full != "set" && full != "setlocal" && full != "setglobal" {
		return 0, nil
	}
	ws := strings.LastIndexAny(before, " \t") + 1
	if ws <= p+i {
		return 0, nil
	}
	word := before[ws:]
	prefix := ""
	for _, pre := range []string{"no", "inv"} {
		if strings.HasPrefix(word, pre) {
			if _, ok := findOpt(strings.TrimPrefix(word, pre)); !ok || word == pre {
				prefix = pre
			}
		}
	}
	var out []string
	for _, o := range OptionNames() {
		if strings.HasPrefix(o, word[len(prefix):]) {
			out = append(out, prefix+o)
		}
	}
	return ws, out
}

func isCmdNameChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-'
}

// commandNames lists the ex commands and IDE commands starting with prefix.
func (m *Machine) commandNames(prefix string) []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range exCmds {
		if strings.HasPrefix(e.name, prefix) && !seen[e.name] {
			seen[e.name] = true
			out = append(out, e.name)
		}
	}
	lp := strings.ToLower(prefix)
	for low, id := range m.sh.commands {
		if strings.HasPrefix(low, lp) && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	if len(out) > maxCompletions {
		out = out[:maxCompletions]
	}
	return out
}

// skipRange returns the length of the range at the start of an ex command
// line (for completion: it need not be valid).
func skipRange(s string) int {
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == ' ' || c == ':' || c == '\t' || c >= '0' && c <= '9' ||
			c == '.' || c == '$' || c == '%' || c == ',' || c == ';' || c == '+' || c == '-':
			i++
		case c == '\'' && i+1 < len(s):
			i += 2
		case c == '/' || c == '?':
			j := i + 1
			for j < len(s) && s[j] != c {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			i = min(j+1, len(s))
		default:
			return i
		}
	}
	return i
}
