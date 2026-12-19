package ui

import (
	"strings"

	"pagezero/internal/ide"
)

// cmdCategory is the translated category of a command, the word the palette
// shows in front of its title ("View: Split Right") so similar commands can be
// told apart. It follows the menu the command is in, read from the first part
// of its id. A command with no clear place gets "".
func (s *state) cmdCategory(c ide.Command) string {
	if c.IsScript() {
		return s.tr.T("menu_scripts")
	}
	id := string(c)
	head, _, _ := strings.Cut(id, ".")
	switch head {
	case "file", "project":
		return s.tr.T("menu_file")
	case "settings":
		return s.tr.T("settings_title")
	case "edit":
		return s.tr.T("menu_edit")
	case "view", "theme", "problems", "preview", "memmap", "scratchpad":
		return s.tr.T("menu_view")
	case "go", "tab":
		return s.tr.T("menu_go")
	case "build", "rebuild", "rebuildAll", "run", "stop", "prg", "ultimate", "hardware", "test":
		return s.tr.T("menu_build")
	case "debug", "continue", "pause", "stepOver", "stepInto", "stepOut", "stepFrame", "runToCursor", "debugToCursor", "runToRaster",
		"stopOn", "breakpoint", "snapshot", "stopwatch", "measure", "profile", "timeline", "coverage", "vice":
		return s.tr.T("menu_debug")
	case "git":
		return s.tr.T("menu_git")
	case "tools":
		return s.tr.T("menu_tools")
	case "scripts":
		return s.tr.T("menu_scripts")
	case "machine":
		return s.tr.T("tb_machine_menu")
	case "gfx":
		return s.tr.T("palette_cat_graphics")
	case "sid":
		return s.tr.T("menu_sid")
	case "music", "sfx":
		return s.tr.T("menu_music")
	case "help":
		return s.tr.T("menu_help")
	}
	return ""
}

// palCategory is the category shown in front of a command's title, or "" when
// the title starts with it already ("SID: Stop", "Debug Panel: Memory").
func palCategory(cat, title string) string {
	if cat == "" || len(title) >= len(cat) && strings.EqualFold(title[:len(cat)], cat) {
		return ""
	}
	return cat
}
