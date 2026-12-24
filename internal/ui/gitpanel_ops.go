package ui

import (
	"context"
	"strings"

	"pagezero/internal/gitrepo"
)

// Rename a branch, start a branch at a branch or a tag, and check a tag out.

// gitRenameBranch asks for the new name of a local branch (the current one
// too) and renames it.
func (s *state) gitRenameBranch(b gitrepo.Branch) {
	if b.Remote {
		s.gitNote(s.tr.T("git_rename_what"), true)
		return
	}
	s.showGitTab(gitTabBranches)
	s.ask(s.tr.TF("git_rename_prompt", map[string]any{"Name": b.Name}), b.Name, nil, func(name string) {
		name = strings.TrimSpace(name)
		if name == b.Name {
			return
		}
		if err := gitrepo.ValidRef(name); err != nil {
			s.gitNote(s.gitErrText(err), true)
			return
		}
		if s.gitHasLocalBranch(name) {
			s.gitNote(s.tr.TF("git_rename_exists", map[string]any{"Name": name}), true)
			return
		}
		s.gitJob("branch", s.tr.TF("git_ok_rename", map[string]any{"Old": b.Name, "New": name}), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
			return noValue(c.RenameBranch(ctx, b.Name, name))
		}, func(any) { s.gitReloadOpen("") })
	})
}

// gitHasLocalBranch says whether a local branch of that name is listed.
func (s *state) gitHasLocalBranch(name string) bool {
	for _, b := range s.gp.branches {
		if !b.Remote && b.Name == name {
			return true
		}
	}
	return false
}

// gitBranchFrom asks for a name and makes a branch at a branch or a tag.
// Enter creates it and switches to it, as New branch does; the button only
// creates it.
func (s *state) gitBranchFrom(kind gitrepo.StartKind, start string) {
	s.showGitTab(gitTabBranches)
	run := func(name string, sw bool) {
		name = strings.TrimSpace(name)
		if err := gitrepo.ValidRef(name); err != nil {
			s.gitNote(s.gitErrText(err), true)
			return
		}
		if s.gitHasLocalBranch(name) {
			s.gitNote(s.tr.TF("git_rename_exists", map[string]any{"Name": name}), true)
			return
		}
		ok := s.tr.TF("git_ok_branch_created", map[string]any{"Name": name, "From": start})
		if sw {
			ok = s.tr.TF("git_ok_switch", map[string]any{"Name": name})
		}
		s.gitJob("switch", ok, false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
			return noValue(c.CreateBranchFrom(ctx, name, kind, start, sw))
		}, func(any) { s.gitReloadOpen("") })
	}
	var a *askStrip
	btns := []askButton{{label: s.tr.T("git_branch_from_only"), act: func() { run(a.ed.Text(), false) }}}
	s.ask(s.tr.TF("git_branch_from_prompt", map[string]any{"From": start}), "", btns, func(name string) { run(name, true) })
	a = s.gfx.ask
}

// gitCheckoutTag asks, then checks the tag out with a detached HEAD. Git
// refuses when local changes would be lost, as it does for Switch.
func (s *state) gitCheckoutTag(t gitrepo.Tag) {
	s.showModal(s.tr.T("git_checkout_tag_title"), s.tr.TF("git_checkout_tag_message", map[string]any{"Name": t.Name}),
		modalBtn{label: s.tr.T("git_checkout_tag_yes"), act: func() {
			s.gitJob("switch", s.tr.TF("git_ok_tag_checkout", map[string]any{"Name": t.Name}), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
				return noValue(c.CheckoutTag(ctx, t.Name))
			}, func(any) { s.gitReloadOpen("") })
		}},
		modalBtn{label: s.tr.T("btn_cancel"), def: true, cancel: true})
}

// The buttons under the lists act on the selected row.

func (s *state) gitRenameSelected() {
	if gp := &s.gp; gp.bsel < len(gp.branches) {
		s.gitRenameBranch(gp.branches[gp.bsel])
	}
}

func (s *state) gitBranchFromSelected() {
	gp := &s.gp
	if gp.bsel >= len(gp.branches) {
		return
	}
	b := gp.branches[gp.bsel]
	kind := gitrepo.StartBranch
	if b.Remote {
		kind = gitrepo.StartRemote
	}
	s.gitBranchFrom(kind, b.Name)
}

func (s *state) gitCheckoutSelectedTag() {
	if gp := &s.gp; gp.tsel < len(gp.tags) {
		s.gitCheckoutTag(gp.tags[gp.tsel])
	}
}

func (s *state) gitBranchFromSelectedTag() {
	if gp := &s.gp; gp.tsel < len(gp.tags) {
		s.gitBranchFrom(gitrepo.StartTag, gp.tags[gp.tsel].Name)
	}
}
