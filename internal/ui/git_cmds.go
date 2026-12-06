package ui

import "pagezero/internal/ide"

// registerGitCommands binds the commands of the Git panel.
func (s *state) registerGitCommands() {
	d := &s.disp
	d.On(ide.CmdGitToggle, s.toggleGit)
	d.On(ide.CmdGitRefresh, func() { s.showGitTab(s.gp.tab) })
	d.On(ide.CmdGitCommit, s.gitCommitCommand)
	d.On(ide.CmdGitStageAll, func() { s.gitNeedPanel(s.gitStageAll) })
	d.On(ide.CmdGitUnstageAll, func() { s.gitNeedPanel(s.gitUnstageAll) })
	d.On(ide.CmdGitFetch, func() { s.gitNeedPanel(s.gitFetch) })
	d.On(ide.CmdGitPull, func() { s.gitNeedPanel(s.gitPull) })
	d.On(ide.CmdGitPush, func() { s.gitNeedPanel(s.gitPush) })
	d.On(ide.CmdGitBranches, func() { s.showGitTab(gitTabBranches) })
	d.On(ide.CmdGitNewBranch, func() { s.gitNeedPanel(s.gitNewBranch) })
	d.On(ide.CmdGitHistory, func() { s.showGitTab(gitTabHistory) })
	d.On(ide.CmdGitContinue, func() { s.gitNeedPanel(s.gitContinue) })
	d.On(ide.CmdGitAbort, func() { s.gitNeedPanel(s.gitAbort) })
	d.On(ide.CmdGitInit, func() { s.showGitTab(s.gp.tab); s.gitInit() })
	d.On(ide.CmdGitClone, s.gitClone)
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
	case ide.CmdGitContinue:
		return s.tr.T("cmd_git_continue"), true
	case ide.CmdGitAbort:
		return s.tr.T("cmd_git_abort"), true
	case ide.CmdGitInit:
		return s.tr.T("cmd_git_init"), true
	case ide.CmdGitClone:
		return s.tr.T("cmd_git_clone"), true
	}
	return "", false
}
