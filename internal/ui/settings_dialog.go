package ui

import (
	"errors"
	"image"
	"io/fs"
	"os"
	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"pagezero/internal/settings"
)

// The settings dialog (File > Settings): the language, the theme, the VICE
// options and a row that opens the Tools window, where every external program
// is set up (cl65 included). It writes the user's settings file, one line at
// a time (package settings), never a project.

const (
	setLang = iota
	setTheme
	setMotion
	setVideo
	setWarp
	setFastGuest
	setErrHelp
	setWrap
	setRaise
	setToolsLink // opens the Tools window
	setHeader    // a category title; the selection skips it
	setVim
	setInlay
	setMinimap
	setAsmInfo
	setGitMarks
	setSticky
	setCrumbs
	setPixelFont
	setPetscii
	setAutoNum
	setSound
	setConfirmExit
	setReuse
	setRememberWin
	setOpenFile // opens settings.toml in the editor
	setLivePreview
	setApplySave
	setRewind   // record the timeline of a debug session for Step Back
	setTrashAsk // ask before the explorer moves a file to the trash
	setInlineVals
	setHistory // keep local history
	setHWPort  // the TeensyROM's serial port
	setHWStorage
	setHWDrive
	setHWFolder
	setHWTestTeensy
	setHWTestDrive
	setUltHost     // the Ultimate's address
	setUltPassword // its password (kept in the keychain)
	setUltTimeout
	setUltClear // removes the password from the keychain
	setUltTest
	setRunTarget // VICE or the built-in emulator
	setKeyboard  // positional or symbolic keys of the built-in emulator
	setKernalROM // the ROM files of the built-in emulator
	setBasicROM
	setCharROM
	setSIDModel // 6581 or 8580 in the built-in emulator
	setBasicCost
	setSoundDev // VICE's sound device: its own or none
)

type setRow struct {
	kind  int
	title string // setHeader: the message ID of the category's name
}

type settingsUI struct {
	open     bool
	rows     []setRow
	set      settings.Settings
	sel, top int
	bar      scrollBar
	keyTag   hit // the dialog's box: it takes the keys
	note     string
	focus    bool
	scrim    hit
	close    hit
	onClose  bool      // Tab reached the Close button: Enter and Space press it
	hits     []*hit    // the rows
	hoverRow int       // the row under the pointer, -1 for none (a cut row shows a tooltip)
	hoverAt  time.Time // since when
	visible  int       // rows shown at once (the last frame's room)
	lastRow  int       // the row of the last click, for a double click
	lastAt   time.Time // and when it was
	// armed is false after the dialog opens: Enter, Space, Left and Right
	// then only arm it, so a stray key cannot flip the selected row (the
	// language). A selection by arrow key or click arms it.
	armed  bool
	loaded bool              // the file has been read for this opening
	broken error             // why the file read for this opening did not load
	disk   settings.Settings // what the file holds: the read, plus the writes that succeeded
	last   chan struct{}     // closed when the latest background write is done
	pend   int               // background writes not finished
	gen    int               // counts the openings; a late read of an older one is dropped
	query  string            // the search text: only rows whose name has it show (a copy of search.Text())
	// search is the text field above the rows (caret, selection, paste);
	// focusSearch asks for the keyboard for it. Without the keyboard it is
	// the list that has it (keyTag): Left and Right change a setting only
	// there.
	search      widget.Editor
	chips       [12]hit // the category quick-links under the search field
	focusSearch bool
	caretEnd    bool         // put the caret after the text once it is laid out
	edit        settingsEdit // the value being typed in a row (the Ultimate address and password)
	// pwSupported is whether the system has a keychain for the Ultimate password.
	pwSupported bool
}

const setVisible = 12

// settingsQueryMax is the longest search text, in runes.
const settingsQueryMax = 40

func (s *state) openSettings() {
	st := &s.setd
	s.closeMenus()
	s.pal.open = false
	st.rows = settingsRows()
	for len(st.hits) < len(st.rows) {
		st.hits = append(st.hits, new(hit))
	}
	st.open, st.focus, st.note = true, true, ""
	st.hoverRow = -1
	st.armed, st.query, st.onClose = false, "", false
	st.search.SetText("")
	st.search.SingleLine, st.search.MaxLen = true, settingsQueryMax
	st.focusSearch = false
	st.edit = settingsEdit{}
	st.sel, st.top = 1, 0 // row 0 is the first category's title
	s.settingsReload()
}

// openSettingsAt opens the dialog with the first row of the given kind
// selected, so a message can point at the setting it is about.
func (s *state) openSettingsAt(kind int) {
	s.openSettings()
	st := &s.setd
	for i, r := range st.rows {
		if r.kind == kind {
			st.sel = i
			return
		}
	}
}

// settingsRows is the list of the dialog: the categories with their rows.
func settingsRows() []setRow {
	h := func(id string) setRow { return setRow{kind: setHeader, title: id} }
	r := func(k int) setRow { return setRow{kind: k} }
	return []setRow{
		h("settings_cat_appearance"), r(setLang), r(setTheme), r(setMotion),
		h("settings_cat_editor"), r(setWrap), r(setVim), r(setInlay), r(setMinimap), r(setAsmInfo), r(setBasicCost), r(setGitMarks), r(setSticky), r(setCrumbs), r(setPixelFont), r(setPetscii), r(setAutoNum),
		h("settings_cat_run"), r(setRunTarget), r(setVideo), r(setReuse), r(setFastGuest),
		h("settings_cat_vice"), r(setWarp), r(setSound), r(setSoundDev), r(setRememberWin), r(setConfirmExit),
		h("settings_cat_builtin"), r(setKeyboard), r(setKernalROM), r(setBasicROM), r(setCharROM), r(setSIDModel),
		h("settings_cat_debugger"), r(setErrHelp), r(setRaise), r(setInlineVals), r(setRewind), r(setLivePreview), r(setApplySave),
		h("settings_cat_hardware"), r(setHWPort), r(setHWStorage), r(setHWTestTeensy), r(setHWFolder), r(setHWDrive), r(setHWTestDrive),
		r(setUltHost), r(setUltPassword), r(setUltClear), r(setUltTimeout), r(setUltTest),
		h("settings_cat_more"), r(setTrashAsk), r(setHistory), r(setToolsLink), r(setOpenFile),
	}
}

// settingsFilter rebuilds the rows for the search text: the rows whose name
// holds it, with their category titles. The selection goes to the first row.
func (s *state) settingsFilter() {
	st := &s.setd
	all := settingsRows()
	q := strings.ToLower(strings.TrimSpace(st.query))
	if q == "" {
		st.rows = all
	} else {
		st.rows = nil
		var hdr setRow
		have := false
		for _, r := range all {
			if r.kind == setHeader {
				hdr, have = r, true
				continue
			}
			if strings.Contains(strings.ToLower(s.settingsLabel(r)), q) {
				if have {
					st.rows = append(st.rows, hdr)
					have = false
				}
				st.rows = append(st.rows, r)
			}
		}
	}
	st.top, st.sel = 0, 0
	for i, r := range st.rows {
		if r.kind != setHeader {
			st.sel = i
			break
		}
	}
	st.note = ""
}

// settingsType adds typed text to the search and gives the field the
// keyboard (typing on the list starts a search); a space opens it only after
// some text (a lone space is the key that changes a value). The field reads
// its own text while it has the keyboard.
func (s *state) settingsType(text string) {
	st := &s.setd
	q := st.search.Text()
	n := utf8.RuneCountInString(q)
	var b strings.Builder
	b.WriteString(q)
	for _, r := range text {
		if r < ' ' || r == 0x7f || (r == ' ' && b.Len() == 0) {
			continue
		}
		if n >= settingsQueryMax {
			break
		}
		b.WriteRune(r)
		n++
	}
	st.search.SetText(b.String())
	st.caretEnd = true
	st.focusSearch = true
	s.settingsSyncQuery()
	st.armed = true
}

// settingsSyncQuery filters the rows when the field's text changed.
func (s *state) settingsSyncQuery() {
	st := &s.setd
	if q := st.search.Text(); q != st.query {
		st.query = q
		s.settingsFilter()
	}
}

// settingsRoom is how many rows show at once.
func (st *settingsUI) settingsRoom() int {
	if st.visible <= 0 {
		return setVisible
	}
	return st.visible
}

func (s *state) closeSettings() {
	s.setd.open = false
	s.refocus()
}

// settingsReload reads the file once, on a goroutine, when the dialog opens.
// Until it arrives the dialog shows the defaults and ignores value changes.
// After that the dialog patches its own copy on every change and never
// reads the file again (ux-principles 3.2).
func (s *state) settingsReload() {
	st := &s.setd
	st.loaded = false
	st.gen++
	gen := st.gen
	s.bgOnPanic(func() func() {
		if settingsLoadHook != nil {
			settingsLoadHook()
		}
		set, err := s.loadSettingsFileErr()
		supported := s.settingsLoadPassword(&set)
		return func() {
			if st.gen != gen {
				return
			}
			st.set, st.disk, st.loaded, st.pwSupported = set, set, true, supported
			// A file that does not load is said in the dialog, which shows
			// the defaults, and no change is written into it (R65E-P1).
			st.broken = nil
			if err != nil {
				st.broken = err
				st.note = s.settingsBrokenText(err)
			} else {
				s.dropToastKey(settingsBrokenToast)
			}
		}
	}, func() {
		// The read failed: the dialog does not wait for it forever, and
		// writes nothing over a file it has not read (R65E-P2).
		if st.gen != gen {
			return
		}
		st.set, st.disk, st.loaded = settings.Default(), settings.Default(), true
		st.broken = errSettingsNotRead
		st.note = s.tr.TF("bg_failed", map[string]any{"Job": s.bgJobLabel("settingsReload")})
	})
}

// settingsWrite applies a value change at once to the dialog's copy and
// writes the file on a goroutine. A failed write puts back what the file
// holds (not a copy taken before the toggle: two failed writes in a row would
// then leave the dialog showing a value the file does not have) and says why.
//
// It returns false, and writes nothing, while the file does not load: the
// dialog then shows the defaults, not the file (R65E-P1).
func (s *state) settingsWrite(patch func(*settings.Settings), write func() error) bool {
	st := &s.setd
	if st.broken != nil {
		st.note = s.tr.TF("settings_not_saved_broken", map[string]any{"Line": settings.LoadErrorLine(st.broken)})
		if st.broken == errSettingsNotRead {
			st.note = s.tr.T("settings_not_saved_unread")
		}
		return false
	}
	patch(&st.set)
	st.note = s.tr.T("settings_saved")
	s.histConfigure(st.set.History)
	gen := st.gen
	st.pend++
	s.saveSetting(patch, write, func() {
		if st.gen == gen {
			st.set = st.disk
		}
	}, func(err error) {
		st.pend--
		if err == nil && st.gen == gen {
			patch(&st.disk)
		}
		if err != nil {
			s.settingsErr(err)
			s.histConfigure(st.set.History)
		}
	})
	return true
}

// settingsCategory is the index of the category title above row i, -1 when
// there is none.
func (st *settingsUI) settingsCategory(i int) int {
	for j := min(i, len(st.rows)-1); j >= 0; j-- {
		if st.rows[j].kind == setHeader {
			return j
		}
	}
	return -1
}

// settingsJump brings the category title at row h to the top of the list and
// selects its first row (a quick-link, PageUp and PageDown).
func (s *state) settingsJump(h int) {
	st := &s.setd
	if h < 0 || h >= len(st.rows) || st.rows[h].kind != setHeader {
		return
	}
	st.top = h
	s.settingsSelect(h + 1)
	st.top = h
}

// settingsJumpStep moves to the next (dir 1) or previous (dir -1) category.
func (s *state) settingsJumpStep(dir int) {
	st := &s.setd
	cur := st.settingsCategory(st.sel)
	for j := cur + dir; j >= 0 && j < len(st.rows); j += dir {
		if st.rows[j].kind == setHeader {
			s.settingsJump(j)
			return
		}
	}
}

func (s *state) settingsSelect(i int) {
	st := &s.setd
	if len(st.rows) == 0 {
		return
	}
	i = min(max(i, 0), len(st.rows)-1)
	if st.edit.active && i != st.sel {
		s.settingsEditCancel()
	}
	// A category title cannot be selected: go on in the direction of travel.
	dir := 1
	if i < st.sel {
		dir = -1
	}
	for j := i; j >= 0 && j < len(st.rows); j += dir {
		if st.rows[j].kind != setHeader {
			i = j
			break
		}
	}
	if st.rows[i].kind == setHeader { // nothing that way: try the other way
		for j := i; j >= 0 && j < len(st.rows); j -= dir {
			if st.rows[j].kind != setHeader {
				i = j
				break
			}
		}
		if st.rows[i].kind == setHeader {
			return
		}
	}
	st.sel = i
	st.armed = true
	room := st.settingsRoom()
	first := i
	if i > 0 && st.rows[i-1].kind == setHeader {
		first = i - 1 // keep the title of the category in view
	}
	if first < st.top {
		st.top = first
	}
	if st.sel >= st.top+room {
		st.top = st.sel - room + 1
	}
	st.note = ""
}

// settingsOpenTools closes the dialog and opens the Tools window.
func (s *state) settingsOpenTools() {
	s.setd.open = false
	s.openTools("")
}

func (s *state) settingsErr(err error) {
	s.setd.note = s.tr.TF("settings_failed", map[string]any{"Err": s.osErrText(err)})
}

// settingsActivate acts on the selected row (Enter, Space): it flips the
// value, or opens the Tools window on the link.
func (s *state) settingsActivate() {
	s.settingsToggle(s.setd.sel)
}

// settingsStep changes the selected row's value (Left and Right): forward
// with dir > 0, backward with dir < 0. Rows with two values just flip.
func (s *state) settingsStep(dir int) {
	st := &s.setd
	if st.sel >= len(st.rows) {
		return
	}
	if dir < 0 {
		switch st.rows[st.sel].kind {
		case setTheme:
			cur := tok().ID
			if s.themeSystem {
				cur = theme.SystemID
			}
			s.applyTheme(prevThemeID(cur), true)
			st.note = ""
			return
		case setWrap:
			// Back is two steps forward: text, on, off.
			m := wrapModeNext(wrapModeNext(wrapModeOf(st.set.Editor.WordWrap)))
			if !st.loaded {
				return
			}
			path := s.cfg.SettingsPath()
			if s.settingsWrite(func(x *settings.Settings) { x.Editor.WordWrap = m },
				func() error { return settings.SetEditorWordWrap(path, m) }) {
				s.look.wordWrap = m // new tabs follow it, only once it is saved (R67A-P1)
			}
			return
		case setHWPort:
			s.hwPortStep(-1)
			return
		case setHWDrive:
			s.hwDriveStep(-1)
			return
		case setHWFolder:
			s.hwFolderAct(true)
			return
		case setUltTimeout:
			s.ultTimeoutStep(-1)
			return
		case setKernalROM, setBasicROM, setCharROM:
			s.emuROMClear(st.rows[st.sel].kind)
			return
		case setMotion:
			prev := map[string]string{settings.MotionSystem: settings.MotionFull, settings.MotionFull: settings.MotionReduce, settings.MotionReduce: settings.MotionSystem}[s.motionMode]
			if prev == "" {
				prev = settings.MotionSystem
			}
			s.applyMotion(prev, true)
			st.note = ""
			return
		}
	}
	s.settingsToggle(st.sel)
}

// settingsToggle flips the language, the video standard or the warp option.
func (s *state) settingsToggle(i int) {
	st := &s.setd
	if i < len(st.rows) && st.rows[i].kind == setToolsLink {
		s.settingsOpenTools()
		return
	}
	if i < len(st.rows) && s.cfg != nil {
		switch st.rows[i].kind {
		case setHWPort:
			s.hwPortStep(1)
			return
		case setHWStorage:
			s.hwStorageToggle()
			return
		case setHWDrive:
			s.hwDriveStep(1)
			return
		case setHWFolder:
			s.hwFolderAct(false)
			return
		case setHWTestTeensy:
			s.hwTestFromSettings(false)
			return
		case setHWTestDrive:
			s.hwTestFromSettings(true)
			return
		case setUltHost, setUltPassword:
			s.settingsEditStart(st.rows[i].kind)
			return
		case setUltTimeout:
			s.ultTimeoutStep(1)
			return
		case setUltClear:
			s.ultClearPassword()
			return
		case setUltTest:
			s.testUltimate()
			return
		case setKernalROM, setBasicROM, setCharROM:
			s.emuROMPick(st.rows[i].kind)
			return
		}
	}
	if i < len(st.rows) && st.rows[i].kind == setOpenFile {
		s.settingsOpenFile()
		return
	}
	if i < len(st.rows) && st.rows[i].kind == setTrashAsk {
		if s.sess != nil {
			s.sess.TrashNoAsk = !s.sess.TrashNoAsk
			s.touch()
			st.note = s.tr.T("settings_saved")
		}
		return
	}
	if i >= len(st.rows) {
		return
	}
	if s.cfg == nil {
		st.note = s.tr.T("settings_no_folder") // a key press that says why nothing happens
		return
	}
	path := s.cfg.SettingsPath()
	var patch func(*settings.Settings)
	var write func() error
	var apply func() // a side effect, run only when settingsWrite accepted the change
	if !st.loaded && st.rows[i].kind != setLang && st.rows[i].kind != setTheme && st.rows[i].kind != setMotion {
		switch st.rows[i].kind {
		case setVideo, setWarp, setFastGuest, setErrHelp, setWrap, setRaise, setHistory, setSound, setSoundDev, setConfirmExit, setReuse, setRememberWin, setRunTarget, setSIDModel, setKeyboard:
			st.note = s.tr.T("settings_loading")
			return // the file has not been read yet
		}
	}
	switch st.rows[i].kind {
	case setLang:
		tag := "en"
		if s.isPolish() == false {
			tag = "pl"
		}
		s.setUILanguage(tag, true)
		st.note = ""
		return
	case setTheme:
		cur := tok().ID
		if s.themeSystem {
			cur = theme.SystemID
		}
		s.applyTheme(nextThemeID(cur), true)
		st.note = ""
		return
	case setMotion:
		next := map[string]string{settings.MotionSystem: settings.MotionReduce, settings.MotionReduce: settings.MotionFull}[s.motionMode]
		if next == "" {
			next = settings.MotionSystem
		}
		s.applyMotion(next, true)
		st.note = ""
		return
	case setVideo:
		v := "pal"
		if !st.set.Emulator.NTSC() {
			v = "ntsc"
		}
		patch = func(x *settings.Settings) { x.Emulator.Video = v }
		write = func() error { return settings.SetEmulatorVideo(path, v) }
		apply = func() { s.emuSetVideo(v) } // the built-in machine takes it at its next reset
	case setWarp:
		v := !st.set.Emulator.WarpUntilStart
		patch = func(x *settings.Settings) { x.Emulator.WarpUntilStart = v }
		write = func() error { return settings.SetEmulatorWarp(path, v) }
	case setFastGuest:
		v := !st.set.Emulator.FastGuestBoot
		patch = func(x *settings.Settings) { x.Emulator.FastGuestBoot = v }
		write = func() error { return settings.SetEmulatorFastGuestBoot(path, v) }
	case setErrHelp:
		v := !st.set.Debug.ErrorHelp
		patch = func(x *settings.Settings) { x.Debug.ErrorHelp = v }
		write = func() error { return settings.SetDebugErrorHelp(path, v) }
	case setWrap:
		mode := wrapModeNext(wrapModeOf(st.set.Editor.WordWrap))
		apply = func() { s.look.wordWrap = mode } // new tabs follow it at once
		patch = func(x *settings.Settings) { x.Editor.WordWrap = mode }
		write = func() error { return settings.SetEditorWordWrap(path, mode) }
	case setRaise:
		v := !st.set.Debug.RaiseOnStop
		patch = func(x *settings.Settings) { x.Debug.RaiseOnStop = v }
		write = func() error { return settings.SetDebugRaiseOnStop(path, v) }
	case setRewind:
		v := !st.set.Debug.Rewind
		patch = func(x *settings.Settings) { x.Debug.Rewind = v }
		write = func() error { return settings.SetDebugRewind(path, v) }
	case setVim:
		s.setVim(!s.vim.on, true)
	case setInlay:
		s.setInlay(!s.inlay, true)
	case setInlineVals:
		s.setInlineValues(!s.inlineVals, true)
	case setMinimap:
		s.setMinimap(!s.minimap, true)
	case setAsmInfo:
		s.setAsmInfo(!s.asmInfo, true)
	case setBasicCost:
		s.setBasicCost(!s.bc.on, true)
	case setGitMarks:
		s.setGitMarkers(!s.gitMarks, true)
	case setSticky:
		s.setStickyScroll(!s.crumb.stickyOn, true)
	case setCrumbs:
		s.setBreadcrumbs(!s.crumb.barOn, true)
	case setPixelFont:
		s.setPixelFont(!s.look.pixelFont, true)
	case setPetscii:
		s.setPetsciiGlyphs(!s.look.petsciiGlyphs, true)
	case setAutoNum:
		s.setAutoNumber(!s.look.autoNumber, true)
	case setLivePreview:
		s.toggleLivePreview() // refreshes the live rate
		_, st.set.Debug.LivePreview = s.uiFlags()
	case setApplySave:
		s.toggleApplyOnSave() // refreshes the status bar chip
		st.set.Run.HotReloadOnSave = s.hotReloadOn()
	case setHistory:
		v := !st.set.History.Enabled
		patch = func(x *settings.Settings) { x.History.Enabled = v }
		write = func() error { return settings.SetHistoryEnabled(path, v) }
	case setSound:
		v := !st.set.Emulator.Sound
		patch = func(x *settings.Settings) { x.Emulator.Sound = v }
		write = func() error { return settings.SetEmulatorSound(path, v) }
	case setSoundDev:
		v := settings.SoundDeviceNone
		if st.set.Emulator.ViceSoundDevice() != "" {
			v = settings.SoundDeviceDefault
		}
		patch = func(x *settings.Settings) { x.Emulator.SoundDevice = v }
		write = func() error { return settings.SetEmulatorSoundDevice(path, v) }
	case setConfirmExit:
		v := !st.set.Emulator.ConfirmOnExit
		patch = func(x *settings.Settings) { x.Emulator.ConfirmOnExit = v }
		write = func() error { return settings.SetEmulatorConfirmOnExit(path, v) }
	case setReuse:
		v := !st.set.Emulator.Reuse
		patch = func(x *settings.Settings) { x.Emulator.Reuse = v }
		write = func() error { return settings.SetEmulatorReuse(path, v) }
	case setRunTarget:
		v := settings.RunTargetBuiltin
		if st.set.Emulator.RunBuiltin() {
			v = settings.RunTargetVICE
		}
		patch = func(x *settings.Settings) { x.Emulator.RunTarget = v }
		write = func() error { return settings.SetEmulatorRunTarget(path, v) }
	case setSIDModel:
		v := settings.SID8580
		if st.set.Emulator.SID8580() {
			v = settings.SID6581
		}
		patch = func(x *settings.Settings) { x.Emulator.SIDModel = v }
		write = func() error { return settings.SetEmulatorSIDModel(path, v) }
		apply = func() { s.emuSetSID(v) } // the running machine switches chips at once
	case setKeyboard:
		v := settings.KeyboardSymbolic
		if st.set.Emulator.SymbolicKeys() {
			v = settings.KeyboardPositional
		}
		patch = func(x *settings.Settings) { x.Emulator.Keyboard = v }
		write = func() error { return settings.SetEmulatorKeyboard(path, v) }
	case setRememberWin:
		v := !st.set.Emulator.RememberWindow
		patch = func(x *settings.Settings) { x.Emulator.RememberWindow = v }
		write = func() error { return settings.SetEmulatorRememberWindow(path, v) }
	case setToolsLink:
		s.settingsOpenTools()
		return
	default:
		return
	}
	if write == nil {
		st.note = s.tr.T("settings_saved")
		return
	}
	if s.settingsWrite(patch, write) {
		if apply != nil {
			apply()
		}
		st.note = s.settingsSavedNote(st.rows[i].kind)
	}
}

// settingsOpenFile closes the dialog and opens settings.toml in the editor;
// a missing file is created empty first. The disk is checked on a goroutine
// (ux-principles 3.2).
func (s *state) settingsOpenFile() {
	if s.cfg == nil {
		return
	}
	path := s.cfg.SettingsPath()
	s.bg(func() func() {
		err := ensureSettingsFile(path)
		return func() {
			if err != nil {
				s.settingsErr(err)
				if !s.setd.open {
					s.status = s.setd.note // from the toast: the dialog is not there to say it
				}
				return
			}
			s.setd.open = false
			s.openPath(path)
		}
	})
}

// ensureSettingsFile creates an empty settings file when there is none. An
// existing file is never touched, and an error of the check other than "does
// not exist" is returned (R65E-R4).
func ensureSettingsFile(path string) error {
	_, err := os.Stat(path)
	if err == nil || !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil // made between the check and now: leave it
	}
	if err != nil {
		return err
	}
	return f.Close()
}

func (s *state) settingsLabel(r setRow) string {
	switch r.kind {
	case setHeader:
		switch r.title {
		case "settings_cat_appearance":
			return s.tr.T("settings_cat_appearance")
		case "settings_cat_editor":
			return s.tr.T("settings_cat_editor")
		case "settings_cat_run":
			return s.tr.T("settings_cat_run")
		case "settings_cat_vice":
			return s.tr.T("settings_cat_vice")
		case "settings_cat_builtin":
			return s.tr.T("settings_cat_builtin")
		case "settings_cat_debugger":
			return s.tr.T("settings_cat_debugger")
		case "settings_cat_hardware":
			return s.tr.T("settings_cat_hardware")
		}
		return s.tr.T("settings_cat_more")
	case setHWPort:
		return s.tr.T("settings_hw_port")
	case setHWStorage:
		return s.tr.T("settings_hw_storage")
	case setHWDrive:
		return s.tr.T("settings_hw_drive")
	case setHWFolder:
		return s.tr.T("settings_hw_folder")
	case setHWTestTeensy:
		return s.tr.T("settings_hw_test_teensyrom")
	case setHWTestDrive:
		return s.tr.T("settings_hw_test_drive")
	case setUltHost:
		return s.tr.T("settings_hw_ult_host")
	case setUltPassword:
		return s.tr.T("settings_hw_ult_password")
	case setUltTimeout:
		return s.tr.T("settings_hw_ult_timeout")
	case setUltClear:
		return s.tr.T("settings_hw_ult_clear")
	case setUltTest:
		return s.tr.T("settings_hw_test_ultimate")
	case setTrashAsk:
		return s.tr.T("settings_trash_ask")
	case setHistory:
		return s.tr.T("settings_history")
	case setRewind:
		return s.tr.T("settings_rewind")
	case setLivePreview:
		return s.tr.T("settings_live_preview")
	case setApplySave:
		return s.tr.T("settings_apply_on_save")
	case setVim:
		return s.tr.T("settings_vim")
	case setInlay:
		return s.tr.T("settings_inlay")
	case setMinimap:
		return s.tr.T("settings_minimap")
	case setAsmInfo:
		return s.tr.T("settings_asm_info")
	case setBasicCost:
		return s.tr.T("settings_basic_cost")
	case setGitMarks:
		return s.tr.T("settings_git_marks")
	case setSticky:
		return s.tr.T("settings_sticky")
	case setCrumbs:
		return s.tr.T("settings_crumbs")
	case setPixelFont:
		return s.tr.T("settings_pixel_font")
	case setPetscii:
		return s.tr.T("settings_petscii")
	case setAutoNum:
		return s.tr.T("settings_auto_number")
	case setSound:
		return s.tr.T("settings_sound")
	case setSoundDev:
		return s.tr.T("settings_sound_device")
	case setConfirmExit:
		return s.tr.T("settings_confirm_exit")
	case setReuse:
		return s.tr.T("settings_reuse")
	case setRememberWin:
		return s.tr.T("settings_remember_window")
	case setKeyboard:
		return s.tr.T("settings_keyboard")
	case setRunTarget:
		return s.tr.T("settings_run_target")
	case setSIDModel:
		return s.tr.T("settings_sid_model")
	case setKernalROM:
		return s.tr.T("settings_kernal_rom")
	case setBasicROM:
		return s.tr.T("settings_basic_rom")
	case setCharROM:
		return s.tr.T("settings_char_rom")
	case setOpenFile:
		return s.tr.T("settings_open_file")
	case setLang:
		return s.tr.T("settings_language")
	case setTheme:
		return s.tr.T("settings_theme")
	case setMotion:
		return s.tr.T("settings_motion")
	case setVideo:
		return s.tr.T("settings_video")
	case setWarp:
		return s.tr.T("settings_warp")
	case setFastGuest:
		return s.tr.T("settings_fast_guest")
	case setErrHelp:
		return s.tr.T("settings_error_help")
	case setWrap:
		return s.tr.T("settings_wrap")
	case setRaise:
		return s.tr.T("settings_raise_on_stop")
	case setInlineVals:
		return s.tr.T("settings_inline_values")
	case setToolsLink:
		return s.tr.T("settings_tools")
	}
	return ""
}

// settingsDesc is the one-line description of a row: what the option does
// and, for the VICE rows, when it applies (audit 49, C49-P4). The footer
// shows it for the selected row and the tooltip for the hovered one. Each ID
// is written out so the locale check sees it is used.
func (s *state) settingsDesc(r setRow) string {
	switch r.kind {
	case setLang:
		return s.tr.T("settings_desc_lang")
	case setTheme:
		return s.tr.T("settings_desc_theme")
	case setMotion:
		return s.tr.T("settings_desc_motion")
	case setVideo:
		return s.tr.T("settings_desc_video")
	case setWarp:
		return s.tr.T("settings_desc_warp")
	case setFastGuest:
		return s.tr.T("settings_desc_fast_guest")
	case setErrHelp:
		return s.tr.T("settings_desc_err_help")
	case setWrap:
		return s.tr.T("settings_desc_wrap")
	case setRaise:
		return s.tr.T("settings_desc_raise")
	case setToolsLink:
		return s.tr.T("settings_desc_tools")
	case setVim:
		return s.tr.T("settings_desc_vim")
	case setInlay:
		return s.tr.T("settings_desc_inlay")
	case setMinimap:
		return s.tr.T("settings_desc_minimap")
	case setAsmInfo:
		return s.tr.T("settings_desc_asm_info")
	case setBasicCost:
		return s.tr.T("settings_desc_basic_cost")
	case setGitMarks:
		return s.tr.T("settings_desc_git_marks")
	case setSticky:
		return s.tr.T("settings_desc_sticky")
	case setCrumbs:
		return s.tr.T("settings_desc_crumbs")
	case setPixelFont:
		return s.tr.T("settings_desc_pixel_font")
	case setPetscii:
		return s.tr.T("settings_desc_petscii")
	case setAutoNum:
		return s.tr.T("settings_desc_auto_number")
	case setSound:
		return s.tr.T("settings_desc_sound")
	case setSoundDev:
		return s.tr.T("settings_desc_sound_device")
	case setConfirmExit:
		return s.tr.T("settings_desc_confirm_exit")
	case setReuse:
		return s.tr.T("settings_desc_reuse")
	case setRememberWin:
		return s.tr.T("settings_desc_remember_window")
	case setKeyboard:
		return s.tr.T("settings_desc_keyboard")
	case setRunTarget:
		return s.tr.T("settings_desc_run_target")
	case setSIDModel:
		return s.tr.T("settings_desc_sid_model")
	case setKernalROM, setBasicROM, setCharROM:
		return s.tr.T("settings_desc_rom")
	case setOpenFile:
		return s.tr.T("settings_desc_open_file")
	case setRewind:
		return s.tr.T("settings_desc_rewind")
	case setLivePreview:
		return s.tr.T("settings_desc_live_preview")
	case setApplySave:
		return s.tr.T("settings_desc_apply_save")
	case setTrashAsk:
		return s.tr.T("settings_desc_trash_ask")
	case setInlineVals:
		return s.tr.T("settings_desc_inline_values")
	case setHistory:
		return s.tr.T("settings_desc_history")
	case setHWPort:
		return s.tr.T("settings_desc_hw_port")
	case setHWStorage:
		return s.tr.T("settings_desc_hw_storage")
	case setHWDrive:
		return s.tr.T("settings_desc_hw_drive")
	case setHWFolder:
		return s.tr.T("settings_desc_hw_folder")
	case setHWTestTeensy:
		return s.tr.T("settings_desc_hw_test_teensy")
	case setHWTestDrive:
		return s.tr.T("settings_desc_hw_test_drive")
	case setUltHost:
		return s.tr.T("settings_desc_ult_host")
	case setUltPassword:
		return s.tr.T("settings_desc_ult_password")
	case setUltTimeout:
		return s.tr.T("settings_desc_ult_timeout")
	case setUltClear:
		return s.tr.T("settings_desc_ult_clear")
	case setUltTest:
		return s.tr.T("settings_desc_ult_test")
	}
	return ""
}

// settingsEmulatorRow says a row is a VICE option that takes effect when VICE
// starts (audit 49, C49-P3).
func settingsEmulatorRow(kind int) bool {
	switch kind {
	case setVideo, setWarp, setFastGuest, setSound, setSoundDev, setReuse, setRememberWin, setConfirmExit:
		return true
	}
	return false
}

// settingsSavedNote is the note after a row is saved: for a VICE option, when
// it takes effect.
func (s *state) settingsSavedNote(kind int) string {
	if !settingsEmulatorRow(kind) {
		return s.tr.T("settings_saved")
	}
	if kind == setVideo && s.emu.sess != nil {
		return s.tr.T("settings_saved_video_builtin") // VICE and the running built-in machine
	}
	if s.ctl != nil && s.ctl.SessionRunning() {
		return s.tr.T("settings_saved_restart")
	}
	return s.tr.T("settings_saved_next")
}

func (s *state) settingsValue(r setRow) string {
	st := &s.setd
	onOff := func(on bool) string {
		if on {
			return s.tr.T("settings_on")
		}
		return s.tr.T("settings_off")
	}
	switch r.kind {
	case setHeader:
		return ""
	case setHWPort:
		return s.hwPortValue()
	case setHWStorage:
		return s.hwStorageValue()
	case setHWDrive:
		return strconv.Itoa(st.set.Hardware.DriveNumber())
	case setHWFolder:
		return s.hwFolderValue()
	case setHWTestTeensy, setHWTestDrive, setUltTest:
		return s.tr.T("settings_hw_test_value")
	case setUltHost:
		return s.ultHostValue()
	case setUltPassword:
		return s.ultPasswordValue()
	case setUltTimeout:
		return s.ultTimeoutValue()
	case setUltClear:
		return s.ultClearValue()
	case setTrashAsk:
		return onOff(s.sess == nil || !s.sess.TrashNoAsk)
	case setHistory:
		return onOff(st.set.History.Enabled)
	case setRewind:
		return onOff(st.set.Debug.Rewind)
	case setLivePreview:
		return onOff(st.set.Debug.LivePreview)
	case setApplySave:
		return onOff(st.set.Run.HotReloadOnSave)
	case setVim:
		return onOff(s.vim.on)
	case setInlay:
		return onOff(s.inlay)
	case setInlineVals:
		return onOff(s.inlineVals)
	case setMinimap:
		return onOff(s.minimap)
	case setAsmInfo:
		return onOff(s.asmInfo)
	case setBasicCost:
		return onOff(s.bc.on)
	case setGitMarks:
		return onOff(s.gitMarks)
	case setSticky:
		return onOff(s.crumb.stickyOn)
	case setCrumbs:
		return onOff(s.crumb.barOn)
	case setPixelFont:
		return onOff(s.look.pixelFont)
	case setPetscii:
		return onOff(s.look.petsciiGlyphs)
	case setAutoNum:
		return onOff(s.look.autoNumber)
	case setSound:
		return onOff(st.set.Emulator.Sound)
	case setSoundDev:
		if st.set.Emulator.ViceSoundDevice() != "" {
			return s.tr.T("settings_sound_device_none")
		}
		return s.tr.T("settings_sound_device_default")
	case setConfirmExit:
		return onOff(st.set.Emulator.ConfirmOnExit)
	case setReuse:
		return onOff(st.set.Emulator.Reuse)
	case setRememberWin:
		return onOff(st.set.Emulator.RememberWindow)
	case setRunTarget:
		if st.set.Emulator.RunBuiltin() {
			return s.tr.T("settings_run_target_builtin")
		}
		return s.tr.T("settings_run_target_vice")
	case setSIDModel:
		if st.set.Emulator.SID8580() {
			return s.tr.T("settings_sid_8580")
		}
		return s.tr.T("settings_sid_6581")
	case setKeyboard:
		if st.set.Emulator.SymbolicKeys() {
			return s.tr.T("settings_keyboard_symbolic")
		}
		return s.tr.T("settings_keyboard_positional")
	case setKernalROM:
		return s.emuROMValue(st.set.Emulator.KernalROM)
	case setBasicROM:
		return s.emuROMValue(st.set.Emulator.BasicROM)
	case setCharROM:
		return s.emuROMValue(st.set.Emulator.CharROM)
	case setOpenFile:
		return s.tr.T("settings_open_file_value")
	case setLang:
		if s.isPolish() {
			return "Polski"
		}
		return "English"
	case setTheme:
		if s.themeSystem {
			return s.tr.T("theme_system")
		}
		return s.themeName(tok())
	case setMotion:
		yes := s.tr.T("settings_off")
		if s.motionReduced() {
			yes = s.tr.T("settings_on")
		}
		if s.motionMode == settings.MotionSystem {
			return s.tr.TF("settings_motion_system", map[string]any{"State": yes})
		}
		return yes
	case setVideo:
		if st.set.Emulator.NTSC() {
			return "NTSC"
		}
		return "PAL"
	case setWarp:
		if st.set.Emulator.WarpUntilStart {
			return s.tr.T("settings_on")
		}
		return s.tr.T("settings_off")
	case setFastGuest:
		if st.set.Emulator.FastGuestBoot {
			return s.tr.T("settings_on")
		}
		return s.tr.T("settings_off")
	case setErrHelp:
		if st.set.Debug.ErrorHelp {
			return s.tr.T("settings_on")
		}
		return s.tr.T("settings_off")
	case setWrap:
		switch wrapModeOf(st.set.Editor.WordWrap) {
		case "on":
			return s.tr.T("settings_wrap_on")
		case "off":
			return s.tr.T("settings_wrap_off")
		}
		return s.tr.T("settings_wrap_text")
	case setRaise:
		if st.set.Debug.RaiseOnStop {
			return s.tr.T("settings_on")
		}
		return s.tr.T("settings_off")
	case setToolsLink:
		return s.tr.T("settings_tools_value")
	}
	return ""
}

func (s *state) layoutSettings(gtx layout.Context) {
	st := &s.setd
	if !st.open {
		return
	}
	win := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: win}, tok().Scrim)
	_ = area(gtx, &st.scrim, image.Rectangle{Max: win}, pointer.Press, pointer.CursorDefault)
	win.Y -= s.toastReserve(gtx) // the box leaves the toasts their room

	// The router knows the tag only after the frame that registered its
	// filters, so the request is repeated until the focus is there.
	if st.focus {
		if gtx.Source.Focused(&st.keyTag) {
			st.focus = false
		} else {
			gtx.Execute(key.FocusCmd{Tag: &st.keyTag})
		}
	}
	fs := []event.Filter{key.FocusFilter{Target: &st.keyTag}}
	for _, n := range []key.Name{key.NameDeleteBackward, key.NameEscape, key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow, key.NameReturn, key.NameEnter, key.NameSpace, key.NamePageUp, key.NamePageDown} {
		fs = append(fs, key.Filter{Focus: &st.keyTag, Name: n})
	}
	fs = append(fs, key.Filter{Focus: &st.keyTag, Name: key.NameTab, Optional: key.ModShift})
	// The search field's own keys come first (the editor would take Up and
	// Down); everything else it reads itself, so the caret keys, paste and
	// selection work as in any text field. Down, Up, Tab and Enter hand the
	// keyboard to the list.
	var sfs []event.Filter
	for _, n := range []key.Name{key.NameEscape, key.NameUpArrow, key.NameDownArrow, key.NameReturn, key.NameEnter} {
		sfs = append(sfs, key.Filter{Focus: &st.search, Name: n})
	}
	sfs = append(sfs, key.Filter{Focus: &st.search, Name: key.NameTab, Optional: key.ModShift})
	for {
		ev, ok := gtx.Event(sfs...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		if ke.Name == key.NameEscape {
			if st.search.Text() != "" {
				st.search.SetText("")
				s.settingsSyncQuery()
				continue
			}
			s.closeSettings()
			return
		}
		st.armed = true
		gtx.Execute(key.FocusCmd{Tag: &st.keyTag})
		if ke.Name == key.NameTab && ke.Modifiers&key.ModShift != 0 {
			s.settingsSelect(st.sel - 1)
		}
	}
	for {
		if _, ok := st.search.Update(gtx); !ok {
			break
		}
	}
	s.settingsSyncQuery()
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		if ee, ok := ev.(key.EditEvent); ok {
			if st.edit.active {
				s.settingsEditType(ee.Text)
				continue
			}
			st.onClose = false
			s.settingsType(ee.Text)
			continue
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		if st.edit.active {
			switch ke.Name {
			case key.NameDeleteBackward:
				s.settingsEditBackspace()
			case key.NameEscape:
				s.settingsEditCancel()
			case key.NameReturn, key.NameEnter:
				s.settingsEditCommit()
			}
			continue
		}
		if st.onClose {
			switch ke.Name {
			case key.NameReturn, key.NameEnter, key.NameSpace:
				s.closeSettings()
				return
			case key.NameTab, key.NameEscape:
			default:
				st.onClose = false // any other key leaves the button
			}
		}
		switch ke.Name {
		case key.NameTab:
			s.settingsTab(ke.Modifiers&key.ModShift != 0)
		case key.NameDeleteBackward:
			if st.query != "" {
				q := st.search.Text()
				_, n := utf8.DecodeLastRuneInString(q)
				q = q[:len(q)-n]
				st.search.SetText(q)
				st.caretEnd = true
				st.focusSearch = true
				s.settingsSyncQuery()
			}
			continue
		case key.NameEscape:
			if st.query != "" {
				st.search.SetText("")
				s.settingsSyncQuery()
				continue
			}
			s.closeSettings()
			return
		case key.NamePageUp:
			s.settingsJumpStep(-1)
		case key.NamePageDown:
			s.settingsJumpStep(1)
		case key.NameUpArrow:
			s.settingsSelect(st.sel - 1)
		case key.NameDownArrow:
			s.settingsSelect(st.sel + 1)
		case key.NameLeftArrow, key.NameRightArrow, key.NameReturn, key.NameEnter, key.NameSpace:
			if st.query != "" && ke.Name == key.NameSpace {
				// With a search typed Space is text (its edit event adds it).
				continue
			}
			if !st.armed {
				st.armed = true // the first key only arms the dialog
				continue
			}
			switch ke.Name {
			case key.NameLeftArrow:
				s.settingsStep(-1)
			case key.NameRightArrow:
				s.settingsStep(1)
			default:
				s.settingsActivate()
			}
		}
	}

	if st.focusSearch {
		if gtx.Source.Focused(&st.search) {
			st.focusSearch = false
			st.caretEnd = true // gaining the keyboard put the caret first
		} else {
			gtx.Execute(key.FocusCmd{Tag: &st.search})
		}
	}
	titleSp, bodySp := unit.Sp(14), unit.Sp(13)
	pad, gap := gtx.Dp(16), gtx.Dp(8)
	rowH, btnH := gtx.Dp(22), gtx.Dp(28)
	boxW := min(gtx.Dp(680), win.X-2*gtx.Dp(20))
	innerW := boxW - 2*pad
	// The rows get the room the window leaves; the dialog scrolls (wheel and
	// keys) when there are more.
	// The line under the rows (a note or the hint) wraps, as other prose does.
	var foot string
	switch {
	case st.note != "":
		foot = st.note
	case st.edit.active && st.edit.kind == setUltPassword:
		foot = s.tr.T("settings_hw_ult_edit_pw_hint")
		if st.loaded && !st.pwSupported {
			foot = s.tr.T("settings_hw_ult_edit_pw_hint_file")
		}
	case st.edit.active:
		foot = s.tr.T("settings_hw_ult_edit_hint")
	case len(st.rows) == 0:
		foot = s.tr.T("settings_search_none")
	default:
		if st.sel >= 0 && st.sel < len(st.rows) {
			foot = s.settingsDesc(st.rows[st.sel])
		}
	}
	// The line on how to change a value is said once, at the foot of the
	// dialog: beside the Close button when it fits there, else in lines of
	// its own above it. The line under the rows tells what the row does.
	cl := s.tr.T("btn_close")
	cw := s.textW(gtx, cl, bodySp) + 2*gtx.Dp(14)
	var hintLines []string
	hintBeside := false
	if !st.edit.active && len(st.rows) > 0 {
		hint := s.tr.T("settings_change_hint")
		if s.textW(gtx, hint, bodySp) <= innerW-cw-2*gap {
			hintBeside, hintLines = true, []string{hint}
		} else {
			hintLines = s.wrapW(gtx, hint, bodySp, innerW, 3)
		}
	}
	hintExtra := 0
	if !hintBeside {
		hintExtra = len(hintLines) * s.textH(gtx, bodySp)
	}
	footLines := s.wrapW(gtx, foot, bodySp, innerW, 4)
	if len(footLines) == 0 {
		footLines = []string{""}
	}
	// The category quick-links wrap into lines under the search field; with a
	// search typed they are hidden (the list is the matches then).
	chipH, chipGap := kit.Height(gtx, kit.Small), gtx.Dp(4)
	type chip struct{ row, w int }
	var chips []chip
	if st.query == "" {
		for i, r := range st.rows {
			if r.kind == setHeader && len(chips) < len(st.chips) {
				chips = append(chips, chip{i, s.textW(gtx, s.settingsLabel(r), bodySp) + 2*gtx.Dp(10)})
			}
		}
	}
	chipsH := 0
	if len(chips) > 0 {
		n, cx := 1, 0
		for _, c := range chips {
			if cx > 0 && cx+c.w > innerW {
				n++
				cx = 0
			}
			cx += c.w + chipGap
		}
		chipsH = n*(chipH+chipGap) + gap - chipGap
	}
	chromeOf := func(foot int) int {
		return pad + s.textH(gtx, titleSp) + gap + btnH + gap + chipsH + gap + foot*s.textH(gtx, bodySp) + hintExtra + gap + btnH + pad
	}
	// The box stays inside the window and above the toasts. In a window too
	// low for that, it keeps the window and the toast may cover its edge:
	// one row and one line under it are the least it shows.
	avail := win.Y - gtx.Dp(24)
	// In a low window the quick-links give way to the rows.
	if chipsH > 0 && avail < chromeOf(1)+10*rowH {
		chips, chipsH = nil, 0
	}
	if avail < chromeOf(1)+rowH {
		avail = gtx.Constraints.Max.Y - gtx.Dp(24)
	}
	if n := (avail - chromeOf(1) - rowH) / max(s.textH(gtx, bodySp), 1); len(footLines) > n+1 {
		footLines = s.wrapW(gtx, foot, bodySp, innerW, max(n+1, 1))
	}
	chrome := chromeOf(len(footLines))
	room := max((avail-chrome)/max(rowH, 1), 1)
	// The labels' column fits the longest label, up to three fifths of the
	// box. A label that is longer still wraps (three lines at most) and its
	// row grows by the lines, so no label is cut (B28-N3).
	labelW := gtx.Dp(110)
	for _, r := range st.rows {
		labelW = max(labelW, s.textW(gtx, s.settingsLabel(r), bodySp)+gtx.Dp(4))
	}
	labelW = min(labelW, innerW*3/5)
	lines := make([][]string, len(st.rows))
	for i, r := range st.rows {
		if r.kind != setHeader && s.textW(gtx, s.settingsLabel(r), bodySp) > labelW {
			lines[i] = s.wrapW(gtx, s.settingsLabel(r), bodySp, labelW, 3)
		}
	}
	units := func(i int) int { return max(len(lines[i]), 1) } // the row's height in rows
	// fit is how many rows from top show in the room, and the height they take.
	fit := func(top int) (n, used int) {
		for i := top; i < len(st.rows); i++ {
			if used+units(i) > room && n > 0 {
				break
			}
			used += units(i)
			n++
		}
		return n, used
	}
	st.top = min(max(st.top, 0), max(len(st.rows)-1, 0))
	st.top = min(st.top, st.sel)
	rows, used := fit(st.top)
	for st.sel >= st.top+rows && st.top < st.sel {
		st.top++
		rows, used = fit(st.top)
	}
	// Do not leave empty room under the last rows.
	for st.top > 0 {
		n, u := fit(st.top - 1)
		if st.top-1+n < len(st.rows) || u > room {
			break
		}
		st.top--
		rows, used = fit(st.top)
	}
	st.visible = max(rows, 1)
	boxH := chrome + used*rowH
	top := max(min((win.Y-boxH)/4, gtx.Constraints.Max.Y-boxH), 0)
	box := image.Rect((win.X-boxW)/2, top, (win.X+boxW)/2, top+boxH)
	// The wheel scrolls the rows, over the box and over a row.
	wheel := func(pe pointer.Event) {
		step := int(pe.Scroll.Y) / max(rowH, 1)
		if step == 0 && pe.Scroll.Y != 0 {
			step = int(sign(pe.Scroll.Y))
		}
		st.top = min(max(st.top+step, 0), max(len(st.rows)-st.settingsRoom(), 0))
	}
	for _, pe := range areaS(gtx, &st.keyTag, box, pointer.Press|pointer.Scroll, pointer.CursorDefault, s.dlgSem(s.tr.T("settings_title"))) {
		if pe.Kind == pointer.Scroll {
			wheel(pe)
		}
	}
	kit.Card(gtx.Ops, gtx, box)
	s.toasts.dlg = s.toasts.dlg.Union(box)

	x0 := box.Min.X + pad
	y := box.Min.Y + pad
	s.drawDialogTitle(gtx, image.Pt(x0, y), s.tr.T("settings_title"), innerW)
	y += s.textH(gtx, titleSp) + gap
	// The search line: the shared bordered text field with a search icon,
	// a prompt until text is typed.
	{
		fr := image.Rect(x0, y, x0+innerW, y+btnH)
		ic := gtx.Dp(14)
		icons.Draw(gtx.Ops, icons.Search, image.Rect(fr.Min.X, fr.Min.Y+(btnH-ic)/2, fr.Min.X+ic, fr.Min.Y+(btnH-ic)/2+ic), tok().TextSecondary)
		s.barInput(gtx, &st.search, image.Rect(fr.Min.X+ic+gap, fr.Min.Y, fr.Max.X, fr.Max.Y), s.tr.T("settings_search_hint"), false)
		if st.caretEnd {
			st.caretEnd = false
			n := utf8.RuneCountInString(st.search.Text())
			st.search.SetCaret(n, n)
		}
	}
	y += btnH + gap
	if len(chips) > 0 {
		cur := st.settingsCategory(st.sel)
		cx := 0
		for k, c := range chips {
			if cx > 0 && cx+c.w > innerW {
				cx = 0
				y += chipH + chipGap
			}
			name := s.settingsLabel(st.rows[c.row])
			spec := btnSpec{label: name, textSp: bodySp, size: kit.Small, variant: kit.Toggle, on: c.row == cur,
				tip: s.tr.TF("settings_jump_tip", map[string]any{"Name": name})}
			if s.btn(gtx, s.btnFor(&st.chips[k]), image.Rect(x0+cx, y, x0+cx+c.w, y+chipH), spec) {
				s.settingsJump(c.row)
			}
			cx += c.w + chipGap
		}
		y += chipH + gap
	}

	rowsTop := y
	for n := 0; n < rows; n++ {
		i := st.top + n
		if i >= len(st.rows) {
			break
		}
		r := st.rows[i]
		rh := units(i) * rowH
		if r.kind == setHeader {
			ty := y + s.vcenter(gtx, bodySp, rowH)
			s.drawText(gtx, image.Pt(x0, ty), s.settingsLabel(r), bodySp, tok().Accent, innerW)
			fill(gtx, image.Rect(x0, y+rowH-1, box.Max.X-pad, y+rowH), tok().TextSecondary)
			y += rowH
			continue
		}
		rr := image.Rect(box.Min.X+gtx.Dp(2), y, box.Max.X-gtx.Dp(2), y+rh)
		if i == st.sel {
			kit.FillRRect(gtx.Ops, rr, gtx.Dp(4), tok().Selection)
		}
		right := box.Max.X - pad
		for _, pe := range areaS(gtx, st.hits[i], image.Rect(rr.Min.X, y, right, y+rh), pointer.Press|pointer.Scroll|pointer.Enter|pointer.Leave, pointer.CursorPointer,
			sem{role: roleButton, label: s.settingsLabel(r), desc: s.settingsValue(r), selected: i == st.sel}) {
			if pe.Kind == pointer.Enter {
				st.hoverRow, st.hoverAt = i, gtx.Now
			}
			if pe.Kind == pointer.Leave && st.hoverRow == i {
				st.hoverRow = -1
			}
			if pe.Kind == pointer.Scroll {
				wheel(pe)
			}
			if pe.Kind == pointer.Press {
				s.settingsClick(i, gtx.Now)
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		ty := y + s.vcenter(gtx, bodySp, rowH)
		if len(lines[i]) > 0 {
			for k, l := range lines[i] {
				s.drawText(gtx, image.Pt(x0, y+k*rowH+s.vcenter(gtx, bodySp, rowH)), l, bodySp, tok().Text, labelW)
			}
		} else {
			s.drawText(gtx, image.Pt(x0, ty), s.settingsLabel(r), bodySp, tok().Text, labelW)
		}
		val := s.settingsValue(r)
		valc := tok().TextSecondary
		if i == st.sel {
			valc = tok().OnSelection(valc) // the selected row is filled with Selection
		}
		s.drawText(gtx, image.Pt(x0+labelW+gap, ty), val, bodySp, valc, right-(x0+labelW+gap))
		lab := s.settingsLabel(r)
		tip := s.settingsDesc(r)
		switch {
		case len(lines[i]) == 0 && s.textW(gtx, lab, bodySp) > labelW:
			tip = strings.TrimSpace(lab + ": " + val + ". " + tip)
		case s.textW(gtx, val, bodySp) > right-(x0+labelW+gap):
			tip = strings.TrimSpace(val + ". " + tip)
		}
		if st.hoverRow == i && tip != "" {
			if wait := tipDelay - gtx.Now.Sub(st.hoverAt); wait > 0 {
				gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(wait)})
			} else {
				s.tooltip(gtx, image.Rect(x0, y, right, y+rh), tip, "", false)
			}
		}
		y += rh
	}
	// A scroll bar at the right edge of the rows when there are more rows
	// than room, so the dialog does not look cut off.
	if total := len(st.rows); total > rows && rows > 0 {
		track := image.Rect(box.Max.X-gtx.Dp(6), rowsTop, box.Max.X-gtx.Dp(3), y)
		if f, ok := st.bar.draw(gtx, track, box.Max.X-gtx.Dp(6), total, rows, st.top, rowH); ok {
			st.top = f
			st.selectInView(rows)
		}
	}
	y += gap

	for _, l := range footLines {
		s.drawText(gtx, image.Pt(x0, y), l, bodySp, tok().TextSecondary, innerW)
		y += s.textH(gtx, bodySp)
	}
	if !hintBeside {
		for _, l := range hintLines {
			s.drawText(gtx, image.Pt(x0, y), l, bodySp, tok().TextSecondary, innerW)
			y += s.textH(gtx, bodySp)
		}
	}
	y += gap

	cr := image.Rect(box.Max.X-pad-cw, y, box.Max.X-pad, y+btnH)
	if s.btn(gtx, s.btnFor(&st.close), cr, btnSpec{label: cl, textSp: bodySp, noTip: true, focused: st.onClose}) {
		s.closeSettings()
		return
	}
	if hintBeside {
		s.drawText(gtx, image.Pt(x0, y+s.vcenter(gtx, bodySp, btnH)), hintLines[0], bodySp, tok().TextSecondary, cr.Min.X-x0-gap)
	}
}

// settingsTab moves through the rows and then the Close button, and back
// round to the first row, in reading order (Shift+Tab the other way).
func (s *state) settingsTab(back bool) {
	st := &s.setd
	if st.edit.active {
		return
	}
	st.armed = true
	if st.onClose {
		st.onClose = false
		if back {
			return // back to the last row
		}
		s.settingsSelect(0)
		return
	}
	was := st.sel
	if back {
		s.settingsSelect(st.sel - 1)
	} else {
		s.settingsSelect(st.sel + 1)
	}
	if st.sel == was || len(st.rows) == 0 { // no further row: the button
		st.onClose = true
	}
}

// settingsClick: a click only selects a row; a second click on it within
// 400 ms (a double click) acts on it, as Enter and Space do.
func (s *state) settingsClick(i int, now time.Time) {
	st := &s.setd
	double := st.lastRow == i && !st.lastAt.IsZero() && now.Sub(st.lastAt) < 400*time.Millisecond
	st.lastRow, st.lastAt = i, now
	if !double {
		s.settingsSelect(i)
		return
	}
	st.lastAt = time.Time{}
	s.settingsSelect(i)
	s.settingsToggle(i)
}

func (s *state) isPolish() bool {
	b, _ := s.tr.Language().Base()
	return b.String() == "pl"
}

// selectInView moves the selection to the nearest row that is not a category
// title inside the rows in view, after the scroll bar moved the list.
func (st *settingsUI) selectInView(rows int) {
	switch {
	case st.sel < st.top:
		st.sel = st.top
		for st.sel < len(st.rows)-1 && st.rows[st.sel].kind == setHeader {
			st.sel++
		}
	case st.sel >= st.top+rows:
		st.sel = min(st.top+rows-1, len(st.rows)-1)
		for st.sel > 0 && st.rows[st.sel].kind == setHeader {
			st.sel--
		}
	}
}

// settingsBrokenToast is the key of the toast that says the settings file
// does not load.
const settingsBrokenToast = "settings-unreadable"

// settingsBrokenText says that settings.toml does not load, with the line
// and the reader's own text (capped), and the next step.
func (s *state) settingsBrokenText(err error) string {
	detail := s.osErrText(err)
	var pe *fs.PathError
	if !errors.As(err, &pe) {
		detail = strings.TrimPrefix(firstLine(err), "settings: ")
	}
	return s.tr.TF("settings_unreadable", map[string]any{"Line": settings.LoadErrorLine(err), "Err": capText(detail, 160)})
}

// settingsUnreadable shows, once, that the settings file does not load, with
// an action that opens it (R65E-P1).
func (s *state) settingsUnreadable(err error) {
	s.notify(notice{kind: toastError, key: settingsBrokenToast, sticky: true, text: s.settingsBrokenText(err),
		acts: []toastAct{{label: s.tr.T("settings_open_file_act"), primary: true, act: s.settingsOpenFile}}})
}

// errSettingsNotRead marks a dialog whose read of the file failed with an
// internal error; settingsLoadHook lets a test make it fail.
var (
	errSettingsNotRead = errors.New("settings: the file was not read")
	settingsLoadHook   func()
)
