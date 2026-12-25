package ui

import "pagezero/internal/ide"

// specificReason says what is missing for a command that cmdState refuses
// with no general reason (a project, a file, a session). "" means there is
// no specific text and the palette says "not available now". Every message is
// named by a literal so the translation checks can see it is used.
func (s *state) specificReason(c ide.Command) string {
	if s.gt.rec != nil && startsJob(c) {
		return s.tr.T("why_recording")
	}
	if r := s.hardwareReason(c); r != "" {
		return r
	}
	if r := s.moreReason(c); r != "" {
		return r
	}
	if r := s.emuReason(c); r != "" {
		return r
	}
	switch c {
	case ide.CmdLSPRestart:
		return s.lspRestartReason()
	case ide.CmdSnapshotRename, ide.CmdSnapshotNote, ide.CmdSnapshotDelete:
		return s.tr.T("why_snap_select")
	case ide.CmdViewFlow, ide.CmdFlowRefresh:
		return s.flowReason(c)
	case ide.CmdBasicProfileStart, ide.CmdBasicProfileStop, ide.CmdBasicProfileClear:
		return s.basicCostReason(c)
	case ide.CmdDebugFrameXray, ide.CmdXrayRefresh:
		return s.xrayReason(c)
	case ide.CmdViewVarsMap, ide.CmdProjectNewVarsFile, ide.CmdProjectAllocateVars:
		return s.varsReason(c)
	case ide.CmdEditMacroRecord, ide.CmdEditMacroPlay, ide.CmdEditMacroPlayN, ide.CmdEditMacroSave, ide.CmdEditMacroRun, ide.CmdEditMacroManage:
		return s.macroReason(c)
	case ide.CmdFileLocalHistory, ide.CmdLocalHistoryRestore, ide.CmdLocalHistoryCompare, ide.CmdLocalHistoryCopy, ide.CmdLocalHistorySaveAs:
		return s.historyWhy(c)
	case ide.CmdEditToggleBookmark, ide.CmdEditNameBookmark:
		if t := s.fgroup().cur(); t != nil && t.od != nil {
			return s.tr.T("why_bookmark_nofile")
		}
	case ide.CmdGoNextBookmark, ide.CmdGoPrevBookmark, ide.CmdEditClearBookmarks:
		return s.tr.T("why_no_bookmarks")
	case ide.CmdEditInsertSnippet:
		if t := s.fgroup().cur(); t != nil && t.od != nil {
			return s.tr.T("why_snippet_here")
		}
	case ide.CmdEditOpenSnippets:
		if s.userSnippetDir() == "" && s.fgroup().cur() != nil {
			return s.tr.T("why_snippet_nodir")
		}
	case ide.CmdFileCloseFolder:
		return s.tr.T("why_no_folder")
	case ide.CmdFileReload:
		return s.reloadCmdWhy()
	case ide.CmdFileSave:
		if s.curNotText() != nil {
			return s.tr.T("why_notext_save")
		}
	case ide.CmdFileSaveAs:
		if s.curNotText() != nil {
			return s.tr.T("why_notext_save")
		}
		if s.fgroup().cur() != nil {
			return s.tr.T("why_save_as_asset")
		}
	case ide.CmdFileSaveAll:
		return s.tr.T("why_nothing_unsaved")
	case ide.CmdEditUndo:
		return s.tr.T("why_nothing_undo")
	case ide.CmdEditRedo:
		return s.tr.T("why_nothing_redo")
	case ide.CmdTrustFolder:
		if s.trustTarget() == "" {
			return s.tr.T("why_no_folder")
		}
		return s.tr.T("why_already_trusted")
	case ide.CmdUntrustFolder:
		return s.tr.T("why_not_trusted")
	case ide.CmdViewSplitRight, ide.CmdViewSplitDown:
		return s.tr.T("why_no_room_group")
	case ide.CmdViewCloseGroup:
		return s.tr.T("why_one_group")
	case ide.CmdViewGroup1, ide.CmdViewGroup2, ide.CmdViewGroup3, ide.CmdViewGroup4:
		return s.tr.T("why_no_such_group")
	case ide.CmdTabNext, ide.CmdTabPrev, ide.CmdTabOrderNext, ide.CmdTabOrderPrev:
		return s.tr.T("why_one_tab")
	case ide.CmdNextProblem, ide.CmdPrevProblem:
		return s.tr.T("why_no_problems")
	case ide.CmdGitContinue, ide.CmdGitAbort:
		return s.tr.T("why_git_no_operation")
	case ide.CmdGitStageHunk, ide.CmdGitDiscardHunk, ide.CmdGitUnstageHunk:
		return s.tr.T("why_git_no_hunk")
	case ide.CmdGitNextConflict, ide.CmdGitPrevConflict, ide.CmdGitAcceptCurrent, ide.CmdGitAcceptIncoming, ide.CmdGitAcceptBoth:
		return s.tr.T("why_no_conflict")
	case ide.CmdGitToggleVisualDiff, ide.CmdGitNextAssetChange, ide.CmdGitPrevAssetChange:
		return s.tr.T("why_git_no_asset_diff")
	case ide.CmdGitInit:
		return s.tr.T("why_git_has_repo")
	case ide.CmdGitToggleAmend, ide.CmdGitStageAll, ide.CmdGitUnstageAll, ide.CmdGitFetch, ide.CmdGitPull, ide.CmdGitPush, ide.CmdGitNewBranch:
		return s.tr.T("why_git_no_repo")
	case ide.CmdScratchpadRun, ide.CmdScratchpadReset, ide.CmdScratchpadCopy, ide.CmdScratchpadSymbols:
		return s.scratchWhy(c)
	case ide.CmdSIDPlayPause:
		return s.tr.T("why_sid_no_tune")
	case ide.CmdSIDStop:
		return s.tr.T("why_sid_not_playing")
	case ide.CmdProfileClear, ide.CmdProfileCopyCSV, ide.CmdTimelineClear, ide.CmdCoverageClear, ide.CmdToolLintClear, ide.CmdAsmTestClear:
		return s.tr.T("why_nothing_recorded")
	case ide.CmdProjectPortFix:
		return s.tr.T("why_no_port_issues")
	case ide.CmdGameTestStop, ide.CmdGameTestAddAssert:
		return s.tr.T("why_not_recording")
	case ide.CmdBuildComparePackers:
		_, msg := s.packCmpWhy()
		return msg
	case ide.CmdRecordCapture:
		_, msg := s.animWhy()
		return msg
	case ide.CmdStopCapture:
		return s.tr.T("cap_why_not_running")
	case ide.CmdPrgExportListing, ide.CmdPrgExportSource:
		return s.tr.T("why_needs_prg")
	case ide.CmdPreviewOptimize:
		return s.tr.T("why_needs_c_preview")
	}
	return ""
}
