package view

import (
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/editor/vim"
)

func vimHarness(t *testing.T, src string) *harness {
	h := newHarness(t, src)
	h.ed.SetVim(vim.NewShared())
	h.frame()
	return h
}

// vimType feeds keys in Vim's notation as the window delivers them: text as
// edit events, the rest as key presses.
func (h *harness) vimType(keys string) {
	for _, k := range vim.ParseKeys(keys, `\`) {
		if k.IsChar() && k.Mod == 0 {
			h.typeText(string(k.R))
			continue
		}
		var mods key.Modifiers
		if k.Mod&vim.ModCtrl != 0 {
			mods |= key.ModCtrl
		}
		if k.Mod&vim.ModShift != 0 {
			mods |= key.ModShift
		}
		name := map[rune]key.Name{
			vim.KeyEsc: key.NameEscape, vim.KeyEnter: key.NameReturn, vim.KeyBS: key.NameDeleteBackward,
			vim.KeyTab: key.NameTab, vim.KeyDel: key.NameDeleteForward, vim.KeyUp: key.NameUpArrow,
			vim.KeyDown: key.NameDownArrow, vim.KeyLeft: key.NameLeftArrow, vim.KeyRight: key.NameRightArrow,
		}[k.R]
		if name == "" {
			name = key.Name(string(k.R - 'a' + 'A'))
		}
		h.press(name, mods)
	}
}

func TestVimEditing(t *testing.T) {
	for _, tc := range []struct{ src, keys, want string }{
		{"one\ntwo\nthree", "dd", "two\nthree"},
		{"one\ntwo", "ddu", "one\ntwo"},
		{"one\ntwo", "ddu<C-r>", "two"},
		{"abc", "ix<Esc>", "xabc"},
		{"abc", "A!<Esc>.", "abc!!"},
		{"abc def", "vwd", "ef"},
		{"a\nb\nc", "<C-v>jIx<Esc>", "xa\nxb\nc"},
		{"one", "ione<CR>two<Esc>", "one\ntwoone"},
		{"abc", "ix<BS>y<Esc>", "yabc"},
		{"a\nb", ":2d<CR>", "a"},
		{"foo foo", ":s/foo/bar/g<CR>", "bar bar"},
		{"lda #$0f", "$<C-a>", "lda #$10"},
		{"x", "qqA!<Esc>q2@q", "x!!!"},
	} {
		h := vimHarness(t, tc.src)
		h.vimType(tc.keys)
		if got := h.text(); got != tc.want {
			t.Errorf("%q + %q: %q, want %q", tc.src, tc.keys, got, tc.want)
		}
	}
}

func TestVimEvents(t *testing.T) {
	h := vimHarness(t, "abc")
	h.ed.Events()
	h.vimType(":w<CR>")
	var got []vim.Command
	for _, ev := range h.ed.Events() {
		if c, ok := ev.(VimCommandEvent); ok {
			got = append(got, c.Cmd)
		}
	}
	if len(got) != 1 || got[0].Name != "write" {
		t.Fatalf("events %+v", got)
	}
	// Ctrl+S still saves; Esc with nothing to cancel reaches the owner.
	h.press("S", key.ModCtrl)
	h.press(key.NameEscape, 0)
	var save, esc bool
	for _, ev := range h.ed.Events() {
		switch ev.(type) {
		case SaveEvent:
			save = true
		case EscapeEvent:
			esc = true
		}
	}
	if !save || !esc {
		t.Fatalf("save %v escape %v", save, esc)
	}
}

func TestVimModesAndCaret(t *testing.T) {
	h := vimHarness(t, "abc\ndef\nghi")
	m := h.ed.Vim()
	if m == nil || m.Mode() != vim.Normal {
		t.Fatal("not in normal mode")
	}
	for _, step := range []struct {
		keys  string
		mode  vim.Mode
		shape vim.Shape
	}{
		{"i", vim.Insert, vim.ShapeBar},
		{"<Esc>", vim.Normal, vim.ShapeBlock},
		{"R", vim.Replace, vim.ShapeUnderline},
		{"<Esc>v", vim.Visual, vim.ShapeBlock},
		{"V", vim.VisualLine, vim.ShapeBlock},
		{"<C-v>", vim.VisualBlock, vim.ShapeBlock},
		{"<Esc>d", vim.OpPending, vim.ShapeUnderline},
		{"<Esc>:", vim.CmdLine, vim.ShapeBar},
	} {
		h.vimType(step.keys)
		if m.Mode() != step.mode || m.Shape() != step.shape {
			t.Errorf("after %q: mode %d shape %d", step.keys, m.Mode(), m.Shape())
		}
		h.frame() // draws the caret of the mode
	}
	h.vimType("<Esc>")
	// Relative numbers.
	h.vimType(":set nonu rnu<CR>j")
	if n, ok := h.ed.vimLineNumber(0, 1); !ok || n != 1 {
		t.Errorf("relative number %d %v", n, ok)
	}
	if n, ok := h.ed.vimLineNumber(1, 1); !ok || n != 0 {
		t.Errorf("cursor line %d %v", n, ok)
	}
	h.vimType(":set nu<CR>")
	if n, _ := h.ed.vimLineNumber(1, 1); n != 2 {
		t.Errorf("cursor line with number %d", n)
	}
	h.frame()
}

func TestVimClipboardAndOff(t *testing.T) {
	h := vimHarness(t, "abc")
	h.vimType(`"+yiw`)
	if h.ed.vim.clip != nil {
		t.Fatal("the clipboard write was not sent")
	}
	// Turning the Vim mode off gives the keys back to the editor.
	h.ed.SetVim(nil)
	h.frame()
	h.typeText("x")
	if got := h.text(); got != "xabc" {
		t.Fatalf("text %q", got)
	}
}

func TestVimKeyOf(t *testing.T) {
	for _, tc := range []struct {
		ev   key.Event
		want vim.Key
		ok   bool
	}{
		{key.Event{Name: "R", Modifiers: key.ModCtrl}, vim.Key{R: 'r', Mod: vim.ModCtrl}, true},
		{key.Event{Name: "[", Modifiers: key.ModCtrl}, vim.Key{R: '[', Mod: vim.ModCtrl}, true},
		{key.Event{Name: key.NameEscape}, vim.Key{R: vim.KeyEsc}, true},
		{key.Event{Name: key.NameTab, Modifiers: key.ModShift}, vim.Key{R: vim.KeyTab, Mod: vim.ModShift}, true},
		{key.Event{Name: "F5"}, vim.Key{R: vim.KeyF1 + 4}, true},
		{key.Event{Name: "A"}, vim.Key{}, false},
		{key.Event{Name: "A", Modifiers: key.ModCtrl | key.ModAlt}, vim.Key{}, false}, // AltGr+a types ą
		{key.Event{Name: "A", Modifiers: key.ModAlt}, vim.Key{R: 'a', Mod: vim.ModAlt}, true},
		{key.Event{Name: key.NameSpace, Modifiers: key.ModCtrl}, vim.Key{R: ' ', Mod: vim.ModCtrl}, true},
	} {
		k, ok := vimKeyOf(tc.ev)
		if ok != tc.ok || k != tc.want {
			t.Errorf("%+v: %+v %v", tc.ev, k, ok)
		}
	}
}

// TestVimInputHint: the editor tells the platform it takes text only where
// letters type (macOS then repeats a held hjkl in normal mode instead of
// waiting for the accent popup).
func TestVimInputHint(t *testing.T) {
	hint := func(h *harness) key.InputHint {
		hn, _ := h.router.TextInputHint()
		return hn
	}
	if h := newHarness(t, "abc"); hint(h) != key.HintText {
		t.Errorf("without Vim: %v, want text", hint(h))
	}
	h := vimHarness(t, "abc\ndef")
	for _, step := range []struct {
		keys string
		want key.InputHint
	}{
		{"", key.HintAny},
		{"i", key.HintText},
		{"<Esc>", key.HintAny},
		{"v", key.HintAny},
		{"<Esc>d", key.HintAny},
		{"<Esc>R", key.HintText},
		{"<Esc>:", key.HintText},
		{"<Esc>", key.HintAny},
	} {
		h.vimType(step.keys)
		h.frame()
		if got := hint(h); got != step.want {
			t.Errorf("after %q: %v, want %v", step.keys, got, step.want)
		}
	}
}
