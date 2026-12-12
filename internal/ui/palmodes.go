package ui

import (
	"strconv"
	"strings"

	"pagezero/internal/ide"
)

// The modes of the palette. The first character of the text picks one, like
// in VS Code: nothing is a file name, ">" a command, "@" a symbol, ":" a line
// and "$" an address. palRefs is a list somebody else filled (find
// references); it takes no prefix.
type palMode int

const (
	palFiles palMode = iota
	palCommands
	palSymbols
	palLine
	palAddr
	palRefs
)

// palPrefix is the character that picks a mode, "" for files.
func (m palMode) prefix() string {
	switch m {
	case palCommands:
		return ">"
	case palSymbols:
		return "@"
	case palLine:
		return ":"
	case palAddr:
		return "$"
	}
	return ""
}

// palModeOf returns the mode a text selects and the rest of the text.
func palModeOf(q string) (palMode, string) {
	if q == "" {
		return palFiles, ""
	}
	m := palFiles
	switch q[0] {
	case '>':
		m = palCommands
	case '@':
		m = palSymbols
	case ':':
		m = palLine
	case '$':
		m = palAddr
	default:
		return palFiles, q
	}
	return m, strings.TrimLeft(q[1:], " ")
}

// openPalette opens the palette in a mode with its prefix typed, or closes it
// when it is open in that mode already.
func (s *state) openPalette(m palMode) {
	p := &s.pal
	if p.open && p.mode == m {
		s.closePalette()
		return
	}
	s.closeMenus()
	p.open, p.focus = true, true
	p.mode = m
	p.cmdsReady = false // the scripts may have changed
	pre := m.prefix()
	p.ed.SetText(pre)
	p.ed.SetCaret(len(pre), len(pre))
	p.query, p.body, p.sel, p.top = pre, "", 0, 0
	s.refilter()
}

// palLoadCommands lists the commands (and the scripts) with their titles in
// the language of the interface.
func (s *state) palLoadCommands() {
	p := &s.pal
	if p.cmdsReady {
		return
	}
	p.cmdsReady = true
	p.titles, p.cmds = p.titles[:0], p.cmds[:0]
	for _, c := range ide.AllCommands {
		p.titles = append(p.titles, s.cmdTitle(c))
		p.cmds = append(p.cmds, c)
	}
	for _, c := range s.scr.order {
		p.titles = append(p.titles, s.cmdTitle(c))
		p.cmds = append(p.cmds, c)
	}
}

// palRemember puts an entry first in the list of recently used ones.
func (s *state) palRemember(e string) {
	if s.sess == nil {
		return
	}
	s.sess.PaletteMRU = ide.PushMRU(s.sess.PaletteMRU, e)
	s.touch()
}

// palRecent returns the recently used entries with the given prefix ("c:" or
// "f:") without the prefix, newest first.
func (s *state) palRecent(pre string) []string {
	if s.sess == nil {
		return nil
	}
	var out []string
	for _, e := range s.sess.PaletteMRU {
		if strings.HasPrefix(e, pre) {
			out = append(out, e[len(pre):])
		}
	}
	return out
}

// refilterCommands lists the commands for the text. Without text the recently
// used ones come first, then the rest in order.
func (s *state) refilterCommands() {
	p := &s.pal
	s.palLoadCommands()
	add := func(i int) {
		c := p.cmds[i]
		it := palItem{cmd: c, title: p.titles[i], shortcut: s.shortcut(c), enabled: s.cmdEnabled(c)}
		if !it.enabled {
			it.reason = s.cmdDisabledReason(c)
		}
		p.items = append(p.items, it)
	}
	if p.body != "" {
		for _, r := range ide.RankFuzzy(p.body, p.titles, palMax) {
			add(r.Index)
		}
		return
	}
	recent := s.palRecent("c:")
	seen := make(map[int]bool, len(recent))
	if len(recent) > 0 {
		byID := make(map[string]int, len(p.cmds))
		for i, c := range p.cmds {
			byID[string(c)] = i
		}
		for _, id := range recent {
			if i, ok := byID[id]; ok && !seen[i] {
				seen[i] = true
				add(i)
			}
		}
	}
	for i := range p.cmds {
		if len(p.items) >= palMax {
			break
		}
		if !seen[i] {
			add(i)
		}
	}
}

// refilterFiles lists the project files for the text; "name:40" goes to a
// line. Without text the recently opened ones come first.
func (s *state) refilterFiles() {
	p := &s.pal
	s.ensureIndex()
	p.line = 0
	if p.idx == nil {
		return
	}
	files, _, _ := p.idx.Files()
	name, line := splitLine(p.body)
	p.line = line
	if name != "" {
		for _, r := range ide.RankFuzzy(name, files, palMax) {
			p.items = append(p.items, palItem{title: files[r.Index], enabled: true})
		}
		return
	}
	recent := s.palRecent("f:")
	in := make(map[string]bool, len(recent))
	for _, f := range recent {
		in[f] = false
	}
	for _, f := range files {
		if _, ok := in[f]; ok {
			in[f] = true
		}
	}
	for _, f := range recent {
		if in[f] {
			in[f] = false // once
			p.items = append(p.items, palItem{title: f, enabled: true})
		}
	}
	shown := make(map[string]bool, len(p.items))
	for _, it := range p.items {
		shown[it.title] = true
	}
	for _, f := range files {
		if len(p.items) >= palMax {
			break
		}
		if !shown[f] {
			p.items = append(p.items, palItem{title: f, enabled: true})
		}
	}
}

// refilterLine offers the line typed after ":".
func (s *state) refilterLine() {
	p := &s.pal
	t := s.fgroup().cur()
	if t == nil || t.od == nil {
		p.note = s.tr.T("palette_why_file")
		return
	}
	last := t.ed.Buf.Lines()
	n, err := strconv.Atoi(p.body)
	if p.body == "" || err != nil || n < 1 {
		p.note = s.tr.TF("palette_line_hint", map[string]any{"Max": last})
		return
	}
	n = min(n, last)
	p.items = append(p.items, palItem{title: s.tr.TF("palette_line_row", map[string]any{"N": n}), enabled: true, line: n})
}

// refilterAddr offers the address typed after "$".
func (s *state) refilterAddr() {
	p := &s.pal
	if p.body == "" {
		p.note = s.tr.T("goto_addr_prompt")
		return
	}
	// After "$" bare hex digits are hex ("$c000"); every other notation the
	// parser knows (0xC000, %..., a label) is read as typed.
	text := p.body
	if isHexDigits(text) {
		text = "$" + text
	}
	if _, err := ide.ParseGotoAddr(text, s.memEnv()); err != nil {
		p.note = s.tr.TF("goto_addr_invalid", map[string]any{"Text": cutText(p.body, 40)})
		return
	}
	p.items = append(p.items, palItem{title: s.tr.TF("palette_addr_row", map[string]any{"Text": cutText(text, 40)}), enabled: true, arg: text})
}

// cmdDisabledReason says why a command the menus grey out cannot run now. It
// mirrors cmdEnabled by group; a command in no group gets the generic reason.
func (s *state) cmdDisabledReason(c ide.Command) string {
	why := func(k string) string {
		switch k {
		case "project":
			return s.tr.T("palette_why_project")
		case "session":
			return s.tr.T("palette_why_session")
		case "file":
			return s.tr.T("palette_why_file")
		case "gfx":
			return s.tr.T("palette_why_gfx")
		case "c64":
			return s.tr.T("palette_why_c64")
		}
		return s.tr.T("palette_why_generic")
	}
	if c64OnlyCommand(c) && !s.machineProfile().IsC64() {
		return why("c64")
	}
	switch c {
	case ide.CmdFileNewDisk, ide.CmdBuild, ide.CmdRebuild, ide.CmdRebuildAll, ide.CmdRun, ide.CmdRunUltimate, ide.CmdRestartProgram,
		ide.CmdEditFindInFiles, ide.CmdEditReplaceInFiles, ide.CmdFileCloseFolder, ide.CmdProjectExport, ide.CmdProjectPortability, ide.CmdGoSymbol:
		return why("project")
	case ide.CmdStop, ide.CmdContinue, ide.CmdPause, ide.CmdStepOver, ide.CmdStepInto, ide.CmdStepOut,
		ide.CmdRunToCursor, ide.CmdStepFrame, ide.CmdDebugSwitchTarget, ide.CmdRunToRaster, ide.CmdStopOnBRK, ide.CmdStopOnIRQ, ide.CmdStopOnNMI,
		ide.CmdMeasureFunction, ide.CmdMeasureCancel, ide.CmdStopwatchReset, ide.CmdProfileStart, ide.CmdProfileStop, ide.CmdProfileSnapshot,
		ide.CmdCoverageStart, ide.CmdTimelineCapture, ide.CmdTimelineCancel, ide.CmdSnapshotList, ide.CmdCaptureVICFrame,
		ide.CmdStepBack, ide.CmdStepBackOver, ide.CmdRunBack, ide.CmdRewindList, ide.CmdApplyChanges, ide.CmdApplyChangesJump,
		ide.CmdSnapshotSave, ide.CmdSnapshotRestore, ide.CmdToggleDebugDock, ide.CmdVICClear, ide.CmdVICCopy, ide.CmdCoverageStop:
		return why("session")
	case ide.CmdToggleBreakpoint, ide.CmdToolLint, ide.CmdAsmTestRun,
		ide.CmdEditCut, ide.CmdEditCopy, ide.CmdEditPaste, ide.CmdEditSelectAll,
		ide.CmdEditAddNextOccurrence, ide.CmdEditSelectAllOccurrences, ide.CmdEditAddCaretAbove, ide.CmdEditAddCaretBelow,
		ide.CmdEditCollapseCarets, ide.CmdEditFind, ide.CmdEditReplace, ide.CmdEditFindNext, ide.CmdEditFindPrev,
		ide.CmdViewFold, ide.CmdViewUnfold, ide.CmdViewFoldAll, ide.CmdViewUnfoldAll, ide.CmdViewWordWrap,
		ide.CmdGoLine, ide.CmdGoBasicLine, ide.CmdGoDefinition, ide.CmdGoReferences, ide.CmdHelpSymbol, ide.CmdEditContextMenu, ide.CmdQuickFix,
		ide.CmdFileSave, ide.CmdFileSaveAs, ide.CmdFileClose, ide.CmdFileCloseAll:
		return why("file")
	case ide.CmdGfxExportPNG, ide.CmdGfxExportPRG, ide.CmdGfxExportPointers, ide.CmdGfxExportC, ide.CmdGfxConvertFLI, ide.CmdGfxExportBins:
		return why("gfx")
	}
	return why("generic")
}

func isHexDigits(t string) bool {
	if t == "" {
		return false
	}
	for i := 0; i < len(t); i++ {
		c := t[i]
		if c < '0' || c > '9' && c < 'A' || c > 'F' && c < 'a' || c > 'f' {
			return false
		}
	}
	return true
}
