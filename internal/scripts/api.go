package scripts

import (
	"strings"

	lua "github.com/yuin/gopher-lua"

	"pagezero/internal/symidx"
)

// The pz table: what a script can ask of PageZero. Positions are 1-based
// byte positions, as string.sub takes them.

// host is the state of one load or run behind the pz table.
type host struct {
	L       *lua.LState
	sc      *Script
	env     Env
	loading bool // the top level runs: the editor functions are not available

	cmds []Command
	fns  map[string]*lua.LFunction

	doc        bool // there is a text document
	text       string
	anchor     int
	head       int
	textEdited bool
	selEdited  bool

	status    string
	hasStatus bool

	out      []Line
	outBytes int
	outCut   bool
}

func (h *host) install() {
	pz := h.L.NewTable()
	for name, fn := range map[string]lua.LGFunction{
		"command":           h.command,
		"text":              h.getText,
		"set_text":          h.setText,
		"selection":         h.selection,
		"replace_selection": h.replaceSelection,
		"insert":            h.insert,
		"caret":             h.caret,
		"file":              h.file,
		"status":            h.setStatus,
		"read_file":         h.readFile,
		"list_files":        h.listFiles,
		"symbols":           h.symbols,
	} {
		pz.RawSetString(name, h.L.NewFunction(fn))
	}
	h.L.SetGlobal("pz", pz)
	h.L.SetGlobal("print", h.L.NewFunction(h.print))
}

func validID(id string) bool {
	if id == "" || len(id) > 40 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !isalnum(c) && c != '_' && c != '-' && c != '.' {
			return false
		}
	}
	return true
}

// command is pz.command(id, title, fn).
func (h *host) command(L *lua.LState) int {
	id := L.CheckString(1)
	title := L.CheckString(2)
	fn := L.CheckFunction(3)
	if !validID(id) {
		L.ArgError(1, "the id must be 1 to 40 letters, digits, '_', '-' or '.'")
	}
	title = strings.TrimSpace(clip(title, MaxTitle))
	if title == "" {
		L.ArgError(2, "the title is empty")
	}
	if _, dup := h.fns[id]; dup {
		L.RaiseError("command %q is registered twice", id)
	}
	if len(h.cmds) >= MaxCommands {
		L.RaiseError("a script may register at most %d commands", MaxCommands)
	}
	if h.fns == nil {
		h.fns = map[string]*lua.LFunction{}
	}
	h.fns[id] = fn
	h.cmds = append(h.cmds, Command{ID: id, Title: title})
	return 0
}

// needDoc raises an error when the editor functions cannot be used.
func (h *host) needDoc(L *lua.LState, name string) {
	if h.loading {
		L.RaiseError("pz.%s is not available while the script loads; call it from a command", name)
	}
	if !h.doc {
		L.RaiseError("pz.%s: no text document is open", name)
	}
}

func (h *host) sel() (int, int) {
	return min(h.anchor, h.head), max(h.anchor, h.head)
}

func (h *host) getText(L *lua.LState) int {
	h.needDoc(L, "text")
	L.Push(lua.LString(h.text))
	return 1
}

func (h *host) checkSize(L *lua.LState, n int) {
	if n > MaxString {
		L.RaiseError("the text is too large")
	}
}

func (h *host) setText(L *lua.LState) int {
	h.needDoc(L, "set_text")
	s := L.CheckString(1)
	h.checkSize(L, len(s))
	h.text = s
	h.anchor, h.head = min(h.anchor, len(s)), min(h.head, len(s))
	h.textEdited, h.selEdited = true, true
	return 0
}

// selection returns the selected text and its first and last position; an
// empty selection gives "", the caret position, and one less.
func (h *host) selection(L *lua.LState) int {
	h.needDoc(L, "selection")
	a, b := h.sel()
	L.Push(lua.LString(h.text[a:b]))
	L.Push(lua.LNumber(a + 1))
	L.Push(lua.LNumber(b))
	return 3
}

// put replaces the selection with s; the new text is selected when sel is
// set, else the caret goes after it.
func (h *host) put(L *lua.LState, s string, sel bool) {
	a, b := h.sel()
	h.checkSize(L, len(h.text)-(b-a)+len(s))
	h.text = h.text[:a] + s + h.text[b:]
	h.anchor, h.head = a+len(s), a+len(s)
	if sel {
		h.anchor = a
	}
	h.textEdited, h.selEdited = true, true
}

func (h *host) replaceSelection(L *lua.LState) int {
	h.needDoc(L, "replace_selection")
	h.put(L, L.CheckString(1), true)
	return 0
}

func (h *host) insert(L *lua.LState) int {
	h.needDoc(L, "insert")
	h.put(L, L.CheckString(1), false)
	return 0
}

// caret returns the line and column of the caret, both 1-based (the column
// counts bytes).
func (h *host) caret(L *lua.LState) int {
	h.needDoc(L, "caret")
	line := strings.Count(h.text[:h.head], "\n") + 1
	col := h.head - (strings.LastIndexByte(h.text[:h.head], '\n') + 1) + 1
	L.Push(lua.LNumber(line))
	L.Push(lua.LNumber(col))
	return 2
}

// file returns the project path of the shown file (its name when it is not
// in the project), or nil.
func (h *host) file(L *lua.LState) int {
	if h.loading || !h.doc || h.env.Doc.File == "" {
		L.Push(lua.LNil)
		return 1
	}
	L.Push(lua.LString(h.env.Doc.File))
	return 1
}

func (h *host) setStatus(L *lua.LState) int {
	h.status = clip(L.CheckString(1), MaxStatus)
	h.hasStatus = true
	return 0
}

func (h *host) readFile(L *lua.LState) int {
	data, err := ReadFile(h.env.Root, L.CheckString(1))
	if err != nil {
		L.Push(lua.LNil)
		L.Push(lua.LString(clip(err.Error(), 200)))
		return 2
	}
	L.Push(lua.LString(data))
	return 1
}

func (h *host) listFiles(L *lua.LState) int {
	names, err := ListFiles(h.env.Root, L.OptString(1, ""))
	if err != nil {
		L.Push(lua.LNil)
		L.Push(lua.LString(clip(err.Error(), 200)))
		return 2
	}
	t := L.CreateTable(len(names), 0)
	for _, n := range names {
		t.Append(lua.LString(n))
	}
	L.Push(t)
	return 1
}

// symbols returns the definitions (labels, constants, functions...) of the
// shown file, or of a file of the project, as a list of tables with name,
// kind, line and col (1-based).
func (h *host) symbols(L *lua.LState) int {
	var name string
	var src []byte
	if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
		name = L.CheckString(1)
		data, err := ReadFile(h.env.Root, name)
		if err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(clip(err.Error(), 200)))
			return 2
		}
		src = data
	} else {
		h.needDoc(L, "symbols")
		name, src = h.env.Doc.File, []byte(h.text)
	}
	t := L.NewTable()
	if in := symidx.Scan(name, src); in != nil {
		for _, s := range in.Syms {
			e := L.CreateTable(0, 4)
			e.RawSetString("name", lua.LString(s.Name))
			e.RawSetString("kind", lua.LString(s.Kind.String()))
			e.RawSetString("line", lua.LNumber(s.Line+1))
			e.RawSetString("col", lua.LNumber(s.Col+1))
			t.Append(e)
		}
	}
	L.Push(t)
	return 1
}

// print collects a line of output with the place it was printed from.
func (h *host) print(L *lua.LState) int {
	var b strings.Builder
	for i := 1; i <= L.GetTop(); i++ {
		if i > 1 {
			b.WriteByte('\t')
		}
		s := L.ToStringMeta(L.Get(i)).String()
		b.WriteString(s[:min(len(s), MaxLineBytes+1)])
		if b.Len() > MaxLineBytes {
			break
		}
	}
	if h.outCut {
		return 0
	}
	if len(h.out) >= MaxOutputLines || h.outBytes >= MaxOutputBytes {
		h.outCut = true
		return 0
	}
	ln := Line{Name: h.sc.Name}
	if dbg, ok := L.GetStack(1); ok {
		if _, err := L.GetInfo("Sl", dbg, lua.LNil); err == nil && dbg.Source == h.sc.Name {
			ln.Line = max(dbg.CurrentLine, 0)
		}
	}
	for _, row := range strings.Split(b.String(), "\n") {
		if len(h.out) >= MaxOutputLines {
			h.outCut = true
			break
		}
		ln.Text = clip(row, MaxLineBytes)
		h.out = append(h.out, ln)
		h.outBytes += len(ln.Text)
	}
	return 0
}
