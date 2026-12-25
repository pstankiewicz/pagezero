package ide

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"runtime"
	"sort"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"github.com/BurntSushi/toml"

	"pagezero/internal/fsutil"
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

// The presets are built per OS (presetBindings). On Windows and Linux the
// shortcut key is Ctrl; on macOS it is Cmd, and the IDE's commands use no
// Control key there at all except Ctrl+Tab (the Mac's own way between tabs):
// macOS takes Ctrl+F1 to Ctrl+F8 for its keyboard navigation (Ctrl+F5 is
// "Move focus to the window toolbar"), Ctrl+arrows for Mission Control and
// Spaces, and the Vim mode takes Ctrl+letter. Commands that are usually on
// F-keys also get a Cmd key on macOS, shown in the menus, because a Mac
// laptop needs Fn for F-keys. Ctrl+Alt is never used on Windows: it is AltGr,
// which types letters such as "ó" and "ł" in Polish.
const (
	shift = key.ModShift
	ctrl  = key.ModCtrl
	alt   = key.ModAlt
	cmd   = key.ModCommand
)

// presetBindings returns the bindings of a preset for macOS (mac) or for
// Windows and Linux.
func presetBindings(name string, mac bool) []Binding {
	var b []Binding
	if name == PresetJetBrains {
		b = jetbrainsBindings(mac)
	} else {
		b = vscodeBindings(mac)
	}
	if !mac && linuxDesktopKeys {
		// First, so the menus show them; the Alt+F-key stays as a second key.
		b = append(linuxWMKeys(name), b...)
	}
	return b
}

// linuxDesktopKeys says PageZero runs on Linux. The window managers of
// GNOME, KDE and Xfce take Alt+F5 to Alt+F11 for the window (restore, move,
// resize, minimise, maximise, full screen), so those keys rarely reach the
// program there. Variable so that the tests can check both worlds.
var linuxDesktopKeys = runtime.GOOS == "linux"

// linuxWMKeys are Ctrl+Alt letters for the commands whose Alt+F-key a Linux
// window manager is likely to take (Alt+F5 to Alt+F11, Alt+F7 move, Alt+F10
// maximise). They are not Alt+Shift letters: the XKB option grp:alt_shift_toggle
// (common among Polish and Russian users) switches the keyboard layout on
// Alt+Shift, and IBus and Fcitx use Alt+Shift too. Ctrl+Alt+T, L and D belong
// to the desktops and are avoided; Ctrl+Alt+F1 to F7 are the virtual
// terminals, so no F-key is used. Windows keeps the F-keys.
func linuxWMKeys(name string) []Binding {
	b := []Binding{
		{CmdApplyChanges, "U", ctrl | alt, false},
		{CmdSnapshotSave, "H", ctrl | alt, false},
		{CmdSnapshotRestore, "R", ctrl | alt, false},
	}
	if name == PresetJetBrains {
		// F10 alone is the menu key there; Alt+F7 (Go to References) is moved.
		return append(b, Binding{CmdRunToCursor, "C", ctrl | alt, false}, Binding{CmdGoReferences, "F", ctrl | alt, false})
	}
	return append(b, Binding{CmdStepBack, "I", ctrl | alt, false}, Binding{CmdViewMenu, "M", ctrl | alt, false})
}

// The default preset is VS Code's.
//
// The graphics editors take F4 (edit the data at the caret) and Shift+F4
// (import a picture). The old Ctrl+Shift+O, E, W and I collided with VS Code
// (symbols in file, explorer, close window, developer tools); opening a
// graphics file is now File > Open, and the tab commands use Ctrl+W and
// Ctrl+Tab. Commands without a key are in the menus and the palette.
func vscodeBindings(mac bool) []Binding {
	return append(append(append(vscodeBase(mac), settingsKey(mac)...), tabOrderKeys(mac)...), lineKeys(mac)...)
}

// tabOrderKeys are the keys of Next Tab and Previous Tab, which walk the tabs
// in the order of the tab strip (Ctrl+Tab walks them by recent use):
// Ctrl+PageDown and Ctrl+PageUp, and Cmd+Alt+] and Cmd+Alt+[ on a Mac (no
// Control key there, the editor takes Cmd+Alt+arrows, and Cmd+Shift+] and [
// fold code).
func tabOrderKeys(mac bool) []Binding {
	if mac {
		return []Binding{
			{CmdTabOrderNext, "]", cmd | alt, false},
			{CmdTabOrderPrev, "[", cmd | alt, false},
		}
	}
	return []Binding{
		{CmdTabOrderNext, key.NamePageDown, ctrl, false},
		{CmdTabOrderPrev, key.NamePageUp, ctrl, false},
	}
}

// settingsKey is Ctrl+, (the key of VS Code), Cmd+, on a Mac (where the
// PageZero menu of the native menu bar shows it).
func settingsKey(mac bool) []Binding {
	if mac {
		return []Binding{{CmdSettingsOpen, ",", cmd, false}}
	}
	return []Binding{{CmdSettingsOpen, ",", ctrl, false}}
}

func vscodeBase(mac bool) []Binding {
	mod := ctrl
	if mac {
		mod = cmd
	}
	b := []Binding{{CmdBuild, "B", mod | shift, false}, testBinding(mac)}
	if mac {
		// Xcode's keys first (the menus show the first key), then VS Code's
		// F-keys. Cmd+. is Quick Fix, so Stop is Cmd+Alt+. (Option types
		// nothing with Cmd held).
		b = append(b,
			Binding{CmdRun, "R", cmd, false},
			Binding{CmdDebug, "R", cmd | shift, false},
			Binding{CmdStop, ".", cmd | alt, false},
			Binding{CmdEditFindNext, "G", cmd, false},
			Binding{CmdEditFindPrev, "G", cmd | shift, false},
			Binding{CmdGoDefinition, "B", cmd | alt, false},
			// Rename Symbol without Fn (F2 stays as the second key).
			Binding{CmdEditRename, "R", cmd | alt, false},
			// Help on the word without Fn (F1 stays as the second key).
			Binding{CmdHelpSymbol, "/", cmd, false},
		)
		b = append(b, macDebugKeys()...)
	} else {
		b = append(b, Binding{CmdRun, key.NameF5, ctrl, false}, Binding{CmdRestartProgram, key.NameF5, ctrl | shift, false})
	}
	b = append(b,
		Binding{CmdToggleProblems, "M", mod | shift, false},
		Binding{CmdStop, key.NameF5, shift, false},
		Binding{CmdDebug, key.NameF5, 0, false},
		Binding{CmdPause, key.NameF6, 0, false},
		Binding{CmdToggleBreakpoint, key.NameF9, 0, false},
		Binding{CmdStepOver, key.NameF10, 0, false},
		Binding{CmdStepInto, key.NameF11, 0, false},
		Binding{CmdStepOut, key.NameF11, shift, false},
		Binding{CmdStepFrame, key.NameF7, 0, false},
		Binding{CmdApplyChanges, key.NameF5, alt, false},
		Binding{CmdSnapshotSave, key.NameF6, alt, false},
		Binding{CmdSnapshotRestore, key.NameF7, alt, false},
		Binding{CmdNextProblem, key.NameF8, 0, false},
		Binding{CmdPrevProblem, key.NameF8, shift, false},
		Binding{CmdGfxEditAtCaret, key.NameF4, 0, false},
		Binding{CmdGfxImport, key.NameF4, shift, false},

		Binding{CmdFileNew, "N", mod, false},
		Binding{CmdFileOpen, "O", mod, false},
		Binding{CmdFileNewProject, "N", mod | shift, false},
		Binding{CmdFileOpenFolder, folderKey(mac), folderMods(mac), false},
		Binding{CmdFileSave, "S", mod, true},
		Binding{CmdFileSaveAs, "S", mod | shift, false},
		Binding{CmdFileClose, "W", mod, false},
		Binding{CmdEditUndo, "Z", mod, true},
		Binding{CmdEditRedo, "Z", mod | shift, true},
		Binding{CmdEditCut, "X", mod, true},
		Binding{CmdEditCopy, "C", mod, true},
		Binding{CmdEditPaste, "V", mod, true},
		Binding{CmdEditSelectAll, "A", mod, true},
		Binding{CmdEditAddNextOccurrence, "D", mod, true},
		Binding{CmdEditSelectAllOccurrences, "L", mod | shift, true},
		Binding{CmdEditAddCaretAbove, key.NameUpArrow, caretMods(mac), true},
		Binding{CmdEditAddCaretBelow, key.NameDownArrow, caretMods(mac), true},
		Binding{CmdEditCollapseCarets, key.NameEscape, 0, true},
		Binding{CmdViewFold, "[", mod | shift, true},
		Binding{CmdViewUnfold, "]", mod | shift, true},
		Binding{CmdViewWordWrap, "Z", wrapMods(mac), false},
		Binding{CmdViewExplorer, "B", mod, false},
		Binding{CmdViewPalette, "P", mod | shift, false},
		Binding{CmdGoQuickOpen, "P", mod, false},
		Binding{CmdViewSplitRight, "\\", mod, false},
		Binding{CmdViewSplitDown, "\\", mod | shift, false},
		Binding{CmdViewCloseGroup, "X", gitMods(mac), false},
		Binding{CmdViewGroup1, "1", mod, false},
		Binding{CmdViewGroup2, "2", mod, false},
		Binding{CmdViewGroup3, "3", mod, false},
		Binding{CmdViewGroup4, "4", mod, false},
		Binding{CmdGoSymbol, "T", mod, false},
		Binding{CmdGoDefinition, key.NameF12, 0, false},
		Binding{CmdGoReferences, key.NameF12, shift, false},
		Binding{CmdViewMenu, key.NameF10, alt, false},
		Binding{CmdHelpSymbol, key.NameF1, 0, false},
		Binding{CmdEditContextMenu, key.NameF10, shift, false},
		Binding{CmdQuickFix, ".", mod, false},
		Binding{CmdTabNext, key.NameTab, ctrl, false},
		Binding{CmdTabPrev, key.NameTab, ctrl | shift, false},
		Binding{CmdEditFormat, "F", alt | shift, false},
		Binding{CmdEditRename, key.NameF2, 0, false},
		Binding{CmdEditFind, "F", mod, false},
		Binding{CmdEditFindNext, key.NameF3, 0, false},
		Binding{CmdEditFindPrev, key.NameF3, shift, false},
		Binding{CmdEditFindInFiles, "F", mod | shift, false},
		// Git: commit, stage all, push (the same in both presets).
		Binding{CmdGitCommit, "C", gitMods(mac), false},
		Binding{CmdGitStageAll, "A", gitMods(mac), false},
		Binding{CmdGitPush, "P", gitMods(mac), false},
		Binding{CmdGitFetch, ",", gitMods(mac), false},
		Binding{CmdGitPull, ";", gitMods(mac), false},
		// SID player: play or pause, stop (the same modifiers as Git).
		Binding{CmdSIDPlayPause, "M", gitMods(mac), false},
		Binding{CmdSIDStop, "S", gitMods(mac), false},
		// The calculator (same modifiers).
		Binding{CmdToolCalc, "Y", gitMods(mac), false},
		// Previous and next merge conflict (7, 8), previous and next
		// reference (9, 0: F4 belongs to the graphics editors), the machine
		// and target menu of the toolbar (6). Digits, because
		// the letters of Cmd+Alt are all taken on a Mac; the same in both
		// presets.
		Binding{CmdGitPrevConflict, "7", gitMods(mac), false},
		Binding{CmdGitNextConflict, "8", gitMods(mac), false},
		Binding{CmdGoRefPrev, "9", gitMods(mac), false},
		Binding{CmdGoRefNext, "0", gitMods(mac), false},
		Binding{CmdMachineMenu, "6", gitMods(mac), false},
	)
	if mac {
		b = append(b,
			// Ctrl+F10 is Run to Cursor elsewhere.
			Binding{CmdRunToCursor, key.NameF10, cmd, false},
			// Cmd+G and Cmd+Shift+G are Find Next and Previous on a Mac, so
			// Go to Line is Xcode's Cmd+L, the Git panel is Cmd+9 (the Git
			// tool window of the JetBrains IDEs), and Go to Address and to a
			// BASIC line take Cmd+Alt.
			Binding{CmdGoLine, "L", cmd, false},
			Binding{CmdGoAddress, "G", cmd | alt, false},
			Binding{CmdGoBasicLine, "J", cmd | alt, false},
			Binding{CmdGitToggle, "9", cmd, false},
			// Cmd+H hides the window.
			Binding{CmdEditReplace, "F", cmd | alt, false},
		)
	} else {
		b = append(b,
			Binding{CmdRunToCursor, key.NameF10, ctrl, false},
			// Reverse stepping: Alt with the step keys (Alt+F10 is the menu
			// bar, so Step Back Over takes Alt+Shift+F10) and with Debug.
			Binding{CmdStepBack, key.NameF11, alt, false},
			Binding{CmdStepBackOver, key.NameF10, alt | shift, false},
			Binding{CmdRunBack, key.NameF5, alt | shift, false},
			Binding{CmdGoLine, "G", ctrl, false},
			// Ctrl+Shift+G is the Git panel here, as in VS Code; Go to
			// Address takes Ctrl+Shift+Y (the JetBrains preset keeps
			// Ctrl+Shift+G).
			Binding{CmdGoAddress, "Y", ctrl | shift, false},
			Binding{CmdGoBasicLine, "J", ctrl | shift, false},
			Binding{CmdGitToggle, "G", ctrl | shift, false},
			Binding{CmdEditReplace, "H", ctrl, false},
		)
	}
	return append(b, dockKeys(mac)...)
}

// dockKeys are the keys that are the same in both presets: the five dock
// groups (Alt+Shift+1 to 5; Cmd+Alt+1 to 5 on a Mac), Undo Last Step and Debug
// to Cursor. Alt+1 to 5 alone would be shorter, but the JetBrains preset has
// Alt+1 (the explorer) and Alt+6 (Problems) as in IntelliJ.
func dockKeys(mac bool) []Binding {
	mods := alt | shift
	if mac {
		mods = cmd | alt
	}
	out := make([]Binding, 0, len(GroupCommands)+8)
	for i, c := range GroupCommands {
		out = append(out, Binding{c, key.Name(string(rune('1' + i))), mods, false})
	}
	// Commands that had no key: the debug dock (Alt+Shift+J), Run on Ultimate
	// and Record Game Test (the Git modifiers), Live Preview and Run to
	// Raster (the modifiers of the other debug keys). The chords are free in
	// both presets and on every system (keymap_nofn_test.go).
	// (Ctrl+J and Cmd+J are the editor's, so the dock takes Alt+Shift+J, or
	// Cmd+Alt+Shift+J on a Mac.)
	// Note: Cmd+Alt+Shift+V is "Paste and Match Style" in AppKit apps with an
	// Edit menu. Gio has none, so the key reaches the window; check it again if
	// a native Edit menu is ever added.
	toggle, dbgMods := alt|shift, alt|shift
	if mac {
		toggle, dbgMods = cmd|alt|shift, cmd|alt|shift
	}
	out = append(out,
		Binding{CmdToggleDebugDock, "J", toggle, false},
		// Bookmarks: toggle, next, previous. Cmd+Alt+H is Hide Others on a
		// Mac and the Cmd+Alt letters are taken, so they use the debug
		// modifiers; Alt+Shift+[ and ] are free on Windows and Linux, and
		// Vim takes none of them. Name, Clear and the list have no key.
		Binding{CmdEditToggleBookmark, "H", dbgMods, false},
		Binding{CmdGoNextBookmark, "]", dbgMods, false},
		Binding{CmdGoPrevBookmark, "[", dbgMods, false},
		Binding{CmdRunUltimate, "Q", gitMods(mac), false},
		// Run in the built-in emulator: Alt+Shift+- (Cmd+Alt+- on a Mac),
		// free in every preset.
		Binding{CmdRunBuiltin, "-", gitMods(mac), false},
		Binding{CmdGameTestRecord, recordKey(mac), recordMods(mac), false},
		Binding{CmdLivePreview, "V", dbgMods, false},
		Binding{CmdRunToRaster, "K", dbgMods, false},
		// Sound on or off (Mute on a Mac); in the JetBrains preset on
		// Windows and Linux Pause and Step Frame (D for halt, L for one
		// frame), which have no F-key there; letters Vim does not take.
		Binding{CmdToggleViceSound, soundKey(mac), dbgMods, false})
	if !mac {
		out = append(out,
			Binding{CmdPause, "D", alt | shift, false},
			Binding{CmdStepFrame, "L", alt | shift, false})
	}
	if mac {
		// Cmd+Alt+Shift+U: the step keys (Cmd+Alt+U is Step Out) with Shift
		// are the reverse ones. Cmd+Alt+T: to the cursor.
		return append(out,
			Binding{CmdUndoLastStep, "U", cmd | alt | shift, false},
			Binding{CmdDebugToCursor, "T", cmd | alt, false})
	}
	return append(out,
		Binding{CmdUndoLastStep, key.NameF11, alt | shift, false},
		Binding{CmdDebugToCursor, key.NameF9, ctrl | shift, false})
}

// macDebugKeys are the Cmd keys of stepping, references and the context
// menu on a Mac, in both presets. They come before the F-keys, so the menus
// show them: a Mac laptop needs Fn for F-keys, and macOS takes some of them
// for itself (F11 is Show Desktop; older systems had F10 and F12 for
// Expose and Dashboard). Cmd with Option types nothing.
func macDebugKeys() []Binding {
	return []Binding{
		{CmdStepOver, "O", cmd | alt, false},
		{CmdStepInto, "I", cmd | alt, false},
		{CmdStepOut, "U", cmd | alt, false},
		{CmdGoReferences, "E", cmd | alt, false},
		{CmdEditContextMenu, "K", cmd | alt, false},
		// Reverse stepping: the step keys with Shift.
		{CmdStepBack, "I", cmd | alt | shift, false},
		{CmdStepBackOver, "O", cmd | alt | shift, false},
		{CmdRunBack, "R", cmd | alt | shift, false},
		// The F-key commands without Fn: Cmd+Alt+Shift with a letter that
		// says what it does (Pause, Apply, Save, Load, Frame) and the
		// full stop of Stop (Cmd+Alt+.) for Restart.
		{CmdPause, "P", cmd | alt | shift, false},
		{CmdApplyChanges, "A", cmd | alt | shift, false},
		{CmdSnapshotSave, "S", cmd | alt | shift, false},
		{CmdSnapshotRestore, "L", cmd | alt | shift, false},
		{CmdStepFrame, "G", cmd | alt | shift, false},
		{CmdRestartProgram, ".", cmd | alt | shift, false},
		// Toggle Breakpoint (F9) and Run to Cursor (Cmd+F10) without Fn.
		{CmdToggleBreakpoint, "B", cmd | alt | shift, false},
		{CmdRunToCursor, "T", cmd | alt | shift, false},
	}
}

// testKey is the key of Run 6502 Tests in both presets. On a Mac it is
// Cmd+U, Xcode's Test. On Windows and Linux it is Ctrl+Shift+T (T for Test):
// Ctrl+Shift+U is taken by IBus and GTK for typing a Unicode code point (and
// Ctrl+Shift+E for emoji), so it would never reach the window on many Linux
// desktops, and Ctrl+Shift+I is Format Document and the developer tools in
// VS Code. Ctrl+T is Go to Symbol, so in the Vim mode (which takes
// Ctrl+letter there) Go to Symbol moves to Alt+T (VimAlt).
func testKey(mac bool) (key.Name, key.Modifiers) {
	if mac {
		return "U", cmd
	}
	return "T", ctrl | shift
}

// testBinding is the binding of Run 6502 Tests.
func testBinding(mac bool) Binding {
	n, m := testKey(mac)
	return Binding{CmdAsmTestRun, n, m, false}
}

// caretMods are the modifiers of Add Caret Above and Below (with the up
// and down arrows): Cmd+Alt on a Mac, as in VS Code, and Alt alone on Windows
// and Linux (Shift+Alt is the column selection; Ctrl+Alt+Up and Down switch
// workspaces on GNOME and KDE).
func caretMods(mac bool) key.Modifiers {
	if mac {
		return cmd | alt
	}
	return alt
}

// lineKeys are the keys of Move Line Up and Down and of Duplicate Line Down
// and Up, the same in both presets. A Mac has Option+Up and Down to move and
// Option+Shift+Up and Down to duplicate (the column selection there is
// Cmd+Alt+Shift+arrows). Windows and Linux move with Ctrl+Shift+Up and Down; Ctrl+D is
// Add Next Occurrence in the editor and Ctrl+Alt is AltGr, so duplicating
// takes Ctrl+Shift+D (down) and Ctrl+Shift+K (up): Alt+Shift+Up and Down are
// the column selection, and Ctrl+Shift+U is the Unicode input of IBus and
// GTK. The move keys and the Mac duplicate keys are the editor's own (local),
// so text fields keep Option+Up and Ctrl+Shift+Up.
func lineKeys(mac bool) []Binding {
	if mac {
		return []Binding{
			{CmdEditMoveLineUp, key.NameUpArrow, alt, true},
			{CmdEditMoveLineDown, key.NameDownArrow, alt, true},
			{CmdEditDuplicateLineDown, key.NameDownArrow, alt | shift, true},
			{CmdEditDuplicateLineUp, key.NameUpArrow, alt | shift, true},
		}
	}
	return []Binding{
		{CmdEditMoveLineUp, key.NameUpArrow, ctrl | shift, true},
		{CmdEditMoveLineDown, key.NameDownArrow, ctrl | shift, true},
		{CmdEditDuplicateLineDown, "D", ctrl | shift, false},
		{CmdEditDuplicateLineUp, "K", ctrl | shift, false},
	}
}

// gitMods are the modifiers of the Git commit, stage-all and push keys:
// Cmd+Alt on a Mac, Alt+Shift elsewhere. Ctrl+Shift+letter is taken by the
// Vim option, the desktops and the older graphics keys.
func gitMods(mac bool) key.Modifiers {
	if mac {
		return cmd | alt
	}
	return alt | shift
}

// projectMods are the modifiers of the New Project and Open Folder keys in
// the JetBrains preset, where Cmd/Ctrl+Shift+N and O are taken.
func projectMods(mac bool) key.Modifiers {
	if mac {
		return cmd | alt
	}
	return alt | shift
}

// folderKey and folderMods are the Open Folder key in both presets: Alt+Shift+O,
// and Cmd+Shift+K on a Mac (K as in VS Code's Ctrl+K Ctrl+O; Cmd+Alt+O and
// Cmd+Shift+O are taken). Ctrl/Cmd+Shift+O is VS Code's Go to Symbol in
// File, Cmd+Alt+W is AppKit's Close All, Ctrl+Alt is AltGr on Windows, and
// the key of VS Code itself (Ctrl+K Ctrl+O) is a chord, which the key map
// has not got: the editor alone handles chords, and Open Folder is needed
// where no editor has the focus.
func folderKey(mac bool) key.Name {
	if mac {
		return "K"
	}
	return "O"
}

func folderMods(mac bool) key.Modifiers {
	if mac {
		return cmd | shift
	}
	return alt | shift
}

func formatKey(mac bool) key.Name {
	if mac {
		return "L"
	}
	return "F"
}

func formatMods(mac bool) key.Modifiers {
	if mac {
		return cmd | alt
	}
	return alt | shift
}

// wrapMods are the modifiers of Word Wrap (with Z): Alt, as in VS Code, and
// Cmd+Alt on a Mac, where Option+Z alone types a character. The Vim mode
// takes neither: it uses Ctrl.
func wrapMods(mac bool) key.Modifiers {
	if mac {
		return cmd | alt
	}
	return alt
}

// The JetBrains preset follows IntelliJ's default keymap where PageZero has
// the command: Shift+F10 runs, Shift+F9 debugs, F9 resumes, F8 and F7 step,
// Ctrl+Shift+A is "Find Action" (the palette), Ctrl+Shift+N opens a file. On
// macOS it follows IntelliJ's macOS keymap: Cmd where Windows has Ctrl
// (Cmd+F9 build, Cmd+F2 stop, Cmd+F8 breakpoint, Cmd+W close).
func jetbrainsBindings(mac bool) []Binding {
	return append(append(append(append(jetbrainsBase(mac), dockKeys(mac)...), settingsKey(mac)...), tabOrderKeys(mac)...), lineKeys(mac)...)
}

func jetbrainsBase(mac bool) []Binding {
	mod := ctrl
	if mac {
		mod = cmd
	}
	var b []Binding
	if mac {
		// Run and debug as in the VS Code keymap on a Mac (Xcode's Cmd+R),
		// so Replace moves from Cmd+R to Cmd+Alt+F there too. Cmd+Alt+R is
		// Resume Program in IntelliJ's macOS keymap. The menu bar is
		// Option+F10: F10 may belong to macOS.
		b = append(macDebugKeys(),
			Binding{CmdRun, "R", cmd, false},
			Binding{CmdDebug, "R", cmd | shift, false},
			Binding{CmdStop, ".", cmd | alt, false},
			Binding{CmdContinue, "R", cmd | alt, false},
			Binding{CmdEditReplace, "F", cmd | alt, false},
			Binding{CmdEditReplaceInFiles, "F", cmd | alt | shift, false},
			// Cmd+Alt+R is Resume Program here, so Rename Symbol without Fn
			// is Cmd+Alt+V (Shift+F6 stays as the second key).
			Binding{CmdEditRename, "V", cmd | alt, false},
			Binding{CmdHelpSymbol, "/", cmd, false},
			Binding{CmdViewMenu, key.NameF10, alt, false},
		)
	}
	if !mac {
		b = append(b, Binding{CmdRestartProgram, key.NameF5, ctrl, false}) // Rerun
	}
	b = append(b, []Binding{
		{CmdBuild, key.NameF9, mod, false},
		testBinding(mac),
		{CmdRun, key.NameF10, shift, false},
		{CmdDebug, key.NameF9, shift, false},
		{CmdContinue, key.NameF9, 0, false},
		{CmdStop, key.NameF2, mod, false},
		{CmdToggleBreakpoint, key.NameF8, mod, false},
		{CmdStepOver, key.NameF8, 0, false},
		{CmdStepInto, key.NameF7, 0, false},
		{CmdStepOut, key.NameF8, shift, false},
		{CmdRunToCursor, key.NameF9, alt, false},
		{CmdToggleProblems, "6", alt, false},
		{CmdNextProblem, key.NameF2, 0, false},
		{CmdPrevProblem, key.NameF2, shift, false},
		{CmdGfxEditAtCaret, key.NameF4, 0, false},
		{CmdGfxImport, key.NameF4, shift, false},
		{CmdApplyChanges, key.NameF5, alt, false},
		{CmdSnapshotSave, key.NameF6, alt, false},
		{CmdSnapshotRestore, key.NameF6, alt | shift, false}, // Alt+F7 is Find Usages here
		// Reverse stepping: Alt+Shift with the step keys and Resume.
		{CmdStepBack, key.NameF7, alt | shift, false},
		{CmdStepBackOver, key.NameF8, alt | shift, false},
		{CmdRunBack, key.NameF9, alt | shift, false},

		{CmdFileNew, "N", mod, false},
		{CmdGitCommit, "C", gitMods(mac), false},
		{CmdGitStageAll, "A", gitMods(mac), false},
		{CmdGitPush, "P", gitMods(mac), false},
		{CmdGitFetch, ",", gitMods(mac), false},
		{CmdGitPull, ";", gitMods(mac), false},
		{CmdViewCloseGroup, "X", gitMods(mac), false},
		{CmdSIDPlayPause, "M", gitMods(mac), false},
		{CmdSIDStop, "S", gitMods(mac), false},
		{CmdToolCalc, "Y", gitMods(mac), false},
		{CmdGitPrevConflict, "7", gitMods(mac), false},
		{CmdGitNextConflict, "8", gitMods(mac), false},
		{CmdGoRefPrev, "9", gitMods(mac), false},
		{CmdGoRefNext, "0", gitMods(mac), false},
		{CmdMachineMenu, "6", gitMods(mac), false},
		{CmdFileOpen, "O", mod | shift, false},
		// Mod+Shift+N and O are Go to File and Open here, so New Project and
		// Open Folder take Alt+Shift (Cmd+Alt+N and W on a Mac: Cmd+Alt+O is
		// Step Over, and a Mac takes no Control keys).
		{CmdFileNewProject, "N", projectMods(mac), false},
		{CmdFileOpenFolder, folderKey(mac), folderMods(mac), false},
		{CmdFileSave, "S", mod, true},
		{CmdFileSaveAs, "S", mod | shift, false},
		{CmdEditUndo, "Z", mod, true},
		{CmdEditRedo, "Z", mod | shift, true},
		{CmdEditCut, "X", mod, true},
		{CmdEditCopy, "C", mod, true},
		{CmdEditPaste, "V", mod, true},
		{CmdEditSelectAll, "A", mod, true},
		{CmdEditSelectAllOccurrences, "L", mod | shift, true},
		{CmdEditAddCaretAbove, key.NameUpArrow, caretMods(mac), true},
		{CmdEditAddCaretBelow, key.NameDownArrow, caretMods(mac), true},
		{CmdEditCollapseCarets, key.NameEscape, 0, true},
		{CmdViewFold, "[", mod | shift, true},
		{CmdViewUnfold, "]", mod | shift, true},
		{CmdViewWordWrap, "Z", wrapMods(mac), false},
		{CmdViewExplorer, "1", alt, false},
		{CmdViewPalette, "A", mod | shift, false},
		{CmdGoQuickOpen, "N", mod | shift, false},
		{CmdViewSplitRight, "\\", mod, false},
		{CmdViewSplitDown, "\\", mod | shift, false},
		{CmdGoLine, "G", mod, false},
		{CmdGoSymbol, "T", mod, false},
		{CmdGoDefinition, "B", mod, false},
		{CmdGoReferences, key.NameF7, alt, false},
		{CmdViewMenu, key.NameF10, 0, false},
		{CmdQuickFix, key.NameReturn, alt, false},
		{CmdHelpSymbol, key.NameF1, 0, false},
		{CmdTabNext, key.NameTab, ctrl, false},
		{CmdTabPrev, key.NameTab, ctrl | shift, false},
		// Reformat Code of the JetBrains IDEs on a Mac. Ctrl+Alt+L locks the
		// screen on Ubuntu and Xfce and is AltGr+L on Windows, and
		// Ctrl+Shift+Alt+L is AltGr+Shift+L (a capital L with a stroke), so
		// Windows and Linux use VS Code's Alt+Shift+F.
		{CmdEditFormat, formatKey(mac), formatMods(mac), false},
		{CmdEditRename, key.NameF6, shift, false},
		{CmdEditFind, "F", mod, false},
		{CmdEditFindNext, key.NameF3, 0, false},
		{CmdEditFindPrev, key.NameF3, shift, false},
		{CmdEditFindInFiles, "F", mod | shift, false},
	}...)
	if mac {
		return append(b,
			Binding{CmdFileClose, "W", cmd, false},
			// "Add selection for next occurrence": Alt+J types a character
			// on a Mac and the IDE uses no Ctrl+letter there, so it is
			// Cmd+D, as in the VS Code preset.
			Binding{CmdEditAddNextOccurrence, "D", cmd, true},
			Binding{CmdGoAddress, "G", cmd | alt, false},
			Binding{CmdGoBasicLine, "J", cmd | alt, false},
			// Shift+F10 runs in this preset, so the context menu takes
			// Shift+F10 with the shortcut key.
			Binding{CmdEditContextMenu, key.NameF10, cmd | shift, false},
		)
	}
	return append(b,
		Binding{CmdEditReplace, "R", ctrl, false},
		Binding{CmdEditReplaceInFiles, "R", ctrl | shift, false},
		Binding{CmdFileClose, key.NameF4, ctrl, false},
		Binding{CmdEditAddNextOccurrence, "J", alt, false},
		Binding{CmdGoAddress, "G", ctrl | shift, false},
		Binding{CmdGoBasicLine, "J", ctrl | shift, false},
		// Shift+F10 runs in this preset, so the context menu takes
		// Ctrl+Shift+F10 (the real Ctrl key, like the other F-key chords
		// here); PageZero binds nothing else to it.
		Binding{CmdEditContextMenu, key.NameF10, ctrl | shift, false},
	)
}

// chordHints are the second keys of commands that are a chord (Ctrl+K, then
// the key), which the editor handles itself. The key map has no chords, so
// they are only shown in menus and the palette.
var chordHints = map[Command]key.Name{
	CmdViewFoldAll:   "0",
	CmdViewUnfoldAll: "J",
	// 8 is free in every preset; Ctrl+/ is Help on the word on a Mac and
	// Toggle Comment elsewhere, so VS Code's Ctrl+K Ctrl+/ cannot be used.
	CmdViewFoldComments: "8",
}

// Keymap maps keys to commands. The zero value has no bindings.
type Keymap struct {
	binds []Binding
	byKey map[chord]Command
	// freed are the keys keymap.toml frees ("Key" = ""): they stay free,
	// even of the Vim mode's Ctrl+Shift keys (VimShift).
	freed map[chord]bool
	mac   bool // the Shortcut texts are macOS's
}

type chord struct {
	name key.Name
	mods key.Modifiers
}

func newKeymap(binds []Binding) *Keymap { return newKeymapFor(binds, runtime.GOOS == "darwin") }

func newKeymapFor(binds []Binding, mac bool) *Keymap {
	k := &Keymap{byKey: map[chord]Command{}, mac: mac}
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

// Preset returns a built-in keymap by name (PresetVSCode, PresetJetBrains)
// for the OS PageZero runs on.
func Preset(name string) (*Keymap, bool) { return PresetFor(name, runtime.GOOS == "darwin") }

// PresetFor returns a built-in keymap for macOS (mac) or for Windows and
// Linux. Its Shortcut texts are those of that OS.
func PresetFor(name string, mac bool) (*Keymap, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", PresetVSCode, "vs code", "code":
		return newKeymapFor(presetBindings(PresetVSCode, mac), mac), true
	case PresetJetBrains, "intellij":
		return newKeymapFor(presetBindings(PresetJetBrains, mac), mac), true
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

// VimAlt returns the command of Alt with a letter while the Vim mode has the
// keyboard: the command whose Ctrl+letter Vim takes and whose Ctrl+Shift+letter
// runs another command (VimShadowed), so it has no key there otherwise. Only
// Windows and Linux (the keymap's own, not the host's) have it. A letter
// with a binding of its own with Alt keeps it, and keymap.toml frees it with
// "Alt+X" = ""; the command then gets Alt+Shift+letter instead, when that key
// is free too (Undo, whose Alt+Z is Word Wrap, is on Alt+Shift+Z).
func (k *Keymap) VimAlt(name key.Name, mods key.Modifiers) (Command, bool) {
	if k.mac || len(name) != 1 || name[0] < 'A' || name[0] > 'Z' || name == "S" {
		return "", false
	}
	if m := k.vimAltMods(name); m == 0 || mods != m {
		return "", false
	}
	shifted, ok := k.byKey[chord{name, key.ModCtrl | key.ModShift}]
	plain, ok2 := k.byKey[chord{name, key.ModCtrl}]
	if ok && ok2 && shifted != plain {
		return plain, true
	}
	return "", false
}

// vimAltMods returns the modifiers VimAlt uses with a letter: Alt, else
// Alt+Shift when Alt+letter has a binding of its own or is freed, else 0
// (neither is free).
func (k *Keymap) vimAltMods(name key.Name) key.Modifiers {
	for _, m := range []key.Modifiers{key.ModAlt, key.ModAlt | key.ModShift} {
		if _, own := k.byKey[chord{name, m}]; !own && !k.freed[chord{name, m}] {
			return m
		}
	}
	return 0
}

// VimAltFilters deliver the keys of VimAlt to the window.
func (k *Keymap) VimAltFilters() []event.Filter {
	var fs []event.Filter
	for c := byte('A'); c <= 'Z'; c++ {
		n := key.Name(string(c))
		m := k.vimAltMods(n)
		if _, ok := k.VimAlt(n, m); ok {
			fs = append(fs, key.Filter{Name: n, Required: m})
		}
	}
	return fs
}

// ShortcutVim is Shortcut while the Vim mode has the keyboard. On Windows and
// Linux Vim takes Ctrl+letter, so a command whose key is Ctrl+letter shows
// the key that runs it there: Ctrl+letter itself when pass says Vim hands
// that key to the IDE (vim.toml "ide_keys"; nil: none), else
// Ctrl+Shift+letter (VimShift), else Alt+letter or Alt+Shift+letter (VimAlt,
// for the commands VimShadowed lists), or no key. Other keys, and macOS, show what Shortcut
// shows.
func (k *Keymap) ShortcutVim(c Command, pass func(key.Name) bool) string {
	bs := k.Keys(c)
	if k.mac || len(bs) == 0 {
		return k.Shortcut(c)
	}
	b := bs[0]
	if b.Modifiers != key.ModCtrl || len(b.Name) != 1 || b.Name == "S" {
		return k.Shortcut(c)
	}
	if n := b.Name[0]; !(n >= 'A' && n <= 'Z' || strings.IndexByte(`[]\^_@`, n) >= 0) {
		return k.Shortcut(c)
	}
	if pass != nil && !b.Local && pass(b.Name) {
		return k.Shortcut(c)
	}
	if got, ok := k.VimShift(b.Name, key.ModCtrl|key.ModShift); ok && got == c {
		return FormatKey(b.Name, key.ModCtrl|key.ModShift, false)
	}
	if m := k.vimAltMods(b.Name); m != 0 {
		if got, ok := k.VimAlt(b.Name, m); ok && got == c {
			return FormatKey(b.Name, m, false)
		}
	}
	return ""
}

// VimShadowed lists the shortcut+letter bindings that VimShift cannot give
// back, because shortcut+Shift+letter runs another command of its own (on
// Windows and Linux VimAlt gives them Alt+letter).
// Ctrl+S is not among them: the Vim mode leaves it to the IDE.
func (k *Keymap) VimShadowed() []Binding {
	var out []Binding
	mod := key.ModCtrl // the keymap's own shortcut key, not the host's
	if k.mac {
		mod = key.ModCommand
	}
	for c := byte('A'); c <= 'Z'; c++ {
		if c == 'S' {
			continue
		}
		name := key.Name(string(c))
		shifted, ok := k.byKey[chord{name, mod | key.ModShift}]
		plain, ok2 := k.byKey[chord{name, mod}]
		if ok && ok2 && shifted != plain {
			out = append(out, Binding{Command: plain, Name: name, Modifiers: mod})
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
		return FormatKey(bs[0].Name, bs[0].Modifiers, k.mac)
	}
	if second, ok := chordHints[c]; ok {
		mac := k.mac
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

// macKeyLabels are the glyphs of keys on macOS (Apple's own menu symbols).
var macKeyLabels = map[key.Name]string{
	key.NameReturn: "⏎", key.NameEnter: "⏎", key.NameTab: "⇥", key.NameEscape: "⎋",
	key.NameUpArrow: "↑", key.NameDownArrow: "↓", key.NameLeftArrow: "←",
	key.NameRightArrow: "→", key.NameHome: "↖", key.NameEnd: "↘",
	key.NamePageUp: "⇞", key.NamePageDown: "⇟", key.NameDeleteForward: "⌦",
	key.NameDeleteBackward: "⌫",
}

// KeyGlyphs lists every rune FormatKey can write on macOS that the Go fonts
// lack; the font in internal/ui/fontglyph must have all of them.
const KeyGlyphs = "⌃⌥⇧⌘⏎⇥⎋↑↓←→↖↘⇞⇟⌦⌫"

// superLabel names the Super modifier on a non-Mac system: the Windows key is
// "Win", elsewhere "Super".
func superLabel(goos string) string {
	if goos == "windows" {
		return "Win+"
	}
	return "Super+"
}

// FormatKey writes a key the way menus show it: "Ctrl+Shift+P" (Win+ or
// Super+ for the Super key, by OS). On macOS it uses the menu glyphs in Apple's order,
// with no plus signs: Control, Option, Shift, Command, then the key.
func FormatKey(name key.Name, mods key.Modifiers, mac bool) string {
	label, ok := keyLabels[name]
	if !ok {
		label = string(name)
	}
	var b strings.Builder
	if mac {
		if g, ok := macKeyLabels[name]; ok {
			label = g
		}
		if mods&key.ModCtrl != 0 {
			b.WriteString("⌃")
		}
		if mods&key.ModAlt != 0 {
			b.WriteString("⌥")
		}
		if mods&key.ModShift != 0 {
			b.WriteString("⇧")
		}
		if mods&(key.ModCommand|key.ModSuper) != 0 {
			b.WriteString("⌘")
		}
		b.WriteString(label)
		return b.String()
	}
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
		b.WriteString(superLabel(runtime.GOOS))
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
# On Linux some keys also have a Ctrl+Alt letter, because desktops take the
# Alt+F-keys (Ctrl+Alt+U Apply Changes, H and R Snapshot Save and Restore,
# I Step Back, M Focus Menu Bar; JetBrains: C Run to Cursor, F Go to
# References). Rebind any key here if your desktop takes it.
#
# Commands (all of them; the command palette shows their names):
# build, rebuild, rebuildAll, run, prg.exportListing, build.comparePackers,
# prg.exportSource, stop, run.ultimate, ultimate.test, ultimate.check,
# run.builtin, debug.builtin, emu.toggle, emu.pause, emu.reset, emu.warp,
# emu.joyPort, emu.mountDisk, emu.mountFolder,
# problems.toggle, hardware.teensyrom, hardware.sdcard, hardware.disk1541,
# hardware.teensyromTest, hardware.driveTest, problems.testsOnly, lsp.restart,
# preview.toggle, preview.optimize, problems.next, memmap.toggle, sid.toggle,
# sid.playPause, sid.stop, sid.hvsc, sid.keyboard, sid.addToProject,
# problems.prev, debug, continue, pause, stepOver, stepInto, stepOut,
# runToCursor, debugToCursor, stepFrame, debug.switchTarget, runToRaster,
# stopOn.brk, stopOn.irq, stopOn.nmi, breakpoint.toggle, debug.panels.toggle,
# debug.stepBack, debug.stepBackOver, debug.runBack, debug.rewind,
# debug.undoLastStep, debug.livePreview, run.applyOnSave, debug.inlineValues,
# snapshot.save, snapshot.restore, snapshot.list, snapshot.rename,
# snapshot.note, snapshot.delete, view.focusDock, view.focusEditor, run.restart,
# vice.toggleSound, run.applyChanges, run.applyChangesJump, stopwatch.reset,
# measure.function, measure.cancel, profile.start, profile.stop,
# profile.snapshot, profile.clear, profile.copyCSV, timeline.capture,
# timeline.cancel, timeline.clear, debug.driveCodeToggle, debug.captureFrame,
# debug.recordCapture, debug.stopCapture, debug.captureVICFrame,
# debug.clearVICFrame, debug.copyVICFrame, coverage.start, coverage.stop,
# coverage.clear, view.coverage, view.scratchpad, scratchpad.run,
# scratchpad.reset, scratchpad.copy, scratchpad.symbols, gfx.editAtCaret,
# gfx.import, gfx.new, gfx.insertBinary, gfx.open, gfx.nextTab, gfx.exportPNG,
# gfx.exportPointers, gfx.d018, gfx.closeTab, gfx.exportPRG, gfx.exportC,
# gfx.exportAsm, gfx.exportBins, gfx.newTiles, gfx.newFLI, gfx.convertFLI,
# gfx.shiftLeft, gfx.shiftRight, gfx.shiftUp, gfx.shiftDown, gfx.colourNext,
# gfx.colourPrev, gfx.multicolour, tools.table, tools.gradient, tools.text,
# tools.scroller, tools.calc, tools.animTable, tools.mux, tools.hex,
# tools.disasm, tools.lint, tools.lintClear, test.run, test.clear,
# test.recordGame, test.stopRecording, test.addAssertion, file.new,
# file.newProject, file.newDisk, file.open, file.openFolder, file.openRecent,
# file.prgToProject, file.save, file.saveAs, file.saveAll, file.reload,
# file.close, file.closeAll, file.closeFolder, project.trust, project.untrust,
# file.exit, edit.undo, edit.redo, edit.cut, edit.copy, edit.paste,
# edit.selectAll, edit.addNextOccurrence, edit.selectAllOccurrences,
# edit.addCaretAbove, edit.addCaretBelow, edit.collapseCarets,
# edit.moveLineUp, edit.moveLineDown, edit.duplicateLineUp,
# edit.duplicateLineDown,
# edit.insertSnippet, edit.openSnippets, edit.toggleBookmark,
# edit.nameBookmark, edit.clearBookmarks, view.bookmarks, go.nextBookmark,
# go.prevBookmark, edit.find, edit.replace, edit.findNext, edit.findPrev,
# edit.findSelectAll, edit.findCase, edit.findWord, edit.findRegex,
# edit.findInSelection, edit.findPreserveCase, edit.findInFiles,
# edit.replaceInFiles, view.explorer, view.palette, view.splitRight,
# view.splitDown, view.closeGroup, view.group1, view.group2, view.group3,
# view.group4, view.menu, view.toolbar, view.fold, view.unfold, view.foldAll,
# view.unfoldAll, view.foldComments, view.minimap, view.wordWrap,
# view.asmInfo, view.gitMarkers, view.stickyScroll, view.breadcrumbs,
# go.breadcrumbs, view.languageEn, view.languagePl, theme.system,
# theme.pagezeroDark, theme.pagezeroLight, theme.solarizedDark,
# theme.solarizedLight, theme.gruvboxDark, theme.nord, theme.c64,
# view.pixelFont, view.petsciiGlyphs, edit.petsciiKeys, edit.petsciiPicker,
# edit.format, edit.rename, edit.undoBulk, edit.undoDelete, edit.vim,
# edit.autoNumber, view.inlayHints, git.compare, go.quickOpen, go.line,
# go.address, go.basicLine, go.symbol, go.definition, go.references,
# go.refNext, go.refPrev, tab.next, tab.prev, tab.orderNext, tab.orderPrev,
# help.about, help.keymap, help.symbol, help.toggle, help.insertExample,
# help.guidance, help.resetHints, help.tutorials, help.nextStep,
# help.examples, help.encyclopedia, help.routines, view.notifyFocus,
# view.notifyDismiss, edit.contextMenu, edit.quickFix, file.localHistory,
# file.localHistoryRestore, file.localHistoryCompare, file.localHistoryCopy,
# file.localHistorySaveAs, file.clearLocalHistory, debug.panel.regs,
# debug.panel.variables, debug.panel.stack, debug.panel.disasm,
# debug.panel.locals, debug.panel.vars, debug.panel.watch, debug.panel.memory,
# debug.panel.screen, debug.panel.gfx, debug.panel.heat, debug.panel.io,
# debug.panel.sid, debug.panel.vic, debug.panel.profile, debug.panel.timeline,
# debug.panel.coverage, debug.panel.history, debug.panel.rewind,
# debug.panel.snapshots, debug.panel.points, debug.panelGroup.1,
# debug.panelGroup.2, debug.panelGroup.3, debug.panelGroup.4,
# debug.panelGroup.5, view.flow, flow.refresh, git.toggle, git.refresh,
# git.commit, git.toggleAmend, git.stageAll, git.unstageAll, git.fetch,
# git.pull, git.push, git.branches, git.newBranch, git.history, git.merge,
# git.tags, git.newTag, git.pushTags, git.stash, git.stashes, git.stageHunk,
# git.unstageHunk, git.discardHunk, git.nextConflict, git.prevConflict,
# git.acceptCurrent, git.acceptIncoming, git.acceptBoth, git.init,
# git.continue, git.abort, git.clone, git.rebase, git.submodules,
# git.submodulesUpdate, git.toggleVisualDiff, git.nextAssetChange,
# git.prevAssetChange, edit.macroRecord, edit.macroPlay, edit.macroPlayN,
# edit.macroSave, edit.macroRun, edit.macroManage, music.toggle, sfx.toggle,
# music.add, music.include, music.player, music.relocate, music.tracker,
# music.export, music.sidchips, sfx.export, project.export, project.import,
# project.portability, project.portabilityFix, settings.open, scripts.reload,
# scripts.show, scripts.new, view.varsMap, project.allocateVars,
# project.newVarsFile, debug.frameXray, xray.refresh, tools.window, machine.menu, file.importProject,
# view.basicCost, basicProfile.start, basicProfile.stop, basicProfile.clear,
# view.basicProfile
`

// ParseKeymap builds a keymap from the text of keymap.toml. An entry it
// cannot use (an unknown command or key) is skipped and described in the
// second result; the rest of the file still applies.
func ParseKeymap(data []byte) (*Keymap, []string, error) {
	var f KeymapFile
	md, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&f)
	if err != nil {
		return DefaultKeymap(), nil, fmt.Errorf("keymap: %w", err)
	}
	k, ok := Preset(f.Preset)
	var warn []string
	seen := map[string]bool{}
	for _, u := range md.Undecoded() {
		if top := u[0]; !seen[top] {
			seen[top] = true
			warn = append(warn, fmt.Sprintf("unknown key or table %q", top))
		}
	}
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
		cmd := Canonical(Command(strings.TrimSpace(f.Keys[s])))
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
	if len(warn) > maxKeymapWarnings {
		n := len(warn) - maxKeymapWarnings
		warn = append(warn[:maxKeymapWarnings:maxKeymapWarnings], fmt.Sprintf("and %d more", n))
	}
	return k, warn, nil
}

// maxKeymapWarnings caps the warnings ParseKeymap lists; a file full of bad
// entries would otherwise give thousands.
const maxKeymapWarnings = 50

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
	f, err := fsutil.OpenRegular(path)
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

// Format is the text of a key in this keymap's platform (Cmd on macOS,
// Ctrl elsewhere for key.ModShortcut), for keys that belong to no command,
// such as the graphics editors' own.
func (k *Keymap) Format(name key.Name, mods key.Modifiers) string {
	return FormatKey(name, mods, k.mac)
}

// recordKey and recordMods are the key of Record Game Test: Alt+Shift+W, and
// on a Mac Cmd+Alt+Shift+C (Cmd+Alt+W is AppKit's Close All, which an app
// never sees).
func recordKey(mac bool) key.Name {
	if mac {
		return "C"
	}
	return "W"
}

func recordMods(mac bool) key.Modifiers {
	if mac {
		return cmd | alt | shift
	}
	return alt | shift
}

func soundKey(mac bool) key.Name {
	if mac {
		return "M"
	}
	return "E"
}
