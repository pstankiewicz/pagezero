package ui

import (
	"runtime"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

// menuCommands lists the commands of every menu and submenu of the bar.
func menuCommands(s *state) []ide.Command {
	var out []ide.Command
	var walk func(items []menuItem)
	walk = func(items []menuItem) {
		for _, it := range items {
			if it.cmd != "" {
				out = append(out, it.cmd)
			}
			if it.sub != nil {
				walk(it.sub())
			}
		}
	}
	for _, top := range s.menu.tops {
		walk(top.items())
	}
	return out
}

// TestEveryMenuShortcutRunsItsCommand presses the key every menu shows next
// to a command, with the keymap of each preset for macOS and for Windows and
// Linux, and checks that the key runs that command. The Vim mode is tried
// with the presets of the OS the test runs on: its key handling follows
// the OS (Gio's shortcut key), so it cannot be played for the other one.
//
// The editor's own keys (Local: save, undo, clipboard, carets, folding) are
// handled by the focused editor; this test checks only that their label is
// their key. In the Vim mode on Windows and Linux, Vim takes Ctrl+letter
// (documented in the manual, "Keys Vim takes from the IDE"); there the key
// checked is Ctrl+Shift+letter, which gives the command back, or Alt+letter
// (Alt+Shift+letter when Alt+letter has a command of its own) for the
// commands whose Ctrl+Shift+letter is another command (VimShadowed).
func TestEveryMenuShortcutRunsItsCommand(t *testing.T) {
	hostMac := runtime.GOOS == "darwin"
	for _, preset := range []string{ide.PresetVSCode, ide.PresetJetBrains} {
		for _, mac := range []bool{true, false} {
			for _, vimOn := range []bool{false, true} {
				if vimOn && mac && !hostMac {
					continue // the Mac keys need the Mac's Command key
				}
				name := preset + map[bool]string{true: "/macos", false: "/windows-linux"}[mac] + map[bool]string{true: "/vim", false: ""}[vimOn]
				t.Run(name, func(t *testing.T) { checkMenuKeys(t, preset, mac, vimOn) })
			}
		}
	}
}

func checkMenuKeys(t *testing.T, preset string, mac, vimOn bool) {
	if vimOn && !mac {
		// Play Windows and Linux whatever the host is.
		oldOS, oldMod := vimShiftOS, vimShortcutMod
		vimShiftOS, vimShortcutMod = true, key.ModCtrl
		defer func() { vimShiftOS, vimShortcutMod = oldOS, oldMod }()
	}
	h, _, _ := vimWindow(t, "")
	s := h.s
	if vimOn {
		s.runCommand(ide.CmdEditVim)
		h.frame()
		if s.ed.Vim() == nil {
			t.Fatal("the Vim mode did not start")
		}
	}
	km, ok := ide.PresetFor(preset, mac)
	if !ok {
		t.Fatal("no preset")
	}
	s.keymap, s.filters = km, km.Filters()
	// Every command only records that it ran, so a key changes nothing.
	var ran []ide.Command
	s.disp = ide.Dispatcher{}
	for _, c := range ide.AllCommands {
		s.disp.On(c, func() { ran = append(ran, c) })
	}
	h.frame()
	h.frame()
	if vimOn && !h.router.Source().Focused(s.ed) {
		t.Fatal("the editor does not have the keyboard")
	}
	checked := 0
	for _, c := range menuCommands(s) {
		label := km.Shortcut(c)
		if vimOn && !mac {
			label = s.shortcut(c) // the key that works in the Vim mode
		}
		keys := km.Keys(c)
		if len(keys) == 0 {
			if label != "" && km.Shortcut(c) != label {
				t.Errorf("%s: the Vim mode changes a chord hint", c)
			}
			continue // no key, or a Ctrl+K chord, which the editor handles
		}
		b := keys[0]
		shadowed := vimOn && !mac && len(b.Name) == 1 && b.Name[0] >= 'A' && b.Name[0] <= 'Z' && vimShadows(km, b)
		if vimOn && !mac && label == "" {
			// Ctrl+punctuation, which Vim takes: the menu shows no key. Every
			// Ctrl+letter has one (Ctrl+Shift, or Alt for VimShadowed).
			if len(b.Name) == 1 && b.Name[0] >= 'A' && b.Name[0] <= 'Z' {
				t.Errorf("%s: no key in the Vim mode", c)
			}
			continue
		}
		// A shadowed command is on Alt+letter, or Alt+Shift+letter when
		// Alt+letter is another command's (Undo: Alt+Z is Word Wrap).
		altMods := key.ModAlt
		if _, ok := km.VimAlt(b.Name, altMods); !ok {
			altMods |= key.ModShift
		}
		want := ide.FormatKey(b.Name, b.Modifiers, mac)
		if shadowed {
			want = ide.FormatKey(b.Name, altMods, mac)
		} else if vimOn && !mac && b.Modifiers == key.ModCtrl && vimCtrlKey(b.Name) {
			want = ide.FormatKey(b.Name, key.ModCtrl|key.ModShift, mac)
		}
		if label != want {
			t.Errorf("%s: the menu shows %q, its key is %q", c, label, want)
		}
		if b.Local && !shadowed {
			continue
		}
		mods := b.Modifiers
		if shadowed {
			mods = altMods
		} else if vimOn && !mac && mods == key.ModCtrl && vimCtrlKey(b.Name) {
			mods |= key.ModShift
		}
		ran = ran[:0]
		h.router.Queue(key.Event{Name: b.Name, Modifiers: mods, State: key.Press})
		h.frame()
		h.router.Queue(key.Event{Name: b.Name, Modifiers: mods, State: key.Release})
		h.frame()
		if len(ran) != 1 || ran[0] != c {
			t.Errorf("%s (%s) ran %v", label, c, ran)
		}
		checked++
	}
	if checked < 20 {
		t.Fatalf("only %d keys checked", checked)
	}
}

// On a Mac, Option with a key types a character and can be a shortcut too
// (Alt+Shift+F is Format; macOS also types "Ï"). The text arrives before the
// key. When the key runs a command, the text must not reach the editor; an
// Option key that runs nothing still types.
func TestOptionShortcutTypesNothing(t *testing.T) {
	old := optionTypesOS
	optionTypesOS = true
	defer func() { optionTypesOS = old }()
	h, _, _ := vimWindow(t, "")
	s := h.s
	km, _ := ide.PresetFor(ide.PresetVSCode, true)
	s.keymap, s.filters = km, km.Filters()
	var ran []ide.Command
	s.disp = ide.Dispatcher{}
	for _, c := range ide.AllCommands {
		s.disp.On(c, func() { ran = append(ran, c) })
	}
	h.frame()
	before := string(s.ed.Buf.Bytes())
	h.router.Queue(key.EditEvent{Text: "Ï"})
	h.router.Queue(key.Event{Name: "F", Modifiers: key.ModAlt | key.ModShift, State: key.Press})
	h.frame()
	h.frame()
	if len(ran) != 1 || ran[0] != ide.CmdEditFormat {
		t.Fatalf("Option+Shift+F ran %v", ran)
	}
	if got := string(s.ed.Buf.Bytes()); got != before {
		t.Fatalf("the shortcut typed into the editor: %q", got)
	}
	// Option+A is no shortcut: its character is typed.
	h.router.Queue(key.EditEvent{Text: "ą"})
	h.router.Queue(key.Event{Name: "A", Modifiers: key.ModAlt, State: key.Press})
	h.frame()
	h.frame()
	if got := string(s.ed.Buf.Bytes()); !strings.Contains(got, "ą") {
		t.Fatalf("Option+A did not type: %q", got)
	}
}

// vimShadows reports whether b is one of the Ctrl+letter bindings the Vim
// mode cannot give back.
func vimShadows(km *ide.Keymap, b ide.Binding) bool {
	for _, sb := range km.VimShadowed() {
		if sb.Name == b.Name && sb.Command == b.Command {
			return true
		}
	}
	return false
}

// In a text field outside the code editors (the find field, the Git commit
// message, the scratchpad) Option with a key types its character and runs no
// command, as in a native Mac field (R64B-B5).
func TestOptionChordTypesInTextFields(t *testing.T) {
	old := optionTypesOS
	optionTypesOS = true
	defer func() { optionTypesOS = old }()
	h, _, _ := vimWindow(t, "")
	s := h.s
	km, _ := ide.PresetFor(ide.PresetVSCode, true)
	s.keymap, s.filters = km, km.Filters()
	var ran []ide.Command
	s.disp = ide.Dispatcher{}
	for _, c := range ide.AllCommands {
		s.disp.On(c, func() { ran = append(ran, c) })
	}
	s.setFilters()
	h.frame()
	s.openFind(false, false)
	h.frame()
	h.frame()
	if !h.focused(&s.fb.find) {
		t.Fatal("the find field has no keyboard")
	}
	h.router.Queue(key.EditEvent{Text: "Ï"})
	h.router.Queue(key.Event{Name: "F", Modifiers: key.ModAlt | key.ModShift, State: key.Press})
	h.frame()
	h.frame()
	if len(ran) != 0 {
		t.Fatalf("Option+Shift+F in the find field ran %v", ran)
	}
	if got := s.fb.find.Text(); got != "Ï" {
		t.Fatalf("the find field holds %q, want Ï", got)
	}
	// Cmd chords still run in the field. The Mac keymap binds Cmd, which is
	// not key.ModShortcut on Linux and Windows.
	h.router.Queue(key.Event{Name: "F", Modifiers: key.ModCommand, State: key.Press})
	h.frame()
	h.frame()
	if len(ran) == 0 {
		t.Fatal("a Cmd chord no longer runs in the find field")
	}
}

// The Git commit message is a text field too (R64B-B5).
func TestOptionChordTypesInCommitMessage(t *testing.T) {
	old := optionTypesOS
	optionTypesOS = true
	defer func() { optionTypesOS = old }()
	gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	h.showGit(cfg, root)
	s := h.s
	km, _ := ide.PresetFor(ide.PresetVSCode, true)
	s.keymap = km
	s.setFilters()
	var ran []ide.Command
	s.disp = ide.Dispatcher{}
	for _, c := range ide.AllCommands {
		s.disp.On(c, func() { ran = append(ran, c) })
	}
	h.frame()
	h.frame()
	h.press(key.NameTab, 0)
	if !h.focused(&s.gp.msg) {
		t.Fatal("the message box has no keyboard")
	}
	h.router.Queue(key.EditEvent{Text: "Ï"})
	h.router.Queue(key.Event{Name: "F", Modifiers: key.ModAlt | key.ModShift, State: key.Press})
	h.frame()
	h.frame()
	if len(ran) != 0 || s.gp.msg.Text() != "Ï" {
		t.Fatalf("ran %v, message %q", ran, s.gp.msg.Text())
	}
}
