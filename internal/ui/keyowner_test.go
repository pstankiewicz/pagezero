package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"pagezero/internal/ide"
)

// usePreset puts a keymap preset of the host OS in the window.
func usePreset(t *testing.T, h *harness, preset string) {
	t.Helper()
	km, ok := ide.PresetFor(preset, runtime.GOOS == "darwin")
	if !ok {
		t.Fatalf("no preset %q", preset)
	}
	h.s.keymap = km
	h.s.setFilters()
}

// recordCommands notes every command the dispatcher runs.
func recordCommands(h *harness) *[]ide.Command {
	var ran []ide.Command
	h.s.disp.Observe = func(c ide.Command) { ran = append(ran, c) }
	return &ran
}

// U57-B1: F3, Cmd/Ctrl+F and Cmd/Ctrl+G reach the focused hex view through
// the real router in every preset: F3 finds the next hit, the shortcut F asks
// for bytes, the shortcut G for an address, and no window command runs.
func TestHexViewKeepsItsFindAndGoToKeys(t *testing.T) {
	for _, preset := range []string{ide.PresetVSCode, ide.PresetJetBrains} {
		t.Run(preset, func(t *testing.T) {
			h, dir := binRig(t)
			usePreset(t, h, preset)
			p := filepath.Join(dir, "data.bin")
			data := make([]byte, 64)
			data[10], data[11], data[40], data[41] = 0xA9, 0x00, 0xA9, 0x00
			must(t, os.WriteFile(p, data, 0o644))
			bt := openHexTab(t, h, p)
			for range 4 {
				h.frame()
			}
			if !h.router.Source().Focused(&bt.tag) {
				t.Fatal("the hex view did not get the keyboard")
			}
			ran := recordCommands(h)
			bt.pat, bt.cur = []byte{0xA9, 0x00}, 0
			h.press(key.NameF3, 0)
			if bt.cur != 10 {
				t.Fatalf("F3: cursor %d, want 10", bt.cur)
			}
			h.press(key.NameF3, 0)
			if bt.cur != 40 {
				t.Fatalf("second F3: cursor %d, want 40", bt.cur)
			}
			for _, c := range []struct {
				name  key.Name
				label string
			}{{"F", "hex_find"}, {"G", "hex_goto"}} {
				h.press(c.name, key.ModShortcut)
				if a := h.s.gfx.ask; a == nil || a.label != h.s.tr.T(c.label) {
					t.Fatalf("shortcut %s: the %s strip did not open (%+v)", c.name, c.label, a)
				}
				h.s.closeAsk()
				h.s.binReq = true
				for range 3 {
					h.frame()
				}
			}
			if len(*ran) != 0 {
				t.Fatalf("window commands ran with the hex view focused: %v", *ran)
			}
		})
	}
}

// windowDialogs are the dialogs over the whole window, each with how to open
// it and whether it is open.
func windowDialogs(s *state) []struct {
	name string
	open func()
	is   func() bool
} {
	return []struct {
		name string
		open func()
		is   func() bool
	}{
		{"question", func() {
			s.showModal("Question", "Sure?", modalBtn{label: "OK", def: true}, modalBtn{label: "Cancel", cancel: true})
		}, func() bool { return s.modal != nil }},
		{"settings", s.openSettings, func() bool { return s.setd.open }},
		{"new project", s.openNewProject, func() bool { return s.np.open }},
		{"examples", s.openExamples, func() bool { return s.exw.open }},
		{"routines", s.openRoutines, func() bool { return s.rw.open }},
		{"tools", func() { s.openTools("") }, func() bool { return s.xt.open }},
		{"tool dialog", func() { s.openTool("calc") }, func() bool { return s.td != nil }},
		{"palette", func() { s.openPalette(palCommands) }, func() bool { return s.pal.open }},
	}
}

// U57-B2, U58-R2: behind every dialog over the window the window's keys run
// no command (Debug, Toggle Breakpoint, Close, New File, Build), and Escape
// still closes the dialog.
func TestDialogsKeepTheWindowKeys(t *testing.T) {
	h := ringHarness(t)
	s := h.s
	ran := recordCommands(h)
	var keys []ide.Binding
	for _, c := range []ide.Command{ide.CmdDebug, ide.CmdToggleBreakpoint, ide.CmdFileClose, ide.CmdFileNew, ide.CmdBuild} {
		var b *ide.Binding
		for _, k := range s.keymap.Keys(c) {
			if !k.Local {
				b = &k
				break
			}
		}
		if b == nil {
			t.Fatalf("%s has no window key", c)
		}
		keys = append(keys, *b)
	}
	// Without a dialog the keys run their commands (else the test proves
	// nothing): F5 is enough to show it, the others would change the window.
	s.focus = true
	h.frame()
	h.press(keys[0].Name, keys[0].Modifiers)
	if len(*ran) != 1 || (*ran)[0] != ide.CmdDebug {
		t.Fatalf("with no dialog the Debug key ran %v", *ran)
	}
	s.disp.Observe = nil
	for _, d := range windowDialogs(s) {
		t.Run(d.name, func(t *testing.T) {
			d.open()
			for range 3 {
				h.frame()
			}
			if !d.is() {
				t.Fatal("did not open")
			}
			ran := recordCommands(h)
			tabs := len(s.fgroup().tabs)
			for _, b := range keys {
				h.press(b.Name, b.Modifiers)
				if !d.is() {
					t.Fatalf("%s closed the dialog", s.keymap.Format(b.Name, b.Modifiers))
				}
			}
			if len(*ran) != 0 || len(s.fgroup().tabs) != tabs {
				t.Fatalf("window commands ran behind the dialog: %v (tabs %d, were %d)", *ran, len(s.fgroup().tabs), tabs)
			}
			s.disp.Observe = nil
			h.press(key.NameEscape, 0)
			for range 2 {
				h.frame()
			}
			if d.is() {
				t.Fatal("Escape did not close the dialog")
			}
		})
	}
}

// U58-B1: a tap of Alt (Windows, Linux) focuses the menu bar, but not while a
// dialog or the palette is open, nor while the C64 screen has the keyboard
// (Alt is the C= key there).
func TestAltTapLeavesDialogsAndTheC64Alone(t *testing.T) {
	old := altTapsMenu
	altTapsMenu = true
	t.Cleanup(func() { altTapsMenu = old })
	h := ringHarness(t)
	s := h.s
	tap := func() {
		h.router.Queue(key.Event{Name: key.NameAlt, State: key.Press})
		h.frame()
		h.router.Queue(key.Event{Name: key.NameAlt, State: key.Release})
		h.frame()
		h.frame()
	}
	s.focus = true
	h.frame()
	tap()
	if s.menu.hot != 0 {
		t.Fatalf("with no dialog Alt did not focus the menu bar (hot %d)", s.menu.hot)
	}
	s.closeMenus()
	h.frame()
	for _, d := range windowDialogs(s) {
		t.Run(d.name, func(t *testing.T) {
			d.open()
			for range 3 {
				h.frame()
			}
			tap()
			if s.menu.hot >= 0 || s.menu.pop != nil {
				t.Fatalf("Alt focused the menu bar behind the dialog (hot %d)", s.menu.hot)
			}
			if !d.is() {
				t.Fatal("the dialog closed")
			}
			h.press(key.NameEscape, 0)
			h.frame()
			if d.is() {
				t.Fatal("Escape did not close the dialog: the keyboard left it")
			}
		})
	}
	t.Run("C64 screen", func(t *testing.T) {
		u := &s.emu
		u.visible = true
		u.pane.focusReq = true
		s.focus = false
		for range 4 {
			h.frame()
		}
		if !h.router.Source().Focused(&u.tag) {
			t.Fatal("the screen did not get the keyboard")
		}
		if s.menu.hot >= 0 || s.menu.pop != nil {
			t.Fatal("a menu is open before the tap")
		}
		tap()
		if s.menu.hot >= 0 {
			t.Fatal("Alt focused the menu bar from the C64 screen")
		}
		if !h.router.Source().Focused(&u.tag) {
			t.Fatal("the screen lost the keyboard")
		}
	})
}

// chordMatches is the router's rule (keyFilterMatch in gio's io/input) for a
// key filter and a press of name with mods.
func chordMatches(f key.Filter, name key.Name, mods key.Modifiers) bool {
	return (f.Name == "" || f.Name == name) && mods&f.Required == f.Required && mods&^(f.Required|f.Optional) == 0
}

// keyWidget is a focusable widget with the keys it reads, its owner and the
// keys it reads but leaves to the window by design.
type keyWidget struct {
	name    string
	filters []event.Filter
	owner   keyOwner
	passOn  func(key.Name, key.Modifiers) bool
}

// hexPassOn: the hex view reads the hex digits with the shortcut key too
// but acts only on Cmd/Ctrl+E and F; Cmd+1, Cmd+A and the like stay the
// window's.
func hexPassOn(name key.Name, mods key.Modifiers) bool {
	return mods == key.ModShortcut && len(name) == 1 && strings.Contains("0123456789ABCD", string(name))
}

// U57-R1: for every focusable widget and every key the window binds in every
// preset, a key the widget reads is either owned by it (the window leaves it
// out while the widget has the keyboard) or passed on to the window by
// design. This is the class of F12 and F1 to F8 on the C64 screen, F3 in the
// hex view and F2 in the file tree under the JetBrains keymap.
func TestFocusedWidgetsOwnTheKeysTheyRead(t *testing.T) {
	h, dir := binRig(t)
	s := h.s
	cs := filepath.Join(dir, "font.64c")
	writeCharset(t, cs)
	gt := openGfxTab(t, h, cs)
	widgets := []keyWidget{
		{name: "C64 screen", filters: s.emuFilters(), owner: emuKeyOwner{}, passOn: func(n key.Name, m key.Modifiers) bool {
			return n == key.NameTab && m&key.ModCtrl != 0 // Ctrl+Tab switches tabs on a Mac (Ctrl is C= there)
		}},
		{name: "hex view", filters: binKeyFilters(&binTab{}), owner: &binTab{}, passOn: hexPassOn},
		{name: "disk directory", filters: diskKeyFilters(&diskTab{}), owner: &diskTab{}},
		{name: "file tree", filters: (&projectTree{}).keyFilters(), owner: &projectTree{}},
		{name: "bookmarks", filters: (&bookmarksPanel{}).filters(), owner: &bookmarksPanel{}},
		{name: "graphics editor", filters: gt.ed.KeyFilters(), owner: gfxKeyOwner{gt.ed}},
		{name: "settings search", filters: settingsSearchFilters(&s.setd.search), owner: settingsSearchKeys{}},
		{name: "new project filter", filters: settingsSearchFilters(&s.np.flt), owner: settingsSearchKeys{}},
	}
	for tab := dockTab(0); tab < numTabs; tab++ {
		d := &debugUI{tab: tab, hjkl: true}
		widgets = append(widgets, keyWidget{name: "dock tab " + string(rune('A'+tab)), filters: d.keyFilters(), owner: d})
	}
	for _, preset := range []string{ide.PresetVSCode, ide.PresetJetBrains} {
		usePreset(t, h, preset)
		for _, w := range widgets {
			own := &notEditorKeys{own: w.owner, s: s}
			for _, wf := range s.filters {
				kf := wf.(key.Filter)
				for _, f := range w.filters {
					ff, ok := f.(key.Filter)
					if !ok || ff.Focus == nil || !chordMatches(ff, kf.Name, kf.Required) {
						continue
					}
					if own.ownsKey(kf.Name, kf.Required) || w.passOn != nil && w.passOn(kf.Name, kf.Required) {
						continue
					}
					c, _ := s.keymap.Match(key.Event{Name: kf.Name, Modifiers: kf.Required, State: key.Press})
					t.Errorf("%s, %s: the %s reads %s but the window's %s takes it", preset, runtime.GOOS, w.name, s.keymap.Format(kf.Name, kf.Required), c)
				}
			}
		}
	}
}

// The owners are found for the real focus: with the file tree, the hex view
// or the C64 screen holding the keyboard, the window's filters keep none of
// the keys the widget owns. Under JetBrains F2 in the tree renames the file
// through the real router and Next Problem does not run.
func TestFocusedOwnerFollowsTheKeyboard(t *testing.T) {
	h, dir := binRig(t)
	s := h.s
	usePreset(t, h, ide.PresetJetBrains)
	gtx := layout.Context{Source: h.router.Source()}
	left := func(what string, name key.Name, mods key.Modifiers) {
		t.Helper()
		o := s.focusedKeyOwner(gtx)
		if o == nil {
			t.Fatalf("%s: no owner", what)
		}
		for _, f := range s.withoutOwnedKeys(s.filters, o) {
			if kf := f.(key.Filter); chordMatches(kf, name, mods) {
				t.Fatalf("%s: the window still reads %s", what, s.keymap.Format(name, mods))
			}
		}
	}
	// The tree: F2 renames, Next Problem does not run.
	s.exp.focusReq = true
	h.frame()
	h.frame()
	if !gtx.Source.Focused(&s.exp.tag) {
		t.Fatal("the tree did not get the keyboard")
	}
	left("tree", key.NameF2, 0)
	ran := recordCommands(h)
	for _, r := range s.exp.rows {
		if r.n != s.exp.root && !r.n.dir {
			s.exp.sel = r.n
			break
		}
	}
	if s.exp.sel == nil {
		t.Fatal("no file row in the tree")
	}
	h.press(key.NameF2, 0)
	if len(*ran) != 0 {
		t.Fatalf("F2 in the tree ran %v", *ran)
	}
	if s.exp.edit == nil {
		t.Fatal("F2 in the tree did not start renaming the file")
	}
	s.exp.edit = nil
	s.disp.Observe = nil
	// The hex view.
	p := filepath.Join(dir, "data.bin")
	must(t, os.WriteFile(p, make([]byte, 32), 0o644))
	bt := openHexTab(t, h, p)
	for range 4 {
		h.frame()
	}
	if !gtx.Source.Focused(&bt.tag) {
		t.Fatal("the hex view did not get the keyboard")
	}
	left("hex", key.NameF3, 0)
	left("hex", "F", key.ModShortcut)
	// The C64 screen.
	u := &s.emu
	u.visible, u.pane.focusReq = true, true
	for range 4 {
		h.frame()
	}
	if !gtx.Source.Focused(&u.tag) {
		t.Fatal("the screen did not get the keyboard")
	}
	left("C64", key.NameF5, 0)
	left("C64", key.NameF12, 0)
}

// settingsSearchFilters lists the keys a single-line widget.Editor reads
// (the ones in gioui.org/widget/editor.go), as filters of the editor.
func settingsSearchFilters(e *widget.Editor) []event.Filter {
	var fs []event.Filter
	for _, n := range []key.Name{key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow} {
		fs = append(fs, key.Filter{Focus: e, Name: n, Optional: key.ModShortcutAlt | key.ModShift | key.ModCtrl})
	}
	for _, n := range []key.Name{key.NameHome, key.NameEnd} {
		fs = append(fs, key.Filter{Focus: e, Name: n, Optional: key.ModShortcut | key.ModShift})
	}
	for _, n := range []key.Name{key.NameDeleteBackward, key.NameDeleteForward} {
		fs = append(fs, key.Filter{Focus: e, Name: n, Optional: key.ModShortcutAlt | key.ModShift})
	}
	fs = append(fs, key.Filter{Focus: e, Name: key.NamePageUp, Optional: key.ModShift}, key.Filter{Focus: e, Name: key.NamePageDown, Optional: key.ModShift})
	for _, n := range []key.Name{"C", "V", "X", "A"} {
		fs = append(fs, key.Filter{Focus: e, Name: n, Required: key.ModShortcut})
	}
	fs = append(fs, key.Filter{Focus: e, Name: "Z", Required: key.ModShortcut, Optional: key.ModShift})
	return fs
}
