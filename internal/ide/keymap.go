package ide

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime"
	"sort"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"github.com/BurntSushi/toml"
)

// Binding ties a key to a command.
type Binding struct {
	Command   Command
	Name      key.Name
	Modifiers key.Modifiers
	// Local marks a binding the focused editor handles itself (undo, copy,
	// save). It is shown in menus but gets no global key filter, so the
	// editor still sees the key.
	Local bool
}

// Names of the built-in keymaps.
const (
	PresetVSCode    = "vscode"
	PresetJetBrains = "jetbrains"
)

// Ctrl and Cmd are the platform's shortcut key (Ctrl on Windows and Linux,
// Cmd on macOS); Ctrl+F5 and Ctrl+F10 are the real Ctrl key everywhere,
// because Cmd+F5 belongs to the macOS accessibility shortcuts.
const (
	mod   = key.ModShortcut
	shift = key.ModShift
	ctrl  = key.ModCtrl
	alt   = key.ModAlt
)

// The default preset is VS Code's. Ctrl+Alt is never used: on Windows it is
// AltGr, which types letters such as "ó" and "ł" in Polish.
//
// The graphics editors take F4 (edit the data at the caret) and Shift+F4
// (import a picture). The old Ctrl+Shift+O, E, W and I collided with VS Code
// (symbols in file, explorer, close window, developer tools); opening a
// graphics file is now File > Open, and the tab commands use Ctrl+W and
// Ctrl+Tab. Commands without a key are in the menus and the palette.
var vscodeBindings = []Binding{
	{CmdBuild, "B", mod | shift, false},
	{CmdToggleProblems, "M", mod | shift, false},
	gitToggleKey(),
	{CmdRun, key.NameF5, ctrl, false},
	{CmdStop, key.NameF5, shift, false},
	{CmdDebug, key.NameF5, 0, false},
	{CmdPause, key.NameF6, 0, false},
	{CmdToggleBreakpoint, key.NameF9, 0, false},
	{CmdStepOver, key.NameF10, 0, false},
	{CmdRunToCursor, key.NameF10, ctrl, false},
	{CmdStepInto, key.NameF11, 0, false},
	{CmdStepOut, key.NameF11, shift, false},
	{CmdStepFrame, key.NameF7, 0, false},
	{CmdHotReload, key.NameF5, alt, false},
	{CmdSnapshotSave, key.NameF6, alt, false},
	{CmdSnapshotRestore, key.NameF7, alt, false},
	{CmdNextProblem, key.NameF8, 0, false},
	{CmdPrevProblem, key.NameF8, shift, false},
	{CmdGfxEditAtCaret, key.NameF4, 0, false},
	{CmdGfxImport, key.NameF4, shift, false},

	{CmdFileNew, "N", mod, false},
	{CmdFileOpen, "O", mod, false},
	{CmdFileSave, "S", mod, true},
	{CmdFileSaveAs, "S", mod | shift, false},
	{CmdFileClose, "W", mod, false},
	{CmdEditUndo, "Z", mod, true},
	{CmdEditRedo, "Z", mod | shift, true},
	{CmdEditCut, "X", mod, true},
	{CmdEditCopy, "C", mod, true},
	{CmdEditPaste, "V", mod, true},
	{CmdEditSelectAll, "A", mod, true},
	{CmdEditAddNextOccurrence, "D", mod, true},
	{CmdEditSelectAllOccurrences, "L", mod | shift, true},
	{CmdEditAddCaretAbove, key.NameUpArrow, ctrl | alt, true},
	{CmdEditAddCaretBelow, key.NameDownArrow, ctrl | alt, true},
	{CmdEditCollapseCarets, key.NameEscape, 0, true},
	{CmdViewFold, "[", mod | shift, true},
	{CmdViewUnfold, "]", mod | shift, true},
	{CmdViewExplorer, "B", mod, false},
	{CmdViewPalette, "P", mod | shift, false},
	{CmdGoQuickOpen, "P", mod, false},
	{CmdViewSplitRight, "\\", mod, false},
	{CmdViewSplitDown, "\\", mod | shift, false},
	{CmdViewGroup1, "1", mod, false},
	{CmdViewGroup2, "2", mod, false},
	{CmdViewGroup3, "3", mod, false},
	{CmdViewGroup4, "4", mod, false},
	{CmdGoLine, "G", ctrl, false},
	// Ctrl+Shift+G is the Git panel here, as in VS Code; Go to Address takes
	// Ctrl+Shift+Y (the JetBrains preset keeps Ctrl+Shift+G).
	{CmdGoAddress, "Y", ctrl | shift, false},
	{CmdGoBasicLine, "J", ctrl | shift, false},
	{CmdGoSymbol, "T", mod, false},
	{CmdGoDefinition, key.NameF12, 0, false},
	{CmdGoReferences, key.NameF12, shift, false},
	{CmdViewMenu, key.NameF10, alt, false},
	{CmdHelpSymbol, key.NameF1, 0, false},
	{CmdEditContextMenu, key.NameF10, shift, false},
	{CmdQuickFix, ".", mod, false},
	{CmdTabNext, key.NameTab, ctrl, false},
	{CmdTabPrev, key.NameTab, ctrl | shift, false},
	{CmdEditFormat, "F", alt | shift, false},
	{CmdEditFind, "F", mod, false},
	{CmdEditFindNext, key.NameF3, 0, false},
	{CmdEditFindPrev, key.NameF3, shift, false},
	{CmdEditFindInFiles, "F", mod | shift, false},
	vscodeReplace(),
	findNextMac(),
	findPrevMac(),
}

// vscodeReplace is Replace: Ctrl+H, and Cmd+Alt+F on macOS, where Cmd+H hides
// the window.
func vscodeReplace() Binding {
	if runtime.GOOS == "darwin" {
		return Binding{CmdEditReplace, "F", mod | alt, false}
	}
	return Binding{CmdEditReplace, "H", mod, false}
}

// gitToggleKey is Ctrl+Shift+G, as in VS Code. On macOS Cmd+Shift+G is Find
// Previous, so the Git panel takes the real Control key there, as VS Code does.
func gitToggleKey() Binding {
	if runtime.GOOS == "darwin" {
		return Binding{CmdGitToggle, "G", ctrl | shift, false}
	}
	return Binding{CmdGitToggle, "G", mod | shift, false}
}

// findNextMac and findPrevMac are Cmd+G and Cmd+Shift+G on macOS. Elsewhere
// Ctrl+G is Go to Line, so only F3 and Shift+F3 step; there the bindings are
// the same F3 keys again.
func findNextMac() Binding {
	if runtime.GOOS == "darwin" {
		return Binding{CmdEditFindNext, "G", mod, false}
	}
	return Binding{CmdEditFindNext, key.NameF3, 0, false}
}

func findPrevMac() Binding {
	if runtime.GOOS == "darwin" {
		return Binding{CmdEditFindPrev, "G", mod | shift, false}
	}
	return Binding{CmdEditFindPrev, key.NameF3, shift, false}
}

// The JetBrains preset follows IntelliJ's default keymap where PageZero has
// the command: Shift+F10 runs, Shift+F9 debugs, F9 resumes, F8 and F7 step,
// Ctrl+Shift+A is "Find Action" (the palette), Ctrl+Shift+N opens a file.
var jetbrainsBindings = []Binding{
	{CmdBuild, key.NameF9, ctrl, false},
	{CmdRun, key.NameF10, shift, false},
	{CmdDebug, key.NameF9, shift, false},
	{CmdContinue, key.NameF9, 0, false},
	{CmdStop, key.NameF2, ctrl, false},
	{CmdToggleBreakpoint, key.NameF8, ctrl, false},
	{CmdStepOver, key.NameF8, 0, false},
	{CmdStepInto, key.NameF7, 0, false},
	{CmdStepOut, key.NameF8, shift, false},
	{CmdRunToCursor, key.NameF9, alt, false},
	{CmdToggleProblems, "6", alt, false},
	{CmdNextProblem, key.NameF2, 0, false},
	{CmdPrevProblem, key.NameF2, shift, false},
	{CmdGfxEditAtCaret, key.NameF4, 0, false},
	{CmdGfxImport, key.NameF4, shift, false},
	{CmdHotReload, key.NameF5, alt, false},
	{CmdSnapshotSave, key.NameF6, alt, false},
	{CmdSnapshotRestore, key.NameF6, alt | shift, false}, // Alt+F7 is Find Usages here

	{CmdFileNew, "N", mod, false},
	{CmdFileOpen, "O", mod | shift, false},
	{CmdFileSave, "S", mod, true},
	{CmdFileSaveAs, "S", mod | shift, false},
	{CmdFileClose, key.NameF4, ctrl, false},
	{CmdEditUndo, "Z", mod, true},
	{CmdEditRedo, "Z", mod | shift, true},
	{CmdEditCut, "X", mod, true},
	{CmdEditCopy, "C", mod, true},
	{CmdEditPaste, "V", mod, true},
	{CmdEditSelectAll, "A", mod, true},
	jetbrainsAddNext(),
	{CmdEditSelectAllOccurrences, "L", mod | shift, true},
	{CmdEditAddCaretAbove, key.NameUpArrow, ctrl | alt, true},
	{CmdEditAddCaretBelow, key.NameDownArrow, ctrl | alt, true},
	{CmdEditCollapseCarets, key.NameEscape, 0, true},
	{CmdViewFold, "[", mod | shift, true},
	{CmdViewUnfold, "]", mod | shift, true},
	{CmdViewExplorer, "1", alt, false},
	{CmdViewPalette, "A", mod | shift, false},
	{CmdGoQuickOpen, "N", mod | shift, false},
	{CmdViewSplitRight, "\\", mod, false},
	{CmdViewSplitDown, "\\", mod | shift, false},
	{CmdGoLine, "G", mod, false},
	{CmdGoAddress, "G", ctrl | shift, false},
	{CmdGoBasicLine, "J", ctrl | shift, false},
	{CmdGoSymbol, "T", mod, false},
	{CmdGoDefinition, "B", mod, false},
	{CmdGoReferences, key.NameF7, alt, false},
	{CmdViewMenu, key.NameF10, 0, false},
	// Shift+F10 runs in this preset, so the context menu takes Ctrl+Shift+F10
	// (the real Ctrl key, like the other F-key chords here); PageZero binds
	// nothing else to it.
	{CmdEditContextMenu, key.NameF10, ctrl | shift, false},
	{CmdQuickFix, key.NameReturn, alt, false},
	{CmdHelpSymbol, key.NameF1, 0, false},
	{CmdTabNext, key.NameTab, ctrl, false},
	{CmdTabPrev, key.NameTab, ctrl | shift, false},
	// Reformat Code of the JetBrains IDEs.
	{CmdEditFormat, "L", mod | alt, false},
	{CmdEditFind, "F", mod, false},
	{CmdEditReplace, "R", mod, false},
	{CmdEditFindNext, key.NameF3, 0, false},
	{CmdEditFindPrev, key.NameF3, shift, false},
	{CmdEditFindInFiles, "F", mod | shift, false},
	{CmdEditReplaceInFiles, "R", mod | shift, false},
}

// jetbrainsAddNext is "Add selection for next occurrence": Alt+J, and Ctrl+G
// on macOS, where Option+J types a character.
func jetbrainsAddNext() Binding {
	if runtime.GOOS == "darwin" {
		return Binding{CmdEditAddNextOccurrence, "G", ctrl, false}
	}
	return Binding{CmdEditAddNextOccurrence, "J", alt, false}
}

// chordHints are the second keys of commands that are a chord (Ctrl+K, then
// the key), which the editor handles itself. The key map has no chords, so
// they are only shown in menus and the palette.
var chordHints = map[Command]key.Name{
	CmdViewFoldAll:   "0",
	CmdViewUnfoldAll: "J",
}

// Keymap maps keys to commands. The zero value has no bindings.
type Keymap struct {
	binds []Binding
	byKey map[chord]Command
	// freed are the keys keymap.toml frees ("Key" = ""): they stay free,
	// even of the Vim mode's Ctrl+Shift keys (VimShift).
	freed map[chord]bool
}

type chord struct {
	name key.Name
	mods key.Modifiers
}

func newKeymap(binds []Binding) *Keymap {
	k := &Keymap{byKey: map[chord]Command{}}
	for _, b := range binds {
		k.Set(b)
	}
	return k
}

// Set binds a key to a command. A key does one thing, so an earlier binding
// of the same key is replaced; a command may have several keys.
func (k *Keymap) Set(b Binding) {
	if k.byKey == nil {
		k.byKey = map[chord]Command{}
	}
	k.byKey[chord{b.Name, b.Modifiers}] = b.Command
	delete(k.freed, chord{b.Name, b.Modifiers})
	for i, e := range k.binds {
		if e.Name == b.Name && e.Modifiers == b.Modifiers {
			k.binds[i] = b
			return
		}
	}
	k.binds = append(k.binds, b)
}

// Unbind removes whatever the key does.
func (k *Keymap) Unbind(name key.Name, mods key.Modifiers) {
	delete(k.byKey, chord{name, mods})
	out := k.binds[:0]
	for _, b := range k.binds {
		if b.Name != name || b.Modifiers != mods {
			out = append(out, b)
		}
	}
	k.binds = out
}

// Preset returns a built-in keymap by name (PresetVSCode, PresetJetBrains).
func Preset(name string) (*Keymap, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", PresetVSCode, "vs code", "code":
		return newKeymap(vscodeBindings), true
	case PresetJetBrains, "intellij":
		return newKeymap(jetbrainsBindings), true
	}
	return nil, false
}

// DefaultKeymap is the VS Code preset.
func DefaultKeymap() *Keymap {
	k, _ := Preset(PresetVSCode)
	return k
}

// Bindings returns a copy of the bindings.
func (k *Keymap) Bindings() []Binding { return append([]Binding(nil), k.binds...) }

// Filters returns the input filters that deliver the bound keys, whoever has
// the focus. Local bindings get none.
func (k *Keymap) Filters() []event.Filter {
	fs := make([]event.Filter, 0, len(k.binds))
	for _, b := range k.binds {
		if !b.Local {
			fs = append(fs, key.Filter{Name: b.Name, Required: b.Modifiers})
		}
	}
	return fs
}

// Match returns the command bound to a key press.
func (k *Keymap) Match(ev key.Event) (Command, bool) {
	if ev.State != key.Press {
		return "", false
	}
	c, ok := k.byKey[chord{ev.Name, ev.Modifiers}]
	return c, ok
}

// VimShift returns the command of Shift with a shortcut letter while the
// Vim mode has the keyboard: on Windows and Linux Vim takes Ctrl+letter, and
// Ctrl+Shift+letter gives the IDE's command back. mods is the platform's
// shortcut key with Shift. A key with a binding of its own keeps it, a key
// the user's keymap.toml freed stays free, and any other runs the command of
// the same key without Shift.
func (k *Keymap) VimShift(name key.Name, mods key.Modifiers) (Command, bool) {
	if len(name) != 1 || name[0] < 'A' || name[0] > 'Z' || !mods.Contain(key.ModShift) {
		return "", false
	}
	if c, ok := k.byKey[chord{name, mods}]; ok {
		return c, true
	}
	if k.freed[chord{name, mods}] {
		return "", false
	}
	c, ok := k.byKey[chord{name, mods &^ key.ModShift}]
	return c, ok
}

// VimShadowed lists the shortcut+letter bindings that VimShift cannot give
// back, because shortcut+Shift+letter runs another command of its own.
// Ctrl+S is not among them: the Vim mode leaves it to the IDE.
func (k *Keymap) VimShadowed() []Binding {
	var out []Binding
	for c := byte('A'); c <= 'Z'; c++ {
		if c == 'S' {
			continue
		}
		name := key.Name(string(c))
		shifted, ok := k.byKey[chord{name, key.ModShortcut | key.ModShift}]
		plain, ok2 := k.byKey[chord{name, key.ModShortcut}]
		if ok && ok2 && shifted != plain {
			out = append(out, Binding{Command: plain, Name: name, Modifiers: key.ModShortcut})
		}
	}
	return out
}

// Keys returns the bindings of a command, global ones before local ones.
func (k *Keymap) Keys(c Command) []Binding {
	var out []Binding
	for _, b := range k.binds {
		if b.Command == c {
			out = append(out, b)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return !out[i].Local && out[j].Local })
	return out
}

// Shortcut is the text shown next to a command: its first key, or "".
func (k *Keymap) Shortcut(c Command) string {
	if bs := k.Keys(c); len(bs) > 0 {
		return FormatKey(bs[0].Name, bs[0].Modifiers, runtime.GOOS == "darwin")
	}
	if second, ok := chordHints[c]; ok {
		mac := runtime.GOOS == "darwin"
		return FormatKey("K", key.ModShortcut, mac) + " " + FormatKey(second, key.ModShortcut, mac)
	}
	return ""
}

// Filters and Match use the default keymap, for callers without a Keymap.
func Filters() []event.Filter { return DefaultKeymap().Filters() }

// Match returns the command the default keymap binds to a key press.
func Match(ev key.Event) (Command, bool) { return DefaultKeymap().Match(ev) }

// ---- key names ----

var keyNames = map[string]key.Name{
	"enter": key.NameReturn, "return": key.NameReturn, "tab": key.NameTab, "esc": key.NameEscape, "escape": key.NameEscape,
	"space": key.NameSpace, "up": key.NameUpArrow, "down": key.NameDownArrow, "left": key.NameLeftArrow,
	"right": key.NameRightArrow, "home": key.NameHome, "end": key.NameEnd, "pageup": key.NamePageUp,
	"pagedown": key.NamePageDown, "delete": key.NameDeleteForward, "del": key.NameDeleteForward,
	"backspace": key.NameDeleteBackward,
}

var keyLabels = map[key.Name]string{
	key.NameReturn: "Enter", key.NameEnter: "Enter", key.NameTab: "Tab", key.NameEscape: "Esc",
	key.NameSpace: "Space", key.NameUpArrow: "Up", key.NameDownArrow: "Down", key.NameLeftArrow: "Left",
	key.NameRightArrow: "Right", key.NameHome: "Home", key.NameEnd: "End", key.NamePageUp: "PageUp",
	key.NamePageDown: "PageDown", key.NameDeleteForward: "Delete", key.NameDeleteBackward: "Backspace",
}

// ParseKey reads a key such as "Ctrl+Shift+P", "Mod+\" or "F5". Modifiers are
// Ctrl, Shift, Alt, Cmd (also Super, Meta, Win) and Mod, the platform's
// shortcut key (Cmd on macOS, Ctrl elsewhere). The plus key is written "Plus".
func ParseKey(s string) (key.Name, key.Modifiers, error) {
	parts := strings.Split(strings.TrimSpace(s), "+")
	var mods key.Modifiers
	for _, p := range parts[:len(parts)-1] {
		switch strings.ToLower(strings.TrimSpace(p)) {
		case "ctrl", "control":
			mods |= key.ModCtrl
		case "shift":
			mods |= key.ModShift
		case "alt", "option", "opt":
			mods |= key.ModAlt
		case "cmd", "command":
			mods |= key.ModCommand
		case "super", "meta", "win":
			mods |= key.ModSuper
		case "mod", "shortcut":
			mods |= key.ModShortcut
		default:
			return "", 0, fmt.Errorf("unknown modifier %q in %q", p, s)
		}
	}
	last := strings.TrimSpace(parts[len(parts)-1])
	if last == "" {
		return "", 0, fmt.Errorf("no key in %q", s)
	}
	if n, ok := keyNames[strings.ToLower(last)]; ok {
		return n, mods, nil
	}
	if strings.EqualFold(last, "plus") {
		return "+", mods, nil
	}
	if (last[0] == 'F' || last[0] == 'f') && len(last) <= 3 {
		var n int
		if _, err := fmt.Sscanf(last[1:], "%d", &n); err == nil && n >= 1 && n <= 12 {
			return key.Name(fmt.Sprintf("F%d", n)), mods, nil
		}
	}
	if r := []rune(last); len(r) == 1 {
		return key.Name(strings.ToUpper(last)), mods, nil
	}
	return "", 0, fmt.Errorf("unknown key %q in %q", last, s)
}

// FormatKey writes a key the way menus show it: "Ctrl+Shift+P", or "Shift+Cmd+P" on
// macOS.
func FormatKey(name key.Name, mods key.Modifiers, mac bool) string {
	label, ok := keyLabels[name]
	if !ok {
		label = string(name)
	}
	var b strings.Builder
	if mods&key.ModCtrl != 0 {
		b.WriteString("Ctrl+")
	}
	if mods&key.ModAlt != 0 {
		b.WriteString("Alt+")
	}
	if mods&key.ModShift != 0 {
		b.WriteString("Shift+")
	}
	if mods&(key.ModCommand|key.ModSuper) != 0 {
		// The embedded fonts have no command key glyph, so words are used.
		if mac {
			b.WriteString("Cmd+")
		} else {
			b.WriteString("Meta+")
		}
	}
	b.WriteString(label)
	return b.String()
}

// ---- the user's keymap file ----

// MaxKeymapSize bounds how much of keymap.toml is read.
const MaxKeymapSize = 256 << 10

// KeymapFile is keymap.toml: a preset to start from and changes to it.
//
//	preset = "jetbrains"          # or "vscode" (the default)
//	[keys]
//	"Ctrl+Shift+K" = "build"      # bind a key to a command
//	"F5" = ""                     # unbind a key
type KeymapFile struct {
	Preset string            `toml:"preset"`
	Keys   map[string]string `toml:"keys"`
}

// KeymapTemplate is written when the user asks to edit the keymap and there
// is no file yet.
const KeymapTemplate = `# PageZero key map. Start from a preset and change single keys.
# Presets: "vscode" (default), "jetbrains".
preset = "vscode"

# Keys are written like "Ctrl+Shift+P"; "Mod" is Cmd on macOS and Ctrl
# elsewhere. A command is one of the identifiers below; an empty string frees
# the key. Example (remove the leading #):
#
# [keys]
# "Mod+Shift+K" = "build"
# "F5" = ""
#
# Commands: build, run, stop, run.ultimate, ultimate.test, debug, continue, pause, stepOver, stepInto,
# stepOut, runToCursor, breakpoint.toggle, problems.toggle, problems.next,
# problems.prev, file.new, file.open, file.openFolder, file.save,
# file.saveAs, file.saveAll, file.close, file.closeAll, view.explorer,
# view.palette, view.splitRight, view.splitDown, view.closeGroup,
# view.menu, view.fold, view.unfold, view.foldAll, view.unfoldAll, view.minimap,
# view.asmInfo, view.gitMarkers, view.languageEn, view.languagePl,
# view.pixelFont, view.petsciiGlyphs,
# edit.petsciiKeys, edit.petsciiPicker, edit.format, edit.vim, git.compare,
# edit.addNextOccurrence, edit.selectAllOccurrences, edit.addCaretAbove,
# edit.addCaretBelow, edit.collapseCarets, edit.find, edit.replace,
# edit.findNext, edit.findPrev, edit.findSelectAll, edit.findCase,
# edit.findWord, edit.findRegex, edit.findInSelection, edit.findPreserveCase, edit.findInFiles,
# edit.replaceInFiles, go.quickOpen, go.symbol, go.line, go.address, go.basicLine, go.definition, go.references, tab.next, tab.prev, gfx.editAtCaret, gfx.import,
# gfx.open, gfx.exportPNG, help.keymap, git.toggle, git.refresh, git.commit,
# git.stageAll, git.unstageAll, git.fetch, git.pull, git.push, git.branches,
# git.newBranch, git.merge, git.history, git.tags, git.newTag, git.pushTags,
# git.rebase, git.submodules, git.submodulesUpdate, git.stash, git.stashes, git.stageHunk, git.unstageHunk, git.discardHunk,
# git.continue, git.abort, git.init, git.clone
`

// ParseKeymap builds a keymap from the text of keymap.toml. An entry it
// cannot use (an unknown command or key) is skipped and described in the
// second result; the rest of the file still applies.
func ParseKeymap(data []byte) (*Keymap, []string, error) {
	var f KeymapFile
	if _, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&f); err != nil {
		return DefaultKeymap(), nil, fmt.Errorf("keymap: %w", err)
	}
	k, ok := Preset(f.Preset)
	var warn []string
	if !ok {
		warn = append(warn, fmt.Sprintf("unknown preset %q", f.Preset))
		k = DefaultKeymap()
	}
	known := map[Command]bool{}
	for _, c := range AllCommands {
		known[c] = true
	}
	known[CmdGfxNextTab], known[CmdGfxCloseTab] = true, true
	names := make([]string, 0, len(f.Keys))
	for s := range f.Keys {
		names = append(names, s)
	}
	sort.Strings(names)
	for _, s := range names {
		name, mods, err := ParseKey(s)
		if err != nil {
			warn = append(warn, err.Error())
			continue
		}
		cmd := Command(strings.TrimSpace(f.Keys[s]))
		if cmd == "" {
			k.Unbind(name, mods)
			if k.freed == nil {
				k.freed = map[chord]bool{}
			}
			k.freed[chord{name, mods}] = true
			continue
		}
		if !known[cmd] {
			warn = append(warn, fmt.Sprintf("unknown command %q for %q", cmd, s))
			continue
		}
		k.Set(Binding{cmd, name, mods, isEditorCommand(cmd)})
	}
	return k, warn, nil
}

// isEditorCommand tells the commands the focused editor handles by itself.
func isEditorCommand(c Command) bool {
	switch c {
	case CmdEditUndo, CmdEditRedo, CmdEditCut, CmdEditCopy, CmdEditPaste, CmdEditSelectAll, CmdFileSave:
		return true
	}
	return false
}

// LoadKeymap reads keymap.toml from path. A missing file gives the default
// keymap.
func LoadKeymap(path string) (*Keymap, []string, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return DefaultKeymap(), nil, nil
	}
	if err != nil {
		return DefaultKeymap(), nil, fmt.Errorf("keymap: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxKeymapSize+1))
	if err != nil {
		return DefaultKeymap(), nil, fmt.Errorf("keymap: %w", err)
	}
	if len(data) > MaxKeymapSize {
		return DefaultKeymap(), nil, fmt.Errorf("keymap: %s is larger than %d bytes", path, MaxKeymapSize)
	}
	return ParseKeymap(data)
}
