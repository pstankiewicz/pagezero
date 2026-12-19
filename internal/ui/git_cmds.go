package ui

import (
	"pagezero/internal/conflict"
	"pagezero/internal/gitrepo"
	"pagezero/internal/ide"
)

// registerGitCommands binds the commands of the Git panel.
func (s *state) registerGitCommands() {
	d := &s.disp
	d.On(ide.CmdGitToggle, s.toggleGit)
	d.On(ide.CmdGitRefresh, func() { s.showGitTab(s.gp.tab) })
	d.On(ide.CmdGitCommit, s.gitCommitCommand)
	d.On(ide.CmdGitToggleAmend, func() { s.gitNeedPanel(s.gitToggleAmendCommand) })
	d.On(ide.CmdGitStageAll, func() { s.gitNeedPanel(s.gitStageAll) })
	d.On(ide.CmdGitUnstageAll, func() { s.gitNeedPanel(s.gitUnstageAll) })
	d.On(ide.CmdGitFetch, func() { s.gitNeedPanel(s.gitFetch) })
	d.On(ide.CmdGitPull, func() { s.gitNeedPanel(s.gitPull) })
	d.On(ide.CmdGitPush, func() { s.gitNeedPanel(s.gitPush) })
	d.On(ide.CmdGitBranches, func() { s.showGitTab(gitTabBranches) })
	d.On(ide.CmdGitNewBranch, func() { s.gitNeedPanel(s.gitNewBranch) })
	d.On(ide.CmdGitHistory, func() { s.showGitTab(gitTabHistory) })
	d.On(ide.CmdGitMerge, func() {
		s.showGitTab(gitTabBranches)
		s.gitNeedPanel(s.gitMergeSelected)
	})
	d.On(ide.CmdGitRebase, func() {
		s.showGitTab(gitTabBranches)
		s.gitNeedPanel(s.gitRebaseSelected)
	})
	d.On(ide.CmdGitSubmodules, func() { s.showGitTab(gitTabModules) })
	d.On(ide.CmdGitSubmodulesUpdate, func() { s.gitNeedPanel(func() { s.gitSubmodules(true) }) })
	d.On(ide.CmdGitTags, func() { s.showGitTab(gitTabTags) })
	d.On(ide.CmdGitNewTag, func() { s.gitNeedPanel(s.gitNewTag) })
	d.On(ide.CmdGitPushTags, func() { s.gitNeedPanel(s.gitPushTags) })
	d.On(ide.CmdGitStash, func() { s.gitNeedPanel(s.gitStashNew) })
	d.On(ide.CmdGitStashes, func() { s.showGitTab(gitTabStash) })
	d.On(ide.CmdGitStageHunk, func() { s.gitHunkAction(gitrepo.PatchStage) })
	d.On(ide.CmdGitUnstageHunk, func() { s.gitHunkAction(gitrepo.PatchUnstage) })
	d.On(ide.CmdGitDiscardHunk, func() { s.gitHunkAction(gitrepo.PatchDiscard) })
	d.On(ide.CmdGitNextConflict, func() { s.conflictStep(true) })
	d.On(ide.CmdGitPrevConflict, func() { s.conflictStep(false) })
	d.On(ide.CmdGitAcceptCurrent, func() { s.conflictAcceptAtCaret(conflict.Current) })
	d.On(ide.CmdGitAcceptIncoming, func() { s.conflictAcceptAtCaret(conflict.Incoming) })
	d.On(ide.CmdGitAcceptBoth, func() { s.conflictAcceptAtCaret(conflict.Both) })
	d.On(ide.CmdGitContinue, func() { s.gitNeedPanel(s.gitContinue) })
	d.On(ide.CmdGitAbort, func() { s.gitNeedPanel(s.gitAbort) })
	d.On(ide.CmdGitInit, func() { s.showGitTab(s.gp.tab); s.gitInit() })
	d.On(ide.CmdGitClone, s.gitClone)
	d.On(ide.CmdGitToggleVisualDiff, s.assetToggle)
	d.On(ide.CmdGitNextAssetChange, func() { s.assetStep(1) })
	d.On(ide.CmdGitPrevAssetChange, func() { s.assetStep(-1) })
}

// gitNeedPanel runs f once the panel has read the repository: it shows the
// panel, and says so when there is no repository to work on.
func (s *state) gitNeedPanel(f func()) {
	s.showGitTab(s.gp.tab)
	if s.gp.state != gpsOK {
		s.gitNote(s.tr.T("git_not_ready"), true)
		return
	}
	f()
}

// gitCmdTitle is the translated title of a Git command.
func (s *state) gitCmdTitle(c ide.Command) (string, bool) {
	switch c {
	case ide.CmdGitToggle:
		return s.tr.T("cmd_git_toggle"), true
	case ide.CmdGitRefresh:
		return s.tr.T("cmd_git_refresh"), true
	case ide.CmdGitCommit:
		return s.tr.T("cmd_git_commit"), true
	case ide.CmdGitToggleAmend:
		return s.tr.T("cmd_git_toggleAmend"), true
	case ide.CmdGitStageAll:
		return s.tr.T("cmd_git_stageAll"), true
	case ide.CmdGitUnstageAll:
		return s.tr.T("cmd_git_unstageAll"), true
	case ide.CmdGitFetch:
		return s.tr.T("cmd_git_fetch"), true
	case ide.CmdGitPull:
		return s.tr.T("cmd_git_pull"), true
	case ide.CmdGitPush:
		return s.tr.T("cmd_git_push"), true
	case ide.CmdGitBranches:
		return s.tr.T("cmd_git_branches"), true
	case ide.CmdGitNewBranch:
		return s.tr.T("cmd_git_newBranch"), true
	case ide.CmdGitHistory:
		return s.tr.T("cmd_git_history"), true
	case ide.CmdGitMerge:
		return s.tr.T("cmd_git_merge"), true
	case ide.CmdGitRebase:
		return s.tr.T("cmd_git_rebase"), true
	case ide.CmdGitSubmodules:
		return s.tr.T("cmd_git_submodules"), true
	case ide.CmdGitSubmodulesUpdate:
		return s.tr.T("cmd_git_submodulesUpdate"), true
	case ide.CmdGitTags:
		return s.tr.T("cmd_git_tags"), true
	case ide.CmdGitNewTag:
		return s.tr.T("cmd_git_newTag"), true
	case ide.CmdGitPushTags:
		return s.tr.T("cmd_git_pushTags"), true
	case ide.CmdGitStash:
		return s.tr.T("cmd_git_stash"), true
	case ide.CmdGitStashes:
		return s.tr.T("cmd_git_stashes"), true
	case ide.CmdGitStageHunk:
		return s.tr.T("cmd_git_stageHunk"), true
	case ide.CmdGitUnstageHunk:
		return s.tr.T("cmd_git_unstageHunk"), true
	case ide.CmdGitDiscardHunk:
		return s.tr.T("cmd_git_discardHunk"), true
	case ide.CmdGitNextConflict:
		return s.tr.T("cmd_git_nextConflict"), true
	case ide.CmdGitPrevConflict:
		return s.tr.T("cmd_git_prevConflict"), true
	case ide.CmdGitAcceptCurrent:
		return s.tr.T("cmd_git_acceptCurrent"), true
	case ide.CmdGitAcceptIncoming:
		return s.tr.T("cmd_git_acceptIncoming"), true
	case ide.CmdGitAcceptBoth:
		return s.tr.T("cmd_git_acceptBoth"), true
	case ide.CmdGitContinue:
		return s.tr.T("cmd_git_continue"), true
	case ide.CmdGitAbort:
		return s.tr.T("cmd_git_abort"), true
	case ide.CmdGitInit:
		return s.tr.T("cmd_git_init"), true
	case ide.CmdGitClone:
		return s.tr.T("cmd_git_clone"), true
	case ide.CmdGitToggleVisualDiff:
		return s.tr.T("cmd_git_toggleVisualDiff"), true
	case ide.CmdGitNextAssetChange:
		return s.tr.T("cmd_git_nextAssetChange"), true
	case ide.CmdGitPrevAssetChange:
		return s.tr.T("cmd_git_prevAssetChange"), true
	}
	return "", false
}
