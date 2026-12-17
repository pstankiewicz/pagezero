package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/editor/vim"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
)

// vimWindow opens a.asm of a fresh folder in a window whose config folder
// has vim.toml; the home folder is empty, so no user file is read.
func vimWindow(t *testing.T, vimToml string) (*harness, string, *ide.UserConfig) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	root := t.TempDir()
	for name, body := range map[string]string{"a.asm": "\tlda #1\n\trts\n", "b.asm": "\tnop\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	if err := os.MkdirAll(cfg.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if vimToml != "" {
		if err := os.WriteFile(filepath.Join(cfg.Dir, "vim.toml"), []byte(vimToml), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := filepath.Join(root, "a.asm")
	h := newHarnessOpts(t, Options{Path: a, Config: cfg})
	h.waitFor("a.asm", func() bool { return h.s.doc != nil && h.s.doc.Path == a })
	return h, root, cfg
}

// ex types a command line and Enter.
func (h *harness) ex(cmd string) {
	h.t.Helper()
	h.typeText(cmd)
	h.press(key.NameReturn, 0)
}

func TestVimToggleIsAppliedAndSaved(t *testing.T) {
	h, _, cfg := vimWindow(t, "nope = 1\n")
	s := h.s
	if s.ed.Vim() != nil || s.vim.sh != nil {
		t.Fatal("the Vim mode is on (or its state made) by default")
	}
	s.runCommand(ide.CmdEditVim)
	h.frame()
	if s.ed.Vim() == nil {
		t.Fatal("the editor has no Vim mode")
	}
	if !strings.Contains(s.status, "vim.toml: problems: 1") || !strings.Contains(s.status, "nope") {
		t.Fatalf("the problem of vim.toml is not shown: %q", s.status)
	}
	s.flushSettings()
	if got, _, _ := settings.Load(cfg.SettingsPath()); !got.Editor.Vim {
		t.Fatal("editor.vim was not saved")
	}
	// A new view starts in the mode.
	s.splitFocused(true)
	h.frame()
	for _, g := range s.groups() {
		for _, tb := range g.tabs {
			if tb.ed.Vim() == nil {
				t.Fatal("a split view has no Vim mode")
			}
		}
	}
	// :set novim turns it off everywhere.
	h.ex(":set novim")
	if s.vim.on || s.ed.Vim() != nil {
		t.Fatal(":set novim did not turn the mode off")
	}
	s.flushSettings()
	if got, _, _ := settings.Load(cfg.SettingsPath()); got.Editor.Vim {
		t.Fatal("editor.vim = false was not saved")
	}
}

func TestVimSettingIsReadAtStart(t *testing.T) {
	deps, _ := fakeDeps(t, true)
	base := deps.LoadSettings
	deps.LoadSettings = func() (settings.Settings, error) {
		set, err := base()
		set.Editor.Vim = true
		return set, err
	}
	h := newHarness(t, "", deps)
	if h.s.ed.Vim() == nil {
		t.Fatal("editor.vim = true was ignored")
	}
}

func TestVimKeysAndExCommandsInTheWindow(t *testing.T) {
	h, root, _ := vimWindow(t, "")
	s := h.s
	s.setVim(true, false)
	h.frame()
	a := filepath.Join(root, "a.asm")

	h.typeText("x")
	if got := string(s.doc.Buf.Bytes()); got != "lda #1\n\trts\n" {
		t.Fatalf("x: %q", got)
	}
	h.typeText("u")
	h.press("R", key.ModCtrl) // Ctrl-R is Vim's redo, whoever binds it
	if got := string(s.doc.Buf.Bytes()); got != "lda #1\n\trts\n" {
		t.Fatalf("u, Ctrl-R: %q", got)
	}

	h.typeText("i")
	if got := s.vimModeText(s.ed.Vim()); got != "-- INSERT --" {
		t.Fatalf("mode %q", got)
	}
	h.press(key.NameEscape, 0)
	if got := s.vimModeText(s.ed.Vim()); got != "NORMAL" {
		t.Fatalf("mode after Esc %q", got)
	}

	h.ex(":w")
	if data, _ := os.ReadFile(a); string(data) != "lda #1\n\trts\n" {
		t.Fatalf(":w wrote %q", data)
	}

	h.ex(":xyz")
	if s.status != "E492: Not an editor command: xyz" {
		t.Fatalf("status %q", s.status)
	}

	h.ex(":ls")
	if !s.help.visible || !strings.Contains(s.help.md, "a.asm") {
		t.Fatalf(":ls: %v %q", s.help.visible, s.help.md)
	}

	h.ex(":e b.asm")
	if s.doc.Path != filepath.Join(root, "b.asm") {
		t.Fatalf(":e opened %q", s.doc.Path)
	}
	h.typeText("x")
	h.ex(":q")
	if !strings.HasPrefix(s.status, "E37") || s.doc.Path != filepath.Join(root, "b.asm") {
		t.Fatalf(":q on a change: %q, %q", s.status, s.doc.Path)
	}
	h.ex(":q!")
	h.frame()
	if s.doc.Path != a {
		t.Fatalf(":q! left %q", s.doc.Path)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "b.asm")); string(data) != "\tnop\n" {
		t.Fatalf(":q! wrote b.asm: %q", data)
	}

	h.ex(":w copy.asm")
	if data, _ := os.ReadFile(filepath.Join(root, "copy.asm")); string(data) != "lda #1\n\trts\n" || s.doc.Path != a {
		t.Fatalf(":w copy.asm: %q, document %q", data, s.doc.Path)
	}
	h.ex(":w copy.asm")
	if !strings.HasPrefix(s.status, "E13") {
		t.Fatalf("an existing file was replaced without !: %q", s.status)
	}
}

func TestVimMessagesAreTranslated(t *testing.T) {
	h, _, _ := vimWindow(t, "")
	for id := vim.MsgPatternNotFound; id <= vim.MsgClipboard; id++ {
		if got := h.s.vimMsgText(vim.Msg{ID: id, S: "x", N: 2, N2: 3}); got == "" || strings.HasPrefix(got, "vim_msg_") {
			t.Errorf("message %d: %q", id, got)
		}
	}
}

// On Windows and Linux Vim takes Ctrl+letter; Ctrl+Shift+letter runs the
// IDE command of Ctrl+letter unless the key has a binding of its own, and
// keymap.toml has the last word.
func TestVimCtrlShiftRunsTheIDECommand(t *testing.T) {
	old := vimShiftOS
	vimShiftOS = true
	defer func() { vimShiftOS = old }()
	h, root, _ := vimWindow(t, "")
	s := h.s
	s.setVim(true, false)
	h.frame()
	shift := key.ModCtrl | key.ModShift

	// Ctrl+Shift+A is Select All (Vim has Ctrl-A).
	h.press("A", shift)
	if lo, hi := s.ed.Selection(); lo != 0 || hi != s.doc.Buf.Len() {
		t.Fatalf("Ctrl+Shift+A selected %d..%d", lo, hi)
	}
	if got := string(s.doc.Buf.Bytes()); got != "\tlda #1\n\trts\n" {
		t.Fatalf("Vim's Ctrl-A ran: %q", got)
	}
	h.press(key.NameEscape, 0)

	// Ctrl+Shift+P keeps its own binding: the palette, not Go to File.
	h.press("P", shift)
	if !s.pal.open || s.pal.mode != palCommands {
		t.Fatalf("Ctrl+Shift+P: open %v, mode %v", s.pal.open, s.pal.mode)
	}
	s.closePalette()
	h.frame()
	h.frame()

	// Ctrl+Shift+E has no command either way: Vim gets Ctrl-E as before.
	h.press("E", shift)

	// Ctrl+Shift+W is Close Tab; keymap.toml can free it.
	km, _, err := ide.ParseKeymap([]byte("[keys]\n\"Mod+Shift+W\" = \"\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	s.keymap, s.filters = km, km.Filters()
	s.openPath(filepath.Join(root, "b.asm"))
	h.frame()
	h.press("W", shift)
	if s.doc.Path != filepath.Join(root, "b.asm") {
		t.Fatalf("a freed Ctrl+Shift+W closed the tab: %q", s.doc.Path)
	}
	s.keymap = ide.DefaultKeymap()
	s.filters = s.keymap.Filters()
	h.frame()
	h.press("W", shift)
	if s.doc.Path != filepath.Join(root, "a.asm") {
		t.Fatalf("Ctrl+Shift+W did not close the tab: %q", s.doc.Path)
	}
}
