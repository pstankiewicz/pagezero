package ui

import (
	"errors"
	"fmt"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"pagezero/internal/editor/document"
	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/tools"
)

// registerShellCommands binds the commands of the window shell: files, tabs,
// groups, the explorer, the palette, the editing commands and help.
func (s *state) registerShellCommands() {
	d := &s.disp
	d.On(ide.CmdFileNew, s.newUntitled)
	d.On(ide.CmdFileNewProject, s.openNewProject)
	d.On(ide.CmdFileNewDisk, s.askNewDisk)
	d.On(ide.CmdFileOpen, s.dlgOpenFile)
	d.On(ide.CmdFileOpenFolder, s.dlgOpenFolder)
	d.On(ide.CmdFileOpenRecent, s.openRecentList)
	d.On(ide.CmdFilePrgToProject, s.prgProjectStart)
	d.On(ide.CmdFileSave, s.saveActive)
	d.On(ide.CmdFileSaveAs, s.saveAsCurrent)
	d.On(ide.CmdFileSaveAll, s.saveAllCmd)
	d.On(ide.CmdFileReload, s.reloadCmd)
	d.On(ide.CmdFileClose, s.closeActive)
	d.On(ide.CmdFileCloseAll, s.closeAllTabs)
	d.On(ide.CmdFileCloseFolder, s.closeFolder)
	d.On(ide.CmdTrustFolder, s.trustFolder)
	d.On(ide.CmdUntrustFolder, s.untrustFolder)
	d.On(ide.CmdFileExit, func() {
		if s.nm.on() {
			// macOS quits: the same way as Quit in the Dock (nativeTerminate).
			s.nm.be.terminate()
			return
		}
		s.askUnsaved(s.closeNow)
	})

	edit := func(name key.Name, mods key.Modifiers) func() {
		return func() { s.editorDo(name, mods) }
	}
	d.On(ide.CmdEditUndo, func() { s.editStep(false) })
	d.On(ide.CmdEditRedo, func() { s.editStep(true) })
	d.On(ide.CmdEditCut, edit("X", key.ModShortcut))
	d.On(ide.CmdEditCopy, edit("C", key.ModShortcut))
	d.On(ide.CmdEditPaste, edit("V", key.ModShortcut))
	d.On(ide.CmdEditSelectAll, edit("A", key.ModShortcut))

	// Carets, folds and the minimap work through the editor's methods, not
	// its keys.
	onEd := func(c ide.Command, f func(e *view.Editor)) {
		d.On(c, func() {
			if t := s.fgroup().cur(); t != nil && t.od != nil {
				f(t.ed)
				s.focus = true
			}
		})
	}
	onEd(ide.CmdEditAddNextOccurrence, (*view.Editor).AddNextOccurrence)
	onEd(ide.CmdEditSelectAllOccurrences, (*view.Editor).SelectAllOccurrences)
	onEd(ide.CmdEditAddCaretAbove, (*view.Editor).AddCaretAbove)
	onEd(ide.CmdEditAddCaretBelow, (*view.Editor).AddCaretBelow)
	onEd(ide.CmdEditCollapseCarets, (*view.Editor).CollapseCarets)
	onEd(ide.CmdEditMoveLineUp, func(e *view.Editor) { e.MoveSelectedLines(-1) })
	onEd(ide.CmdEditMoveLineDown, func(e *view.Editor) { e.MoveSelectedLines(1) })
	onEd(ide.CmdEditDuplicateLineUp, func(e *view.Editor) { e.DuplicateLines(false) })
	onEd(ide.CmdEditDuplicateLineDown, func(e *view.Editor) { e.DuplicateLines(true) })
	onEd(ide.CmdViewFold, (*view.Editor).FoldCaret)
	onEd(ide.CmdViewUnfold, (*view.Editor).UnfoldCaret)
	onEd(ide.CmdViewFoldAll, (*view.Editor).FoldAll)
	onEd(ide.CmdViewUnfoldAll, (*view.Editor).UnfoldAll)
	onEd(ide.CmdViewFoldComments, func(e *view.Editor) { e.FoldComments() })
	d.On(ide.CmdViewMinimap, func() { s.setMinimap(!s.minimap, true) })
	d.On(ide.CmdViewWordWrap, s.toggleWrap)
	d.On(ide.CmdViewAsmInfo, func() { s.setAsmInfo(!s.asmInfo, true) })
	d.On(ide.CmdViewInlayHints, func() { s.setInlay(!s.inlay, true) })
	d.On(ide.CmdInlineValues, func() { s.setInlineValues(!s.inlineVals, true) })
	d.On(ide.CmdViewGitMarkers, func() { s.setGitMarkers(!s.gitMarks, true) })
	d.On(ide.CmdViewStickyScroll, func() { s.setStickyScroll(!s.crumb.stickyOn, true) })
	d.On(ide.CmdViewBreadcrumbs, func() { s.setBreadcrumbs(!s.crumb.barOn, true) })
	d.On(ide.CmdGoBreadcrumbs, s.focusBreadcrumbs)
	d.On(ide.CmdViewLanguageEn, func() { s.setUILanguage("en", true) })
	d.On(ide.CmdViewLanguagePl, func() { s.setUILanguage("pl", true) })
	d.On(ide.CmdGitCompare, s.compareWithHEAD)
	s.registerLookCommands()

	d.On(ide.CmdViewExplorer, s.toggleExplorer)
	d.On(ide.CmdViewPalette, func() { s.openPalette(palCommands) })
	d.On(ide.CmdGoQuickOpen, func() { s.openPalette(palFiles) })
	d.On(ide.CmdViewSplitRight, func() { s.splitFocused(true) })
	d.On(ide.CmdViewSplitDown, func() { s.splitFocused(false) })
	d.On(ide.CmdViewCloseGroup, s.closeGroup)
	for i, c := range []ide.Command{ide.CmdViewGroup1, ide.CmdViewGroup2, ide.CmdViewGroup3, ide.CmdViewGroup4} {
		d.On(c, func() { s.focusNth(i) })
	}
	d.On(ide.CmdViewMenu, s.focusMenuBar)
	d.On(ide.CmdViewToolbar, s.toggleToolbar)
	d.On(ide.CmdGoLine, func() { s.openPalette(palLine) })
	d.On(ide.CmdGoAddress, func() { s.openPalette(palAddr) })
	d.On(ide.CmdGoSymbol, func() { s.openPalette(palSymbols) })
	d.On(ide.CmdGoBasicLine, s.askGoToBasicLine)
	d.On(ide.CmdGoDefinition, s.langDefinition)
	d.On(ide.CmdGoReferences, s.langReferences)
	d.On(ide.CmdGoRefNext, func() { s.stepRef(1) })
	d.On(ide.CmdGoRefPrev, func() { s.stepRef(-1) })
	d.On(ide.CmdEditToggleBookmark, s.toggleBookmarkAtCaret)
	d.On(ide.CmdEditNameBookmark, s.nameBookmarkAtCaret)
	d.On(ide.CmdEditClearBookmarks, s.clearBookmarks)
	d.On(ide.CmdViewBookmarks, s.showBookmarks)
	d.On(ide.CmdGoNextBookmark, func() { s.stepBookmark(1) })
	d.On(ide.CmdGoPrevBookmark, func() { s.stepBookmark(-1) })
	d.On(ide.CmdEditRename, s.askRename)
	s.registerHistoryCommands()
	s.registerSnippetCommands()
	s.registerMacroCommands()
	s.registerVarsCommands()
	s.registerFlowCommands()
	s.registerBasicCostCommands()
	s.registerXrayCommands()
	d.On(ide.CmdEditUndoBulk, s.undoBulk)
	d.On(ide.CmdEditUndoDelete, s.undoLastDelete)
	d.On(ide.CmdTabNext, func() { s.stepMRU(1) })
	d.On(ide.CmdTabPrev, func() { s.stepMRU(-1) })
	d.On(ide.CmdTabOrderNext, func() { s.stepTabOrder(1) })
	d.On(ide.CmdTabOrderPrev, func() { s.stepTabOrder(-1) })
	d.On(ide.CmdHelpSymbol, s.helpSymbol)
	d.On(ide.CmdToggleHelp, s.toggleHelp)
	d.On(ide.CmdNotifyFocus, s.focusToasts)
	d.On(ide.CmdFocusDock, s.focusDock)
	d.On(ide.CmdFocusEditor, func() { s.focus = true })
	d.On(ide.CmdNotifyDismiss, s.dismissToasts)
	d.On(ide.CmdHelpInsertExample, s.insertHelpExample)
	d.On(ide.CmdHelpGuidance, func() { s.setGuide(!s.guideInit().Enabled, true) })
	d.On(ide.CmdHelpResetHints, s.resetGuide)
	d.On(ide.CmdHelpNextStep, s.nextStep)
	d.On(ide.CmdHelpTutorials, s.openTutorials)
	d.On(ide.CmdHelpExamples, s.openExamples)
	d.On(ide.CmdHelpRoutines, s.openRoutines)
	d.On(ide.CmdHelpEncyclopedia, func() { s.openEncyclopedia("") })
	d.On(ide.CmdEditContextMenu, s.editorContextMenu)
	d.On(ide.CmdQuickFix, s.quickFix)
	d.On(ide.CmdHelpAbout, s.showAbout)
	d.On(ide.CmdHelpKeymap, s.openKeymapFile)
}

// editorDo runs an editing command in the shown editor.
func (s *state) editorDo(name key.Name, mods key.Modifiers) {
	if s.gtx.Ops == nil {
		s.edQueue = append(s.edQueue, func() { s.editorDo(name, mods) })
		return
	}
	t := s.fgroup().cur()
	if t != nil && t.dt != nil && name == "Z" && mods&key.ModShortcut != 0 {
		if mods&key.ModShift != 0 {
			s.diskRedo(t.dt)
		} else {
			s.diskUndo(t.dt)
		}
		return
	}
	if t == nil || t.od == nil {
		return
	}
	t.ed.Do(s.gtx, name, mods)
	s.focus = true
}

// What Edit > Undo and Redo work on.
const (
	undoCode    = iota // the shown tab
	undoMemory         // the memory edits of the debugger
	undoEffects        // the Effects editor
)

// trackUndoFocus remembers which of the three has the keyboard, once a frame.
// The owner stays when none of them has it (a menu or a dialog is up), so
// Edit > Undo does what the keys would have done a moment ago.
//
// The owner goes back to the code when another tab is shown, or when the
// keyboard goes to a hex or disk tab: Effects and the memory editor never
// keep Undo while the user works elsewhere.
func (s *state) trackUndoFocus(gtx layout.Context) {
	cur := s.fgroup().cur()
	if cur != s.undoTab {
		s.undoTab = cur
		s.undoOwner = undoCode
	}
	switch {
	case s.dbg != nil && s.dbg.me.on && gtx.Source.Focused(&s.dbg.me.tag):
		s.undoOwner = undoMemory
	case s.mus.visible && gtx.Source.Focused(&s.mus.tag):
		s.undoOwner = undoEffects
	default:
		if t := cur; t != nil && (t.ed != nil && gtx.Source.Focused(t.ed) ||
			t.bt != nil && gtx.Source.Focused(&t.bt.tag) ||
			t.dt != nil && gtx.Source.Focused(&t.dt.keyTag)) {
			s.undoOwner = undoCode
		}
	}
}

// undoTarget is what Edit > Undo and Redo work on now: the memory editor and
// the Effects editor only while they are up and last had the keyboard.
func (s *state) undoTarget() int {
	switch {
	case s.undoOwner == undoMemory && s.dbg != nil && s.dbg.me.on:
		return undoMemory
	case s.undoOwner == undoEffects && s.mus.visible && s.mus.tab == musicTabSFX:
		return undoEffects
	}
	return undoCode
}

// canStep says whether Edit > Undo (or Redo) has something to do in what the
// user is working on: the Effects editor when its panel is up, else the
// shown tab (text, hex, picture or disk image).
func (s *state) canStep(redo bool) bool {
	switch s.undoTarget() {
	case undoMemory:
		return s.memCanStep(redo)
	case undoEffects:
		m := &s.mus
		if m.visible && m.tab == musicTabSFX {
			f := &m.sfx
			return f.bank != nil && len(map[bool][]sfxSnap{false: f.undo, true: f.redo}[redo]) > 0
		}
	}
	t := s.fgroup().cur()
	switch {
	case t == nil:
		return false
	case t.dt != nil:
		if redo {
			return t.dt.writable() && len(t.dt.redo) > 0
		}
		return t.dt.writable() && len(t.dt.undo) > 0
	case t.bt != nil:
		if redo {
			return t.bt.doc.CanRedo()
		}
		return t.bt.doc.CanUndo()
	case t.gt != nil:
		if redo {
			return t.view().CanRedo()
		}
		return t.view().CanUndo()
	case t.od != nil:
		if redo {
			return t.od.doc.Buf.RedoLen() > 0
		}
		return t.od.doc.Buf.UndoLen() > 0
	}
	return false
}

// editStep is Edit > Undo or Redo for the tab kind that canStep checks.
func (s *state) editStep(redo bool) {
	switch s.undoTarget() {
	case undoMemory:
		s.memUndo(redo)
		return
	case undoEffects:
		if m := &s.mus; m.visible && m.tab == musicTabSFX {
			s.sfxUndo(redo)
			return
		}
	}
	t := s.fgroup().cur()
	switch {
	case t == nil:
	case t.bt != nil:
		var off int
		var ok bool
		if redo {
			off, ok = t.bt.doc.Redo()
		} else {
			off, ok = t.bt.doc.Undo()
			t.bt.disasm = t.bt.disasm && t.bt.doc.IsPRG()
		}
		if ok {
			t.bt.cur = min(off, t.bt.doc.Len()-1)
		}
	case t.gt != nil:
		if redo {
			t.view().Redo()
		} else {
			t.view().Undo()
		}
	default:
		mods := key.ModShortcut
		if redo {
			mods |= key.ModShift
		}
		s.editorDo("Z", mods)
	}
}

// saveActive saves what the focused group shows.
func (s *state) saveActive() {
	if t := s.fgroup().cur(); t != nil {
		s.saveTab(t)
	}
}

// gotoLine puts the caret of the shown editor on a 1-based line, opening a
// fold that hides it.
func (s *state) gotoLine(n int) {
	t := s.fgroup().cur()
	if t == nil || t.od == nil {
		return
	}
	n = min(max(n, 1), t.ed.Buf.Lines())
	t.ed.RevealLine(n - 1)
	t.ed.SetCaret(t.ed.Buf.LineStart(n - 1))
}

func (s *state) showAbout() {
	v := s.version
	if v == "" {
		v = "dev"
	}
	s.showModal(s.tr.T("about_title"), s.tr.TF("about_text", map[string]any{"Version": v}),
		modalBtn{label: s.tr.T("btn_ok"), def: true, cancel: true})
}

// openKeymapFile opens keymap.toml for editing, writing a template first when
// there is none.
func (s *state) openKeymapFile() {
	p := s.cfg.KeymapPath()
	if p == "" {
		s.status = s.tr.T("status_no_config_dir")
		return
	}
	if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err == nil {
			err = os.WriteFile(p, []byte(ide.KeymapTemplate), 0o600)
			if err != nil {
				s.status = s.tr.TF("error_save", map[string]any{"Name": p, "Err": s.osErrText(err)})
				return
			}
		}
	}
	s.openPath(p)
}

// reloadKeymap reads keymap.toml again (after it was saved).
func (s *state) reloadKeymap() {
	km, warn, err := ide.LoadKeymap(s.cfg.KeymapPath())
	s.keymap = km
	s.setFilters()
	switch {
	case err != nil:
		s.status = s.tr.TF("keymap_error", map[string]any{"Err": s.osErrText(err)})
	case len(warn) > 0:
		s.status = s.tr.TF("keymap_warning", map[string]any{"Msg": warn[0], "N": len(warn)})
	default:
		s.status = s.tr.T("keymap_reloaded")
	}
}

// ---- keys ----

// setFilters builds the key filters of the keymap and notes the keys of the
// editor-only commands (see focusedKeyOwner).
func (s *state) setFilters() {
	s.filters = s.keymap.Filters()
	s.editorOnlyKeys = nil
	for _, c := range editorOnlyCmds {
		s.editorOnlyKeys = append(s.editorOnlyKeys, s.keymap.Keys(c)...)
	}
}

// handleKeys runs the commands bound to keys, whoever has the focus.
func (s *state) handleKeys(gtx layout.Context) {
	s.trackUndoFocus(gtx)
	fs := s.filters
	if altTapsMenu {
		const all = key.ModCtrl | key.ModShift | key.ModAlt | key.ModSuper | key.ModCommand
		fs = append(fs[:len(fs):len(fs)], key.Filter{Name: key.NameAlt, Optional: all})
	}
	for _, f := range s.mruKeyFilters() {
		fs = append(fs[:len(fs):len(fs)], f)
	}
	if s.vimShiftActive(gtx) {
		fs = append(fs[:len(fs):len(fs)], vimShiftFilters...)
		fs = append(fs, s.keymap.VimAltFilters()...)
	}
	dragging := s.activeSplitter()
	if dragging != nil {
		// Escape puts the size back while a splitter is dragged.
		fs = append(fs[:len(fs):len(fs)], key.Filter{Name: key.NameEscape})
	}
	if s.gfx.imp != nil {
		// Escape closes the import page. The window reads the keys before
		// the page is laid out and the first handler that matches gets
		// them, so the window asks for Escape itself.
		fs = append(fs[:len(fs):len(fs)], key.Filter{Name: key.NameEscape})
	}
	// The focused widget's own keys are left out (see keyowner.go): key
	// events go to the first handler whose filter matches, and the window
	// reads before the widgets are laid out.
	if o := s.focusedKeyOwner(gtx); o != nil {
		fs = s.withoutOwnedKeys(fs, o)
	}
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			return
		}
		ke, ok := ev.(key.Event)
		if !ok {
			continue
		}
		if ke.Name == key.NameEscape && ke.State == key.Press && ke.Modifiers == 0 && dragging != nil && dragging.active {
			dragging.cancel = true
			continue
		}
		if ke.Name == key.NameEscape && ke.State == key.Press && s.gfx.imp != nil && ke.Modifiers == 0 {
			s.cancelImport()
			continue
		}
		// A tap of Alt gives the menu bar the keyboard, but not from a
		// dialog, the palette or the C64 screen (Alt is C= there).
		menuOK := !s.dialogOpen() && !s.pal.open && !s.emuHasKeys(gtx)
		if s.altKeys(ke, menuOK) || s.mruKey(ke) {
			continue
		}
		if s.dialogOpen() || ke.State != key.Press {
			continue
		}
		if s.vimShift(gtx, ke) || s.vimAlt(gtx, ke) || s.vimForward(gtx, ke) || s.petsciiForward(gtx, ke) {
			continue
		}
		c, ok := s.keymap.Match(ke)
		if !ok {
			continue
		}
		if s.pal.open && c != ide.CmdViewPalette && c != ide.CmdGoQuickOpen && c != ide.CmdGoSymbol && c != ide.CmdGoLine && c != ide.CmdGoAddress && !isFindCommand(c) {
			continue
		}
		s.dropOptionText(gtx, ke)
		// A key runs the handler even when the menu would grey the item out:
		// the handler says why it cannot do its work.
		s.disp.Do(c)
	}
}

// optionTypesOS is whether Option (Alt) with a key also types a character:
// macOS does (Option+Shift+F is "Ï"). Tests set it.
var optionTypesOS = runtime.GOOS == "darwin"

// dropOptionText keeps the character an Option shortcut also typed out of
// the editors (only the focused one gets text). macOS hands the text over
// before the key, in the same frame, and the editors read their events after
// the window's keys; each forgets the request at the end of its frame.
func (s *state) dropOptionText(gtx layout.Context, ke key.Event) {
	if !optionTypesOS || !ke.Modifiers.Contain(key.ModAlt) || ke.Modifiers.Contain(key.ModCommand) || ke.Modifiers.Contain(key.ModCtrl) {
		return
	}
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.ed != nil {
				t.ed.DropText(gtx)
			}
		}
	}
}

// ---- the window ----

// layoutShell draws the menu bar, the explorer, the editor groups with the
// panels below them, and the status bar.
func (s *state) layoutShell(gtx layout.Context) {
	win := gtx.Constraints.Max
	menuH := s.layoutMenuBar(gtx)
	if s.toolbarShown() {
		// The toolbar is one row under the menu bar; below, menuH is the
		// height of both.
		func() {
			defer op.Offset(image.Pt(0, menuH)).Push(gtx.Ops).Pop()
			g := gtx
			g.Constraints = layout.Exact(image.Pt(win.X, gtx.Dp(toolbarDp)))
			menuH += s.layoutToolbar(g, image.Pt(0, menuH))
		}()
	} else {
		clear(s.tbar.rects)
	}
	if s.viceBarShown() {
		func() {
			defer op.Offset(image.Pt(0, menuH)).Push(gtx.Ops).Pop()
			g := gtx
			g.Constraints = layout.Exact(image.Pt(win.X, gtx.Dp(toolbarDp)))
			menuH += s.layoutViceBar(g)
		}()
	}
	statusH := gtx.Dp(statusBarDp)
	bodyH := max(win.Y-menuH-statusH, 0)

	// The explorer, with its splitter.
	sbw := s.sidebarWidthPx(gtx)
	x := 0
	if sbw > 0 {
		func() {
			defer op.Offset(image.Pt(0, menuH)).Push(gtx.Ops).Pop()
			defer clip.Rect{Max: image.Pt(sbw, bodyH)}.Push(gtx.Ops).Pop()
			g := gtx
			g.Constraints = layout.Exact(image.Pt(sbw, bodyH))
			s.layoutSidebar(g, image.Pt(0, menuH))
		}()
		sw := gtx.Dp(splitBarDp)
		bar := image.Rect(sbw, menuH, sbw+sw, menuH+bodyH)
		func() {
			fill(gtx, bar, tok().Border)
			d, ended := s.exp.bar.drag(gtx, bar, true, s.tr.T("a11y_splitter_explorer"))
			if s.exp.bar.started {
				w0 := s.exp.width
				s.exp.bar.undo = func() { s.exp.width = w0 }
			}
			if d != 0 || ended {
				w := s.exp.width + int(float32(d)/gtx.Metric.PxPerDp)
				s.exp.width = min(max(w, expMinW), int(float32(win.X/2)/gtx.Metric.PxPerDp))
				if ended {
					s.touch()
				}
			}
		}()
		x = sbw + sw
	}

	// The main column.
	s.mainOrg = image.Pt(x, menuH)
	func() {
		defer op.Offset(s.mainOrg).Push(gtx.Ops).Pop()
		size := image.Pt(max(win.X-x, 0), bodyH)
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		g := gtx
		tw := 0 // the tutorials panel, to the right of the column
		s.toasts.rightW = 0
		if s.tut.visible {
			tw = min(gtx.Dp(tutWidthDp), size.X/2)
			s.toasts.rightW = tw // the toasts keep clear of its buttons
			func() {
				defer op.Offset(image.Pt(size.X-tw, 0)).Push(gtx.Ops).Pop()
				tg := gtx
				tg.Constraints = layout.Exact(image.Pt(tw, size.Y))
				s.layoutTutorial(tg)
			}()
		}
		g.Constraints = layout.Exact(image.Pt(size.X-tw, size.Y))
		s.toasts.gridBottom = 0
		children := []layout.FlexChild{layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			d := s.layoutGrid(gtx)
			// The toasts float over the editors, not over the panels below.
			s.toasts.gridBottom = s.mainOrg.Y + d.Size.Y
			return d
		})}
		if s.sid.visible && s.sid.zoom {
			// The SID panel takes the whole column; the editor waits.
			children = []layout.FlexChild{layout.Flexed(1, s.layoutSID)}
		}
		// The Problems panel is drawn last, under the capped ones, and has a
		// fixed height: its room is kept back from them.
		reserve := 0
		if s.panel.visible {
			reserve = gtx.Dp(22) + panelRows*gtx.Dp(20)
		}
		rigid, capped, settle := capPanels(size.Y, gtx.Dp(editorFloorDp), reserve, &s.capst, s.layoutCapStrip)
		mid := 0 // the height of the strips between the editors and the dock
		track := func(f func(layout.Context) layout.Dimensions) layout.FlexChild {
			return rigid(func(gtx layout.Context) layout.Dimensions {
				d := f(gtx)
				mid += d.Size.Y
				return d
			})
		}
		if s.gfx.ask != nil {
			children = append(children, track(s.layoutAsk))
		}
		if s.fb.open && !s.fb.files {
			children = append(children, track(s.layoutFindBar))
		}
		if s.dbg != nil && s.dbg.hidden {
			s.dbg.focusReq, s.dbg.focusTries = false, 0 // no request outlives the dock
		}
		if s.dbg != nil && !s.dbg.hidden {
			children = append(children, track(s.layoutDockBar), rigid(func(gtx layout.Context) layout.Dimensions {
				s.dbg.winMid = mid
				return s.layoutDock(gtx)
			}))
		}
		if s.sid.visible && !s.sid.zoom {
			children = append(children, rigid(s.layoutSID))
		}
		if s.emu.visible {
			children = append(children, rigid(s.layoutEmu))
		}
		if s.prev.visible {
			children = append(children, rigid(s.layoutPreview))
		}
		below := 0 // the height of what is under the 6502 panel
		if s.mm.visible {
			children = append(children, rigid(func(gtx layout.Context) layout.Dimensions {
				d := s.layoutMemmap(gtx)
				below += d.Size.Y
				return d
			}))
		}
		if s.mus.visible {
			children = append(children, rigid(func(gtx layout.Context) layout.Dimensions {
				d := s.layoutMusic(gtx)
				below += d.Size.Y
				return d
			}))
		}
		if s.help.visible {
			children = append(children, rigid(func(gtx layout.Context) layout.Dimensions {
				d := s.layoutHelp(gtx)
				below += d.Size.Y
				return d
			}))
		}
		if s.enc.open {
			children = append(children, rigid(func(gtx layout.Context) layout.Dimensions {
				d := s.layoutEncyclopedia(gtx)
				below += d.Size.Y
				return d
			}))
		}
		if s.pad.visible {
			children = append(children, capped(cappedPanel{key: "pad", has: func(gtx layout.Context) bool { return gtx.Source.Focused(&s.pad.ed) }, focus: func() { s.pad.focusReq = true; s.focus = false }, name: s.tr.T("panel_name_scratchpad"), close: func() { s.pad.visible = false }, draw: func(gtx layout.Context) layout.Dimensions {
				d := s.layoutScratchpad(gtx)
				below += d.Size.Y
				return d
			}}))
		}
		if s.vars.visible {
			children = append(children, rigid(func(gtx layout.Context) layout.Dimensions {
				d := s.layoutVarsMap(gtx)
				below += d.Size.Y
				return d
			}))
		}
		if s.flow.visible {
			children = append(children, rigid(func(gtx layout.Context) layout.Dimensions {
				d := s.layoutFlow(gtx)
				below += d.Size.Y
				return d
			}))
		}
		if s.xray.visible {
			children = append(children, rigid(func(gtx layout.Context) layout.Dimensions {
				d := s.layoutXray(gtx)
				below += d.Size.Y
				return d
			}))
		}
		// Find in Files, References, Bookmarks and Local history share one
		// area with a tab each: they never stack (V60B-P8).
		if s.syncResults(); len(s.res.order) > 0 {
			act := s.res.active
			children = append(children, capped(cappedPanel{key: "results", has: func(layout.Context) bool { return s.resultsFocused() }, focus: func() { s.focusResult(act) }, stamp: s.resultName(act), name: s.resultName(act), close: func() { s.hideResult(act) }, draw: func(gtx layout.Context) layout.Dimensions {
				d := s.layoutResults(gtx, below)
				below += d.Size.Y
				return d
			}}))
		}
		if s.gp.visible {
			children = append(children, capped(cappedPanel{key: "git", has: func(gtx layout.Context) bool {
				return gtx.Source.Focused(&s.gp.tag) || gtx.Source.Focused(&s.gp.msg) || gtx.Source.Focused(&s.gp.amendTag)
			}, focus: func() { s.gp.focusReq = true; s.focus = false }, name: s.tr.T("panel_name_git"), close: func() { s.gp.visible = false }, draw: func(gtx layout.Context) layout.Dimensions {
				s.gp.yOff = below
				d := s.layoutGit(gtx)
				below += d.Size.Y
				return d
			}}))
		}
		if s.panel.visible {
			children = append(children, rigid(func(gtx layout.Context) layout.Dimensions {
				d := s.panel.layout(gtx, s.th, s.panelText(), s.probs)
				s.panel.org = image.Pt(s.mainOrg.X, s.mainOrg.Y+size.Y-d.Size.Y)
				s.toggleTip(gtx, d.Size)
				s.panelCloseBtn(gtx, d.Size)
				below += d.Size.Y
				return d
			}))
		}
		layout.Flex{Axis: layout.Vertical}.Layout(g, children...)
		s.stackTop = s.mainOrg.Y + size.Y - below
		if old, starved, changed := settle(); changed {
			gtx.Execute(op.InvalidateCmd{})
		} else if old != nil {
			s.keyboardToEditorFrom(gtx, old)
			old.close()
			s.status = s.tr.TF("status_panel_squeezed", map[string]any{"Starved": starved.name, "Closed": old.name})
			gtx.Execute(op.InvalidateCmd{})
		} else if starved != nil {
			s.keyboardToEditorFrom(gtx, starved)
			starved.close()
			s.status = s.tr.TF("status_panel_no_room", map[string]any{"Starved": starved.name})
			gtx.Execute(op.InvalidateCmd{})
		}
		// Where the 6502 panel is in the window, for the menu of its button.
		s.prev.winY = menuH + bodyH - below - (s.prev.headerH + previewRows*s.prev.rowH)
	}()

	func() {
		defer op.Offset(image.Pt(0, win.Y-statusH)).Push(gtx.Ops).Pop()
		g := gtx
		g.Constraints = layout.Exact(image.Pt(win.X, statusH))
		s.statusBar(g, image.Pt(0, win.Y-statusH))
	}()
}

// overlayActive says whether a menu, the palette or a question has the
// keyboard.
func (s *state) overlayActive() bool {
	return s.dialogOpen() || s.pal.open || s.menu.pop != nil || s.menu.hot >= 0
}

// ---- the session ----

// touch records that something the session keeps has changed. The file is
// written a little later, once, not on every change.
func (s *state) touch() {
	if s.cfg == nil {
		return
	}
	s.sessDirty = true
	if s.sessTimer == nil {
		s.sessTimer = time.AfterFunc(2*time.Second, func() {
			s.sessDue.Store(true)
			s.wake()
		})
	}
}

// flushSession writes the session when the timer has fired.
func (s *state) flushSession() {
	if s.sessDue.Swap(false) {
		s.sessTimer = nil
		if s.sessDirty {
			s.saveSession()
		}
	}
}

// snapshot describes the tabs and the layout of the window.
func (s *state) snapshot() *ide.WorkspaceState {
	ws := &ide.WorkspaceState{RowRatio: s.grid.rowRatio, FocusRow: s.grid.fr, FocusCol: s.grid.fc}
	for r, row := range s.grid.rows {
		rs := ide.RowState{ColRatio: s.grid.colRatio[r]}
		for _, g := range row {
			gs := ide.GroupState{}
			active := 0
			for i, t := range g.tabs {
				p := t.path()
				if p == "" {
					continue
				}
				if i == g.active {
					active = len(gs.Tabs)
				}
				ts := ide.TabState{Path: p, Gfx: t.gt != nil, Disk: t.dt != nil, Bin: t.bt != nil}
				if t.od != nil {
					ts.Folds = t.ed.FoldedLines()
					ts.Top, ts.Left = t.ed.Top(), t.ed.Left()
					wrap := t.ed.Wrap()
					ts.Wrap = &wrap
				}
				gs.Tabs = append(gs.Tabs, ts)
			}
			gs.Active = active
			rs.Groups = append(rs.Groups, gs)
		}
		ws.Rows = append(ws.Rows, rs)
	}
	ws.Expanded = s.exp.openDirs()
	ws.Breakpoints = s.ctl.Breakpoints.Export()
	ws.Bookmarks = s.ctl.Bookmarks.Export()
	ws.Watches = s.ctl.Watches.Export()
	ws.DataMarks = s.ctl.DataMarks.Export()
	s.captureView()
	ws.DebugView = s.view
	ws.Target, ws.RunUltimate = s.tbar.pin, s.tbar.ultimate
	ws.GfxKinds = s.gfxKinds
	return ws
}

// saveSession writes session.json now.
func (s *state) saveSession() {
	s.sessDirty = false
	if s.cfg == nil || s.sess == nil {
		return
	}
	s.sess.SidebarWidth = s.exp.width
	s.sess.SidebarHidden = !s.exp.visible
	s.sess.ToolbarHidden = !s.tbar.visible
	s.sess.SIDPanelHeight = s.sid.heightDp
	s.sess.DockHeight, s.sess.DockRegsHidden = s.dockHeightDp, s.dockRegsHide
	s.sess.DockRegsTabs = nil
	for t, hide := range s.dockRegsTab {
		if s.sess.DockRegsTabs == nil {
			s.sess.DockRegsTabs = map[string]bool{}
		}
		s.sess.DockRegsTabs[panelDefs[t].id] = hide
	}
	s.sess.HelpOpen = s.help.visible
	s.sess.EncOpen, s.sess.EncEntry = s.enc.open, s.enc.cur
	if root := s.exp.rootPath(); root != "" && s.wsLoaded {
		s.sess.Last = root
		s.sess.SetWorkspace(root, s.snapshot())
	}
	s.windowStore()
	if err := ide.SaveSession(s.cfg.SessionPath(), s.sess); err != nil {
		s.status = s.tr.TF("error_session", map[string]any{"Err": s.osErrText(err)})
	}
}

// maxDamagedSessions bounds the damaged session copies kept.
const maxDamagedSessions = 5

// damagedSessionName returns the file a damaged session is moved to in dir:
// session-damaged.json, then session-damaged-2.json and so on up to
// maxDamagedSessions. When all are taken the oldest is replaced, so an
// earlier damaged copy is never lost to the next one (R67A-R3).
func damagedSessionName(dir string) string {
	oldest, oldestTime := "", time.Time{}
	for i := 1; i <= maxDamagedSessions; i++ {
		name := "session-damaged.json"
		if i > 1 {
			name = fmt.Sprintf("session-damaged-%d.json", i)
		}
		p := filepath.Join(dir, name)
		st, err := os.Lstat(p)
		if err != nil {
			return p
		}
		if oldest == "" || st.ModTime().Before(oldestTime) {
			oldest, oldestTime = p, st.ModTime()
		}
	}
	return oldest
}

// sessionUnreadable keeps a session file that does not load as
// session-damaged.json (or the next free numbered name, a few are kept), so
// the next save does not overwrite it unseen, and says so (R65E-P5).
func (s *state) sessionUnreadable(err error) {
	path := s.cfg.SessionPath()
	keep := damagedSessionName(filepath.Dir(path))
	if os.Rename(path, keep) != nil {
		keep = ""
	}
	n := notice{kind: toastWarning, key: "session-unreadable", sticky: true}
	if keep != "" {
		n.text = s.tr.TF("session_unreadable_kept", map[string]any{"Name": filepath.Base(keep)})
		n.acts = []toastAct{{label: s.tr.T("cap_show"), primary: true, act: func() { s.revealPath(keep) }}}
	} else {
		n.text = s.tr.TF("session_unreadable", map[string]any{"Err": s.osErrText(err)})
	}
	s.notify(n)
}

// restoreTabs opens the tabs of a remembered session in the layout it had.
// Files that are gone are skipped. It reports false and changes nothing when
// no tab can be restored.
func (s *state) restoreTabs(w *ide.WorkspaceState) bool {
	if len(w.Rows) == 0 {
		return false
	}
	old := s.grid
	oldDocs, oldCur := s.docs, s.cur
	g := grid{rowRatio: w.RowRatio, fr: w.FocusRow, fc: w.FocusCol}
	g.colRatio = [2]float64{0.5, 0.5}
	// Keep the open document of the command line; it is found again by path.
	s.grid = g
	any := false
	for r, rs := range w.Rows {
		var row []*group
		for _, gs := range rs.Groups {
			grp := &group{}
			for i, ts := range gs.Tabs {
				t := s.restoreTab(ts)
				if t == nil {
					continue
				}
				if i == gs.Active {
					grp.active = len(grp.tabs)
				}
				grp.tabs = append(grp.tabs, t)
				any = true
			}
			if len(grp.tabs) > 0 {
				row = append(row, grp)
			}
		}
		if len(row) > 0 {
			s.grid.rows = append(s.grid.rows, row)
			s.grid.colRatio[len(s.grid.rows)-1] = rs.ColRatio
		}
		_ = r
	}
	if !any {
		s.grid, s.docs, s.cur = old, oldDocs, oldCur
		return false
	}
	s.grid.fr = min(s.grid.fr, len(s.grid.rows)-1)
	s.grid.fc = min(s.grid.fc, len(s.grid.rows[s.grid.fr])-1)
	// Views of the old layout that the new one does not use stop listening.
	used := map[*view.Editor]bool{}
	for _, g2 := range s.groups() {
		for _, t := range g2.tabs {
			used[t.ed] = true
		}
	}
	for _, r := range old.rows {
		for _, g2 := range r {
			for _, t := range g2.tabs {
				if t.ed != nil && !used[t.ed] {
					t.ed.Close()
				}
			}
		}
	}
	// Documents that came with the old layout and have no tab are dropped.
	keep := s.docs[:0]
	for _, od := range s.docs {
		if s.tabsOf(od) > 0 {
			keep = append(keep, od)
		} else {
			od.free()
			s.forgetDoc(od)
		}
	}
	s.docs = keep
	s.syncCur()
	if s.cur == nil || !s.hasDoc(s.cur) {
		s.afterTabsChanged(s.fgroup())
	}
	return true
}

// restoreTab opens one remembered tab, or returns nil.
func (s *state) restoreTab(ts ide.TabState) *tab {
	if ts.Disk {
		if !isDiskPath(ts.Path) {
			return nil
		}
		d, err := s.newDiskView(ts.Path)
		if err != nil {
			return nil
		}
		return &tab{dt: d}
	}
	if ts.Bin {
		doc, err := tools.OpenHex(ts.Path)
		if err != nil {
			return nil
		}
		bt := &binTab{doc: doc, cpu: s.cpuVariant()}
		bt.setMode(false)
		return &tab{bt: bt}
	}
	if ts.Gfx {
		if !s.isGfxArg(ts.Path) {
			return nil
		}
		ed, err := openGfxQuiet(s, ts.Path)
		if err != nil {
			return nil
		}
		gt := &gfxTab{ed: ed}
		s.wireGfx(gt)
		s.gfx.tabs = append(s.gfx.tabs, gt)
		return &tab{gt: gt, gv: gt.ed}
	}
	od, err := s.openFile(ts.Path)
	if err != nil {
		return nil
	}
	t := &tab{od: od, ed: s.viewFor(od)}
	if len(ts.Folds) > 0 {
		t.ed.SetFoldedLines(ts.Folds)
	}
	if ts.Wrap != nil {
		t.ed.SetWrap(*ts.Wrap)
	}
	if ts.Top > 0 || ts.Left > 0 {
		t.ed.SetView(ts.Top, ts.Left)
	}
	return t
}

// isPristine is true while nothing the user did is open: one empty Untitled
// document, or the single file of the command line, unchanged.
func (s *state) isPristine() bool {
	if s.totalTabs() != 1 || s.gfx.active() || len(s.disk.models) > 0 {
		return false
	}
	d := s.fgroup().cur()
	if d == nil || d.od == nil || d.od.doc.Buf.Modified() {
		return false
	}
	return d.od.doc.Path != "" || d.od.doc.Buf.Len() == 0
}

// ---- switching the workspace ----

// openFolderPath makes a folder the workspace.
func (s *state) openFolderPath(dir string) { s.openFolderThen(dir, nil) }

const (
	openNotFolder = iota
	openMissing
	openUnavailable
)

// openFailure explains why abs is not a folder (st and err are from
// os.Stat), and says whether the recent list forgets it:
// only a path that is missing while its parent folder exists, or a file.
func openFailure(abs string, st os.FileInfo, err error) (why int, drop bool) {
	if err == nil && st != nil && !st.IsDir() {
		return openNotFolder, true
	}
	if errors.Is(err, fs.ErrNotExist) {
		if p, perr := os.Stat(filepath.Dir(abs)); perr == nil && p.IsDir() && filepath.Dir(abs) != abs {
			return openMissing, true
		}
		return openUnavailable, false
	}
	return openUnavailable, false
}

// openFolderThen opens a folder as the project, as File > Open Folder does,
// and runs then once the project is loaded (not when the user cancels the
// question about unsaved files).
func (s *state) openFolderThen(dir string, then func()) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		s.status = s.tr.TF("error_open", map[string]any{"Name": dir, "Err": s.osErrText(err)})
		return
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		why, drop := openFailure(abs, st, err)
		var text string
		switch why {
		case openNotFolder:
			text = s.tr.T("not_a_folder")
		case openMissing:
			text = s.tr.T("folder_missing")
		default:
			text = s.tr.T("folder_unavailable")
		}
		s.status = s.tr.TF("error_open", map[string]any{"Name": abs, "Err": text})
		// A folder that is gone does not stay in the recent list; one on a
		// drive or share that is not there may come back, so it stays.
		if drop && s.sess != nil {
			s.sess.RecentFolders = dropPath(s.sess.RecentFolders, dir, abs)
			s.touch()
		}
		return
	}
	s.askUnsaved(func() {
		s.saveSession()
		s.ctl.Breakpoints.Restore(nil)
		s.ctl.Bookmarks.Restore(nil)
		s.ctl.Watches.Restore(nil)
		s.ctl.DataMarks.Restore(nil)
		s.view = nil
		s.resetTabs()
		s.ws, s.wsLoaded = ide.Workspace{}, false
		s.probs.Set(nil)
		s.panel.reset()
		s.recordRecent(abs, true)
		s.argExplicit = true
		s.afterLoad = then
		s.trustAskDir = abs
		s.discover(abs)
	})
}

// closeFolder closes the open folder the way openFolderThen replaces it,
// but leaves the no-folder state of a first start. The session forgets the
// folder (it stays in Open Recent). Nothing is deleted on disk. Cancel in the
// question about unsaved files keeps everything.
func (s *state) closeFolder() {
	if s.exp.rootPath() == "" {
		return
	}
	s.askUnsaved(func() {
		s.saveSession() // the folder's own state, for when it is opened again
		s.ctl.Breakpoints.Restore(nil)
		s.ctl.Bookmarks.Restore(nil)
		s.ctl.Watches.Restore(nil)
		s.ctl.DataMarks.Restore(nil)
		s.view = nil
		s.resetTabs()
		s.ws, s.wsLoaded = ide.Workspace{}, false
		s.wsCh, s.afterLoad = nil, nil
		s.probs.Set(nil)
		s.panel.reset()
		s.argExplicit = false
		s.sess.Last = ""
		s.setExplorerRoot("", nil)
		s.discover("")
		s.saveSession()
	})
}

// resetTabs closes everything without asking. The views and documents are
// freed first, as closeAllTabs does: a document's git handle (with the file's
// text at HEAD) would otherwise stay in the git service for good.
func (s *state) resetTabs() {
	// The record of the last bulk edit belongs to the project that is going
	// away: it holds file text and document pointers.
	s.bulk = nil
	s.dropToastKey("bulk")
	s.closeViews()
	for _, g := range s.groups() {
		g.tabs = nil
	}
	s.closeLinks()
	s.gfx.tabs, s.gfx.imp = nil, nil
	s.disk.models, s.disk.cur = nil, nil
	s.sfxReset()
	s.cleanRunDir()
	s.docs, s.execDoc, s.execHostDoc, s.cur = nil, nil, nil, nil
	s.grid = newGrid()
	od := s.add(document.New())
	s.grid.rows[0][0].tabs = []*tab{{od: od, ed: od.ed}}
	s.show(od)
}

// workspaceRoot is the folder the explorer shows for a workspace.
func (s *state) workspaceRoot(ws ide.Workspace, arg string) string {
	if ws.Root != "" {
		if st, err := os.Stat(ws.Root); err == nil && st.IsDir() {
			return ws.Root
		}
		return filepath.Dir(ws.Root)
	}
	if arg != "" {
		if abs, err := filepath.Abs(arg); err == nil {
			if st, err := os.Stat(abs); err == nil {
				if st.IsDir() {
					return abs
				}
				return filepath.Dir(abs)
			}
		}
	}
	if ws.File != "" {
		return filepath.Dir(ws.File)
	}
	return ""
}

// onFocus is called when the window gets the keyboard focus: the files may
// have changed meanwhile.
func (s *state) onFocus() {
	s.trustRecheck()
	s.languageRecheck()
	s.motionSync() // the system's Reduce motion may have changed
	s.themeSync()  // and so may its light or dark look
	s.expRefresh()
	s.gitOnFocus()
	s.extCheckAll()
	s.sbar.branchDirty = true // the branch may have changed outside
	s.musicOnFocus()
}

// dropPath returns list without the given paths.
func dropPath(list []string, drop ...string) []string {
	out := make([]string, 0, len(list))
	for _, p := range list {
		keep := true
		for _, d := range drop {
			if p == d {
				keep = false
			}
		}
		if keep {
			out = append(out, p)
		}
	}
	return out
}

// editorFloorDp is the least height the editors keep, tab strip included,
// however many panels are open: about eight lines of code.
const editorFloorDp = 190

// capPanels makes the rigid strips under the editors. Both kinds count in the
// height used; the capped ones also leave the editors floor pixels of the
// column's height colH, and reserve pixels for a strip drawn after them: a
// capped strip that does not fit is cut at the bottom. A capped panel with no
// room collapses to its header strip (cs keeps which); only when not even a
// strip fits does settle name a panel to close, the last resort. The panels
// the user resizes themselves, and the dock, are not capped.
func capPanels(colH, floor, reserve int, cs *capState, strip func(layout.Context, cappedPanel) layout.Dimensions) (plain func(func(layout.Context) layout.Dimensions) layout.FlexChild, capped func(cappedPanel) layout.FlexChild, settle func() (closed, starved *cappedPanel, changed bool)) {
	floor = min(floor, colH/2)
	if cs == nil {
		cs = &capState{}
	}
	if cs.collapsed == nil {
		cs.collapsed = map[string]bool{}
	}
	if cs.cur == nil {
		cs.cur = map[string]string{}
	}
	if cs.at == nil {
		cs.at = map[string]int{}
	}
	wantPx := 0
	used := 0
	var drawn, drawnAll []*cappedPanel // the expanded ones, and all
	var starve, noStrip *cappedPanel
	needRoom, roomOK := false, false
	kb := map[string]bool{} // the panels that have the keyboard this frame
	// collapse also moves the keyboard to the strip of a panel that had it
	// (ux-principles 6.2): the panel is no longer drawn to keep it.
	collapse := func(key string) {
		cs.collapse(key, colH)
		if kb[key] {
			cs.focusStrip = key
		}
	}
	plain = func(w func(layout.Context) layout.Dimensions) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d := w(gtx)
			used += d.Size.Y
			return d
		})
	}
	capped = func(cp cappedPanel) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			cs.cur[cp.key] = cp.stamp
			if cp.has != nil && cp.has(gtx) {
				kb[cp.key] = true
			}
			if old, seen := cs.prev[cp.key]; !seen || old != cp.stamp {
				cs.raise(cp.key)
			}
			wantPx = gtx.Dp(capWantDp)
			avail := max(colH-floor-used-reserve, 0)
			if cs.collapsed[cp.key] {
				if avail < gtx.Dp(panelRowDp) || strip == nil {
					if noStrip == nil {
						noStrip = &cp
					}
					return layout.Dimensions{}
				}
				d := strip(gtx, cp)
				used += d.Size.Y
				drawnAll = append(drawnAll, &cp)
				return d
			}
			// A panel with no room is not drawn, so it cannot take the
			// keyboard; settle collapses it.
			if avail < gtx.Dp(minCappedDp) {
				if starve == nil {
					starve = &cp
				}
				return layout.Dimensions{}
			}
			if cs.makeRoom != "" && cs.makeRoom == cp.key {
				if avail < gtx.Dp(capWantDp) && len(drawn) > 0 {
					needRoom = true
				} else {
					roomOK = true
				}
			}
			g := gtx
			g.Constraints.Min.Y = 0
			g.Constraints.Max.Y = min(gtx.Constraints.Max.Y, avail)
			rec := op.Record(gtx.Ops)
			d := cp.draw(g)
			call := rec.Stop()
			d.Size.Y = min(d.Size.Y, avail)
			func() {
				defer clip.Rect{Max: d.Size}.Push(gtx.Ops).Pop()
				call.Add(gtx.Ops)
			}()
			used += d.Size.Y
			drawn = append(drawn, &cp)
			drawnAll = append(drawnAll, &cp)
			return d
		})
	}
	settle = func() (closed, starved *cappedPanel, changed bool) {
		defer func() {
			for k := range cs.collapsed {
				if _, ok := cs.cur[k]; !ok {
					delete(cs.collapsed, k)
				}
			}
			cs.prev, cs.cur = cs.cur, map[string]string{}
		}()
		switch {
		case needRoom:
			// The raised panel is short of room: the oldest expanded one
			// collapses to its strip.
			collapse(drawn[0].key)
			return nil, nil, true
		case starve != nil:
			if cs.makeRoom == starve.key && len(drawn) > 0 {
				collapse(drawn[0].key)
			} else {
				collapse(starve.key)
				if cs.makeRoom == starve.key {
					cs.makeRoom = ""
				}
			}
			return nil, nil, true
		case noStrip != nil:
			// Not even a strip fits: close the oldest panel, the last
			// resort.
			if len(drawnAll) == 0 {
				return nil, noStrip, false // nothing older: this one goes
			}
			return drawnAll[0], noStrip, false
		}
		if roomOK {
			cs.makeRoom = ""
		}
		// A panel the app collapsed opens again when the column has grown
		// enough; one per frame, the upper first.
		for _, p := range drawnAll {
			if at, ok := cs.at[p.key]; ok && cs.collapsed[p.key] && colH >= at+wantPx {
				delete(cs.collapsed, p.key)
				delete(cs.at, p.key)
				return nil, nil, true
			}
		}
		return nil, nil, false
	}
	return plain, capped, settle
}

// minCappedDp is the least height a capped panel is drawn with: a header and
// a row or two. With less room it is not drawn.
const minCappedDp = 48

// keyboardToEditorFrom gives the keyboard to the editor when a panel that the
// window closes for lack of room had it (ux-principles 6.2).
func (s *state) keyboardToEditorFrom(gtx layout.Context, cp *cappedPanel) {
	if cp.has != nil && cp.has(gtx) {
		s.focus = true
	}
}

// cappedPanel is a bottom strip that the editor floor can cut: its name for
// the status line, how to close it and how to draw it.
type cappedPanel struct {
	focus func()                    // asks the panel for the keyboard
	has   func(layout.Context) bool // the keyboard is in the panel
	key   string                    // names the panel in the collapsed set
	stamp string                    // a change raises (expands) the panel: another result tab
	name  string
	close func()
	draw  func(layout.Context) layout.Dimensions
}

// saveAllCmd is File > Save All; the answer to a "File changed on disk"
// question carries on with the remaining files.
func (s *state) saveAllCmd() {
	// The same walk as the one before quitting: a new file asks for its name
	// in turn; Cancel stops the walk.
	items := s.unsavedDirty()
	say := func(names []string) {
		if len(names) == 0 {
			s.status = s.tr.T("status_saved")
			return
		}
		list := strings.Join(names[:min(len(names), 4)], ", ")
		if len(names) > 4 {
			list += ", …"
		}
		s.status = s.tr.TF("status_saved_list", map[string]any{"Names": list})
	}
	done := false
	// A save question asked in the walk takes the walk with it; its answer
	// carries on with the remaining files.
	s.extResume(func() {
		s.saveAllNamed(func() {
			done = true
			// Named after the walk: a new tab shows the name it was given.
			say(workNames(items))
		})
	})
	if !done {
		// The walk stopped at a question or an error: say only what was saved.
		var saved []unsavedWork
		for _, w := range items {
			if !w.Dirty() {
				saved = append(saved, w)
			}
		}
		if len(saved) > 0 {
			say(workNames(saved))
		}
	}
}
