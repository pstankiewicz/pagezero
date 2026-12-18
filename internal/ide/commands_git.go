package ide

// The commands of the Git panel (CmdGitCompare, the comparison of a file
// with HEAD, is older and lives with the View commands). They work with the
// user's own git program, only in a trusted folder, and ask for no password:
// git uses its own credential helpers.
const (
	// CmdGitToggle shows or hides the Git panel.
	CmdGitToggle  Command = "git.toggle"
	CmdGitRefresh Command = "git.refresh"
	// CmdGitCommit moves to the commit message of the panel (the commit
	// itself is the button, or this command again with a message typed).
	CmdGitCommit Command = "git.commit"
	// CmdGitToggleAmend turns "amend the last commit" on or off in the panel.
	CmdGitToggleAmend Command = "git.toggleAmend"
	CmdGitStageAll    Command = "git.stageAll"
	CmdGitUnstageAll  Command = "git.unstageAll"
	CmdGitFetch       Command = "git.fetch"
	CmdGitPull        Command = "git.pull"
	CmdGitPush        Command = "git.push"
	// CmdGitBranches and CmdGitHistory show those tabs of the panel;
	// CmdGitNewBranch asks for a name and switches to the new branch.
	CmdGitBranches  Command = "git.branches"
	CmdGitNewBranch Command = "git.newBranch"
	CmdGitHistory   Command = "git.history"
	// CmdGitMerge merges the branch selected in the panel into the current
	// one. CmdGitTags and CmdGitStashes show those tabs, CmdGitNewTag and
	// CmdGitStash ask for what they need, CmdGitPushTags sends all tags.
	CmdGitMerge    Command = "git.merge"
	CmdGitTags     Command = "git.tags"
	CmdGitNewTag   Command = "git.newTag"
	CmdGitPushTags Command = "git.pushTags"
	CmdGitStash    Command = "git.stash"
	CmdGitStashes  Command = "git.stashes"
	// The hunk commands work on a tab that shows the diff of a file: the
	// hunk at the caret, or the changed lines of the selection.
	CmdGitStageHunk   Command = "git.stageHunk"
	CmdGitUnstageHunk Command = "git.unstageHunk"
	CmdGitDiscardHunk Command = "git.discardHunk"
	// The conflict commands work on the conflict blocks (<<<<<<< ... >>>>>>>)
	// of the open file: go to the next or previous one, and keep the current,
	// the incoming or both sides of the block at the caret.
	CmdGitNextConflict   Command = "git.nextConflict"
	CmdGitPrevConflict   Command = "git.prevConflict"
	CmdGitAcceptCurrent  Command = "git.acceptCurrent"
	CmdGitAcceptIncoming Command = "git.acceptIncoming"
	CmdGitAcceptBoth     Command = "git.acceptBoth"
	// CmdGitInit makes a repository of the project folder, CmdGitClone
	// copies a repository by its address and opens it as a project.
	CmdGitInit Command = "git.init"
	// CmdGitContinue and CmdGitAbort finish or give up the merge, rebase,
	// cherry-pick or revert that is half done.
	CmdGitContinue Command = "git.continue"
	CmdGitAbort    Command = "git.abort"
	CmdGitClone    Command = "git.clone"
	// CmdGitRebase rebases the current branch onto the branch selected in
	// the panel. CmdGitSubmodules shows the submodules, CmdGitSubmodulesUpdate
	// initialises and updates them (all levels).
	CmdGitRebase           Command = "git.rebase"
	CmdGitSubmodules       Command = "git.submodules"
	CmdGitSubmodulesUpdate Command = "git.submodulesUpdate"
	// The visual diff of graphics and music files: toggle it against the
	// text diff, and step between the changes it shows.
	CmdGitToggleVisualDiff Command = "git.toggleVisualDiff"
	CmdGitNextAssetChange  Command = "git.nextAssetChange"
	CmdGitPrevAssetChange  Command = "git.prevAssetChange"
)

// GitCommands lists them in menu order.
var GitCommands = []Command{
	CmdGitToggle, CmdGitRefresh, CmdGitCommit, CmdGitToggleAmend, CmdGitStageAll, CmdGitUnstageAll,
	CmdGitFetch, CmdGitPull, CmdGitPush,
	CmdGitBranches, CmdGitNewBranch, CmdGitMerge, CmdGitHistory,
	CmdGitTags, CmdGitNewTag, CmdGitPushTags, CmdGitStash, CmdGitStashes,
	CmdGitStageHunk, CmdGitUnstageHunk, CmdGitDiscardHunk,
	CmdGitNextConflict, CmdGitPrevConflict, CmdGitAcceptCurrent, CmdGitAcceptIncoming, CmdGitAcceptBoth,
	CmdGitContinue, CmdGitAbort, CmdGitInit, CmdGitClone,
	CmdGitRebase, CmdGitSubmodules, CmdGitSubmodulesUpdate,
	CmdGitToggleVisualDiff, CmdGitNextAssetChange, CmdGitPrevAssetChange,
}

func init() { AllCommands = append(AllCommands, GitCommands...) }
