package view

import (
	"bytes"
	"io"
	"unicode/utf8"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/vim"
	"pagezero/internal/search"
)

// The Vim mode of the editor: when it is on, keys go to a vim.Machine,
// which edits through the editor (vimHost). The owner turns it on with
// SetVim, shows the mode and messages from Vim(), and carries out the
// commands it reports with VimCommandEvent.

// VimCommandEvent asks the owner to carry out an ex command or a key of the
// IDE (":w", ":e file", "gd", "K", Ctrl-W ...).
type VimCommandEvent struct{ Cmd vim.Command }

// vimState is the Vim mode of one editor.
type vimState struct {
	m       *vim.Machine
	clip    *string           // text to write to the clipboard at the next frame
	read    func(text string) // waits for the clipboard
	askRead bool              // a clipboard read is to be asked for
	lang    string
}

// SetVim turns the Vim mode on with the window's shared state, or off with
// nil.
func (e *Editor) SetVim(sh *vim.Shared) {
	if e.vim.m != nil {
		e.vim.m.Close()
		e.vim.m = nil
	}
	e.vim.read, e.vim.askRead, e.vim.clip = nil, false, nil
	if sh != nil {
		e.vim.m = vim.New(vimHost{e}, sh)
	}
}

// Vim returns the Vim state of the editor, nil when the Vim mode is off.
func (e *Editor) Vim() *vim.Machine { return e.vim.m }

// VimKey gives the Vim mode a key the window caught first (a shortcut of
// the IDE that Vim uses, such as Ctrl-R or Ctrl-O). It reports whether the
// Vim mode is on and took it.
func (e *Editor) VimKey(gtx layout.Context, ev key.Event) bool {
	if e.vim.m == nil {
		return false
	}
	k, ok := vimKeyOf(ev)
	if !ok {
		return false
	}
	e.vim.m.Feed(k)
	e.vimAfter(gtx)
	return true
}

// vimTakes reports whether a key press goes to the Vim mode: everything but
// the macOS Command shortcuts, Ctrl-S (save) and Ctrl-Space (completion).
func (e *Editor) vimTakes(ev key.Event) bool {
	if e.vim.m == nil {
		return false
	}
	if ev.Modifiers.Contain(key.ModCommand) {
		return false
	}
	if ev.Modifiers.Contain(key.ModCtrl) && (ev.Name == "S" || ev.Name == key.NameSpace) {
		return false
	}
	return true
}

// vimKeyOf turns a key press into Vim's key.
func vimKeyOf(ev key.Event) (vim.Key, bool) {
	var mod vim.Mod
	if ev.Modifiers.Contain(key.ModCtrl) {
		mod |= vim.ModCtrl
	}
	if ev.Modifiers.Contain(key.ModAlt) {
		mod |= vim.ModAlt
	}
	shift := ev.Modifiers.Contain(key.ModShift)
	special := func(r rune) (vim.Key, bool) {
		if shift {
			mod |= vim.ModShift
		}
		return vim.Key{R: r, Mod: mod}, true
	}
	switch ev.Name {
	case key.NameEscape:
		return special(vim.KeyEsc)
	case key.NameReturn, key.NameEnter:
		return special(vim.KeyEnter)
	case key.NameTab:
		return special(vim.KeyTab)
	case key.NameDeleteBackward:
		return special(vim.KeyBS)
	case key.NameDeleteForward:
		return special(vim.KeyDel)
	case key.NameUpArrow:
		return special(vim.KeyUp)
	case key.NameDownArrow:
		return special(vim.KeyDown)
	case key.NameLeftArrow:
		return special(vim.KeyLeft)
	case key.NameRightArrow:
		return special(vim.KeyRight)
	case key.NameHome:
		return special(vim.KeyHome)
	case key.NameEnd:
		return special(vim.KeyEnd)
	case key.NamePageUp:
		return special(vim.KeyPageUp)
	case key.NamePageDown:
		return special(vim.KeyPageDown)
	case key.NameSpace:
		return vim.Key{R: ' ', Mod: mod}, true
	}
	if len(ev.Name) >= 2 && ev.Name[0] == 'F' {
		n := 0
		for _, c := range ev.Name[1:] {
			if c < '0' || c > '9' {
				return vim.Key{}, false
			}
			n = n*10 + int(c-'0')
		}
		if n >= 1 && n <= 12 {
			return special(vim.KeyF1 + rune(n-1))
		}
		return vim.Key{}, false
	}
	r, size := utf8.DecodeRuneInString(string(ev.Name))
	if size != len(ev.Name) || mod == 0 {
		// A plain character arrives as text (an EditEvent).
		return vim.Key{}, false
	}
	if mod&vim.ModCtrl != 0 && mod&vim.ModAlt != 0 {
		// Ctrl+Alt is AltGr on Windows: the letter it types (ą, ł ...)
		// arrives as text, and the key must not reach "r", "f" or "t" first.
		return vim.Key{}, false
	}
	if r >= 'A' && r <= 'Z' {
		r += 'a' - 'A' // Ctrl-Shift-A is Ctrl-A in Vim
	}
	return vim.Key{R: r, Mod: mod}, true
}

// vimText feeds typed text.
func (e *Editor) vimText(gtx layout.Context, text string) {
	e.vim.m.FeedText(text)
	e.vimAfter(gtx)
}

// vimAfter runs what the keys asked of the window: the clipboard and the
// wake-up for the mapping timeout.
func (e *Editor) vimAfter(gtx layout.Context) {
	e.box = nil
	e.HideHover()
	if c := e.vim.clip; c != nil {
		e.vim.clip = nil
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(bytes.NewReader([]byte(*c)))})
	}
	if e.vim.askRead {
		e.vim.askRead = false
		gtx.Execute(clipboard.ReadCmd{Tag: e})
	}
	e.vimWake(gtx)
}

// vimWake asks for a frame when a mapping times out.
func (e *Editor) vimWake(gtx layout.Context) {
	if m := e.vim.m; m != nil {
		if due, ok := m.Deadline(); ok {
			gtx.Execute(op.InvalidateCmd{At: due})
		}
	}
}

// vimTick runs the mapping timeout when it is due.
func (e *Editor) vimTick(gtx layout.Context) {
	m := e.vim.m
	if m == nil {
		return
	}
	if m.PollShell() {
		e.vimAfter(gtx)
	}
	if due, ok := m.Deadline(); ok && !gtx.Now.Before(due) {
		m.Timeout()
		e.vimAfter(gtx)
	}
}

// vimPaste hands clipboard text to the Vim mode when it asked for it.
func (e *Editor) vimPaste(gtx layout.Context, data []byte) bool {
	f := e.vim.read
	if f == nil {
		return false
	}
	e.vim.read = nil
	f(string(eolText(data)))
	e.vimAfter(gtx)
	return true
}

// vimInserting reports whether the Vim mode is in insert or replace mode.
func (e *Editor) vimInserting() bool {
	if e.vim.m == nil {
		return false
	}
	md := e.vim.m.Mode()
	return md == vim.Insert || md == vim.Replace
}

// vimClicked tells the Vim mode the pointer moved the cursor.
func (e *Editor) vimClicked() {
	if e.vim.m != nil {
		e.vim.m.Clicked()
	}
}

// vimHost is the editor as the Vim mode sees it.
type vimHost struct{ e *Editor }

func (h vimHost) Buffer() *buffer.Buffer { return h.e.Buf }

func (h vimHost) Sels() ([]buffer.Sel, int) { return h.e.selsSnapshot(), h.e.primary }

func (h vimHost) SetSels(sels []buffer.Sel, primary int) {
	e := h.e
	e.box = nil
	e.setSelsPrimary(sels, primary)
	e.revealCarets()
}

func (h vimHost) Edit(start, end int, text []byte) { h.e.rawEdit(start, end, text) }

// MoveLines is :m: the lines and their markers move as one step.
func (h vimHost) MoveLines(first, last, to int) bool { return h.e.MoveLines(first, last, to) }

func (h vimHost) Type(text string) {
	h.e.typeText([]byte(text), buffer.Typing)
	h.e.afterTyped(text)
}

func (h vimHost) Newline() { h.e.newline() }

// AutoNumber gives o and O the automatic BASIC line number of the new line.
func (h vimHost) AutoNumber(off int, above bool) string { return h.e.autoNumberText(off, above) }

func (h vimHost) DeleteBack() {
	e := h.e
	e.deleteRanges(func(c cursor) (int, int) { return e.runeLeft(c.head), c.head })
}

func (h vimHost) DeleteForward() {
	e := h.e
	e.deleteRanges(func(c cursor) (int, int) { return c.head, e.runeRight(c.head) })
}

func (h vimHost) Undo() bool {
	v := h.e.Buf.Version()
	h.e.undo()
	return h.e.Buf.Version() != v
}

func (h vimHost) Redo() bool {
	v := h.e.Buf.Version()
	h.e.redo()
	return h.e.Buf.Version() != v
}

func (h vimHost) View() (top, rows int) { return h.e.top, h.e.linesOnScreen() }

func (h vimHost) SetTop(line int) {
	h.e.setTop(min(max(line, 0), h.e.Buf.Lines()-1))
}

func (h vimHost) StepVisible(line, n int) int { return h.e.stepVisible(line, n) }

// StepScreen moves n screen rows for gj and gk (vim.ScreenHost).
func (h vimHost) StepScreen(pos, n int) (int, bool) { return h.e.StepScreen(pos, n) }

func (h vimHost) Fold(op vim.FoldOp, line int) {
	e := h.e
	switch op {
	case vim.FoldOpen:
		e.Unfold(line)
	case vim.FoldClose:
		if !e.Fold(line) {
			e.FoldAround(line)
		}
	case vim.FoldToggle:
		e.ToggleFold(line)
	case vim.FoldOpenAll:
		e.UnfoldAll()
	case vim.FoldCloseAll:
		e.FoldAll()
	case vim.FoldDelete:
		e.DeleteFold(line)
	case vim.FoldDeleteAll:
		e.DeleteAllFolds()
	}
}

func (h vimHost) FoldRange(l1, l2 int) bool { return h.e.CreateFold(l1, l2) }

func (h vimHost) TabWidth() int        { return max(h.e.TabWidth, 1) }
func (h vimHost) Lang() string         { return h.e.vim.lang }
func (h vimHost) Path() string         { return h.e.FilePath }
func (h vimHost) Complete()            { h.e.events = append(h.e.events, CompleteEvent{}) }
func (h vimHost) CompletionOpen() bool { return h.e.cmp != nil }

func (h vimHost) CompletionKey(k vim.Key) bool {
	var name key.Name
	switch k.R {
	case vim.KeyUp:
		name = key.NameUpArrow
	case vim.KeyDown:
		name = key.NameDownArrow
	case vim.KeyEnter:
		name = key.NameReturn
	case vim.KeyEsc:
		name = key.NameEscape
	case vim.KeyTab:
		name = key.NameTab
	default:
		return false
	}
	return h.e.completionKey(key.Event{Name: name, State: key.Press})
}

func (h vimHost) SetClipboard(text string) { h.e.vim.clip = &text }

func (h vimHost) ReadClipboard(f func(text string)) {
	h.e.vim.read = f
	h.e.vim.askRead = true
}

func (h vimHost) Highlight(m *search.Matcher) { h.e.SetFind(m) }

func (h vimHost) Command(c vim.Command) {
	if c.Name == "escape" {
		h.e.events = append(h.e.events, EscapeEvent{})
		return
	}
	h.e.events = append(h.e.events, VimCommandEvent{Cmd: c})
}

func (h vimHost) Format(src []byte) ([]byte, bool) {
	if h.e.VimFormat == nil {
		return nil, false
	}
	return h.e.VimFormat(src)
}

// vimCaret returns the shape of the caret and, in visual mode, where the
// Vim cursor is (the editor's cursors then hold the selection).
func (e *Editor) vimCaret() (shape vim.Shape, at int, visual bool) {
	m := e.vim.m
	if m == nil {
		return vim.ShapeBar, 0, false
	}
	at, visual = m.VisualCursor()
	return m.Shape(), at, visual
}

// vimLineNumber returns the number to show for a line: relative to the
// cursor line with 'relativenumber' (the cursor line itself shows its own
// number with 'number', 0 without).
func (e *Editor) vimLineNumber(ln, cur int) (int, bool) {
	m := e.vim.m
	if m == nil || !m.Options().RelativeNumber {
		return 0, false
	}
	if ln == cur {
		if m.Options().Number {
			return ln + 1, true
		}
		return 0, true
	}
	return max(ln-cur, cur-ln), true
}
