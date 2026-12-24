// Package ide holds the logic of the IDE shell that needs no window: command
// identifiers and key bindings, finding the project of a file, and the state
// machine that builds and runs in the background. The Gio code in package ui
// only draws and forwards events, so everything here is tested headlessly.
package ide

import (
	"slices"
	"strings"
)

// Command is the identifier of an action. Identifiers are never translated,
// so key maps and config files work in every language.
type Command string

// TitleKey is the message ID of the command's title (menu item, palette
// row): "cmd_" and the identifier with dots turned into underscores.
func (c Command) TitleKey() string {
	return "cmd_" + strings.ReplaceAll(string(c), ".", "_")
}

// The commands of the IDE shell.
const (
	CmdBuild Command = "build"
	// CmdRebuild builds the current target again even when nothing changed
	// (it ignores the incremental build cache); CmdRebuildAll does that for
	// every target of the project.
	CmdRebuild    Command = "rebuild"
	CmdRebuildAll Command = "rebuildAll"
	CmdRun        Command = "run"
	// CmdPrgExportListing and CmdPrgExportSource export the BASIC listing
	// and the disassembly of the .prg inspector as source files.
	CmdPrgExportListing Command = "prg.exportListing"
	// CmdBuildComparePackers builds the target once, packs it with every
	// installed packer and lists size and unpacking time of each.
	CmdBuildComparePackers Command = "build.comparePackers"
	CmdPrgExportSource     Command = "prg.exportSource"
	CmdStop                Command = "stop"
	// CmdRunUltimate builds and sends the program to the Ultimate of the
	// settings; CmdTestUltimate only checks the connection.
	CmdRunUltimate  Command = "run.ultimate"
	CmdTestUltimate Command = "ultimate.test"
	// CmdCheckUltimate resets the Ultimate, runs a tiny program on it and
	// confirms through the API that it ran.
	CmdCheckUltimate  Command = "ultimate.check"
	CmdToggleProblems Command = "problems.toggle"
	// Real hardware (hardware.go): send to a TeensyROM, copy to a card
	// folder, write a .d64 to a 1541, and test the two connections.
	CmdHWTeensyROM     Command = "hardware.teensyrom"
	CmdHWSDCard        Command = "hardware.sdcard"
	CmdHWDisk1541      Command = "hardware.disk1541"
	CmdHWTeensyROMTest Command = "hardware.teensyromTest"
	CmdHWDriveTest     Command = "hardware.driveTest"
	// CmdLSPRestart starts the C language server again (after it stopped).
	CmdLSPRestart Command = "lsp.restart"
	// CmdProblemsTestsOnly shows only the test results in the Problems panel.
	CmdProblemsTestsOnly Command = "problems.testsOnly"
	CmdTogglePreview     Command = "preview.toggle"
	// CmdPreviewOptimize opens the menu of optimisation levels of the 6502
	// panel of a C file.
	CmdPreviewOptimize Command = "preview.optimize"
	CmdNextProblem     Command = "problems.next"
	CmdToggleMemMap    Command = "memmap.toggle"

	// The SID panel: show or hide it, play or pause the tune, stop it, and
	// show it on the HVSC browser or the SID keyboard. They have no default
	// key.
	CmdToggleSID       Command = "sid.toggle"
	CmdSIDPlayPause    Command = "sid.playPause"
	CmdSIDStop         Command = "sid.stop"
	CmdSIDHVSC         Command = "sid.hvsc"
	CmdSIDKeyboard     Command = "sid.keyboard"
	CmdSIDAddToProject Command = "sid.addToProject"
	CmdPrevProblem     Command = "problems.prev"

	// The debugger. CmdDebug starts a debug session, or continues a stopped
	// one: F5 does both, like the VS Code preset. The others work on the
	// running session and do nothing without one.
	CmdDebug       Command = "debug"
	CmdContinue    Command = "continue"
	CmdPause       Command = "pause"
	CmdStepOver    Command = "stepOver"
	CmdStepInto    Command = "stepInto"
	CmdStepOut     Command = "stepOut"
	CmdRunToCursor Command = "runToCursor"
	// CmdDebugToCursor starts a debug session that stops at the caret line:
	// a one-shot breakpoint, taken away when it is hit.
	CmdDebugToCursor Command = "debugToCursor"
	CmdStepFrame     Command = "stepFrame"
	// CmdDebugSwitchTarget switches the debugger between the computer and
	// the disk drives (drive code, see debugger/drive.go).
	CmdDebugSwitchTarget Command = "debug.switchTarget"
	CmdRunToRaster       Command = "runToRaster"
	CmdStopOnBRK         Command = "stopOn.brk"
	CmdStopOnIRQ         Command = "stopOn.irq"
	CmdStopOnNMI         Command = "stopOn.nmi"
	CmdToggleBreakpoint  Command = "breakpoint.toggle"
	CmdToggleDebugDock   Command = "debug.panels.toggle"

	// Reverse debugging (docs/reverse-debugging.md): one instruction back (one
	// BASIC line in BASIC), back over a subroutine that just returned, back to
	// the caret's line or a breakpoint, and the Rewind tab of the dock.
	CmdStepBack     Command = "debug.stepBack"
	CmdStepBackOver Command = "debug.stepBackOver"
	CmdRunBack      Command = "debug.runBack"
	CmdRewindList   Command = "debug.rewind"
	// CmdUndoLastStep goes back to the stop before the current one, however
	// far the last step went.
	CmdUndoLastStep Command = "debug.undoLastStep"

	// CmdLivePreview turns the live preview of the Memory and Screen tabs on
	// or off ([debug] live_preview); CmdApplyOnSave turns Apply Changes on
	// every save of a project file on or off ([run] hot_reload_on_save).
	// Neither has a default key.
	CmdLivePreview Command = "debug.livePreview"
	CmdApplyOnSave Command = "run.applyOnSave"

	// CmdInlineValues shows or hides the values of the registers and
	// addresses a source line uses, at the end of the line, while the
	// program is stopped ([debug] inline_values). No default key.
	CmdInlineValues Command = "debug.inlineValues"

	// The snapshot commands save the state of VICE under a time stamp,
	// restore the newest one, and show the list (a tab of the debug dock).
	CmdSnapshotSave    Command = "snapshot.save"
	CmdSnapshotRestore Command = "snapshot.restore"
	CmdSnapshotList    Command = "snapshot.list"

	// The rename, note and delete commands act on the snapshot selected in
	// the Snapshots tab of the debug dock. No default keys: F2, Shift+F2 and
	// Delete do the same inside the tab.
	CmdSnapshotRename Command = "snapshot.rename"
	CmdSnapshotNote   Command = "snapshot.note"
	CmdSnapshotDelete Command = "snapshot.delete"

	// CmdFocusDock moves the keyboard into the debug dock (the tab that is
	// shown); CmdFocusEditor gives it back to the editor. No default keys.
	CmdFocusDock   Command = "view.focusDock"
	CmdFocusEditor Command = "view.focusEditor"

	// CmdRestartProgram builds the current sources, resets the emulator and
	// runs the new build (under the debugger too); CmdToggleViceSound mutes
	// or unmutes VICE. Restart has keys (Ctrl+Shift+F5 or Ctrl+F5, and
	// Cmd+Alt+Shift+. on a Mac), the sound toggle none.
	CmdRestartProgram  Command = "run.restart"
	CmdToggleViceSound Command = "vice.toggleSound"
	// CmdApplyChanges rebuilds and writes only the changed bytes into the
	// running program and refuses an unsafe change (the user may then choose
	// Restart Program); CmdApplyChangesJump asks where to continue. They
	// replaced Hot Reload (see commandAliases).
	CmdApplyChanges     Command = "run.applyChanges"
	CmdApplyChangesJump Command = "run.applyChangesJump"

	// The cycle stopwatch: CmdStopwatchReset zeroes it, CmdMeasureFunction
	// measures the function at the caret (or the selected call-stack row) and
	// CmdMeasureCancel ends a measurement under way. They have no default key.
	CmdStopwatchReset  Command = "stopwatch.reset"
	CmdMeasureFunction Command = "measure.function"
	CmdMeasureCancel   Command = "measure.cancel"

	// The profiler: start and stop it (the stop shows the heat map and the
	// hottest routines), read what it found so far, drop the result, and
	// record the raster timeline. They work on the running debug session and
	// have no default key.
	CmdProfileStart    Command = "profile.start"
	CmdProfileStop     Command = "profile.stop"
	CmdProfileSnapshot Command = "profile.snapshot"
	CmdProfileClear    Command = "profile.clear"
	CmdProfileCopyCSV  Command = "profile.copyCSV"
	CmdTimelineCapture Command = "timeline.capture"
	CmdTimelineCancel  Command = "timeline.cancel"
	CmdTimelineClear   Command = "timeline.clear"

	// CmdDriveCodeToggle marks the file in the editor as drive code of the
	// project ([debug] drive_code in pagezero.toml: assembled for the 1541's
	// CPU), or unmarks it. It has no default key.
	CmdDriveCodeToggle Command = "debug.driveCodeToggle"

	// CmdCaptureFrame records the raster timeline and the VIC-II register
	// writes of a frame, one after the other. It has no default key.
	CmdCaptureFrame Command = "debug.captureFrame"

	// CmdRecordCapture asks how long and how fast, then records the running
	// program as an animated GIF or a PNG sequence in the background;
	// CmdStopCapture ends the recording early and keeps what was captured.
	// They have no default key.
	CmdRecordCapture Command = "debug.recordCapture"
	CmdStopCapture   Command = "debug.stopCapture"

	// The VIC-II frame view: record one frame of VIC register writes and
	// show them per raster line with the code that made them; drop the
	// result; copy it as text. They have no default key.
	CmdCaptureVICFrame Command = "debug.captureVICFrame"
	CmdVICClear        Command = "debug.clearVICFrame"
	CmdVICCopy         Command = "debug.copyVICFrame"

	// Code coverage: start a run, stop it (which reads which instructions
	// ran and marks the lines in the gutter), drop the result, and show or
	// hide the gutter markers. They have no default key.
	CmdCoverageStart Command = "coverage.start"
	CmdCoverageStop  Command = "coverage.stop"
	CmdCoverageClear Command = "coverage.clear"
	CmdViewCoverage  Command = "view.coverage"

	// The 6502 scratchpad: show or hide it, run what is typed in it, reset
	// its machine, copy the entries as source and use the project's labels.
	// They have no default key.
	CmdViewScratchpad    Command = "view.scratchpad"
	CmdScratchpadRun     Command = "scratchpad.run"
	CmdScratchpadReset   Command = "scratchpad.reset"
	CmdScratchpadCopy    Command = "scratchpad.copy"
	CmdScratchpadSymbols Command = "scratchpad.symbols"

	// The graphics editors: edit the data block at the caret, import a
	// picture, open a graphics file, and switch between the open editors and
	// the code. CmdGfxNextTab and CmdGfxCloseTab are the tab commands under
	// their old names and have no default key.
	CmdGfxEditAtCaret  Command = "gfx.editAtCaret"
	CmdGfxImport       Command = "gfx.import"
	CmdGfxNew          Command = "gfx.new"
	CmdGfxInsertBinary Command = "gfx.insertBinary"
	CmdGfxOpen         Command = "gfx.open"
	CmdGfxNextTab      Command = "gfx.nextTab"
	CmdGfxExportPNG    Command = "gfx.exportPNG"
	// CmdGfxExportPointers writes the sprite pointer table of a sprite set.
	CmdGfxExportPointers Command = "gfx.exportPointers"
	// CmdGfxD018 works out the $D018 value for a character set and screen address.
	CmdGfxD018     Command = "gfx.d018"
	CmdGfxCloseTab Command = "gfx.closeTab"
	// The runnable program, the C source and the .bin files of an asset, and
	// new tile/map and FLI pictures.
	CmdGfxExportPRG  Command = "gfx.exportPRG"
	CmdGfxExportC    Command = "gfx.exportC"
	CmdGfxExportAsm  Command = "gfx.exportAsm"
	CmdGfxExportBins Command = "gfx.exportBins"
	CmdGfxNewTiles   Command = "gfx.newTiles"
	CmdGfxNewFLI     Command = "gfx.newFLI"
	CmdGfxConvertFLI Command = "gfx.convertFLI"

	// The controls of the graphics editors that were mouse only: shift the
	// picture, step the colour of the chosen slot, toggle multicolour.
	CmdGfxShiftLeft  Command = "gfx.shiftLeft"
	CmdGfxShiftRight Command = "gfx.shiftRight"
	CmdGfxShiftUp    Command = "gfx.shiftUp"
	CmdGfxShiftDown  Command = "gfx.shiftDown"
	CmdGfxColourNext Command = "gfx.colourNext"
	CmdGfxColourPrev Command = "gfx.colourPrev"
	CmdGfxMulti      Command = "gfx.multicolour"

	// The built-in tools of the Tools menu. The first four open a dialog;
	// CmdToolHex and CmdToolDisasm open a file in the hex or the disassembly
	// view; CmdToolLint checks the shown assembler file for slow code and
	// CmdToolLintClear removes its findings from the Problems panel.
	CmdToolTable    Command = "tools.table"
	CmdToolGradient Command = "tools.gradient"
	CmdToolText     Command = "tools.text"
	CmdToolScroller Command = "tools.scroller"
	CmdToolCalc     Command = "tools.calc"
	// CmdToolAnimTable and CmdToolMux are the sprite code generators: the
	// frame table of an animation of the shown sprite set, and a multiplexer
	// skeleton. The pointer table of a sprite set is CmdGfxExportPointers.
	CmdToolAnimTable Command = "tools.animTable"
	CmdToolMux       Command = "tools.mux"
	CmdToolHex       Command = "tools.hex"
	CmdToolDisasm    Command = "tools.disasm"
	CmdToolLint      Command = "tools.lint"
	CmdToolLintClear Command = "tools.lintClear"

	// CmdAsmTestRun runs the 6502 unit tests (the "; @test" directives of
	// the program's sources) on the built-in CPU core, without VICE, and
	// lists the results in the Problems panel; CmdAsmTestClear removes them.
	CmdAsmTestRun   Command = "test.run"
	CmdAsmTestClear Command = "test.clear"

	// The recorded-input game tests (package gametest). Run 6502 Tests also
	// replays the tests/*.gametest.toml files of the project. Record Game
	// starts the built program in VICE and records the play; Stop Recording
	// ends it and writes the test file; Add Assertion adds a check of the
	// current screen to the recording.
	CmdGameTestRecord    Command = "test.recordGame"
	CmdGameTestStop      Command = "test.stopRecording"
	CmdGameTestAddAssert Command = "test.addAssertion"

	// The File menu.
	CmdFileNew        Command = "file.new"
	CmdFileNewProject Command = "file.newProject"
	// CmdFileNewDisk makes an empty formatted disk image in the project.
	CmdFileNewDisk    Command = "file.newDisk"
	CmdFileOpen       Command = "file.open"
	CmdFileOpenFolder Command = "file.openFolder"
	// CmdFileOpenRecent lists the recent folders and files in the palette.
	CmdFileOpenRecent Command = "file.openRecent"
	// CmdFilePrgToProject turns a .prg file into an editable project.
	CmdFilePrgToProject Command = "file.prgToProject"
	CmdFileSave         Command = "file.save"
	CmdFileSaveAs       Command = "file.saveAs"
	CmdFileSaveAll      Command = "file.saveAll"
	// CmdFileReload takes the file of the shown tab from disk again.
	CmdFileReload   Command = "file.reload"
	CmdFileClose    Command = "file.close"
	CmdFileCloseAll Command = "file.closeAll"
	// CmdFileCloseFolder closes the open folder (the project) and leaves the
	// IDE in its no-folder state. Nothing is deleted on disk.
	CmdFileCloseFolder Command = "file.closeFolder"
	// CmdTrustFolder and CmdUntrustFolder add the project folder to the
	// user's trusted folders and take it off (see settings.Trust).
	CmdTrustFolder   Command = "project.trust"
	CmdUntrustFolder Command = "project.untrust"
	CmdFileExit      Command = "file.exit"

	// The Edit and Selection menus act on the focused editor.
	CmdEditUndo      Command = "edit.undo"
	CmdEditRedo      Command = "edit.redo"
	CmdEditCut       Command = "edit.cut"
	CmdEditCopy      Command = "edit.copy"
	CmdEditPaste     Command = "edit.paste"
	CmdEditSelectAll Command = "edit.selectAll"

	// Multiple carets, in the Selection menu. The keys of most of them are
	// handled by the editor itself (see view.Editor), so they are local
	// bindings.
	CmdEditAddNextOccurrence    Command = "edit.addNextOccurrence"
	CmdEditSelectAllOccurrences Command = "edit.selectAllOccurrences"
	CmdEditAddCaretAbove        Command = "edit.addCaretAbove"
	CmdEditAddCaretBelow        Command = "edit.addCaretBelow"
	CmdEditCollapseCarets       Command = "edit.collapseCarets"

	// Move and duplicate the lines the carets touch. The move keys and the
	// Mac duplicate keys are handled by the editor itself (local bindings);
	// elsewhere the duplicate keys are global.
	CmdEditMoveLineUp        Command = "edit.moveLineUp"
	CmdEditMoveLineDown      Command = "edit.moveLineDown"
	CmdEditDuplicateLineUp   Command = "edit.duplicateLineUp"
	CmdEditDuplicateLineDown Command = "edit.duplicateLineDown"

	// CmdEditInsertSnippet lists the snippets of the file's language and
	// inserts the chosen one; CmdEditOpenSnippets opens (and first makes) the
	// user's snippet file of that language.
	CmdEditInsertSnippet Command = "edit.insertSnippet"
	CmdEditOpenSnippets  Command = "edit.openSnippets"

	// Bookmarks: CmdEditToggleBookmark marks the caret's line or takes the
	// mark away, CmdEditNameBookmark does the same with a name asked for,
	// CmdEditClearBookmarks removes them all (with an Undo), CmdViewBookmarks
	// shows the list, and CmdGoNextBookmark and CmdGoPrevBookmark jump through
	// the bookmarks of all files, round the ends.
	CmdEditToggleBookmark Command = "edit.toggleBookmark"
	CmdEditNameBookmark   Command = "edit.nameBookmark"
	CmdEditClearBookmarks Command = "edit.clearBookmarks"
	CmdViewBookmarks      Command = "view.bookmarks"
	CmdGoNextBookmark     Command = "go.nextBookmark"
	CmdGoPrevBookmark     Command = "go.prevBookmark"

	// Find and replace. The find bar works on the shown editor; the two "in
	// files" commands search the project folder.
	CmdEditFind             Command = "edit.find"
	CmdEditReplace          Command = "edit.replace"
	CmdEditFindNext         Command = "edit.findNext"
	CmdEditFindPrev         Command = "edit.findPrev"
	CmdEditFindSelectAll    Command = "edit.findSelectAll"
	CmdEditFindCase         Command = "edit.findCase"
	CmdEditFindWord         Command = "edit.findWord"
	CmdEditFindRegex        Command = "edit.findRegex"
	CmdEditFindInSelection  Command = "edit.findInSelection"
	CmdEditFindPreserveCase Command = "edit.findPreserveCase"
	CmdEditFindInFiles      Command = "edit.findInFiles"
	CmdEditReplaceInFiles   Command = "edit.replaceInFiles"

	// The View menu.
	CmdViewExplorer   Command = "view.explorer"
	CmdViewPalette    Command = "view.palette"
	CmdViewSplitRight Command = "view.splitRight"
	CmdViewSplitDown  Command = "view.splitDown"
	CmdViewCloseGroup Command = "view.closeGroup"
	CmdViewGroup1     Command = "view.group1"
	CmdViewGroup2     Command = "view.group2"
	CmdViewGroup3     Command = "view.group3"
	CmdViewGroup4     Command = "view.group4"
	CmdViewMenu       Command = "view.menu"
	// CmdViewToolbar shows or hides the main toolbar (the session keeps
	// it); during a debug session the toolbar shows anyway.
	CmdViewToolbar Command = "view.toolbar"

	// Folding and the minimap, in the View menu. Fold and unfold work on the
	// caret's line; the two "all" commands are the Ctrl+K chords of the editor.
	CmdViewFold      Command = "view.fold"
	CmdViewUnfold    Command = "view.unfold"
	CmdViewFoldAll   Command = "view.foldAll"
	CmdViewUnfoldAll Command = "view.unfoldAll"
	// CmdViewFoldComments collapses every run of comment lines.
	CmdViewFoldComments Command = "view.foldComments"
	CmdViewMinimap      Command = "view.minimap"
	// CmdViewWordWrap turns soft word wrap on or off in the focused view
	// (each tab keeps its own; the session remembers it).
	CmdViewWordWrap Command = "view.wordWrap"
	// CmdViewAsmInfo shows or hides the address, cycles and bytes columns
	// of the gutter in assembler files.
	CmdViewAsmInfo Command = "view.asmInfo"
	// CmdViewGitMarkers shows or hides the change markers relative to git
	// HEAD in the gutter.
	CmdViewGitMarkers Command = "view.gitMarkers"
	// CmdViewStickyScroll pins the header lines of the enclosing scopes at
	// the top of the editor; CmdViewBreadcrumbs shows the bar with the file
	// path and the scope chain above the text; CmdGoBreadcrumbs puts the
	// keyboard on that bar (no default key).
	CmdViewStickyScroll Command = "view.stickyScroll"
	CmdViewBreadcrumbs  Command = "view.breadcrumbs"
	CmdGoBreadcrumbs    Command = "go.breadcrumbs"
	// CmdViewLanguageEn and CmdViewLanguagePl switch the interface language
	// at once and write it to "[ui] language" in the settings file.
	CmdViewLanguageEn Command = "view.languageEn"
	CmdViewLanguagePl Command = "view.languagePl"
	// The theme commands switch the colour theme at once and write it to
	// "[ui] theme" in the settings file; ThemeCommands pairs them with the
	// theme IDs.
	// CmdThemeSystem follows the light or dark look of the system.
	CmdThemeSystem         Command = "theme.system"
	CmdThemePageZeroDark   Command = "theme.pagezeroDark"
	CmdThemePageZeroLight  Command = "theme.pagezeroLight"
	CmdThemeSolarizedDark  Command = "theme.solarizedDark"
	CmdThemeSolarizedLight Command = "theme.solarizedLight"
	CmdThemeGruvboxDark    Command = "theme.gruvboxDark"
	CmdThemeNord           Command = "theme.nord"
	CmdThemeC64            Command = "theme.c64"
	// CmdViewPixelFont draws the editor text with the built-in C64-style
	// font; CmdViewPetsciiGlyphs shows PETSCII escapes and letters in strings
	// as C64 characters.
	CmdViewPixelFont     Command = "view.pixelFont"
	CmdViewPetsciiGlyphs Command = "view.petsciiGlyphs"
	// CmdEditPetsciiKeys turns the C64 keyboard on (Ctrl+1..8 colours,
	// Alt+letter CBM graphics, Alt+Shift+letter shifted graphics);
	// CmdEditPetsciiPicker opens the palette of every PETSCII code;
	// CmdEditFormat formats the file (assembler columns, BASIC).
	CmdEditPetsciiKeys   Command = "edit.petsciiKeys"
	CmdEditPetsciiPicker Command = "edit.petsciiPicker"
	CmdEditFormat        Command = "edit.format"
	// CmdEditRename renames the symbol at the caret in all the files of the
	// program (assembly and C).
	CmdEditRename Command = "edit.rename"
	// CmdEditUndoBulk puts back the files of the last Replace in Files or
	// Rename Symbol (the buffers and the files rewritten on disk).
	CmdEditUndoBulk Command = "edit.undoBulk"
	// CmdEditUndoDelete brings back the last file or folder that Delete in the
	// explorer moved to the trash (a few are remembered).
	CmdEditUndoDelete Command = "edit.undoDelete"
	// CmdEditVim turns the Vim mode on or off (the [editor] vim setting).
	CmdEditVim Command = "edit.vim"
	// CmdEditAutoNumber turns the automatic BASIC line numbers on or off
	// (the [editor] auto_number setting).
	CmdEditAutoNumber Command = "edit.autoNumber"
	// CmdViewInlayHints shows or hides the inlay hints after the lines.
	CmdViewInlayHints Command = "view.inlayHints"
	// CmdGitCompare opens a read-only view of the file at HEAD beside the
	// buffer, with the differences marked.
	CmdGitCompare Command = "git.compare"

	// The Go menu.
	CmdGoQuickOpen Command = "go.quickOpen"
	CmdGoLine      Command = "go.line"
	// CmdGoAddress asks for an address ($c000, any notation) and goes to the
	// source line that produced it; CmdGoBasicLine asks for a BASIC line
	// number and goes to it; CmdGoSymbol (Ctrl+T) lists the symbols of the
	// file and the project.
	CmdGoAddress   Command = "go.address"
	CmdGoBasicLine Command = "go.basicLine"
	CmdGoSymbol    Command = "go.symbol"
	// CmdGoDefinition goes to the definition of the line number, label or name
	// at the caret; CmdGoReferences lists where it is used.
	CmdGoDefinition Command = "go.definition"
	CmdGoReferences Command = "go.references"
	// CmdGoRefNext and CmdGoRefPrev jump to the next or previous use in the
	// References panel (they have no key: F4 belongs to the graphics editors).
	CmdGoRefNext Command = "go.refNext"
	CmdGoRefPrev Command = "go.refPrev"
	CmdTabNext   Command = "tab.next"
	CmdTabPrev   Command = "tab.prev"
	// CmdTabOrderNext and CmdTabOrderPrev step through the tabs in the order
	// of the tab strip, wrapping around (CmdTabNext and CmdTabPrev go by
	// recent use).
	CmdTabOrderNext Command = "tab.orderNext"
	CmdTabOrderPrev Command = "tab.orderPrev"

	// The Help menu. CmdHelpSymbol (F1) opens the documentation of what is
	// at the caret in the help panel: the memory cell of an address, else the
	// language's own help; CmdToggleHelp shows or hides that panel.
	CmdHelpAbout  Command = "help.about"
	CmdHelpKeymap Command = "help.keymap"
	CmdHelpSymbol Command = "help.symbol"
	CmdToggleHelp Command = "help.toggle"
	// CmdHelpInsertExample pastes the example of the help page at the caret.
	CmdHelpInsertExample Command = "help.insertExample"
	// CmdHelpGuidance turns the hint strip on or off; CmdHelpResetHints
	// shows the hints hidden for good again; CmdHelpTutorials opens the
	// interactive tutorials in the side panel.
	CmdHelpGuidance   Command = "help.guidance"
	CmdHelpResetHints Command = "help.resetHints"
	CmdHelpTutorials  Command = "help.tutorials"
	// CmdHelpNextStep says the next step of the usual way (project, code,
	// build, run, debug) and offers to do it.
	CmdHelpNextStep Command = "help.nextStep"
	// CmdHelpExamples opens the Examples window.
	CmdHelpExamples Command = "help.examples"
	// CmdHelpEncyclopedia opens the Encyclopedia window.
	CmdHelpEncyclopedia Command = "help.encyclopedia"
	// CmdHelpRoutines opens the Game Routines window.
	CmdHelpRoutines Command = "help.routines"

	// CmdNotifyFocus gives the notifications (toasts) the keyboard;
	// CmdNotifyDismiss closes them all.
	CmdNotifyFocus   Command = "view.notifyFocus"
	CmdNotifyDismiss Command = "view.notifyDismiss"

	// CmdEditContextMenu opens the editor's context menu at the caret (the
	// keyboard way to a right click).
	CmdEditContextMenu Command = "edit.contextMenu"
	// CmdQuickFix opens the quick fixes of the problem at the caret (the
	// BASIC assistant's), like a click on the lightbulb of the line.
	CmdQuickFix Command = "edit.quickFix"

	// Local history: CmdFileLocalHistory lists the kept versions of the
	// shown file (see package localhist). Restore, Compare and Copy act on
	// the version selected there; CmdFileClearLocalHistory deletes the whole
	// history after a question.
	CmdFileLocalHistory      Command = "file.localHistory"
	CmdLocalHistoryRestore   Command = "file.localHistoryRestore"
	CmdLocalHistoryCompare   Command = "file.localHistoryCompare"
	CmdLocalHistoryCopy      Command = "file.localHistoryCopy"
	CmdLocalHistorySaveAs    Command = "file.localHistorySaveAs"
	CmdFileClearLocalHistory Command = "file.clearLocalHistory"
)

// AllCommands lists every command in the order the palette shows them when
// nothing is typed.
var AllCommands = []Command{
	CmdFileNew, CmdFileNewProject, CmdFileNewDisk, CmdFileOpen, CmdFileOpenFolder, CmdFileOpenRecent, CmdFilePrgToProject, CmdFileCloseFolder, CmdFileSave, CmdFileSaveAs, CmdFileSaveAll, CmdFileReload, CmdFileClose, CmdFileCloseAll, CmdTrustFolder, CmdUntrustFolder, CmdFileExit,
	CmdEditUndo, CmdEditRedo, CmdEditCut, CmdEditCopy, CmdEditPaste, CmdEditSelectAll,
	CmdEditFind, CmdEditReplace, CmdEditFindNext, CmdEditFindPrev, CmdEditFindSelectAll,
	CmdEditFindCase, CmdEditFindWord, CmdEditFindRegex, CmdEditFindInSelection, CmdEditFindPreserveCase, CmdEditFindInFiles, CmdEditReplaceInFiles,
	CmdEditAddNextOccurrence, CmdEditSelectAllOccurrences, CmdEditAddCaretAbove, CmdEditAddCaretBelow, CmdEditCollapseCarets, CmdEditMoveLineUp, CmdEditMoveLineDown, CmdEditDuplicateLineUp, CmdEditDuplicateLineDown, CmdEditInsertSnippet, CmdEditOpenSnippets,
	CmdEditToggleBookmark, CmdEditNameBookmark, CmdEditClearBookmarks, CmdViewBookmarks,
	CmdFileLocalHistory, CmdLocalHistoryRestore, CmdLocalHistoryCompare, CmdLocalHistoryCopy, CmdLocalHistorySaveAs, CmdFileClearLocalHistory,
	CmdViewExplorer, CmdViewPalette, CmdViewSplitRight, CmdViewSplitDown, CmdViewCloseGroup,
	CmdViewGroup1, CmdViewGroup2, CmdViewGroup3, CmdViewGroup4, CmdViewMenu, CmdViewToolbar,
	CmdViewFold, CmdViewUnfold, CmdViewFoldAll, CmdViewUnfoldAll, CmdViewFoldComments, CmdViewMinimap, CmdViewWordWrap, CmdViewAsmInfo, CmdViewGitMarkers, CmdViewStickyScroll, CmdViewBreadcrumbs, CmdGoBreadcrumbs, CmdViewLanguageEn, CmdViewLanguagePl,
	CmdThemeSystem, CmdThemePageZeroDark, CmdThemePageZeroLight, CmdThemeSolarizedDark, CmdThemeSolarizedLight, CmdThemeGruvboxDark, CmdThemeNord, CmdThemeC64,
	CmdViewPixelFont, CmdViewPetsciiGlyphs, CmdEditPetsciiKeys, CmdEditPetsciiPicker, CmdEditFormat, CmdEditRename, CmdEditUndoBulk, CmdEditUndoDelete, CmdEditVim, CmdEditAutoNumber, CmdViewInlayHints, CmdGitCompare, CmdToggleProblems, CmdProblemsTestsOnly, CmdLSPRestart, CmdTogglePreview, CmdPreviewOptimize, CmdToggleDebugDock, CmdToggleMemMap, CmdNotifyFocus, CmdNotifyDismiss,
	CmdToggleSID, CmdSIDPlayPause, CmdSIDStop, CmdSIDHVSC, CmdSIDKeyboard, CmdSIDAddToProject,
	CmdGoQuickOpen, CmdGoSymbol, CmdGoLine, CmdGoAddress, CmdGoBasicLine, CmdGoDefinition, CmdGoReferences, CmdGoRefNext, CmdGoRefPrev, CmdGoNextBookmark, CmdGoPrevBookmark, CmdTabNext, CmdTabPrev, CmdTabOrderNext, CmdTabOrderPrev, CmdNextProblem, CmdPrevProblem,
	CmdBuild, CmdRebuild, CmdRebuildAll, CmdRun, CmdStop, CmdRestartProgram, CmdApplyChanges, CmdApplyChangesJump, CmdToggleViceSound, CmdRunUltimate, CmdTestUltimate, CmdCheckUltimate, CmdHWTeensyROM, CmdHWSDCard, CmdHWDisk1541, CmdHWTeensyROMTest, CmdHWDriveTest, CmdPrgExportListing, CmdPrgExportSource, CmdBuildComparePackers,
	CmdAsmTestRun, CmdAsmTestClear, CmdGameTestRecord, CmdGameTestStop, CmdGameTestAddAssert,
	CmdDebug, CmdContinue, CmdPause, CmdStepOver, CmdStepInto, CmdStepOut, CmdRunToCursor, CmdDebugToCursor, CmdStepFrame, CmdDebugSwitchTarget, CmdRunToRaster, CmdStopOnBRK, CmdStopOnIRQ, CmdStopOnNMI, CmdToggleBreakpoint,
	CmdStepBack, CmdStepBackOver, CmdRunBack, CmdRewindList, CmdUndoLastStep, CmdLivePreview, CmdApplyOnSave, CmdInlineValues,
	CmdSnapshotSave, CmdSnapshotRestore, CmdSnapshotList, CmdSnapshotRename, CmdSnapshotNote, CmdSnapshotDelete, CmdFocusDock, CmdFocusEditor,
	CmdStopwatchReset, CmdMeasureFunction, CmdMeasureCancel,
	CmdProfileStart, CmdProfileStop, CmdProfileSnapshot, CmdProfileClear, CmdProfileCopyCSV, CmdTimelineCapture, CmdTimelineCancel, CmdTimelineClear,
	CmdCaptureFrame, CmdRecordCapture, CmdStopCapture, CmdDriveCodeToggle, CmdCaptureVICFrame, CmdVICClear, CmdVICCopy,
	CmdCoverageStart, CmdCoverageStop, CmdCoverageClear, CmdViewCoverage,
	CmdViewScratchpad, CmdScratchpadRun, CmdScratchpadReset, CmdScratchpadCopy, CmdScratchpadSymbols,
	CmdGfxEditAtCaret, CmdGfxImport, CmdGfxNew, CmdGfxInsertBinary, CmdGfxOpen, CmdGfxExportPNG, CmdGfxExportPointers, CmdGfxD018,
	CmdGfxExportPRG, CmdGfxExportC, CmdGfxExportAsm, CmdGfxExportBins, CmdGfxNewTiles, CmdGfxNewFLI, CmdGfxConvertFLI,
	CmdGfxShiftLeft, CmdGfxShiftRight, CmdGfxShiftUp, CmdGfxShiftDown, CmdGfxColourNext, CmdGfxColourPrev, CmdGfxMulti,
	CmdToolTable, CmdToolGradient, CmdToolText, CmdToolScroller, CmdToolCalc, CmdToolAnimTable, CmdToolMux, CmdToolHex, CmdToolDisasm, CmdToolLint, CmdToolLintClear,
	CmdHelpSymbol, CmdToggleHelp, CmdHelpInsertExample, CmdHelpTutorials, CmdHelpExamples, CmdHelpEncyclopedia, CmdHelpRoutines, CmdHelpGuidance, CmdHelpNextStep, CmdHelpResetHints, CmdEditContextMenu, CmdQuickFix,
	CmdHelpAbout, CmdHelpKeymap,
}

// ThemeCommands lists the theme commands with the IDs of their themes
// (package theme), in the order of the settings.
var ThemeCommands = []struct {
	Cmd     Command
	ThemeID string
}{
	{CmdThemePageZeroDark, "pagezero-dark"},
	{CmdThemePageZeroLight, "pagezero-light"},
	{CmdThemeSolarizedDark, "solarized-dark"},
	{CmdThemeSolarizedLight, "solarized-light"},
	{CmdThemeGruvboxDark, "gruvbox-dark"},
	{CmdThemeNord, "nord"},
	{CmdThemeC64, "c64"},
}

// commandAliases are the IDs of commands that were replaced: a keymap.toml,
// a Vim configuration or a tutorial that names one gets the new command.
var commandAliases = map[Command]Command{
	"debug.hotReload":     CmdApplyChanges,
	"debug.hotReloadJump": CmdApplyChangesJump,
}

// CommandAliases returns the old IDs that still name a command, sorted.
func CommandAliases() []Command {
	out := make([]Command, 0, len(commandAliases))
	for c := range commandAliases {
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}

// Canonical is the command an ID names now: the new command for an old ID,
// else c itself.
func Canonical(c Command) Command {
	if n, ok := commandAliases[c]; ok {
		return n
	}
	return c
}

// Dispatcher runs the handler registered for a command.
type Dispatcher struct {
	handlers map[Command]func()
	// Observe, when set, is called with every command before its handler
	// runs (the keyboard macro recorder).
	Observe func(Command)
}

// On registers the handler of a command, replacing an earlier one.
func (d *Dispatcher) On(c Command, f func()) {
	if d.handlers == nil {
		d.handlers = map[Command]func(){}
	}
	d.handlers[c] = f
}

// Do runs the handler of c. It reports false when there is none.
func (d *Dispatcher) Do(c Command) bool {
	f, ok := d.handlers[c]
	if !ok {
		return false
	}
	if d.Observe != nil {
		d.Observe(c)
	}
	f()
	return true
}

// Has reports whether c has a handler.
func (d *Dispatcher) Has(c Command) bool {
	_, ok := d.handlers[c]
	return ok
}
