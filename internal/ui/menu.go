package ui

import (
	"image"
	"path/filepath"
	"runtime"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"pagezero/internal/ide"
	"pagezero/internal/sid"
	"pagezero/internal/ui/gfxed"
)

// The menu bar and the pop-up menus (the menus of the bar, and the context
// menus of the explorer and the tabs) are drawn by Gio on every OS. An item
// is a command of the registry: its title is translated, its shortcut comes
// from the active keymap, and it is greyed out when the command is not
// available.

const (
	menuBarDp  = 24
	menuRowDp  = 24
	menuSepDp  = 9
	menuTextSp = shellTextSp
)

// menuItem is one row of a menu.
type menuItem struct {
	cmd      ide.Command       // the command to run; its title and shortcut are shown
	label    string            // the text of an item that is not a command
	act      func()            // what such an item does
	sub      func() []menuItem // a submenu, built when it opens
	sep      bool
	disabled bool // for items without a command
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
}

// menuState is the menu bar's state.
type menuState struct {
	tops    []menuTop
	titles  []string
	hits    []*hit
	rects   []image.Rectangle
	open    int    // the top menu with a dropdown, -1 for none
	hot     int    // the highlighted title while the bar has the keyboard, -1
	pop     *popup // the open dropdown or context menu
	ctx     bool   // pop is a context menu, not a dropdown of the bar
	scrim   hit
	tag     hit // the keyboard focus tag
	focus   bool
	altDown bool // Alt was pressed alone
}

func (m *menuState) active() bool { return m.pop != nil || m.hot >= 0 }

// ---- what is available ----

// cmdEnabled tells whether a command can run now.
func (s *state) cmdEnabled(c ide.Command) bool {
	code := s.fgroup().cur() != nil && s.fgroup().cur().od != nil
	gfxTab := s.curGfx() != nil
	session := s.dbgStatus.Active
	hasProject := s.wsLoaded && s.ws.Project != nil
	if en, ok := s.petsciiCmdEnabled(c); ok {
		return en
	}
	switch c {
	case ide.CmdBuild, ide.CmdRebuild, ide.CmdRebuildAll, ide.CmdRun, ide.CmdRunUltimate:
		return hasProject
	case ide.CmdPrgExportListing:
		v := s.currentPRG()
		return v != nil && len(v.info.Listings) > 0
	case ide.CmdPrgExportSource:
		v := s.currentPRG()
		return v != nil && v.info.HasEntry
	case ide.CmdStop:
		return s.ctl.Status().Busy || s.ctl.SessionRunning()
	case ide.CmdContinue, ide.CmdPause, ide.CmdStepOver, ide.CmdStepInto, ide.CmdStepOut,
		ide.CmdRunToCursor, ide.CmdStepFrame, ide.CmdRunToRaster, ide.CmdStopOnBRK, ide.CmdStopOnIRQ, ide.CmdStopOnNMI, ide.CmdMeasureFunction, ide.CmdMeasureCancel, ide.CmdStopwatchReset,
		ide.CmdProfileStart, ide.CmdProfileStop, ide.CmdProfileSnapshot,
		ide.CmdTimelineCapture, ide.CmdTimelineCancel, ide.CmdHotReloadJump, ide.CmdSnapshotList:
		return session
	case ide.CmdHotReload, ide.CmdSnapshotSave, ide.CmdSnapshotRestore:
		return s.ctl.SessionRunning()
	case ide.CmdProfileClear, ide.CmdProfileCopyCSV:
		return s.keep.a != nil
	case ide.CmdTimelineClear:
		return s.keep.tl != nil
	case ide.CmdToggleBreakpoint, ide.CmdGfxEditAtCaret:
		return code && s.gfx.imp == nil
	case ide.CmdToggleDebugDock:
		return session
	case ide.CmdPreviewOptimize:
		return s.prev.visible && s.cur != nil && previewIsC(s.previewEntry(s.cur))
	case ide.CmdToolTable, ide.CmdToolText, ide.CmdToolScroller, ide.CmdToolCalc, ide.CmdToolGradient:
		return true
	case ide.CmdToolLint:
		return code
	case ide.CmdToolLintClear:
		return len(s.lint) > 0
	case ide.CmdGfxExportPNG, ide.CmdGfxExportPRG:
		return gfxTab
	case ide.CmdGfxExportPointers:
		return gfxTab && s.curGfx().ed.Kind == gfxed.KindSprites
	case ide.CmdGfxExportC:
		return gfxTab && s.curGfx().ed.Kind == gfxed.KindScreen
	case ide.CmdGfxConvertFLI:
		if !gfxTab {
			return false
		}
		k := s.curGfx().ed.Kind
		return k == gfxed.KindFLI || k == gfxed.KindNUFLI
	case ide.CmdGfxExportBins:
		return gfxTab && s.curGfx().ed.Kind == gfxed.KindTiles
	case ide.CmdEditUndo:
		if t := s.fgroup().cur(); t != nil && t.dt != nil {
			return t.dt.writable() && len(t.dt.undo) > 0
		}
		return code
	case ide.CmdEditRedo:
		if t := s.fgroup().cur(); t != nil && t.dt != nil {
			return t.dt.writable() && len(t.dt.redo) > 0
		}
		return code
	case ide.CmdEditCut, ide.CmdEditCopy, ide.CmdEditPaste, ide.CmdEditSelectAll,
		ide.CmdEditAddNextOccurrence, ide.CmdEditSelectAllOccurrences, ide.CmdEditAddCaretAbove, ide.CmdEditAddCaretBelow,
		ide.CmdEditCollapseCarets, ide.CmdEditFind, ide.CmdEditReplace, ide.CmdEditFindNext, ide.CmdEditFindPrev,
		ide.CmdEditFindSelectAll, ide.CmdEditFindCase, ide.CmdEditFindWord, ide.CmdEditFindRegex, ide.CmdEditFindInSelection, ide.CmdEditFindPreserveCase,
		ide.CmdViewFold, ide.CmdViewUnfold, ide.CmdViewFoldAll, ide.CmdViewUnfoldAll:
		return code
	case ide.CmdEditFindInFiles, ide.CmdEditReplaceInFiles:
		return s.exp.rootPath() != ""
	case ide.CmdFileSave, ide.CmdFileSaveAs, ide.CmdFileClose, ide.CmdFileCloseAll:
		return s.fgroup().cur() != nil
	case ide.CmdTrustFolder:
		d := s.trustTarget()
		return d != "" && s.trustedBy(d) == ""
	case ide.CmdUntrustFolder:
		return s.trustedBy(s.trustTarget()) != ""
	case ide.CmdFileSaveAll:
		return len(s.unsavedNames()) > 0
	case ide.CmdProjectExport, ide.CmdProjectPortability:
		return s.ws.Project != nil && !s.ws.Implicit
	case ide.CmdProjectPortFix:
		return len(s.pk.issues) > 0
	case ide.CmdViewSplitRight:
		return s.groupCount() < 4 && len(s.grid.rows[s.grid.fr]) < 2
	case ide.CmdViewSplitDown:
		return s.groupCount() < 4 && len(s.grid.rows) < 2
	case ide.CmdViewCloseGroup:
		return s.groupCount() > 1
	case ide.CmdViewGroup1:
		return s.groupCount() >= 1
	case ide.CmdViewGroup2:
		return s.groupCount() >= 2
	case ide.CmdViewGroup3:
		return s.groupCount() >= 3
	case ide.CmdViewGroup4:
		return s.groupCount() >= 4
	case ide.CmdTabNext, ide.CmdTabPrev:
		return len(s.fgroup().tabs) > 1
	case ide.CmdGoLine, ide.CmdGoBasicLine, ide.CmdGoDefinition, ide.CmdGoReferences, ide.CmdHelpSymbol, ide.CmdEditContextMenu, ide.CmdQuickFix:
		return code
	case ide.CmdNextProblem, ide.CmdPrevProblem:
		return s.probs.Len() > 0
	case ide.CmdGitContinue, ide.CmdGitAbort:
		return s.gp.st != nil && s.gp.st.Operation != ""
	case ide.CmdGitStageHunk, ide.CmdGitDiscardHunk:
		t := s.fgroup().cur()
		return t != nil && t.od != nil && t.od.gitDiff != nil && !t.od.gitDiff.staged
	case ide.CmdGitUnstageHunk:
		t := s.fgroup().cur()
		return t != nil && t.od != nil && t.od.gitDiff != nil && t.od.gitDiff.staged
	case ide.CmdGitInit:
		return s.gp.state == gpsNotRepo || s.gp.state == gpsUnknown && s.trustTarget() != ""
	case ide.CmdGitStageAll, ide.CmdGitUnstageAll, ide.CmdGitFetch, ide.CmdGitPull, ide.CmdGitPush, ide.CmdGitNewBranch:
		return s.gp.state == gpsOK || !s.gp.visible
	case ide.CmdSIDPlayPause:
		return s.sid.sess != nil && s.sid.sess.Tune() != nil
	case ide.CmdSIDStop:
		return s.sid.sess != nil && s.sid.sess.State() != sid.Stopped
	}
	return true
}

// runCommand runs a command if it is available.
func (s *state) runCommand(c ide.Command) {
	if !s.cmdEnabled(c) {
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
	m.open, m.hot = -1, -1
	m.hits = nil
	m.tops = []menuTop{
		{s.tr.T("menu_file"), func() []menuItem {
			return join(cmds(ide.CmdFileNew, ide.CmdFileNewProject, ide.CmdFileOpen, ide.CmdFileOpenFolder),
				[]menuItem{{label: s.tr.T("menu_open_recent"), sub: s.recentItems}}, sepItem,
				cmds(ide.CmdFileSave, ide.CmdFileSaveAs, ide.CmdFileSaveAll), sepItem,
				cmds(ide.CmdFileClose, ide.CmdFileCloseAll), sepItem,
				cmds(ide.CmdTrustFolder, ide.CmdUntrustFolder), sepItem,
				cmds(ide.CmdProjectExport, ide.CmdProjectImport, ide.CmdProjectPortability, ide.CmdProjectPortFix), sepItem,
				cmds(ide.CmdSettingsOpen), sepItem, cmds(ide.CmdFileExit))
		}},
		{s.tr.T("menu_edit"), func() []menuItem {
			return join(cmds(ide.CmdEditUndo, ide.CmdEditRedo, ide.CmdEditCut, ide.CmdEditCopy, ide.CmdEditPaste), sepItem,
				cmds(ide.CmdEditFind, ide.CmdEditReplace, ide.CmdEditFindNext, ide.CmdEditFindPrev, ide.CmdEditFindInSelection,
					ide.CmdEditFindCase, ide.CmdEditFindWord, ide.CmdEditFindRegex, ide.CmdEditFindPreserveCase), sepItem,
				cmds(ide.CmdEditFindInFiles, ide.CmdEditReplaceInFiles), sepItem,
				cmds(ide.CmdEditFormat, ide.CmdEditPetsciiKeys, ide.CmdEditPetsciiPicker, ide.CmdEditVim), sepItem,
				cmds(ide.CmdEditContextMenu, ide.CmdQuickFix))
		}},
		{s.tr.T("menu_selection"), func() []menuItem {
			return join(cmds(ide.CmdEditSelectAll), sepItem,
				cmds(ide.CmdEditFindSelectAll, ide.CmdEditAddNextOccurrence, ide.CmdEditSelectAllOccurrences, ide.CmdEditAddCaretAbove,
					ide.CmdEditAddCaretBelow, ide.CmdEditCollapseCarets))
		}},
		{s.tr.T("menu_view"), func() []menuItem {
			return join(cmds(ide.CmdViewPalette, ide.CmdViewExplorer, ide.CmdToggleProblems, ide.CmdTogglePreview, ide.CmdPreviewOptimize, ide.CmdToggleDebugDock, ide.CmdToggleMemMap, ide.CmdToggleHelp), sepItem,
				cmds(ide.CmdViewSplitRight, ide.CmdViewSplitDown, ide.CmdViewCloseGroup), sepItem,
				cmds(ide.CmdViewFold, ide.CmdViewUnfold, ide.CmdViewFoldAll, ide.CmdViewUnfoldAll, ide.CmdViewMinimap, ide.CmdViewAsmInfo, ide.CmdViewGitMarkers, ide.CmdViewInlayHints, ide.CmdViewPixelFont, ide.CmdViewPetsciiGlyphs), sepItem,
				cmds(ide.CmdViewLanguageEn, ide.CmdViewLanguagePl), sepItem,
				[]menuItem{{label: s.tr.T("menu_sid"), sub: func() []menuItem {
					return cmds(ide.CmdToggleSID, ide.CmdSIDPlayPause, ide.CmdSIDStop, ide.CmdSIDHVSC, ide.CmdSIDKeyboard)
				}}}, sepItem,
				[]menuItem{{label: s.tr.T("menu_focus_group"), sub: func() []menuItem {
					return cmds(ide.CmdViewGroup1, ide.CmdViewGroup2, ide.CmdViewGroup3, ide.CmdViewGroup4)
				}}}, sepItem, cmds(ide.CmdViewMenu))
		}},
		{s.tr.T("menu_go"), func() []menuItem {
			return join(cmds(ide.CmdGoQuickOpen, ide.CmdGoSymbol, ide.CmdGoLine, ide.CmdGoAddress, ide.CmdGoBasicLine, ide.CmdGoDefinition, ide.CmdGoReferences), sepItem, cmds(ide.CmdTabNext, ide.CmdTabPrev), sepItem,
				cmds(ide.CmdNextProblem, ide.CmdPrevProblem))
		}},
		{s.tr.T("menu_build"), func() []menuItem {
			return join(cmds(ide.CmdBuild, ide.CmdRebuild, ide.CmdRebuildAll, ide.CmdRun, ide.CmdStop, ide.CmdRunUltimate, ide.CmdTestUltimate), sepItem,
				cmds(ide.CmdPrgExportListing, ide.CmdPrgExportSource))
		}},
		{s.tr.T("menu_debug"), func() []menuItem {
			return join(cmds(ide.CmdDebug, ide.CmdContinue, ide.CmdPause), sepItem,
				cmds(ide.CmdStepOver, ide.CmdStepInto, ide.CmdStepOut, ide.CmdRunToCursor, ide.CmdStepFrame, ide.CmdRunToRaster), sepItem,
				cmds(ide.CmdStopOnBRK, ide.CmdStopOnIRQ, ide.CmdStopOnNMI), sepItem,
				cmds(ide.CmdToggleBreakpoint), sepItem,
				cmds(ide.CmdHotReload, ide.CmdHotReloadJump), sepItem,
				cmds(ide.CmdSnapshotSave, ide.CmdSnapshotRestore, ide.CmdSnapshotList), sepItem,
				cmds(ide.CmdStopwatchReset, ide.CmdMeasureFunction, ide.CmdMeasureCancel), sepItem,
				cmds(ide.CmdProfileStart, ide.CmdProfileStop, ide.CmdProfileSnapshot, ide.CmdProfileClear, ide.CmdProfileCopyCSV), sepItem,
				cmds(ide.CmdTimelineCapture, ide.CmdTimelineCancel, ide.CmdTimelineClear))
		}},
		{s.tr.T("menu_git"), func() []menuItem {
			return join(cmds(ide.CmdGitToggle, ide.CmdGitRefresh), sepItem,
				cmds(ide.CmdGitCommit, ide.CmdGitStageAll, ide.CmdGitUnstageAll), sepItem,
				cmds(ide.CmdGitFetch, ide.CmdGitPull, ide.CmdGitPush), sepItem,
				cmds(ide.CmdGitBranches, ide.CmdGitNewBranch, ide.CmdGitMerge, ide.CmdGitRebase, ide.CmdGitHistory), sepItem,
				cmds(ide.CmdGitTags, ide.CmdGitNewTag, ide.CmdGitPushTags), sepItem,
				cmds(ide.CmdGitStash, ide.CmdGitStashes), sepItem,
				cmds(ide.CmdGitSubmodules, ide.CmdGitSubmodulesUpdate), sepItem,
				cmds(ide.CmdGitStageHunk, ide.CmdGitUnstageHunk, ide.CmdGitDiscardHunk), sepItem,
				cmds(ide.CmdGitContinue, ide.CmdGitAbort), sepItem,
				cmds(ide.CmdGitCompare), sepItem,
				cmds(ide.CmdGitInit, ide.CmdGitClone))
		}},
		{s.tr.T("menu_tools"), func() []menuItem {
			return join(cmds(ide.CmdToolTable, ide.CmdToolGradient, ide.CmdToolText, ide.CmdToolScroller, ide.CmdToolCalc), sepItem,
				cmds(ide.CmdToolHex, ide.CmdToolDisasm), sepItem,
				cmds(ide.CmdToolLint, ide.CmdToolLintClear), sepItem,
				cmds(ide.CmdGfxEditAtCaret, ide.CmdGfxImport, ide.CmdGfxOpen, ide.CmdGfxNewTiles, ide.CmdGfxNewFLI, ide.CmdGfxConvertFLI), sepItem,
				cmds(ide.CmdGfxExportPNG, ide.CmdGfxExportPointers, ide.CmdGfxExportPRG, ide.CmdGfxExportC, ide.CmdGfxExportBins))
		}},
		{s.tr.T("menu_music"), func() []menuItem {
			return join(cmds(ide.CmdMusicToggle, ide.CmdSFXToggle), sepItem,
				cmds(ide.CmdMusicAdd, ide.CmdMusicInclude, ide.CmdMusicPlayer, ide.CmdMusicReloc), sepItem,
				cmds(ide.CmdMusicTracker, ide.CmdMusicExport, ide.CmdMusicSIDChips), sepItem, cmds(ide.CmdSFXExport))
		}},
		{s.tr.T("menu_help"), func() []menuItem {
			return cmds(ide.CmdHelpSymbol, ide.CmdHelpInsertExample, ide.CmdHelpTutorials, ide.CmdHelpGuidance, ide.CmdHelpResetHints, ide.CmdHelpKeymap, ide.CmdHelpAbout)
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
		return []menuItem{{label: s.tr.T("menu_no_recent"), disabled: true}}
	}
	out = append(out, menuItem{sep: true}, menuItem{label: s.tr.T("menu_clear_recent"), act: func() {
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
	m.open, m.ctx = i, false
	if kbd {
		m.hot = i
	}
	r := m.rects[i]
	m.pop = &popup{items: m.tops[i].items(), at: image.Pt(r.Min.X, r.Max.Y), sel: -1}
	if kbd {
		m.pop.sel = firstEnabled(s, m.pop.items, 0, 1)
	}
	m.focus = true
}

// openContext opens a context menu at a window position.
func (s *state) openContext(items []menuItem, at image.Point) {
	m := &s.menu
	m.open, m.hot, m.ctx = -1, -1, true
	m.pop = &popup{items: items, at: at, sel: -1}
	m.focus = true
}

func (s *state) closeMenus() {
	m := &s.menu
	if !m.active() {
		return
	}
	m.pop, m.open, m.hot, m.ctx = nil, -1, -1, false
	s.refocus()
}

// focusMenuBar puts the keyboard on the menu bar (Alt, F10).
func (s *state) focusMenuBar() {
	m := &s.menu
	if m.hot >= 0 || m.pop != nil {
		s.closeMenus()
		return
	}
	m.hot = 0
	m.focus = true
}

func (s *state) enabledItem(it menuItem) bool {
	switch {
	case it.sep:
		return false
	case it.cmd != "":
		return s.cmdEnabled(it.cmd)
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
	if it.cmd != "" {
		return s.cmdTitle(it.cmd)
	}
	return it.label
}

// activateItem runs a row: it opens a submenu, or closes the menus and runs
// the command.
func (s *state) activateItem(p *popup, i int, kbd bool) {
	it := p.items[i]
	if !s.enabledItem(it) {
		return
	}
	if it.sub != nil {
		p.child = &popup{items: it.sub(), sel: -1}
		p.sel = i
		if kbd {
			p.child.sel = firstEnabled(s, p.child.items, 0, 1)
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

// menuKeys handles the keys of the menu bar and the open menu.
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

// altKeys turns a tap of the Alt key into focusing the menu bar. It is for
// Windows and Linux; on macOS Option types characters.
func (s *state) altKeys(ke key.Event) bool {
	if runtime.GOOS == "darwin" {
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
		if was {
			s.focusMenuBar()
		}
		return true
	}
	m.altDown = false // another key while Alt is down: Alt was a modifier
	return false
}

// ---- drawing ----

// layoutMenuBar draws the bar and returns its height.
func (s *state) layoutMenuBar(gtx layout.Context) int {
	m := &s.menu
	w := gtx.Constraints.Max.X
	h := gtx.Dp(menuBarDp)
	fill(gtx, image.Rect(0, 0, w, h), colBar)
	fill(gtx, image.Rect(0, h-1, w, h), colBorder)
	pad := gtx.Dp(10)
	x := gtx.Dp(4)
	for i, title := range m.titles {
		tw := s.textW(gtx, title, menuTextSp)
		r := image.Rect(x, 0, x+tw+2*pad, h)
		m.rects[i] = r
		for _, pe := range area(gtx, m.hits[i], r, pointer.Press|pointer.Enter, pointer.CursorDefault) {
			switch {
			case pe.Kind == pointer.Press && pe.Buttons == pointer.ButtonPrimary:
				if m.open == i {
					s.closeMenus()
				} else {
					s.openTopMenu(i, false)
				}
			case pe.Kind == pointer.Enter && m.pop != nil && !m.ctx && m.open != i:
				s.openTopMenu(i, m.hot >= 0)
			}
		}
		bg := colBar
		if m.open == i || m.hot == i {
			bg = colSel
		}
		fill(gtx, r, bg)
		s.drawText(gtx, image.Pt(r.Min.X+pad, s.vcenter(gtx, menuTextSp, h)), title, menuTextSp, colText, 0)
		x = r.Max.X
	}
	return h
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
	s.menuKeys(gtx)
	if m.pop == nil {
		return
	}
	// A click outside closes the menu; the bar stays clickable.
	top := gtx.Dp(menuBarDp)
	if m.ctx {
		top = 0
	}
	for _, pe := range area(gtx, &m.scrim, image.Rect(0, top, win.X, win.Y), pointer.Press, pointer.CursorDefault) {
		if pe.Kind == pointer.Press {
			s.closeMenus()
			gtx.Execute(op.InvalidateCmd{})
			return
		}
	}
	for p := m.pop; p != nil; p = p.child {
		s.layoutPopup(gtx, m.pop, p, win)
	}
}

// layoutPopup draws one menu level and handles hover and clicks.
func (s *state) layoutPopup(gtx layout.Context, root, p *popup, win image.Point) {
	rowH, sepH, pad := gtx.Dp(menuRowDp), gtx.Dp(menuSepDp), gtx.Dp(12)
	gap := gtx.Dp(28)
	w, hgt := 0, gtx.Dp(8)
	for _, it := range p.items {
		if it.sep {
			hgt += sepH
			continue
		}
		hgt += rowH
		tw := s.textW(gtx, s.itemTitle(it), menuTextSp)
		if it.cmd != "" {
			if sc := s.keymap.Shortcut(it.cmd); sc != "" {
				tw += gap + s.textW(gtx, sc, menuTextSp)
			}
		}
		if it.sub != nil {
			tw += gap
		}
		w = max(w, tw)
	}
	w += 2 * pad
	w = min(max(w, gtx.Dp(160)), max(win.X-gtx.Dp(8), gtx.Dp(160)))
	// Keep it inside the window.
	if p.at.X+w > win.X {
		p.at.X = max(win.X-w, 0)
		if q := root.parentOf(p); q != nil {
			p.at.X = max(q.at.X-w, 0) // a submenu goes to the left of its parent
		}
	}
	if p.at.Y+hgt > win.Y {
		p.at.Y = max(win.Y-hgt, 0)
	}
	box := image.Rect(p.at.X, p.at.Y, p.at.X+w, p.at.Y+hgt)
	// Swallow clicks on the frame so the scrim does not close the menu.
	if len(p.hits) < len(p.items)+1 {
		for len(p.hits) < len(p.items)+1 {
			p.hits = append(p.hits, new(hit))
		}
	}
	_ = area(gtx, p.hits[len(p.items)], box, pointer.Press, pointer.CursorDefault)
	fill(gtx, box, colPopup)
	outline(gtx, box, colBorder)

	p.rects = p.rects[:0]
	y := box.Min.Y + gtx.Dp(4)
	for i, it := range p.items {
		if it.sep {
			p.rects = append(p.rects, image.Rect(box.Min.X, y, box.Max.X, y+sepH))
			fill(gtx, image.Rect(box.Min.X+pad/2, y+sepH/2, box.Max.X-pad/2, y+sepH/2+1), colBorder)
			y += sepH
			continue
		}
		r := image.Rect(box.Min.X+gtx.Dp(3), y, box.Max.X-gtx.Dp(3), y+rowH)
		p.rects = append(p.rects, r)
		enabled := s.enabledItem(it)
		for _, pe := range area(gtx, p.hits[i], r, pointer.Press|pointer.Enter, pointer.CursorDefault) {
			switch {
			case pe.Kind == pointer.Enter && enabled:
				p.sel = i
				if it.sub != nil {
					s.activateItem(p, i, false)
				} else {
					p.child = nil
				}
			case pe.Kind == pointer.Press && pe.Buttons == pointer.ButtonPrimary && enabled:
				s.activateItem(p, i, false)
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		if p.sel == i && enabled {
			fill(gtx, r, colSel)
		}
		c := colText
		if !enabled {
			c = colDim
		}
		ty := y + s.vcenter(gtx, menuTextSp, rowH)
		if it.cmd == ide.CmdStopOnBRK && s.dbgStatus.Stops.BRK || it.cmd == ide.CmdStopOnIRQ && s.dbgStatus.Stops.IRQ || it.cmd == ide.CmdStopOnNMI && s.dbgStatus.Stops.NMI ||
			it.cmd == ide.CmdViewMinimap && s.minimap || it.cmd == ide.CmdViewAsmInfo && s.asmInfo || it.cmd == ide.CmdViewGitMarkers && s.gitMarks || it.cmd == ide.CmdViewInlayHints && s.inlay || it.cmd == ide.CmdViewLanguageEn && s.langIs("en") || it.cmd == ide.CmdViewLanguagePl && s.langIs("pl") || it.cmd == ide.CmdViewPixelFont && s.look.pixelFont || it.cmd == ide.CmdViewPetsciiGlyphs && s.look.petsciiGlyphs || it.cmd == ide.CmdEditPetsciiKeys && s.look.petsciiKeys || it.cmd == ide.CmdEditVim && s.vim.on ||
			it.cmd == ide.CmdTogglePreview && s.prev.visible || it.cmd == ide.CmdToggleMemMap && s.mm.visible || it.cmd == ide.CmdMusicToggle && s.mus.visible && s.mus.tab == musicTabTunes || it.cmd == ide.CmdSFXToggle && s.mus.visible && s.mus.tab == musicTabSFX || it.cmd == ide.CmdToggleHelp && s.help.visible || it.cmd == ide.CmdGitToggle && s.gp.visible || it.cmd == ide.CmdHelpGuidance && s.guideInit().Enabled || it.cmd == ide.CmdToggleSID && s.sid.visible {
			// A check box, drawn: the embedded fonts have no check mark glyph.
			sz := gtx.Dp(6)
			fill(gtx, image.Rect(r.Min.X+gtx.Dp(3), y+(rowH-sz)/2, r.Min.X+gtx.Dp(3)+sz, y+(rowH+sz)/2), c)
		}
		s.drawText(gtx, image.Pt(r.Min.X+pad-gtx.Dp(3), ty), s.itemTitle(it), menuTextSp, c, r.Dx()-pad)
		if it.cmd != "" {
			if sc := s.keymap.Shortcut(it.cmd); sc != "" {
				sw := s.textW(gtx, sc, menuTextSp)
				s.drawText(gtx, image.Pt(r.Max.X-pad+gtx.Dp(3)-sw, ty), sc, menuTextSp, colDim, 0)
			}
		}
		if it.sub != nil {
			chevron(gtx, image.Rect(r.Max.X-gtx.Dp(18), r.Min.Y, r.Max.X-gtx.Dp(4), r.Max.Y), false, c)
		}
		y += rowH
		if it.sub != nil && p.child != nil && p.sel == i {
			p.child.at = image.Pt(box.Max.X-gtx.Dp(2), r.Min.Y-gtx.Dp(4))
		}
	}
}

// pathLabel shortens a long path for a menu: the last two elements.
func pathLabel(p string) string {
	d, f := filepath.Split(filepath.Clean(p))
	return filepath.Join(filepath.Base(filepath.Clean(d)), f)
}
