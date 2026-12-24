package ui

import (
	"io"
	"strings"

	"gioui.org/io/clipboard"

	"pagezero/internal/gitrepo"
)

// The context menus of the Branches, Tags and Stash tabs. Each item runs the
// code of the button or key of the same name, on the row the menu was opened
// for (a right click selects the row first; a refresh meanwhile may move the
// selection, the item keeps its row). A greyed item says why when it is
// clicked.

// gitCopyText puts text on the clipboard.
func (s *state) gitCopyText(text string) {
	if s.gtx.Ops == nil {
		return
	}
	s.gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
	s.status = s.tr.TF("git_ctx_copied", map[string]any{"Text": text})
}

// gitBranchMenu lists what a branch can do.
func (s *state) gitBranchMenu(b gitrepo.Branch) []menuItem {
	gp := &s.gp
	ready := gp.state == gpsOK && gp.st != nil
	other := func(why, detached string) (bool, string) {
		switch {
		case !ready:
			return true, s.tr.T("git_not_ready")
		case gp.st.Detached:
			return true, detached
		case b.Current:
			return true, why
		}
		return false, ""
	}
	merge, mergeWhy := other(s.tr.T("git_merge_what"), s.tr.T("git_merge_detached"))
	rebase, rebaseWhy := other(s.tr.T("git_rebase_what"), s.tr.T("git_rebase_detached"))
	del, delWhy := b.Remote || b.Current, s.tr.T("git_delete_what")
	if !ready {
		del, delWhy = true, s.tr.T("git_not_ready")
	}
	kind := gitBranchKind(b)
	return []menuItem{
		{label: s.tr.T("git_btn_switch"), disabled: b.Current, why: s.tr.T("git_ctx_why_current"), act: func() { s.gitSwitch(b) }},
		{label: s.tr.T("git_btn_branch_from"), disabled: !ready, why: s.tr.T("git_not_ready"), act: func() { s.gitBranchFrom(kind, b.Name) }},
		{label: s.tr.T("git_btn_rename_branch"), disabled: b.Remote || !ready, why: s.gitRenameWhy(b, ready), act: func() { s.gitRenameBranch(b) }},
		{sep: true},
		{label: s.tr.T("git_btn_merge"), disabled: merge, why: mergeWhy, act: func() { s.gitMergeBranch(b) }},
		{label: s.tr.T("git_btn_rebase"), disabled: rebase, why: rebaseWhy, act: func() { s.gitRebaseBranch(b) }},
		{label: s.tr.T("git_btn_history_of"), act: func() { s.gitHistoryOfBranch(b) }},
		{sep: true},
		{label: s.tr.T("git_btn_delete_branch"), disabled: del, why: delWhy, act: func() { s.gitDeleteBranch(b) }},
		{sep: true},
		{label: s.tr.T("git_ctx_copy_name"), act: func() { s.gitCopyText(b.Name) }},
	}
}

// gitRenameWhy says why Rename cannot run.
func (s *state) gitRenameWhy(b gitrepo.Branch, ready bool) string {
	if b.Remote {
		return s.tr.T("git_rename_what")
	}
	if !ready {
		return s.tr.T("git_not_ready")
	}
	return ""
}

// gitTagMenu lists what a tag can do.
func (s *state) gitTagMenu(t gitrepo.Tag) []menuItem {
	ready := s.gp.state == gpsOK && s.gp.st != nil
	return []menuItem{
		{label: s.tr.T("git_ctx_show_commit"), disabled: gitrepo.ValidHash(t.Hash) != nil, why: s.tr.T("git_ctx_why_hash"), act: func() { s.gitTagShowOf(t) }},
		{sep: true},
		{label: s.tr.T("git_btn_checkout_tag"), disabled: !ready, why: s.tr.T("git_not_ready"), act: func() { s.gitCheckoutTag(t) }},
		{label: s.tr.T("git_btn_branch_from"), disabled: !ready, why: s.tr.T("git_not_ready"), act: func() { s.gitBranchFrom(gitrepo.StartTag, t.Name) }},
		{sep: true},
		{label: s.tr.T("git_btn_delete_tag"), act: func() { s.gitDeleteTagOf(t) }},
		{sep: true},
		{label: s.tr.T("git_ctx_copy_name"), act: func() { s.gitCopyText(t.Name) }},
	}
}

// gitStashMenu lists what a stash entry can do.
func (s *state) gitStashMenu(st gitrepo.Stash) []menuItem {
	return []menuItem{
		{label: s.tr.T("git_ctx_stash_show"), act: func() { s.gitStashShowOf(st) }},
		{sep: true},
		{label: s.tr.T("git_btn_stash_apply"), act: func() { s.gitStashOpOn("apply", st) }},
		{label: s.tr.T("git_btn_stash_pop"), act: func() { s.gitStashOpOn("pop", st) }},
		{sep: true},
		{label: s.tr.T("git_btn_drop_stash"), act: func() { s.gitStashOpOn("drop", st) }},
	}
}
