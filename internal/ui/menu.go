package ui

import (
	"image"
	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
	"path/filepath"
	"runtime"
	"slices"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"pagezero/internal/ide"
	"pagezero/internal/sid"
	"pagezero/internal/ui/gfxed"
	"pagezero/internal/ui/motion"
)

// The menu bar and the pop-up menus (the menus of the bar, and the context
// menus of the explorer and the tabs) are drawn by Gio on every OS. An item
// is a command of the registry: its title is translated, its shortcut comes
// from the active keymap, and it is greyed out when the command is not
// available.

const (
	menuBarDp = 24
	menuRowDp = 24
	menuSepDp = 9
	// menuCheckDp is the column left of the titles where a check mark
	// shows: every row has it, so a title never moves when its setting is
	// switched on.
	menuCheckDp = 24
	menuCheckIc = 14
	menuTextSp  = shellTextSp
)

// menuItem is one row of a menu.
type menuItem struct {
	cmd      ide.Command       // the command to run; its title and shortcut are shown
	label    string            // the text of an item that is not a command
	act      func()            // what such an item does
	sub      func() []menuItem // a submenu, built when it opens
	sep      bool
	disabled bool   // for items without a command
	why      string // why such an item is disabled; a click on it shows this in the status line
	checked  bool   // an item without a command that shows a check mark
	value    string // the current value of a submenu row, shown before its arrow
}

// menuTop is a title in the bar with its items.
type menuTop struct {
	title string
	items func() []menuItem
}

// popup is an open menu.
type popup struct {
	items []menuItem
	at    image.Point // top left, in window coordinates
	sel   int         // the highlighted row, -1 for none
	hits  []*hit
	child *popup // the open submenu
	rects []image.Rectangle
	in    []bool // the pointer is in the row, after its Enter and Leave events
	hover int    // the row the pointer is in, -1 for none
	// scroll is how far a menu taller than the window is scrolled, in pixels.
	scroll int
	reveal bool // scroll the keyboard's row into view in the next frame
	// skipHover keeps the keyboard's row when the rows moved under a pointer
	// that did not move (the keyboard scrolled the menu).
	skipHover bool
	lit       []int        // the rows the last frame painted highlighted (for tests)
	fade      motion.Value // fades the menu in when it opens
}

func newPopup(items []menuItem, at image.Point) *popup {
	return &popup{items: items, at: at, sel: -1, hover: -1}
}

// menuState is the menu bar's state.
type menuState struct {
	tops   []menuTop
	titles []string
	hits   []*hit
	rects  []image.Rectangle // of the titles; empty for a title in the overflow menu
	// more is the button of the overflow menu, when the bar is too narrow
	// for every title; it opens the hidden titles as submenus.
	more    image.Rectangle
	moreBtn btnState
	open    int    // the top menu with a dropdown, -1 for none
	hot     int    // the highlighted title while the bar has the keyboard, -1
	pop     *popup // the open dropdown or context menu
	ctx     bool   // pop is a context menu, not a dropdown of the bar
	// prev is who held the keyboard when a context menu opened; closing the
	// menu gives it back there (B32-B2), not always to the editor.
	prev    event.Tag
	scrim   hit
	tag     hit // the keyboard focus tag
	focus   bool
	altDown bool   // Alt was pressed alone
	in      []bool // the pointer is in the title, after its Enter and Leave events
	hover   int    // the title the pointer is in, -1 for none
	// litTitles are the titles the last frame painted highlighted (for tests).
	litTitles []int
	// gen counts the builds of tops (initMenu): a new language.
	gen int
}

func (m *menuState) active() bool { return m.pop != nil || m.hot >= 0 }

// ---- what is available ----

// cmdEnabled tells whether a command can run now.
func (s *state) cmdEnabled(c ide.Command) bool {
	on, _ := s.cmdState(c)
	return on
}

// Why a command cannot run: the reason keys of cmdState.
const (
	whyGeneric = "generic"
	whyProject = "project"
	whySession = "session"
	whyFile    = "file"
	whyGfx     = "gfx"
	whyC64     = "c64"
	// whyRecording: a game test is being recorded in its own VICE.
	whyRecording = "recording"
	// whyBuiltin: the debug session is on the built-in emulator, which
	// does not have this VICE tool.
	whyBuiltin = "builtin"
)

// gate is the answer of cmdState: on, or off with a reason.
func gate(on bool, why string) (bool, string) {
	if on {
		return true, ""
	}
	return false, why
}

// cmdState tells whether a command can run now and, when it cannot, why (a
// why* key). It is the one place that decides: the menus, the toolbar, the
// shortcuts and the palette all read it.
func (s *state) cmdState(c ide.Command) (bool, string) {
	code := s.fgroup().cur() != nil && s.fgroup().cur().od != nil
	gfxTab := s.curGfx() != nil
	session := s.dbgStatus.Active
	hasProject := s.wsLoaded && s.ws.Project != nil
	if en, ok := s.petsciiCmdEnabled(c); ok {
		return gate(en, whyGeneric)
	}
	if slices.Contains(ide.BasicCostCommands, c) {
		return s.basicCostCmdState(c)
	}
	if slices.Contains(ide.FlowCommands, c) {
		return gate(s.flowReason(c) == "", whyGeneric)
	}
	if slices.Contains(ide.XrayCommands, c) {
		return gate(s.xrayReason(c) == "", whyGeneric)
	}
	if slices.Contains(ide.VarsCommands, c) {
		return gate(s.varsReason(c) == "", whyGeneric)
	}
	if slices.Contains(ide.MacroCommands, c) {
		return gate(s.macroReason(c) == "", whyGeneric)
	}
	if c == ide.CmdLSPRestart {
		return gate(s.lspRestartReason() == "", whyFile)
	}
	if s.gt.rec != nil && startsJob(c) {
		return false, whyRecording
	}
	if c64OnlyCommand(c) && !s.machineProfile().IsC64() {
		return false, whyC64
	}
	if on, why, ok := s.machineCmdState(c); ok {
		return gate(on, why)
	}
	if on, why, ok := s.hardwareCmdState(c); ok {
		return gate(on, why)
	}
	if on, why, ok := s.emuCmdState(c); ok {
		return gate(on, why)
	}
	if builtinOff(c) && s.builtinDebugging() {
		return false, whyBuiltin
	}
	switch c {
	case ide.CmdMachineMenu:
		return gate(hasProject, whyProject)
	case ide.CmdFileNewDisk, ide.CmdGfxNew, ide.CmdGfxInsertBinary:
		return gate(hasProject, whyProject)
	case ide.CmdSIDAddToProject:
		return gate(hasProject && !s.ws.Implicit, whyProject)
	case ide.CmdBuild, ide.CmdRebuild, ide.CmdRebuildAll, ide.CmdRun, ide.CmdRunUltimate:
		// The latter offers to make pagezero.toml.
		return gate(hasProject || s.folderWithoutProject(), whyProject)
	case ide.CmdDriveCodeToggle:
		return gate(code && s.driveCodeFile() != "", whyFile)
	case ide.CmdBuildComparePackers:
		why, _ := s.packCmpWhy()
		return gate(why == "", why)
	case ide.CmdPrgExportListing:
		v := s.currentPRG()
		return gate(v != nil && len(v.info.Listings) > 0, whyGeneric)
	case ide.CmdPrgExportSource:
		v := s.currentPRG()
		return gate(v != nil && v.info.HasEntry, whyGeneric)
	case ide.CmdStop:
		return gate(s.ctl.Status().Busy || s.ctl.SessionRunning(), whySession)
	case ide.CmdDebugToCursor:
		if !s.canDebugToHere() {
			return false, whyGeneric // a session is there, or a build runs
		}
		return gate(code && s.relPath(s.cur) != "", whyFile)
	case ide.CmdContinue, ide.CmdPause, ide.CmdStepOver, ide.CmdStepInto, ide.CmdStepOut,
		ide.CmdRunToCursor, ide.CmdStepFrame, ide.CmdDebugSwitchTarget, ide.CmdRunToRaster, ide.CmdStopOnBRK, ide.CmdStopOnIRQ, ide.CmdStopOnNMI, ide.CmdMeasureFunction, ide.CmdMeasureCancel, ide.CmdStopwatchReset,
		ide.CmdProfileStart, ide.CmdProfileStop, ide.CmdProfileSnapshot, ide.CmdCoverageStart,
		ide.CmdTimelineCapture, ide.CmdTimelineCancel, ide.CmdSnapshotList, ide.CmdCaptureVICFrame, ide.CmdCaptureFrame,
		ide.CmdStepBack, ide.CmdStepBackOver, ide.CmdRunBack, ide.CmdRewindList, ide.CmdUndoLastStep:
		return gate(session, whySession)
	case ide.CmdRecordCapture:
		key, _ := s.animWhy()
		return gate(key == "", whyGeneric)
	case ide.CmdStopCapture:
		return gate(s.anim.running, whyGeneric)
	case ide.CmdLivePreview, ide.CmdApplyOnSave:
		return gate(s.cfg != nil, whyGeneric)
	case ide.CmdInlineValues:
		return true, "" // a setting: it works without a session too
	case ide.CmdRestartProgram:
		return gate(hasProject, whyProject)
	case ide.CmdSnapshotRename, ide.CmdSnapshotNote, ide.CmdSnapshotDelete:
		_, ok := s.selectedSnapshot()
		return gate(ok, whyGeneric)
	case ide.CmdFocusDock:
		return gate(s.dbg != nil, whySession)
	case ide.CmdFocusEditor:
		return true, ""
	case ide.CmdApplyChanges, ide.CmdApplyChangesJump, ide.CmdSnapshotSave, ide.CmdSnapshotRestore:
		return gate(s.ctl.SessionRunning(), whySession)
	case ide.CmdProfileClear, ide.CmdProfileCopyCSV:
		return gate(s.keep.a != nil, whyGeneric)
	case ide.CmdTimelineClear:
		return gate(s.keep.tl != nil, whyGeneric)
	case ide.CmdVICClear, ide.CmdVICCopy:
		return gate(session && s.dbgStatus.VIC.Capture != nil, whySession)
	case ide.CmdCoverageStop:
		return gate(session && s.dbgStatus.Coverage.Mode == ide.CoverageRunning && !s.dbgStatus.Coverage.Busy, whySession)
	case ide.CmdCoverageClear:
		return gate(s.keep.cov != nil || s.dbgStatus.Coverage.Mode == ide.CoverageRunning, whyGeneric)
	case ide.CmdToggleBreakpoint, ide.CmdGfxEditAtCaret:
		return gate(code && s.gfx.imp == nil, whyFile)
	case ide.CmdToggleDebugDock:
		return gate(session || s.dbg != nil, whySession) // an idle dock can be hidden
	case ide.CmdPanelGroup1, ide.CmdPanelGroup2, ide.CmdPanelGroup3, ide.CmdPanelGroup4, ide.CmdPanelGroup5:
		return gate(true, whyGeneric) // opens the dock, with its empty state when no session runs
	case ide.CmdPanelVariables, ide.CmdPanelRegs, ide.CmdPanelStack, ide.CmdPanelDisasm, ide.CmdPanelLocals, ide.CmdPanelVars, ide.CmdPanelWatch,
		ide.CmdPanelMemory, ide.CmdPanelScreen, ide.CmdPanelGfx, ide.CmdPanelHeat, ide.CmdPanelIO, ide.CmdPanelSID, ide.CmdPanelVIC,
		ide.CmdPanelProfile, ide.CmdPanelTimeline, ide.CmdPanelCoverage, ide.CmdPanelHistory, ide.CmdPanelRewind,
		ide.CmdPanelSnapshots, ide.CmdPanelPoints:
		on, _ := s.panelCmdEnabled(c)
		return gate(on, whyGeneric)
	case ide.CmdPreviewOptimize:
		return gate(s.prev.visible && s.cur != nil && previewIsC(s.previewEntry(s.cur)), whyGeneric)
	case ide.CmdViewScratchpad:
		return gate(true, whyGeneric)
	case ide.CmdScratchpadRun, ide.CmdScratchpadReset, ide.CmdScratchpadCopy, ide.CmdScratchpadSymbols:
		on, _ := s.scratchCmdState(c)
		return gate(on, whyGeneric)
	case ide.CmdToolTable, ide.CmdToolText, ide.CmdToolScroller, ide.CmdToolCalc, ide.CmdToolGradient, ide.CmdToolMux:
		return gate(true, whyGeneric)
	case ide.CmdToolLint:
		return gate(code, whyFile)
	case ide.CmdToolLintClear:
		return gate(len(s.lint) > 0, whyGeneric)
	case ide.CmdAsmTestRun:
		return gate((code || hasProject) && !s.asmt.running, whyFile)
	case ide.CmdAsmTestClear:
		return gate(len(s.asmt.probs) > 0 || s.asmt.running || len(s.gt.probs) > 0 || s.gt.running, whyGeneric)
	case ide.CmdGameTestRecord:
		// Always: recordGame says why it cannot record.
		return gate(true, whyGeneric)
	case ide.CmdGameTestStop, ide.CmdGameTestAddAssert:
		return gate(s.gt.rec != nil, whyGeneric)
	case ide.CmdGfxExportPNG, ide.CmdGfxExportPRG,
		ide.CmdGfxShiftLeft, ide.CmdGfxShiftRight, ide.CmdGfxShiftUp, ide.CmdGfxShiftDown, ide.CmdGfxColourNext, ide.CmdGfxColourPrev:
		return gate(gfxTab, whyGfx)
	case ide.CmdGfxMulti:
		return gate(gfxTab && (s.curGfx().ed.Kind == gfxed.KindCharset || s.curGfx().ed.Kind == gfxed.KindSprites), whyGfx)
	case ide.CmdToolAnimTable, ide.CmdGfxExportPointers:
		return gate(gfxTab && s.curGfx().ed.Kind == gfxed.KindSprites, whyGfx)
	case ide.CmdGfxD018:
		return gate(gfxTab && s.curGfx().ed.Kind == gfxed.KindCharset, whyGfx)
	case ide.CmdGfxExportC, ide.CmdGfxExportAsm:
		return gate(gfxTab && s.curGfx().ed.Kind == gfxed.KindScreen, whyGfx)
	case ide.CmdGfxConvertFLI:
		if !gfxTab {
			return gate(false, whyGfx)
		}
		k := s.curGfx().ed.Kind
		return gate(k == gfxed.KindFLI || k == gfxed.KindNUFLI, whyGfx)
	case ide.CmdGfxExportBins:
		return gate(gfxTab && s.curGfx().ed.Kind == gfxed.KindTiles, whyGfx)
	case ide.CmdEditInsertSnippet:
		t := s.fgroup().cur()
		return gate(t != nil && t.od != nil && t.ed.SnippetOK(), whyFile)
	case ide.CmdEditOpenSnippets:
		return gate(code && s.userSnippetDir() != "", whyFile)
	case ide.CmdEditUndo:
		return gate(s.canStep(false), whyGeneric)
	case ide.CmdEditRedo:
		return gate(s.canStep(true), whyGeneric)
	case ide.CmdEditCut, ide.CmdEditCopy, ide.CmdEditPaste, ide.CmdEditSelectAll,
		ide.CmdEditAddNextOccurrence, ide.CmdEditSelectAllOccurrences, ide.CmdEditAddCaretAbove, ide.CmdEditAddCaretBelow,
		ide.CmdEditMoveLineUp, ide.CmdEditMoveLineDown, ide.CmdEditDuplicateLineUp, ide.CmdEditDuplicateLineDown,
		ide.CmdEditCollapseCarets, ide.CmdEditFind, ide.CmdEditReplace, ide.CmdEditFindNext, ide.CmdEditFindPrev,
		ide.CmdEditFindSelectAll, ide.CmdEditFindCase, ide.CmdEditFindWord, ide.CmdEditFindRegex, ide.CmdEditFindInSelection, ide.CmdEditFindPreserveCase,
		ide.CmdViewFold, ide.CmdViewUnfold, ide.CmdViewFoldAll, ide.CmdViewUnfoldAll, ide.CmdViewFoldComments, ide.CmdViewWordWrap:
		return gate(code, whyFile)
	case ide.CmdGoBreadcrumbs:
		return gate(code, whyFile)
	case ide.CmdEditFindInFiles, ide.CmdEditReplaceInFiles:
		return gate(s.exp.rootPath() != "", whyProject)
	case ide.CmdFileLocalHistory, ide.CmdLocalHistoryRestore, ide.CmdLocalHistoryCompare, ide.CmdLocalHistoryCopy, ide.CmdLocalHistorySaveAs, ide.CmdFileClearLocalHistory:
		return s.historyCmdState(c)
	case ide.CmdEditToggleBookmark, ide.CmdEditNameBookmark:
		t := s.fgroup().cur()
		return gate(t != nil && t.od != nil && s.bmKey(t.od) != "", whyFile)
	case ide.CmdGoNextBookmark, ide.CmdGoPrevBookmark, ide.CmdEditClearBookmarks:
		return gate(s.ctl.Bookmarks.Len() > 0, whyGeneric)
	case ide.CmdGoRefNext, ide.CmdGoRefPrev:
		return gate(s.refs.visible && len(s.refs.rows) > 1, whyGeneric)
	case ide.CmdEditUndoBulk:
		return gate(s.bulkUndoAvailable(), whyGeneric)
	case ide.CmdEditUndoDelete:
		return gate(len(s.trashStack) > 0, whyGeneric)
	case ide.CmdFileSaveAs:
		t := s.fgroup().cur()
		return gate(t != nil && !(t.gt != nil && (t.gt.link != nil || t.gt.bin != nil)) && s.curNotText() == nil, whyFile)
	case ide.CmdFileSave:
		return gate(s.fgroup().cur() != nil && s.curNotText() == nil, whyFile)
	case ide.CmdFileReload:
		return gate(s.reloadCmdWhy() == "", whyFile)
	case ide.CmdFileClose, ide.CmdFileCloseAll:
		return gate(s.fgroup().cur() != nil, whyFile)
	case ide.CmdFileCloseFolder:
		return gate(s.exp.rootPath() != "", whyProject)
	case ide.CmdTrustFolder:
		d := s.trustTarget()
		return gate(d != "" && s.trustedBy(d) == "", whyGeneric)
	case ide.CmdUntrustFolder:
		return gate(s.trustedBy(s.trustTarget()) != "", whyGeneric)
	case ide.CmdFileSaveAll:
		return gate(len(s.unsavedNames()) > 0, whyGeneric)
	case ide.CmdProjectExport, ide.CmdProjectPortability:
		return gate(s.ws.Project != nil && !s.ws.Implicit, whyProject)
	case ide.CmdProjectPortFix:
		return gate(len(s.pk.issues) > 0, whyGeneric)
	case ide.CmdViewSplitRight:
		return gate(s.groupCount() < 4 && len(s.grid.rows[s.grid.fr]) < 2, whyGeneric)
	case ide.CmdViewSplitDown:
		return gate(s.groupCount() < 4 && len(s.grid.rows) < 2, whyGeneric)
	case ide.CmdViewCloseGroup:
		return gate(s.groupCount() > 1, whyGeneric)
	case ide.CmdViewGroup1:
		return gate(s.groupCount() >= 1, whyGeneric)
	case ide.CmdViewGroup2:
		return gate(s.groupCount() >= 2, whyGeneric)
	case ide.CmdViewGroup3:
		return gate(s.groupCount() >= 3, whyGeneric)
	case ide.CmdViewGroup4:
		return gate(s.groupCount() >= 4, whyGeneric)
	case ide.CmdTabNext, ide.CmdTabPrev, ide.CmdTabOrderNext, ide.CmdTabOrderPrev:
		return gate(len(s.fgroup().tabs) > 1, whyGeneric)
	case ide.CmdGoLine, ide.CmdGoBasicLine, ide.CmdGoDefinition, ide.CmdGoReferences, ide.CmdHelpSymbol, ide.CmdEditContextMenu, ide.CmdQuickFix, ide.CmdEditRename:
		return gate(code, whyFile)
	case ide.CmdNextProblem, ide.CmdPrevProblem:
		return gate(s.probs.Len() > 0, whyGeneric)
	case ide.CmdGitContinue, ide.CmdGitAbort:
		return gate(s.gp.st != nil && s.gp.st.Operation != "", whyGeneric)
	case ide.CmdGitStageHunk, ide.CmdGitDiscardHunk:
		t := s.fgroup().cur()
		return gate(t != nil && t.od != nil && t.od.gitDiff != nil && !t.od.gitDiff.staged, whyGeneric)
	case ide.CmdGitUnstageHunk:
		t := s.fgroup().cur()
		return gate(t != nil && t.od != nil && t.od.gitDiff != nil && t.od.gitDiff.staged, whyGeneric)
	case ide.CmdGitToggleVisualDiff:
		return gate(s.curAssetView() != nil, whyGeneric)
	case ide.CmdGitNextAssetChange, ide.CmdGitPrevAssetChange:
		return gate(s.assetCanStep(), whyGeneric)
	case ide.CmdGitNextConflict, ide.CmdGitPrevConflict:
		return gate(s.conflictCount() > 0, whyGeneric)
	case ide.CmdGitAcceptCurrent, ide.CmdGitAcceptIncoming, ide.CmdGitAcceptBoth:
		_, ok := s.conflictAtCaret()
		return gate(ok, whyGeneric)
	case ide.CmdGitInit:
		return gate(s.gp.state == gpsNotRepo || s.gp.state == gpsUnknown && s.trustTarget() != "", whyGeneric)
	case ide.CmdGitToggleAmend, ide.CmdGitStageAll, ide.CmdGitUnstageAll, ide.CmdGitFetch, ide.CmdGitPull, ide.CmdGitPush, ide.CmdGitNewBranch:
		return gate(s.gp.state == gpsOK || !s.gp.visible, whyGeneric)
	case ide.CmdSIDPlayPause:
		return gate(s.sid.sess != nil && s.sid.sess.Tune() != nil, whyGeneric)
	case ide.CmdSIDStop:
		return gate(s.sid.sess != nil && s.sid.sess.State() != sid.Stopped, whyGeneric)
	case ide.CmdViewMenu:
		return gate(!s.nm.on(), whyGeneric)
	}
	return true, ""
}

// c64OnlyCommand reports whether a command works with what only a C64 has:
// the Ultimate, the SID player and the graphics editors (sprites, VIC-II
// character sets, bitmaps, FLI). They are off in a project for another
// machine.
func c64OnlyCommand(c ide.Command) bool {
	switch c {
	case ide.CmdRunUltimate, ide.CmdCheckUltimate, ide.CmdHWTeensyROM, ide.CmdHWDisk1541, ide.CmdHWTeensyROMTest, ide.CmdHWDriveTest, ide.CmdToggleSID, ide.CmdSIDPlayPause, ide.CmdSIDStop, ide.CmdSIDHVSC, ide.CmdSIDKeyboard, ide.CmdSIDAddToProject,
		ide.CmdGfxEditAtCaret, ide.CmdGfxImport, ide.CmdGfxNew, ide.CmdGfxInsertBinary, ide.CmdGfxOpen, ide.CmdGfxNewTiles, ide.CmdGfxNewFLI, ide.CmdGfxConvertFLI, ide.CmdGfxD018,
		ide.CmdGfxShiftLeft, ide.CmdGfxShiftRight, ide.CmdGfxShiftUp, ide.CmdGfxShiftDown, ide.CmdGfxColourNext, ide.CmdGfxColourPrev, ide.CmdGfxMulti,
		ide.CmdBuildComparePackers, ide.CmdToolMux:
		return true
	}
	return false
}

// runCommand runs a command if it is available. While a dialog takes the
// input the command is refused (as its keys and the menu are), so a second
// dialog never opens over the first.
func (s *state) runCommand(c ide.Command) {
	if s.nmBlocked() || !s.cmdEnabled(c) {
		return
	}
	if c.IsScript() {
		s.runScriptCmd(c)
		return
	}
	if !s.disp.Do(c) {
		s.status = s.tr.TF("status_no_command", map[string]any{"Name": string(c)})
	}
}

// ---- the menus ----

func cmds(cs ...ide.Command) []menuItem {
	out := make([]menuItem, len(cs))
	for i, c := range cs {
		out[i] = menuItem{cmd: c}
	}
	return out
}

func join(parts ...[]menuItem) []menuItem {
	var out []menuItem
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

var sepItem = []menuItem{{sep: true}}

func (s *state) initMenu() {
	m := &s.menu
	m.open, m.hot, m.hover = -1, -1, -1
	m.hits = nil
	m.gen++
	m.tops = []menuTop{
		{s.tr.T("menu_file"), func() []menuItem {
			return join(cmds(ide.CmdFileNew, ide.CmdFileNewProject, ide.CmdFileNewDisk, ide.CmdFileOpen, ide.CmdFileOpenFolder),
				[]menuItem{{label: s.tr.T("menu_open_recent"), sub: s.recentItems}},
				cmds(ide.CmdFileCloseFolder), sepItem,
				cmds(ide.CmdFileSave, ide.CmdFileSaveAs, ide.CmdFileSaveAll, ide.CmdFileReload), sepItem,
				cmds(ide.CmdFileLocalHistory), []menuItem{{label: s.tr.T("menu_local_history"), sub: func() []menuItem {
					return cmds(ide.CmdLocalHistoryRestore, ide.CmdLocalHistoryCompare, ide.CmdLocalHistoryCopy, ide.CmdLocalHistorySaveAs, ide.CmdFileClearLocalHistory)
				}}}, sepItem,
				cmds(ide.CmdFileClose, ide.CmdFileCloseAll), sepItem,
				cmds(ide.CmdTrustFolder, ide.CmdUntrustFolder), sepItem,
				cmds(ide.CmdProjectExport),
				[]menuItem{{label: s.tr.T("menu_import"), sub: func() []menuItem {
					return cmds(ide.CmdProjectImport, ide.CmdFileImportProject, ide.CmdFilePrgToProject)
				}}},
				sepItem, cmds(ide.CmdProjectPortability, ide.CmdProjectPortFix), sepItem,
				cmds(ide.CmdProjectNewVarsFile, ide.CmdProjectAllocateVars), sepItem,
				cmds(ide.CmdSettingsOpen), sepItem, cmds(ide.CmdFileExit))
		}},
		{s.tr.T("menu_edit"), func() []menuItem {
			return join(cmds(ide.CmdEditUndo, ide.CmdEditRedo, ide.CmdEditCut, ide.CmdEditCopy, ide.CmdEditPaste), sepItem,
				cmds(ide.CmdEditFind, ide.CmdEditReplace, ide.CmdEditFindNext, ide.CmdEditFindPrev, ide.CmdEditFindInSelection,
					ide.CmdEditFindCase, ide.CmdEditFindWord, ide.CmdEditFindRegex, ide.CmdEditFindPreserveCase), sepItem,
				cmds(ide.CmdEditFindInFiles, ide.CmdEditReplaceInFiles, ide.CmdEditUndoBulk, ide.CmdEditUndoDelete),
				[]menuItem{{label: s.tr.T("menu_undo_delete_list"), disabled: len(s.trashStack) < 2, sub: s.undoDeleteItems}}, sepItem,
				cmds(ide.CmdEditInsertSnippet, ide.CmdEditOpenSnippets), sepItem,
				cmds(ide.CmdEditToggleBookmark, ide.CmdEditNameBookmark, ide.CmdEditClearBookmarks), sepItem,
				[]menuItem{{label: s.tr.T("menu_macros"), sub: func() []menuItem { return cmds(ide.MacroCommands...) }}}, sepItem,
				cmds(ide.CmdEditRename, ide.CmdEditFormat, ide.CmdEditPetsciiKeys, ide.CmdEditPetsciiPicker, ide.CmdEditAutoNumber, ide.CmdEditVim), sepItem,
				cmds(ide.CmdEditContextMenu, ide.CmdQuickFix))
		}},
		{s.tr.T("menu_selection"), func() []menuItem {
			return join(cmds(ide.CmdEditSelectAll), sepItem,
				cmds(ide.CmdEditFindSelectAll, ide.CmdEditAddNextOccurrence, ide.CmdEditSelectAllOccurrences, ide.CmdEditAddCaretAbove,
					ide.CmdEditAddCaretBelow, ide.CmdEditCollapseCarets), sepItem,
				cmds(ide.CmdEditMoveLineUp, ide.CmdEditMoveLineDown, ide.CmdEditDuplicateLineDown, ide.CmdEditDuplicateLineUp))
		}},
		{s.tr.T("menu_view"), func() []menuItem {
			// Panels, editor toggles and the split are submenus, so the menu
			// fits a window 800 px high without scrolling.
			subm := func(label string, cs ...ide.Command) []menuItem {
				return []menuItem{{label: label, sub: func() []menuItem { return cmds(cs...) }}}
			}
			return join(cmds(ide.CmdViewPalette, ide.CmdViewToolbar), sepItem,
				subm(s.tr.T("menu_view_panels"), ide.CmdViewExplorer, ide.CmdToggleProblems, ide.CmdProblemsTestsOnly, ide.CmdTogglePreview, ide.CmdPreviewOptimize, ide.CmdToggleDebugDock, ide.CmdToggleMemMap, ide.CmdViewBookmarks, ide.CmdViewVarsMap, ide.CmdViewFlow, ide.CmdFlowRefresh, ide.CmdViewScratchpad, ide.CmdEmuToggle, ide.CmdScratchpadRun, ide.CmdScratchpadReset, ide.CmdScratchpadCopy, ide.CmdScratchpadSymbols, ide.CmdToggleHelp),
				subm(s.tr.T("menu_view_split"), ide.CmdViewSplitRight, ide.CmdViewSplitDown, ide.CmdViewCloseGroup),
				subm(s.tr.T("menu_view_editor"), ide.CmdViewFold, ide.CmdViewUnfold, ide.CmdViewFoldAll, ide.CmdViewUnfoldAll, ide.CmdViewFoldComments, ide.CmdViewMinimap, ide.CmdViewWordWrap, ide.CmdViewAsmInfo, ide.CmdViewBasicCost, ide.CmdViewGitMarkers, ide.CmdViewInlayHints, ide.CmdViewCoverage, ide.CmdViewStickyScroll, ide.CmdViewBreadcrumbs),
				sepItem,
				[]menuItem{{label: s.tr.T("menu_appearance"), sub: s.appearanceItems},
					{label: s.tr.T("menu_view_language"), sub: func() []menuItem { return cmds(ide.CmdViewLanguageEn, ide.CmdViewLanguagePl) }},
					{label: s.tr.T("menu_view_focus"), sub: func() []menuItem {
						return join(cmds(ide.CmdFocusDock, ide.CmdFocusEditor, ide.CmdNotifyFocus, ide.CmdNotifyDismiss), sepItem,
							[]menuItem{{label: s.tr.T("menu_focus_group"), sub: func() []menuItem {
								return cmds(ide.CmdViewGroup1, ide.CmdViewGroup2, ide.CmdViewGroup3, ide.CmdViewGroup4)
							}}})
					}}}, sepItem,
				[]menuItem{{label: s.tr.T("menu_sid"), sub: func() []menuItem {
					return cmds(ide.CmdToggleSID, ide.CmdSIDPlayPause, ide.CmdSIDStop, ide.CmdSIDHVSC, ide.CmdSIDKeyboard, ide.CmdSIDAddToProject)
				}}}, sepItem,
				cmds(ide.CmdViewMenu))
		}},
		{s.tr.T("menu_go"), func() []menuItem {
			return join(cmds(ide.CmdGoQuickOpen, ide.CmdGoSymbol, ide.CmdGoLine, ide.CmdGoAddress, ide.CmdGoBasicLine, ide.CmdGoDefinition, ide.CmdGoReferences, ide.CmdGoRefNext, ide.CmdGoRefPrev, ide.CmdGoNextBookmark, ide.CmdGoPrevBookmark, ide.CmdGoBreadcrumbs), sepItem, cmds(ide.CmdTabNext, ide.CmdTabPrev, ide.CmdTabOrderNext, ide.CmdTabOrderPrev), sepItem,
				cmds(ide.CmdNextProblem, ide.CmdPrevProblem))
		}},
		{s.tr.T("menu_build"), func() []menuItem {
			return join(cmds(ide.CmdBuild, ide.CmdRebuild, ide.CmdRebuildAll), sepItem,
				cmds(ide.CmdRun, ide.CmdStop, ide.CmdRestartProgram, ide.CmdApplyChanges, ide.CmdApplyChangesJump, ide.CmdToggleViceSound), sepItem,
				[]menuItem{{label: s.tr.T("menu_build_ultimate"), sub: func() []menuItem {
					return cmds(ide.CmdRunUltimate, ide.CmdTestUltimate, ide.CmdCheckUltimate)
				}}, {label: s.tr.T("menu_build_builtin"), sub: func() []menuItem {
					return cmds(ide.EmuCommands...)
				}}, {label: s.tr.T("menu_build_hardware"), sub: func() []menuItem {
					return cmds(ide.CmdHWTeensyROM, ide.CmdHWSDCard, ide.CmdHWDisk1541, ide.CmdHWTeensyROMTest, ide.CmdHWDriveTest)
				}}}, sepItem,
				cmds(ide.CmdAsmTestRun, ide.CmdAsmTestClear, ide.CmdGameTestRecord, ide.CmdGameTestStop, ide.CmdGameTestAddAssert), sepItem,
				// One row: the submenu; the command that opens the same menu
				// from the keyboard (with its key) is its first row.
				[]menuItem{{label: s.tr.T("tb_machine_menu"), sub: func() []menuItem {
					return join(cmds(ide.CmdMachineMenu), sepItem, s.machineSubmenu())
				}}}, sepItem,
				cmds(ide.CmdBuildComparePackers, ide.CmdPrgExportListing, ide.CmdPrgExportSource))
		}},
		{s.tr.T("menu_debug"), func() []menuItem {
			sub := func(label string, cs ...ide.Command) []menuItem {
				return []menuItem{{label: label, sub: func() []menuItem { return cmds(cs...) }}}
			}
			// "Start Debugging / Continue" is Continue too; a row of its own
			// only where Continue has a key of its own (a second row with the
			// same words and no key says nothing).
			head := []ide.Command{ide.CmdDebug}
			if s.shortcut(ide.CmdContinue) != "" {
				head = append(head, ide.CmdContinue)
			}
			return join(cmds(head...), cmds(ide.CmdPause, ide.CmdStop, ide.CmdRestartProgram, ide.CmdApplyChanges), sepItem,
				cmds(ide.CmdStepOver, ide.CmdStepInto, ide.CmdStepOut, ide.CmdRunToCursor, ide.CmdDebugToCursor, ide.CmdToggleBreakpoint), sepItem,
				sub(s.tr.T("menu_debug_more_step"), ide.CmdStepFrame, ide.CmdRunToRaster),
				sub(s.tr.T("menu_debug_drive"), ide.CmdDriveCodeToggle, ide.CmdDebugSwitchTarget),
				sub(s.tr.T("menu_debug_reverse"), ide.CmdUndoLastStep, ide.CmdStepBack, ide.CmdStepBackOver, ide.CmdRunBack, ide.CmdRewindList),
				sub(s.tr.T("menu_debug_stop_on"), ide.CmdStopOnBRK, ide.CmdStopOnIRQ, ide.CmdStopOnNMI),
				sub(s.tr.T("menu_debug_snapshots"), ide.CmdSnapshotSave, ide.CmdSnapshotRestore, ide.CmdSnapshotList, ide.CmdSnapshotRename, ide.CmdSnapshotNote, ide.CmdSnapshotDelete),
				sub(s.tr.T("menu_debug_stopwatch"), ide.CmdStopwatchReset, ide.CmdMeasureFunction, ide.CmdMeasureCancel),
				sub(s.tr.T("menu_debug_profiler"), ide.CmdProfileStart, ide.CmdProfileStop, ide.CmdProfileSnapshot, ide.CmdProfileClear, ide.CmdProfileCopyCSV,
					ide.CmdBasicProfileStart, ide.CmdBasicProfileStop, ide.CmdBasicProfileClear, ide.CmdViewBasicProfile),
				sub(s.tr.T("menu_debug_frame"), ide.CmdCaptureFrame, ide.CmdTimelineCapture, ide.CmdTimelineCancel, ide.CmdTimelineClear, ide.CmdCaptureVICFrame, ide.CmdVICCopy, ide.CmdVICClear, ide.CmdDebugFrameXray, ide.CmdXrayRefresh),
				cmds(ide.CmdRecordCapture, ide.CmdStopCapture),
				sub(s.tr.T("menu_debug_coverage"), ide.CmdCoverageStart, ide.CmdCoverageStop, ide.CmdCoverageClear), sepItem,
				sub(s.tr.T("menu_debug_options"), ide.CmdLivePreview, ide.CmdInlineValues, ide.CmdApplyOnSave), sepItem,
				[]menuItem{{label: s.tr.T("menu_debug_panels"), sub: s.panelMenuItems}})
		}},
		{s.tr.T("menu_git"), func() []menuItem {
			return join(cmds(ide.CmdGitToggle, ide.CmdGitRefresh), sepItem,
				cmds(ide.CmdGitCommit, ide.CmdGitToggleAmend, ide.CmdGitStageAll, ide.CmdGitUnstageAll), sepItem,
				cmds(ide.CmdGitFetch, ide.CmdGitPull, ide.CmdGitPush), sepItem,
				cmds(ide.CmdGitBranches, ide.CmdGitNewBranch, ide.CmdGitMerge, ide.CmdGitRebase, ide.CmdGitHistory), sepItem,
				cmds(ide.CmdGitTags, ide.CmdGitNewTag, ide.CmdGitPushTags), sepItem,
				cmds(ide.CmdGitStash, ide.CmdGitStashes), sepItem,
				cmds(ide.CmdGitSubmodules, ide.CmdGitSubmodulesUpdate), sepItem,
				cmds(ide.CmdGitStageHunk, ide.CmdGitUnstageHunk, ide.CmdGitDiscardHunk), sepItem,
				cmds(ide.CmdGitNextConflict, ide.CmdGitPrevConflict, ide.CmdGitAcceptCurrent, ide.CmdGitAcceptIncoming, ide.CmdGitAcceptBoth), sepItem,
				cmds(ide.CmdGitContinue, ide.CmdGitAbort), sepItem,
				cmds(ide.CmdGitCompare, ide.CmdGitToggleVisualDiff, ide.CmdGitNextAssetChange, ide.CmdGitPrevAssetChange), sepItem,
				cmds(ide.CmdGitInit, ide.CmdGitClone))
		}},
		{s.tr.T("menu_tools"), func() []menuItem {
			return join(cmds(ide.CmdToolsWindow), sepItem, cmds(ide.CmdToolTable, ide.CmdToolGradient, ide.CmdToolText, ide.CmdToolScroller, ide.CmdToolCalc), sepItem,
				cmds(ide.CmdToolHex, ide.CmdToolDisasm), sepItem,
				cmds(ide.CmdToolLint, ide.CmdToolLintClear, ide.CmdLSPRestart), sepItem,
				[]menuItem{{label: s.tr.T("menu_scripts"), sub: s.scriptMenu}}, sepItem,
				cmds(ide.CmdGfxEditAtCaret, ide.CmdGfxImport, ide.CmdGfxNew, ide.CmdGfxOpen, ide.CmdGfxNewTiles, ide.CmdGfxNewFLI, ide.CmdGfxConvertFLI), sepItem,
				cmds(ide.CmdGfxExportPNG, ide.CmdGfxExportPointers, ide.CmdToolAnimTable, ide.CmdToolMux, ide.CmdGfxD018, ide.CmdGfxExportPRG, ide.CmdGfxExportC, ide.CmdGfxExportAsm, ide.CmdGfxExportBins, ide.CmdGfxInsertBinary), sepItem,
				cmds(ide.CmdGfxShiftLeft, ide.CmdGfxShiftRight, ide.CmdGfxShiftUp, ide.CmdGfxShiftDown, ide.CmdGfxColourNext, ide.CmdGfxColourPrev, ide.CmdGfxMulti))
		}},
		{s.tr.T("menu_music"), func() []menuItem {
			return join(cmds(ide.CmdMusicToggle, ide.CmdSFXToggle), sepItem,
				cmds(ide.CmdMusicAdd, ide.CmdMusicInclude, ide.CmdMusicPlayer, ide.CmdMusicReloc), sepItem,
				cmds(ide.CmdMusicTracker, ide.CmdMusicExport, ide.CmdMusicSIDChips), sepItem, cmds(ide.CmdSFXExport))
		}},
		{s.tr.T("menu_help"), func() []menuItem {
			return cmds(ide.CmdHelpSymbol, ide.CmdHelpInsertExample, ide.CmdHelpTutorials, ide.CmdHelpExamples, ide.CmdHelpEncyclopedia, ide.CmdHelpRoutines, ide.CmdHelpGuidance, ide.CmdHelpResetHints, ide.CmdHelpNextStep, ide.CmdHelpKeymap, ide.CmdHelpAbout)
		}},
	}
	m.titles = make([]string, len(m.tops))
	for i, t := range m.tops {
		m.titles[i] = t.title
		m.hits = append(m.hits, new(hit))
	}
	m.rects = make([]image.Rectangle, len(m.tops))
}

// recentItems builds the Open Recent submenu.
func (s *state) recentItems() []menuItem {
	var out []menuItem
	for _, p := range s.sess.RecentFolders {
		p := p
		out = append(out, menuItem{label: pathLabel(p), act: func() { s.openFolderPath(p) }})
	}
	if len(s.sess.RecentFolders) > 0 && len(s.sess.RecentFiles) > 0 {
		out = append(out, menuItem{sep: true})
	}
	for _, p := range s.sess.RecentFiles {
		p := p
		out = append(out, menuItem{label: pathLabel(p), act: func() { s.openPath(p) }})
	}
	if len(out) == 0 {
		return append([]menuItem{{label: s.tr.T("menu_no_recent"), disabled: true}, {sep: true}}, cmds(ide.CmdFileOpenRecent)...)
	}
	// The last rows: the searchable list in the palette, and clearing.
	out = append(out, menuItem{sep: true})
	out = append(out, cmds(ide.CmdFileOpenRecent)...)
	out = append(out, menuItem{label: s.tr.T("menu_clear_recent"), act: func() {
		s.sess.RecentFiles, s.sess.RecentFolders = nil, nil
		s.touch()
	}})
	return out
}

// ---- opening and closing ----

func (s *state) openTopMenu(i int, kbd bool) {
	if i < 0 || i >= len(s.menu.tops) {
		return
	}
	m := &s.menu
	s.menuRememberFocus()
	m.open, m.ctx = i, false
	if kbd {
		m.hot = i
	}
	r := m.rects[i]
	if r.Empty() && !m.more.Empty() {
		// A hidden title: its menu drops from the overflow button.
		m.pop = newPopup(m.tops[i].items(), image.Pt(m.more.Min.X, m.more.Max.Y))
		if kbd {
			m.pop.sel = firstEnabled(s, m.pop.items, 0, 1)
			m.pop.reveal = true
		}
		m.focus = true
		return
	}
	m.pop = newPopup(m.tops[i].items(), image.Pt(r.Min.X, r.Max.Y))
	if kbd {
		m.pop.sel = firstEnabled(s, m.pop.items, 0, 1)
		m.pop.reveal = true
	}
	m.focus = true
}

// openContext opens a context menu at a window position.
func (s *state) openContext(items []menuItem, at image.Point) {
	m := &s.menu
	s.menuRememberFocus()
	m.open, m.hot, m.ctx = -1, -1, true
	m.pop = newPopup(items, at)
	m.focus = true
}

func (s *state) closeMenus() {
	m := &s.menu
	if !m.active() {
		return
	}
	prev := m.prev
	m.pop, m.open, m.hot, m.ctx, m.prev = nil, -1, -1, false, nil
	s.returnFocus(prev)
}

// focusMenuBar puts the keyboard on the menu bar (Alt, F10).
func (s *state) focusMenuBar() {
	m := &s.menu
	if s.nm.on() {
		return // the menu bar is the system's
	}
	if s.dialogOpen() || s.pal.open {
		return // the keyboard stays in the dialog
	}
	if m.hot >= 0 || m.pop != nil {
		s.closeMenus()
		return
	}
	s.menuRememberFocus()
	m.hot = 0
	m.focus = true
}

// menuRememberFocus notes who had the keyboard before a menu bar dropdown or
// a context menu took it, so closing the menu gives it back (B33-P3). A menu
// that is already open keeps the owner it noted.
func (s *state) menuRememberFocus() {
	m := &s.menu
	if m.pop == nil && m.hot < 0 && s.focusNow != &m.tag {
		m.prev = s.focusNow
	}
}

func (s *state) enabledItem(it menuItem) bool {
	switch {
	case it.sep:
		return false
	case it.cmd != "":
		return s.cmdEnabled(it.cmd)
	case it.sub != nil && !it.disabled:
		// A submenu with nothing to pick is greyed.
		for _, c := range it.sub() {
			if s.enabledItem(c) {
				return true
			}
		}
		return false
	}
	return !it.disabled
}

// firstEnabled finds the next enabled row from i in direction d (1 or -1),
// without wrapping past the ends; -1 when there is none.
func firstEnabled(s *state, items []menuItem, i, d int) int {
	for ; i >= 0 && i < len(items); i += d {
		if s.enabledItem(items[i]) {
			return i
		}
	}
	return -1
}

func (s *state) itemTitle(it menuItem) string {
	// The Panels submenu says what the panel is called in the dock: the
	// "Debug Panel:" of the palette title is the submenu's own name here.
	if t, ok := panelOfCommand(it.cmd); ok && it.cmd != "" {
		return s.panelName(t)
	}
	for i, c := range ide.GroupCommands {
		if it.cmd == c {
			return s.tr.TF("menu_panel_group", map[string]any{"Name": s.groupName(dockGroup(i))})
		}
	}
	// The Language submenu names the languages themselves.
	switch it.cmd {
	case ide.CmdViewLanguageEn:
		return s.tr.T("menu_lang_en")
	case ide.CmdViewLanguagePl:
		return s.tr.T("menu_lang_pl")
	}
	if it.cmd != "" {
		if title, ok := s.helpMenuTitle(it.cmd); ok {
			return title
		}
		return s.cmdTitle(it.cmd)
	}
	return it.label
}

// helpMenuTitle is the shorter title the Help menu shows for a command:
// inside it the "Help:" prefix of the palette titles says nothing.
func (s *state) helpMenuTitle(c ide.Command) (string, bool) {
	switch c {
	case ide.CmdHelpEncyclopedia:
		return s.tr.T("menu_help_encyclopedia"), true
	case ide.CmdHelpInsertExample:
		return s.tr.T("menu_help_insertExample"), true
	case ide.CmdHelpGuidance:
		return s.tr.T("menu_help_guidance"), true
	case ide.CmdHelpNextStep:
		return s.tr.T("menu_help_nextStep"), true
	case ide.CmdHelpResetHints:
		return s.tr.T("menu_help_resetHints"), true
	case ide.CmdHelpTutorials:
		return s.tr.T("menu_help_tutorials"), true
	case ide.CmdHelpExamples:
		return s.tr.T("menu_help_examples"), true
	case ide.CmdHelpRoutines:
		return s.tr.T("menu_help_routines"), true
	}
	return "", false
}

// activateItem runs a row: it opens a submenu, or closes the menus and runs
// the command.
func (s *state) activateItem(p *popup, i int, kbd bool) {
	it := p.items[i]
	if !s.enabledItem(it) {
		return
	}
	if it.sub != nil {
		p.child = newPopup(it.sub(), image.Point{})
		p.sel = i
		if kbd {
			p.child.sel = firstEnabled(s, p.child.items, 0, 1)
			p.child.reveal = true
		}
		return
	}
	s.closeMenus()
	if it.cmd != "" {
		s.runCommand(it.cmd)
	} else if it.act != nil {
		it.act()
	}
}

// ---- keyboard ----

// menuKeys handles the keys of the menu bar and the open menu. It runs
// before the bar and the menus are drawn, so they show the key's result in
// the same frame.
func (s *state) menuKeys(gtx layout.Context) {
	m := &s.menu
	if !m.active() {
		return
	}
	fs := []event.Filter{}
	for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow,
		key.NameReturn, key.NameEnter, key.NameEscape, key.NameHome, key.NameEnd, key.NameSpace} {
		fs = append(fs, key.Filter{Focus: &m.tag, Name: n})
	}
	fs = append(fs, key.FocusFilter{Target: &m.tag})
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			return
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		s.menuKey(ke.Name)
		if !m.active() {
			return
		}
	}
}

// deepest returns the popup that has the keyboard: the innermost submenu.
func (p *popup) deepest() *popup {
	for p.child != nil {
		p = p.child
	}
	return p
}

func (p *popup) parentOf(c *popup) *popup {
	for q := p; q != nil; q = q.child {
		if q.child == c {
			return q
		}
	}
	return nil
}

func (s *state) menuKey(name key.Name) {
	m := &s.menu
	n := len(m.tops)
	if m.pop == nil {
		// The bar has the keyboard, no dropdown is open.
		switch name {
		case key.NameLeftArrow:
			m.hot = (m.hot + n - 1) % n
		case key.NameRightArrow:
			m.hot = (m.hot + 1) % n
		case key.NameDownArrow, key.NameReturn, key.NameEnter, key.NameSpace:
			s.openTopMenu(m.hot, true)
		case key.NameHome:
			m.hot = 0
		case key.NameEnd:
			m.hot = n - 1
		case key.NameEscape:
			s.closeMenus()
		}
		return
	}
	p := m.pop.deepest()
	p.reveal = true
	switch name {
	case key.NameDownArrow:
		next := firstEnabled(s, p.items, p.sel+1, 1)
		if next < 0 {
			next = firstEnabled(s, p.items, 0, 1)
		}
		p.sel = next
	case key.NameUpArrow:
		start := p.sel - 1
		if p.sel < 0 {
			start = len(p.items) - 1
		}
		next := firstEnabled(s, p.items, start, -1)
		if next < 0 {
			next = firstEnabled(s, p.items, len(p.items)-1, -1)
		}
		p.sel = next
	case key.NameHome:
		p.sel = firstEnabled(s, p.items, 0, 1)
	case key.NameEnd:
		p.sel = firstEnabled(s, p.items, len(p.items)-1, -1)
	case key.NameReturn, key.NameEnter, key.NameSpace:
		if p.sel >= 0 {
			s.activateItem(p, p.sel, true)
		}
	case key.NameRightArrow:
		if p.sel >= 0 && p.items[p.sel].sub != nil {
			s.activateItem(p, p.sel, true)
		} else if !m.ctx && m.open >= 0 {
			s.openTopMenu((m.open+1)%n, true)
		}
	case key.NameLeftArrow:
		if parent := m.pop.parentOf(p); parent != nil {
			parent.child = nil
		} else if !m.ctx && m.open >= 0 {
			s.openTopMenu((m.open+n-1)%n, true)
		}
	case key.NameEscape:
		if parent := m.pop.parentOf(p); parent != nil {
			parent.child = nil
		} else if m.ctx || m.hot < 0 {
			s.closeMenus()
		} else {
			// Back to the bar.
			m.pop, m.open = nil, -1
		}
	}
}

// altTapsMenu is whether a tap of Alt focuses the menu bar: on Windows and
// Linux; on macOS Option types characters. Tests set it.
var altTapsMenu = runtime.GOOS != "darwin"

// altKeys turns a tap of the Alt key into focusing the menu bar when focus
// is true (no dialog, palette or C64 screen has the keyboard). It takes the
// Alt key either way.
func (s *state) altKeys(ke key.Event, focus bool) bool {
	if !altTapsMenu {
		return false
	}
	m := &s.menu
	switch {
	case ke.Name == key.NameAlt && ke.State == key.Press:
		// AltGr arrives as Ctrl+Alt and types letters: not a tap.
		m.altDown = ke.Modifiers&(key.ModCtrl|key.ModShift) == 0
		return true
	case ke.Name == key.NameAlt && ke.State == key.Release:
		was := m.altDown
		m.altDown = false
		if was && focus {
			s.focusMenuBar()
		}
		return true
	}
	m.altDown = false // another key while Alt is down: Alt was a modifier
	return false
}

// ---- drawing ----

// A frame handles all pointer events of a menu level before it paints any
// row of it: an event of a later row (the pointer entered row 3) changes
// what an earlier row (row 2, highlighted until now) looks like, and that
// frame is the last one until the next input. The same holds for the titles
// of the bar, and the keys of the menus are handled before the bar is drawn
// (layout calls menuKeys first).
//
// Where the pointer is comes from Enter, Leave and Cancel per row (inside),
// not from the order of the events: rows are handled one after another, so a
// fast move over several rows between two frames hands over the events of
// row 2 before those of row 3 whichever way the pointer went. A row
// highlights when the row under the pointer changes, so the keyboard and the
// pointer share one highlight: the last to move wins.

// menuRowKinds are the pointer events a row and a title take.
const menuRowKinds = pointer.Press | pointer.Enter | pointer.Leave | pointer.Cancel

// hoverIn tells whether the pointer is in a row after the row's events evs,
// given whether it was in it before.
func hoverIn(inside bool, evs []pointer.Event) bool {
	for _, pe := range evs {
		switch pe.Kind {
		case pointer.Enter:
			inside = true
		case pointer.Leave, pointer.Cancel:
			inside = false
		}
	}
	return inside
}

// pressedPrimary reports whether evs has a press of the primary button.
func pressedPrimary(evs []pointer.Event) bool {
	for _, pe := range evs {
		if pe.Kind == pointer.Press && pe.Buttons == pointer.ButtonPrimary {
			return true
		}
	}
	return false
}

// hoverRow highlights the row the pointer moved into (i, or -1 when it
// left the rows). A greyed out row and the space outside the rows highlight
// nothing, except that the row of an open submenu stays highlighted while
// the pointer is outside the rows: it is on its way into the submenu.
func (s *state) hoverRow(p *popup, i int) {
	switch {
	case i >= 0 && s.enabledItem(p.items[i]):
		p.sel = i
		if p.items[i].sub != nil {
			s.activateItem(p, i, false)
		} else {
			p.child = nil
		}
	case i < 0 && p.child != nil:
	default:
		p.sel = -1
		p.child = nil
	}
}

// itemChecked tells whether a row shows a check box: a setting that is on.
func (s *state) itemChecked(it menuItem) bool {
	if it.checked {
		return true
	}
	if _, _, ok := machineCmdOf(it.cmd); ok {
		return s.machineCmdChecked(it.cmd)
	}
	switch it.cmd {
	case ide.CmdStopOnBRK:
		return s.dbgStatus.Stops.BRK
	case ide.CmdStopOnIRQ:
		return s.dbgStatus.Stops.IRQ
	case ide.CmdStopOnNMI:
		return s.dbgStatus.Stops.NMI
	case ide.CmdViewToolbar:
		return s.tbar.visible
	case ide.CmdViewMinimap:
		return s.minimap
	case ide.CmdViewWordWrap:
		t := s.fgroup().cur()
		return t != nil && t.od != nil && t.ed.Wrap()
	case ide.CmdViewAsmInfo:
		return s.asmInfo
	case ide.CmdViewBasicCost:
		return s.bc.on
	case ide.CmdViewBasicProfile:
		return s.resultOpen(resBasicProf)
	case ide.CmdViewGitMarkers:
		return s.gitMarks
	case ide.CmdViewStickyScroll:
		return s.crumb.stickyOn
	case ide.CmdViewBreadcrumbs:
		return s.crumb.barOn
	case ide.CmdViewInlayHints:
		return s.inlay
	case ide.CmdViewCoverage:
		return !s.keep.covHide
	case ide.CmdThemeSystem:
		return s.themeSystem
	case ide.CmdThemePageZeroDark, ide.CmdThemePageZeroLight, ide.CmdThemeSolarizedDark, ide.CmdThemeSolarizedLight,
		ide.CmdThemeGruvboxDark, ide.CmdThemeNord, ide.CmdThemeC64:
		return !s.themeSystem && themeOf(it.cmd) == tok()
	case ide.CmdViewLanguageEn:
		return s.langIs("en")
	case ide.CmdViewLanguagePl:
		return s.langIs("pl")
	case ide.CmdViewPixelFont:
		return s.look.pixelFont
	case ide.CmdViewPetsciiGlyphs:
		return s.look.petsciiGlyphs
	case ide.CmdEditAutoNumber:
		return s.look.autoNumber
	case ide.CmdEditPetsciiKeys:
		return s.look.petsciiKeys
	case ide.CmdEditVim:
		return s.vim.on
	case ide.CmdTogglePreview:
		return s.prev.visible
	case ide.CmdToggleMemMap:
		return s.mm.visible
	case ide.CmdViewScratchpad:
		return s.pad.visible
	case ide.CmdViewVarsMap:
		return s.vars.visible
	case ide.CmdViewFlow:
		return s.flow.visible
	case ide.CmdDebugFrameXray:
		return s.xray.visible
	case ide.CmdScratchpadSymbols:
		return s.pad.symbols
	case ide.CmdMusicToggle:
		return s.mus.visible && s.mus.tab == musicTabTunes
	case ide.CmdSFXToggle:
		return s.mus.visible && s.mus.tab == musicTabSFX
	case ide.CmdToggleHelp:
		return s.help.visible
	case ide.CmdGitToggle:
		return s.gp.visible
	case ide.CmdHelpGuidance:
		return s.guideInit().Enabled
	case ide.CmdToggleSID:
		return s.sid.visible
	case ide.CmdEmuToggle:
		return s.emu.visible
	case ide.CmdEmuWarp:
		return s.emu.sess != nil && s.emu.sess.Warp()
	case ide.CmdLivePreview:
		_, live := s.uiFlags()
		return live
	case ide.CmdInlineValues:
		return s.inlineVals
	case ide.CmdApplyOnSave:
		return s.autoApplyOn()
	}
	return false
}

// scrollArrow paints a strip of a menu with a small triangle pointing up or
// down: there are more rows that way.
func scrollArrow(gtx layout.Context, r image.Rectangle, up bool) {
	fill(gtx, r, tok().Overlay)
	cx, cy := float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2)
	u := float32(gtx.Dp(4))
	var p clip.Path
	p.Begin(gtx.Ops)
	if up {
		p.MoveTo(f32.Pt(cx-u, cy+u/2))
		p.LineTo(f32.Pt(cx+u, cy+u/2))
		p.LineTo(f32.Pt(cx, cy-u/2))
	} else {
		p.MoveTo(f32.Pt(cx-u, cy-u/2))
		p.LineTo(f32.Pt(cx+u, cy-u/2))
		p.LineTo(f32.Pt(cx, cy+u/2))
	}
	p.Close()
	paint.FillShape(gtx.Ops, tok().TextSecondary, clip.Outline{Path: p.End()}.Op())
}

// layoutMenuBar draws the bar and returns its height.
func (s *state) layoutMenuBar(gtx layout.Context) int {
	m := &s.menu
	if s.nm.on() {
		return 0 // the menus are in the system's menu bar
	}
	w := gtx.Constraints.Max.X
	h := gtx.Dp(menuBarDp)
	fill(gtx, image.Rect(0, 0, w, h), tok().Chrome)
	fill(gtx, image.Rect(0, h-1, w, h), tok().Border)
	pad := gtx.Dp(10)
	x := gtx.Dp(4)
	total := x
	tws := make([]int, len(m.titles))
	for i, title := range m.titles {
		tws[i] = s.textW(gtx, title, menuTextSp) + 2*pad
		total += tws[i]
	}
	// Titles that do not fit move into the overflow menu, from the last.
	limit := w
	m.more = image.Rectangle{}
	if total > w {
		moreW := h + gtx.Dp(4)
		limit = w - moreW
		m.more = image.Rect(w-moreW, 0, w, h)
	}
	for i := range m.titles {
		if x+tws[i] > limit {
			m.rects[i] = image.Rectangle{}
			continue
		}
		m.rects[i] = image.Rect(x, 0, x+tws[i], h)
		x = m.rects[i].Max.X
	}
	// The events of every title first.
	if len(m.in) != len(m.titles) {
		m.in = make([]bool, len(m.titles))
	}
	hover, pressed := -1, -1
	for i := range m.titles {
		if m.rects[i].Empty() {
			m.in[i] = false
			continue
		}
		evs := areaEvents(gtx, m.hits[i], menuRowKinds, false)
		m.in[i] = hoverIn(m.in[i], evs)
		if m.in[i] {
			hover = i
		}
		if pressedPrimary(evs) {
			pressed = i
		}
	}
	if hover != m.hover {
		m.hover = hover
		// With a dropdown open, the title under the pointer opens its own.
		if hover >= 0 && m.pop != nil && !m.ctx && m.open != hover {
			s.openTopMenu(hover, m.hot >= 0)
		}
	}
	if pressed >= 0 {
		if m.open == pressed {
			s.closeMenus()
		} else {
			s.openTopMenu(pressed, false)
		}
	}
	m.litTitles = m.litTitles[:0]
	for i, title := range m.titles {
		r := m.rects[i]
		if r.Empty() {
			continue
		}
		areaOpS(gtx, m.hits[i], r, pointer.CursorDefault, sem{role: roleButton, label: title, desc: s.tr.T("a11y_menu"), selected: m.open == i})
		bg := tok().Chrome
		if m.open == i || m.hot == i {
			bg = tok().Selection
			m.litTitles = append(m.litTitles, i)
		}
		fill(gtx, r, bg)
		s.drawText(gtx, image.Pt(r.Min.X+pad, s.vcenter(gtx, menuTextSp, h)), title, menuTextSp, tok().Text, 0)
	}
	if !m.more.Empty() {
		lit := m.open >= 0 && m.rects[m.open].Empty() || m.hot >= 0 && m.rects[m.hot].Empty()
		if s.btn(gtx, &m.moreBtn, m.more.Inset(gtx.Dp(1)), btnSpec{icon: icons.Ellipsis, variant: kit.Secondary, size: kit.Small, on: lit, tip: s.tr.T("menu_more")}) {
			if m.pop != nil && !m.ctx && m.open >= 0 && m.rects[m.open].Empty() {
				s.closeMenus()
			} else {
				s.openMoreMenu(false)
			}
		}
	}
	return h
}

// hiddenTitles are the titles that are in the overflow menu.
func (s *state) hiddenTitles() []int {
	var out []int
	for i, r := range s.menu.rects {
		if r.Empty() {
			out = append(out, i)
		}
	}
	return out
}

// openMoreMenu opens the overflow menu: each hidden title is a submenu.
func (s *state) openMoreMenu(kbd bool) {
	m := &s.menu
	var items []menuItem
	for _, i := range s.hiddenTitles() {
		items = append(items, menuItem{label: m.titles[i], sub: m.tops[i].items})
	}
	if len(items) == 0 {
		return
	}
	m.open, m.ctx = -1, false
	if kbd {
		m.hot = s.hiddenTitles()[0]
	}
	m.pop = newPopup(items, image.Pt(m.more.Min.X, m.more.Max.Y))
	if kbd {
		m.pop.sel = 0
		m.pop.reveal = true
	}
	m.focus = true
}

// layoutMenuOverlay draws the open menu above everything and handles its
// clicks. It runs last in a frame.
func (s *state) layoutMenuOverlay(gtx layout.Context) {
	m := &s.menu
	if m.pop == nil && m.hot < 0 {
		return
	}
	win := gtx.Constraints.Max
	// The keyboard focus tag.
	if m.focus {
		m.focus = false
		gtx.Execute(key.FocusCmd{Tag: &m.tag})
	}
	{
		st := clip.Rect{Max: image.Pt(1, 1)}.Push(gtx.Ops)
		event.Op(gtx.Ops, &m.tag)
		st.Pop()
	}
	// The keys were handled before the bar was drawn; this call registers
	// the key filters of a menu that opened later in this frame (a click on
	// a title), without which the focus above does not take.
	s.menuKeys(gtx)
	if m.pop == nil {
		return
	}
	// A click outside closes the menu; the bar stays clickable.
	top := gtx.Dp(menuBarDp)
	if m.ctx {
		top = 0
	}
	for _, pe := range areaS(gtx, &m.scrim, image.Rect(0, top, win.X, win.Y), pointer.Press, pointer.CursorDefault, btnSem(s.tr.T("a11y_menu_close"))) {
		if pe.Kind == pointer.Press {
			s.closeMenus()
			gtx.Execute(op.InvalidateCmd{})
			return
		}
	}
	root := m.pop
	for p := root; p != nil; p = p.child {
		if !s.layoutPopup(gtx, root, p, win, top) || m.pop != root {
			// A row ran its command and closed the menus.
			gtx.Execute(op.InvalidateCmd{})
			return
		}
	}
}

// layoutPopup draws one menu level and handles hover, clicks and scrolling.
// A menu taller than the window below top scrolls. It returns false when a
// row closed the menus.
func (s *state) layoutPopup(gtx layout.Context, root, p *popup, win image.Point, top int) bool {
	rowH, sepH, pad := gtx.Dp(menuRowDp), gtx.Dp(menuSepDp), gtx.Dp(12)
	gap := gtx.Dp(28)
	edge := gtx.Dp(4) // the margin above the first and below the last row
	w, hgt := 0, 2*edge
	for _, it := range p.items {
		if it.sep {
			hgt += sepH
			continue
		}
		hgt += rowH
		tw := s.textW(gtx, s.itemTitle(it), menuTextSp)
		if it.cmd != "" {
			if sc := s.shortcut(it.cmd); sc != "" {
				tw += gap + s.textW(gtx, sc, menuTextSp)
			}
		}
		if it.sub != nil {
			tw += gap
		}
		if it.value != "" {
			tw += gap + s.textW(gtx, it.value, menuTextSp)
		}
		w = max(w, tw)
	}
	w += gtx.Dp(menuCheckDp) + pad + gtx.Dp(9)
	w = min(max(w, gtx.Dp(160)), max(win.X-gtx.Dp(8), gtx.Dp(160)))
	// Keep it inside the window, below top (the bar of a dropdown).
	if p.at.X+w > win.X {
		p.at.X = max(win.X-w, 0)
		if q := root.parentOf(p); q != nil {
			p.at.X = max(q.at.X-w, 0) // a submenu goes to the left of its parent
		}
	}
	p.at.Y = max(p.at.Y, top)
	if p.at.Y+hgt > win.Y {
		p.at.Y = max(win.Y-hgt, top)
	}
	viewH := max(min(hgt, win.Y-p.at.Y), rowH+2*edge)
	box := image.Rect(p.at.X, p.at.Y, p.at.X+w, p.at.Y+viewH)
	maxScroll := hgt - viewH

	// Row positions in the content, before scrolling.
	if len(p.hits) < len(p.items)+1 {
		for len(p.hits) < len(p.items)+1 {
			p.hits = append(p.hits, new(hit))
		}
	}
	if len(p.in) != len(p.items) {
		p.in = make([]bool, len(p.items))
	}
	p.rects = p.rects[:0]
	y := edge
	for _, it := range p.items {
		h := rowH
		if it.sep {
			h = sepH
		}
		p.rects = append(p.rects, image.Rect(box.Min.X+gtx.Dp(3), y, box.Max.X-gtx.Dp(3), y+h))
		y += h
	}

	// Scrolling: the wheel over the menu, and the keyboard's row kept in view.
	for _, pe := range areaEvents(gtx, p.hits[len(p.items)], pointer.Press|pointer.Scroll, false) {
		if pe.Kind == pointer.Scroll {
			p.scroll += int(pe.Scroll.Y)
		}
	}
	evs := make([][]pointer.Event, len(p.items))
	for i, it := range p.items {
		if it.sep {
			continue
		}
		evs[i] = areaEvents(gtx, p.hits[i], menuRowKinds|pointer.Scroll, false)
		for _, pe := range evs[i] {
			if pe.Kind == pointer.Scroll {
				p.scroll += int(pe.Scroll.Y)
			}
		}
	}
	p.scroll = min(max(p.scroll, 0), max(maxScroll, 0))
	before := p.scroll
	if p.reveal && p.sel >= 0 && p.sel < len(p.rects) {
		// Clear of the arrows at the ends, see below.
		r, margin := p.rects[p.sel], edge+gtx.Dp(8)
		if r.Min.Y-margin < p.scroll {
			p.scroll = r.Min.Y - margin
		} else if r.Max.Y+margin > p.scroll+viewH {
			p.scroll = r.Max.Y + margin - viewH
		}
	}
	p.reveal = false
	p.scroll = min(max(p.scroll, 0), max(maxScroll, 0))
	keyScrolled := p.scroll != before
	for i := range p.rects {
		p.rects[i] = p.rects[i].Add(image.Pt(0, box.Min.Y-p.scroll))
	}

	// Hover and clicks.
	hover, pressed := -1, -1
	for i, it := range p.items {
		if it.sep {
			p.in[i] = false
			continue
		}
		p.in[i] = hoverIn(p.in[i], evs[i])
		if p.in[i] {
			hover = i
		}
		if pressedPrimary(evs[i]) {
			pressed = i
		}
	}
	if hover != p.hover {
		p.hover = hover
		if !p.skipHover {
			s.hoverRow(p, hover)
		}
	}
	p.skipHover = keyScrolled
	if pressed >= 0 && s.enabledItem(p.items[pressed]) {
		s.activateItem(p, pressed, false)
		if s.menu.pop != root {
			return false
		}
	} else if pressed >= 0 && p.items[pressed].cmd != "" {
		// A greyed command says why in the status line; the menu stays.
		s.status = s.disabledText(p.items[pressed].cmd)
	} else if pressed >= 0 && p.items[pressed].why != "" && !s.enabledItem(p.items[pressed]) {
		s.status = p.items[pressed].why
	}

	// Drawing.
	// The frame takes the clicks between rows, so the scrim does not close
	// the menu, and the wheel.
	areaOpS(gtx, p.hits[len(p.items)], box, pointer.CursorDefault, panelSem(s.tr.T("a11y_menu"), s.tr.T("a11y_panel")))
	if v := p.fade.Animate(gtx, true); v < 1 {
		defer paint.PushOpacity(gtx.Ops, v).Pop()
	}
	kit.Card(gtx.Ops, gtx, box)
	defer clip.Rect(box.Inset(1)).Push(gtx.Ops).Pop()
	p.lit = p.lit[:0]
	for i, it := range p.items {
		r := p.rects[i]
		if r.Max.Y <= box.Min.Y || r.Min.Y >= box.Max.Y {
			continue
		}
		if it.sep {
			fill(gtx, image.Rect(box.Min.X+pad/2, r.Min.Y+sepH/2, box.Max.X-pad/2, r.Min.Y+sepH/2+1), tok().Border)
			continue
		}
		enabled := s.enabledItem(it)
		areaOpS(gtx, p.hits[i], r, pointer.CursorDefault, s.itemSem(it, enabled))
		if p.sel == i && enabled {
			kit.FillRRect(gtx.Ops, r, gtx.Dp(theme.RadiusSmall)+1, tok().Selection)
			p.lit = append(p.lit, i)
		}
		c := tok().Text
		if !enabled {
			c = tok().TextDisabled
		}
		ty := r.Min.Y + s.vcenter(gtx, menuTextSp, rowH)
		if s.itemChecked(it) {
			icons.Draw(gtx.Ops, icons.Check, menuCheckBox(gtx, r), c)
		}
		tx := r.Min.X + gtx.Dp(menuCheckDp)
		s.drawText(gtx, image.Pt(tx, ty), s.itemTitle(it), menuTextSp, c, r.Max.X-tx-pad+gtx.Dp(3))
		if it.cmd != "" {
			if sc := s.shortcut(it.cmd); sc != "" {
				sw := s.textW(gtx, sc, menuTextSp)
				sc2 := tok().TextSecondary
				if p.sel == i && enabled {
					sc2 = tok().OnSelection(sc2)
				}
				s.drawText(gtx, image.Pt(r.Max.X-pad+gtx.Dp(3)-sw, ty), sc, menuTextSp, sc2, 0)
			}
		}
		if it.value != "" {
			vc := tok().TextSecondary
			if p.sel == i && enabled {
				vc = tok().OnSelection(vc)
			}
			vw := s.textW(gtx, it.value, menuTextSp)
			s.drawText(gtx, image.Pt(r.Max.X-gtx.Dp(22)-vw, ty), it.value, menuTextSp, vc, 0)
		}
		if it.sub != nil {
			chevron(gtx, image.Rect(r.Max.X-gtx.Dp(18), r.Min.Y, r.Max.X-gtx.Dp(4), r.Max.Y), false, c)
		}
		if it.sub != nil && p.child != nil && p.sel == i {
			p.child.at = image.Pt(box.Max.X-gtx.Dp(2), r.Min.Y-edge)
		}
	}
	// Arrows say that there is more above or below.
	if p.scroll > 0 {
		scrollArrow(gtx, image.Rect(box.Min.X+1, box.Min.Y+1, box.Max.X-1, box.Min.Y+edge+gtx.Dp(8)), true)
	}
	if p.scroll < maxScroll {
		scrollArrow(gtx, image.Rect(box.Min.X+1, box.Max.Y-edge-gtx.Dp(8), box.Max.X-1, box.Max.Y-1), false)
	}
	return true
}

// pathLabel shortens a long path for a menu: the last two elements.
func pathLabel(p string) string {
	d, f := filepath.Split(filepath.Clean(p))
	return filepath.Join(filepath.Base(filepath.Clean(d)), f)
}

// menuCheckBox is where the check mark of a menu row r is drawn: centred in
// the check column.
func menuCheckBox(gtx layout.Context, r image.Rectangle) image.Rectangle {
	ic, col := gtx.Dp(menuCheckIc), gtx.Dp(menuCheckDp)
	x := r.Min.X + (col-ic)/2
	y := r.Min.Y + (r.Dy()-ic)/2
	return image.Rect(x, y, x+ic, y+ic)
}

// startsJob says a command starts a build, a run or a debug session.
func startsJob(c ide.Command) bool {
	switch c {
	case ide.CmdBuild, ide.CmdRebuild, ide.CmdRebuildAll, ide.CmdRun, ide.CmdRunUltimate, ide.CmdDebug,
		ide.CmdDebugToCursor, ide.CmdRestartProgram:
		return true
	}
	return false
}

// stackAt turns a position inside a bottom panel (panel coordinates, the
// panel's top at yOff in the stack of bottom panels) into a window position.
func (s *state) stackAt(yOff int, at image.Point) image.Point {
	return image.Pt(s.mainOrg.X+at.X, s.stackTop+yOff+at.Y)
}
