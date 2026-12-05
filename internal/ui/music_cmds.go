package ui

import "pagezero/internal/ide"

// musicCmdTitle is the translated title of a command of the music tools.
func (s *state) musicCmdTitle(c ide.Command) (string, bool) {
	switch c {
	case ide.CmdMusicToggle:
		return s.tr.T("cmd_music_toggle"), true
	case ide.CmdSFXToggle:
		return s.tr.T("cmd_sfx_toggle"), true
	case ide.CmdMusicAdd:
		return s.tr.T("cmd_music_add"), true
	case ide.CmdMusicInclude:
		return s.tr.T("cmd_music_include"), true
	case ide.CmdMusicPlayer:
		return s.tr.T("cmd_music_player"), true
	case ide.CmdMusicReloc:
		return s.tr.T("cmd_music_relocate"), true
	case ide.CmdMusicTracker:
		return s.tr.T("cmd_music_tracker"), true
	case ide.CmdMusicExport:
		return s.tr.T("cmd_music_export"), true
	case ide.CmdMusicSIDChips:
		return s.tr.T("cmd_music_sidchips"), true
	case ide.CmdSFXExport:
		return s.tr.T("cmd_sfx_export"), true
	}
	return "", false
}
