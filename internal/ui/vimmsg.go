package ui

import "pagezero/internal/editor/vim"

// vimMsgText translates a message of the Vim mode. Every message id is
// written out so the locale test sees it.
func (s *state) vimMsgText(m vim.Msg) string {
	a := map[string]any{"S": m.S, "N": m.N, "N2": m.N2}
	switch m.ID {
	case vim.MsgNone:
		return ""
	case vim.MsgPatternNotFound:
		return s.tr.TF("vim_msg_pattern_not_found", a)
	case vim.MsgNoPrevPattern:
		return s.tr.T("vim_msg_no_prev_pattern")
	case vim.MsgNoPrevSubstitute:
		return s.tr.T("vim_msg_no_prev_substitute")
	case vim.MsgNotEditorCommand:
		return s.tr.TF("vim_msg_not_editor_command", a)
	case vim.MsgUnknownOption:
		return s.tr.TF("vim_msg_unknown_option", a)
	case vim.MsgInvalidArgument:
		return s.tr.TF("vim_msg_invalid_argument", a)
	case vim.MsgTrailing:
		return s.tr.TF("vim_msg_trailing", a)
	case vim.MsgArgRequired:
		return s.tr.T("vim_msg_arg_required")
	case vim.MsgInvalidRange:
		return s.tr.T("vim_msg_invalid_range")
	case vim.MsgMarkNotSet:
		return s.tr.T("vim_msg_mark_not_set")
	case vim.MsgInvalidMark:
		return s.tr.T("vim_msg_invalid_mark")
	case vim.MsgNothingInRegister:
		return s.tr.TF("vim_msg_nothing_in_register", a)
	case vim.MsgReadOnly:
		return s.tr.T("vim_msg_read_only")
	case vim.MsgNoMapping:
		return s.tr.T("vim_msg_no_mapping")
	case vim.MsgRecursiveMapping:
		return s.tr.T("vim_msg_recursive_mapping")
	case vim.MsgPatternBackref:
		return s.tr.TF("vim_msg_pattern_backref", a)
	case vim.MsgPatternLookaround:
		return s.tr.TF("vim_msg_pattern_lookaround", a)
	case vim.MsgPatternUnsupported:
		return s.tr.TF("vim_msg_pattern_unsupported", a)
	case vim.MsgPatternUnmatched:
		return s.tr.TF("vim_msg_pattern_unmatched", a)
	case vim.MsgPatternInvalid:
		return s.tr.TF("vim_msg_pattern_invalid", a)
	case vim.MsgPatternTooLong:
		return s.tr.T("vim_msg_pattern_too_long")
	case vim.MsgPatternEveryLine:
		return s.tr.TF("vim_msg_pattern_every_line", a)
	case vim.MsgUnknownKey:
		return s.tr.TF("vim_msg_unknown_key", a)
	case vim.MsgVimrcUnreadable:
		return s.tr.TF("vim_msg_vimrc_unreadable", a)
	case vim.MsgTooManyLines:
		return s.tr.T("vim_msg_too_many_lines")
	case vim.MsgNoPrevCommand:
		return s.tr.T("vim_msg_no_prev_command")
	case vim.MsgFilterFailed:
		return s.tr.TF("vim_msg_filter_failed", a)
	case vim.MsgFilterTimeout:
		return s.tr.TF("vim_msg_filter_timeout", a)
	case vim.MsgFilterTooBig:
		return s.tr.T("vim_msg_filter_too_big")
	case vim.MsgFilterNotText:
		return s.tr.T("vim_msg_filter_not_text")
	case vim.MsgFilterRunning:
		return s.tr.TF("vim_msg_filter_running", a)
	case vim.MsgFilterBusy:
		return s.tr.T("vim_msg_filter_busy")
	case vim.MsgFilterCancelled:
		return s.tr.T("vim_msg_filter_cancelled")
	case vim.MsgFilterStale:
		return s.tr.T("vim_msg_filter_stale")
	case vim.MsgNotSupported:
		return s.tr.TF("vim_msg_not_supported", a)
	case vim.MsgSearchHitBottom:
		return s.tr.T("vim_msg_search_hit_bottom")
	case vim.MsgSearchHitTop:
		return s.tr.T("vim_msg_search_hit_top")
	case vim.MsgSubstitutions:
		return s.tr.TF("vim_msg_substitutions", a)
	case vim.MsgMatches:
		return s.tr.TF("vim_msg_matches", a)
	case vim.MsgConfirm:
		return s.tr.TF("vim_msg_confirm", a)
	case vim.MsgFewerLines:
		return s.tr.TF("vim_msg_fewer_lines", a)
	case vim.MsgMoreLines:
		return s.tr.TF("vim_msg_more_lines", a)
	case vim.MsgYankedLines:
		return s.tr.TF("vim_msg_yanked_lines", a)
	case vim.MsgLinesMoved:
		return s.tr.TF("vim_msg_lines_moved", a)
	case vim.MsgOldestChange:
		return s.tr.T("vim_msg_oldest_change")
	case vim.MsgNewestChange:
		return s.tr.T("vim_msg_newest_change")
	case vim.MsgOption, vim.MsgPrint, vim.MsgList:
		// Vim's own text: options, lines of the file, listings. Ctrl-G gives
		// the file and its number of lines.
		if m.ID == vim.MsgPrint && m.N > 0 {
			name := m.S
			if name == "" {
				name = s.tr.T("untitled")
			}
			return s.tr.TF("vim_msg_file_info", map[string]any{"S": name, "N": m.N})
		}
		return m.S
	case vim.MsgLineNumber:
		return s.tr.TF("vim_msg_line_number", a)
	case vim.MsgConfig:
		return s.tr.TF("vim_msg_config", a)
	case vim.MsgClipboard:
		return s.tr.T("vim_msg_clipboard")
	case vim.MsgFiltered:
		return s.tr.TF("vim_msg_filtered", a)
	}
	return ""
}
