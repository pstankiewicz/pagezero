package ui

import "pagezero/internal/ide"

// specificReason says what is missing for a command that cmdState refuses
// with no general reason (a project, a file, a session). "" means there is
// no specific text and the palette says "not available now". Every message is
// named by a literal so the translation checks can see it is used.
func (s *state) specificReason(c ide.Command) string {
	t := s.tr.T
	switch c {
	case ide.CmdFileCloseFolder:
		return t("why_no_folder")
	case ide.CmdFileSaveAll:
		return t("why_nothing_unsaved")
	case ide.CmdEditUndo:
		return t("why_nothing_undo")
	case ide.CmdEditRedo:
		return t("why_nothing_redo")
	case ide.CmdTrustFolder:
		if s.trustTarget() == "" {
			return t("why_no_folder")
		}
		return t("why_already_trusted")
	case ide.CmdUntrustFolder:
		return t("why_not_trusted")
	case ide.CmdViewSplitRight, ide.CmdViewSplitDown:
		return t("why_no_room_group")
	case ide.CmdViewCloseGroup:
		return t("why_one_group")
	case ide.CmdViewGroup1, ide.CmdViewGroup2, ide.CmdViewGroup3, ide.CmdViewGroup4:
		return t("why_no_such_group")
	case ide.CmdTabNext, ide.CmdTabPrev:
		return t("why_one_tab")
	case ide.CmdNextProblem, ide.CmdPrevProblem:
		return t("why_no_problems")
	case ide.CmdGitContinue, ide.CmdGitAbort:
		return t("why_git_no_operation")
	case ide.CmdGitStageHunk, ide.CmdGitDiscardHunk, ide.CmdGitUnstageHunk:
		return t("why_git_no_hunk")
	case ide.CmdGitInit:
		return t("why_git_has_repo")
	case ide.CmdGitStageAll, ide.CmdGitUnstageAll, ide.CmdGitFetch, ide.CmdGitPull, ide.CmdGitPush, ide.CmdGitNewBranch:
		return t("why_git_no_repo")
	case ide.CmdSIDPlayPause:
		return t("why_sid_no_tune")
	case ide.CmdSIDStop:
		return t("why_sid_not_playing")
	case ide.CmdProfileClear, ide.CmdProfileCopyCSV, ide.CmdTimelineClear, ide.CmdCoverageClear, ide.CmdToolLintClear, ide.CmdAsmTestClear:
		return t("why_nothing_recorded")
	case ide.CmdProjectPortFix:
		return t("why_no_port_issues")
	case ide.CmdGameTestStop, ide.CmdGameTestAddAssert:
		return t("why_not_recording")
	case ide.CmdPrgExportListing, ide.CmdPrgExportSource:
		return t("why_needs_prg")
	case ide.CmdPreviewOptimize:
		return t("why_needs_c_preview")
	}
	return ""
}
