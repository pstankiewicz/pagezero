package ui

import (
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"

	"pagezero/internal/ide"
	"pagezero/internal/ui/gfxed"
)

// keyOwner is a widget that reads, while it has the keyboard, a key the
// keymap also binds to a window command (F3 in the hex view, F2 in the file
// tree, F1 to F8 on the C64 screen). Key events go to the first handler whose
// filter matches, and the window reads its keys before the panes are laid
// out, so the window would take such a key from the widget. handleKeys asks
// the owner of the focused widget and leaves the keys it owns out of the
// window's filters.
//
// A widget that reads a key the window binds declares it here; the test in
// keyowner_test.go presses every window key of every preset on every
// focusable widget and fails when a widget reads one it does not own.
type keyOwner interface {
	ownsKey(name key.Name, mods key.Modifiers) bool
}

// focusedKeyOwner returns the owner of the keys for whoever has the keyboard,
// or nil when the window keeps every key (a code editor has the keyboard).
//
// Some commands act only on the caret of a code editor (editorOnlyCmds): their
// keys are the window's only while a code editor has the keyboard. Anywhere
// else the same key is the focused widget's (F2 renames the file in the tree,
// the item in a list), or nothing.
func (s *state) focusedKeyOwner(gtx layout.Context) keyOwner {
	src := gtx.Source
	t := s.fgroup().cur()
	if t != nil && t.od != nil && t.ed != nil && src.Focused(t.ed) {
		return nil
	}
	var own keyOwner
	switch {
	case s.setd.open && src.Focused(&s.setd.search):
		own = settingsSearchKeys{}
	case s.np.open && src.Focused(&s.np.flt):
		own = settingsSearchKeys{}
	case s.emuHasKeys(gtx):
		own = emuKeyOwner{}
	case t != nil && t.gt != nil && src.Focused(t.view()):
		own = gfxKeyOwner{t.view()}
	case t != nil && t.bt != nil && src.Focused(&t.bt.tag):
		own = t.bt
	case t != nil && t.dt != nil && src.Focused(&t.dt.keyTag):
		own = t.dt
	case src.Focused(&s.exp.tag):
		own = &s.exp
	case s.dbg != nil && src.Focused(&s.dbg.tag):
		own = s.dbg
	case src.Focused(&s.bm):
		own = &s.bm
	}
	if optionTypesOS && s.textFieldFocused(src) {
		own = optionTextKeys{inner: own}
	}
	s.keyOwn = notEditorKeys{own: own, s: s}
	return &s.keyOwn
}

// textFieldFocused reports whether a text field outside the code editors has
// the keyboard: the find fields, the Git commit message, the palette, the
// scratchpad, the name typed in the tree, the ask strip, the debug prompt and
// address field, the flow filter and the preview's iteration count. The
// fields of dialogs are not listed: no command runs from a window key while
// a dialog is open.
func (s *state) textFieldFocused(src input.Source) bool {
	if src.Focused(&s.gp.msg) || src.Focused(&s.fb.find) || src.Focused(&s.fb.rep) || src.Focused(&s.fb.glob) ||
		src.Focused(&s.pal.ed) || src.Focused(&s.pad.ed) || src.Focused(&s.flow.filter) || src.Focused(&s.prev.iter) {
		return true
	}
	if e := s.exp.edit; e != nil && src.Focused(&e.ed) {
		return true
	}
	if a := s.gfx.ask; a != nil && src.Focused(&a.ed) {
		return true
	}
	return s.dbg != nil && (src.Focused(&s.dbg.addr.ed) || src.Focused(&s.dbg.prompt.ed))
}

// optionTextKeys is a text field on macOS: Option with a key types the
// character the layout gives (Option+Shift+F is "Ï"), so the field owns every
// Option chord without Cmd or Ctrl and no window command runs from it. The
// field's own keys (inner) stay owned too.
type optionTextKeys struct{ inner keyOwner }

func (o optionTextKeys) ownsKey(name key.Name, mods key.Modifiers) bool {
	if mods.Contain(key.ModAlt) && !mods.Contain(key.ModCommand) && !mods.Contain(key.ModCtrl) {
		return true
	}
	return o.inner != nil && o.inner.ownsKey(name, mods)
}

// editorOnlyCmds act on the caret of a code editor; their keys are left to
// any other widget that has the keyboard.
var editorOnlyCmds = []ide.Command{ide.CmdEditRename}

// notEditorKeys owns, while something other than a code editor has the
// keyboard, the keys of that widget and those of the editor-only commands.
type notEditorKeys struct {
	own keyOwner
	s   *state
}

func (o *notEditorKeys) ownsKey(name key.Name, mods key.Modifiers) bool {
	if o.own != nil && o.own.ownsKey(name, mods) {
		return true
	}
	for _, b := range o.s.editorOnlyKeys {
		if b.Name == name && b.Modifiers == mods {
			return true
		}
	}
	return false
}

// withoutOwnedKeys drops from the window's filters the keys o owns. The
// result reuses a buffer of the state; it lives for one frame.
func (s *state) withoutOwnedKeys(fs []event.Filter, o keyOwner) []event.Filter {
	out := s.keyFsBuf[:0]
	for _, f := range fs {
		if kf, ok := f.(key.Filter); ok && o.ownsKey(kf.Name, kf.Required) {
			continue
		}
		out = append(out, f)
	}
	s.keyFsBuf = out
	return out[:len(out):len(out)]
}

// The owners. Each lists the keys its widget reads that a keymap preset also
// binds to a window command, and nothing else: a key a widget only passes on
// (Cmd+1 in the hex view) stays the window's.

// emuKeyOwner is the C64 screen: the keys of the C64 matrix (F1 to F8 too),
// RESTORE and the key that gives the keyboard back (see emuTakes).
type emuKeyOwner struct{}

func (emuKeyOwner) ownsKey(name key.Name, mods key.Modifiers) bool {
	return emuTakes(key.Filter{Name: name, Required: mods})
}

// gfxKeyOwner is a graphics editor: F8 and Shift+F8 step through the marked
// cells.
type gfxKeyOwner struct{ e *gfxed.Editor }

func (o gfxKeyOwner) ownsKey(name key.Name, mods key.Modifiers) bool {
	return o.e.OwnsKey(name, mods)
}

// ownsKey of the hex view: F2 (the picture mode), F3 (find next), and with
// the shortcut key F (find bytes), G (go to an address), S, Z, Y and E.
func (t *binTab) ownsKey(name key.Name, mods key.Modifiers) bool {
	switch mods {
	case 0:
		return name == key.NameF2 || name == key.NameF3
	case key.ModShortcut:
		switch name {
		case "F", "G", "S", "Z", "Y", "E":
			return true
		}
	}
	return false
}

// ownsKey of a disk image's directory: F2 renames the entry.
func (t *diskTab) ownsKey(name key.Name, mods key.Modifiers) bool {
	return name == key.NameF2 && mods == 0
}

// ownsKey of the file tree: F2 renames the file.
func (e *projectTree) ownsKey(name key.Name, mods key.Modifiers) bool {
	return name == key.NameF2 && mods == 0
}

// ownsKey of the debug dock: F2 and Shift+F2 name and note a snapshot in
// the Snapshots tab.
func (d *debugUI) ownsKey(name key.Name, mods key.Modifiers) bool {
	return d.tab == tabSnapshots && name == key.NameF2 && mods&^key.ModShift == 0
}

// ownsKey of the Bookmarks panel: F2 renames the bookmark.
func (p *bookmarksPanel) ownsKey(name key.Name, mods key.Modifiers) bool {
	return name == key.NameF2 && mods == 0
}

// settingsSearchKeys is the search field of the Settings dialog: the caret
// and editing keys of any text field (arrows, Home, End, page keys, Delete,
// Backspace with their modifiers) and the shortcut key with A, C, V, X and Z
// (Shift for redo).
type settingsSearchKeys struct{}

func (settingsSearchKeys) ownsKey(name key.Name, mods key.Modifiers) bool {
	switch name {
	case key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow,
		key.NameHome, key.NameEnd, key.NamePageUp, key.NamePageDown,
		key.NameDeleteBackward, key.NameDeleteForward:
		return mods&^(key.ModShift|key.ModAlt|key.ModCtrl|key.ModCommand|key.ModSuper) == 0
	case "A", "C", "V", "X", "Z":
		return mods&key.ModShortcut != 0 && mods&^(key.ModShortcut|key.ModShift) == 0
	}
	return false
}
