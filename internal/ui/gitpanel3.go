package ui

import (
	"context"

	"pagezero/internal/gitrepo"
)

// Cherry-pick, revert and adding or removing submodules.

// gitHistoryOf shows the history of the branch selected in the Branches tab,
// so a commit of it can be cherry-picked. The current branch shows its own.
func (s *state) gitHistoryOf() {
	gp := &s.gp
	if gp.state != gpsOK || gp.bsel >= len(gp.branches) {
		s.gitNote(s.tr.T("git_not_ready"), true)
		return
	}
	s.gitHistoryOfBranch(gp.branches[gp.bsel])
}

// gitHistoryOfBranch shows the history of the branch b.
func (s *state) gitHistoryOfBranch(b gitrepo.Branch) {
	ref, kind := b.Name, gitrepo.StartBranch
	if b.Remote {
		kind = gitrepo.StartRemote
	}
	if b.Current {
		ref, kind = "", gitrepo.StartBranch
	}
	s.gitSetHistoryRef(kind, ref)
}

// gitHistoryCurrent points the History tab back at the current branch.
func (s *state) gitHistoryCurrent() { s.gitSetHistoryRef(gitrepo.StartBranch, "") }

// gitSetHistoryRef points the History tab at a branch ("" for the current),
// local or remote-tracking by kind.
func (s *state) gitSetHistoryRef(kind gitrepo.StartKind, ref string) {
	gp := &s.gp
	if gp.histRef != ref || gp.histKind != kind {
		gp.histRef, gp.histKind = ref, kind
		gp.commits, gp.moreCommits, gp.csel, gp.ctop = nil, false, 0, 0
	}
	s.showGitTab(gitTabHistory)
}

// gitPickSelected cherry-picks (or reverts) the commit selected in the
// History tab, after a question. A conflict leaves the operation under way,
// and the panel continues as for a merge with conflicts.
func (s *state) gitPickSelected(revert bool) {
	gp := &s.gp
	if gp.state != gpsOK || gp.st == nil || gp.csel >= len(gp.commits) {
		s.gitNote(s.tr.T("git_not_ready"), true)
		return
	}
	if gp.st.Operation != "" {
		s.gitNote(s.tr.T("git_pick_busy"), true)
		return
	}
	cm := gp.commits[gp.csel]
	args := map[string]any{"Hash": cm.Short(), "Subject": cm.Subject}
	title, msg, yes, ok := s.tr.T("git_pick_title"), s.tr.TF("git_pick_message", args), s.tr.T("git_pick_yes"), s.tr.TF("git_ok_pick", args)
	if revert {
		if gp.histRef != "" {
			s.gitNote(s.tr.T("git_revert_what"), true)
			return
		}
		title, msg, yes, ok = s.tr.T("git_revert_title"), s.tr.TF("git_revert_message", args), s.tr.T("git_revert_yes"), s.tr.TF("git_ok_revert", args)
	} else if gp.histRef == "" {
		s.gitNote(s.tr.T("git_pick_what"), true)
		return
	}
	hash := cm.Hash
	s.showModal(title, msg,
		modalBtn{label: yes, act: func() {
			name := "cherry-pick"
			if revert {
				name = "revert"
			}
			s.gitJob(name, ok, false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
				if revert {
					return noValue(c.Revert(ctx, hash))
				}
				return noValue(c.CherryPick(ctx, hash))
			}, nil)
		}, def: true},
		modalBtn{label: s.tr.T("btn_cancel"), cancel: true})
}

// gitSubmoduleAdd asks for the address and the folder, checks both and asks
// once more before it downloads.
func (s *state) gitSubmoduleAdd() {
	s.showGitTab(gitTabModules)
	s.ask(s.tr.T("git_mod_add_url"), "", nil, func(url string) {
		if err := gitrepo.ValidSubmoduleURL(url); err != nil {
			s.gitNote(s.gitErrText(err), true)
			return
		}
		def := gitrepo.RepoNameFromURL(url)
		s.ask(s.tr.T("git_mod_add_path"), def, nil, func(path string) {
			if err := gitrepo.ValidPath(path); err != nil {
				s.gitNote(s.gitErrText(err), true)
				return
			}
			args := map[string]any{"URL": url, "Path": path}
			s.showModal(s.tr.T("git_mod_add_title"), s.tr.TF("git_mod_add_message", args),
				modalBtn{label: s.tr.T("git_mod_add_yes"), act: func() {
					s.gitJob("submodule", s.tr.TF("git_ok_mod_add", args), true, func(ctx context.Context, c *gitrepo.Client) (any, error) {
						return noValue(c.SubmoduleAdd(ctx, url, path))
					}, nil)
				}, def: true},
				modalBtn{label: s.tr.T("btn_cancel"), cancel: true})
		})
	})
}

// gitSubmoduleRemove removes the submodule selected in the Submodules tab,
// after a question.
func (s *state) gitSubmoduleRemove() {
	gp := &s.gp
	if gp.state != gpsOK || gp.msel >= len(gp.mods) {
		s.gitNote(s.tr.T("git_not_ready"), true)
		return
	}
	path := gp.mods[gp.msel].Path
	args := map[string]any{"Path": path}
	s.showModal(s.tr.T("git_mod_remove_title"), s.tr.TF("git_mod_remove_message", args),
		modalBtn{label: s.tr.T("git_mod_remove_yes"), danger: true, act: func() {
			s.gitJob("submodule", s.tr.TF("git_ok_mod_remove", args), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
				return noValue(c.SubmoduleRemove(ctx, path))
			}, nil)
		}},
		modalBtn{label: s.tr.T("btn_cancel"), def: true, cancel: true})
}
