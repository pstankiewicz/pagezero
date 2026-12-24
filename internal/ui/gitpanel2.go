package ui

import (
	"path/filepath"
	"strconv"

	"context"
	"errors"
	"pagezero/internal/localhist"
	"strings"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/gitrepo"
)

// Merge, tags, stash and staging by hunk or line.

// gitDiffInfo marks a tab that shows the diff of one file, so hunks and
// selected lines of it can be staged, unstaged or discarded.
type gitDiffInfo struct {
	path   string
	staged bool // the diff of the index against HEAD
	// raw is the diff as git wrote it. The tab shows a cleaned copy of it
	// (no CR, "?" for odd bytes) with the same lines; patches are built from
	// raw only, so they keep the bytes of the file.
	raw string
	cut bool // raw was cut at the size limit of a diff
}

// ---- merge ----

// gitBranchKind says whether b is a local or a remote-tracking branch, for
// the commands that name it by its full ref.
func gitBranchKind(b gitrepo.Branch) gitrepo.StartKind {
	if b.Remote {
		return gitrepo.StartRemote
	}
	return gitrepo.StartBranch
}

// gitMergeSelected merges the branch selected in the Branches tab into the
// current one, after a question. A conflict leaves the merge under way, and
// the panel continues as for a pull with conflicts.
func (s *state) gitMergeSelected() {
	gp := &s.gp
	if gp.state != gpsOK || gp.st == nil || gp.bsel >= len(gp.branches) {
		s.gitNote(s.tr.T("git_not_ready"), true)
		return
	}
	s.gitMergeBranch(gp.branches[gp.bsel])
}

// gitMergeBranch is gitMergeSelected for the branch b (a context menu item
// keeps the row it was opened for, whatever a refresh selects meanwhile).
func (s *state) gitMergeBranch(b gitrepo.Branch) {
	gp := &s.gp
	if gp.state != gpsOK || gp.st == nil {
		s.gitNote(s.tr.T("git_not_ready"), true)
		return
	}
	if gp.st.Detached {
		s.gitNote(s.tr.T("git_merge_detached"), true)
		return
	}
	if b.Current {
		s.gitNote(s.tr.T("git_merge_what"), true)
		return
	}
	into := gp.st.Branch
	s.showModal(s.tr.T("git_merge_title"), s.tr.TF("git_merge_message", map[string]any{"Name": b.Name, "Into": into}),
		modalBtn{label: s.tr.T("git_merge_yes"), act: func() {
			s.gitJob("merge", s.tr.TF("git_ok_merge", map[string]any{"Name": b.Name}), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
				return noValue(c.Merge(ctx, gitBranchKind(b), b.Name))
			}, nil)
		}, def: true},
		modalBtn{label: s.tr.T("btn_cancel"), cancel: true})
}

// ---- tags ----

func (s *state) gitNewTag() {
	s.showGitTab(gitTabTags)
	s.ask(s.tr.T("git_new_tag_prompt"), "", nil, func(name string) {
		name = strings.TrimSpace(name)
		if err := gitrepo.ValidRef(name); err != nil {
			s.gitNote(s.gitErrText(err), true)
			return
		}
		create := func(msg string) {
			s.gitJob("tag", s.tr.TF("git_ok_tag", map[string]any{"Name": name}), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
				return noValue(c.CreateTag(ctx, name, msg))
			}, nil)
		}
		s.ask(s.tr.TF("git_tag_kind", map[string]any{"Name": name}), "", []askButton{
			{label: s.tr.T("git_tag_light"), act: func() { create("") }},
			{label: s.tr.T("git_tag_annotated"), act: func() {
				s.ask(s.tr.T("git_tag_message_prompt"), "", nil, create)
			}},
		}, nil)
	})
}

func (s *state) gitDeleteTag() {
	gp := &s.gp
	if gp.tsel >= len(gp.tags) {
		return
	}
	s.gitDeleteTagOf(gp.tags[gp.tsel])
}

// gitDeleteTagOf asks, then deletes the tag t.
func (s *state) gitDeleteTagOf(t gitrepo.Tag) {
	name := t.Name
	s.showModal(s.tr.T("git_tag_delete_title"), s.tr.TF("git_tag_delete_message", map[string]any{"Name": name}),
		modalBtn{label: s.tr.T("git_delete_yes"), danger: true, act: func() {
			s.gitJob("tag", s.tr.TF("git_ok_tag_delete", map[string]any{"Name": name}), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
				return noValue(c.DeleteTag(ctx, name))
			}, nil)
		}},
		modalBtn{label: s.tr.T("btn_cancel"), def: true, cancel: true})
}

func (s *state) gitPushTags() {
	s.gitJob("push", s.tr.T("git_ok_push_tags"), true, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		return noValue(c.PushTags(ctx))
	}, nil)
}

// ---- stash ----

// gitStashDefaultMessage is the message of a one-click stash.
const gitStashDefaultMessage = "WIP"

// gitStashQuick puts the changes of the tracked files away at once under the
// default message.
func (s *state) gitStashQuick() {
	s.showGitTab(gitTabStash)
	s.gitJob("stash", s.tr.T("git_ok_stash"), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		return noValue(c.StashPush(ctx, gitStashDefaultMessage, false))
	}, nil)
}

// gitStashNew asks what to put away and under which name.
func (s *state) gitStashNew() {
	s.showGitTab(gitTabStash)
	ask := func(untracked bool) {
		s.ask(s.tr.T("git_stash_prompt"), "WIP", nil, func(msg string) {
			s.gitJob("stash", s.tr.T("git_ok_stash"), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
				return noValue(c.StashPush(ctx, msg, untracked))
			}, nil)
		})
	}
	s.ask(s.tr.T("git_stash_kind"), "", []askButton{
		{label: s.tr.T("git_stash_tracked"), act: func() { ask(false) }},
		{label: s.tr.T("git_stash_untracked"), act: func() { ask(true) }},
	}, nil)
}

// gitStashShow opens the patch of the selected stash entry in a read-only tab.
func (s *state) gitStashShow() {
	gp := &s.gp
	if gp.ssel >= len(gp.stashes) {
		return
	}
	s.gitStashShowOf(gp.stashes[gp.ssel])
}

// gitStashShowOf opens the patch of the stash entry st, when the stash list
// still has it at its index.
func (s *state) gitStashShowOf(st gitrepo.Stash) {
	title := s.tr.TF("git_stash_title", map[string]any{"Index": st.Index})
	s.gitJob("show", "", false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		if err := c.StashVerify(ctx, st); err != nil {
			return nil, err
		}
		t, trunc, err := c.ShowStash(ctx, st.Index)
		return gitTrunc(t, trunc), err
	}, func(v any) {
		if t, ok := v.(string); ok {
			s.gitOpenText(title, t)
		}
	})
}

// gitTagShow opens the tagged commit like the History tab does.
func (s *state) gitTagShow() {
	gp := &s.gp
	if gp.tsel >= len(gp.tags) {
		return
	}
	s.gitTagShowOf(gp.tags[gp.tsel])
}

// gitTagShowOf opens the commit of the tag t.
func (s *state) gitTagShowOf(t gitrepo.Tag) {
	if gitrepo.ValidHash(t.Hash) != nil {
		return
	}
	title := s.tr.TF("git_tag_show_title", map[string]any{"Name": t.Name})
	s.gitJob("show", "", false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		text, trunc, err := c.Show(ctx, t.Hash)
		return gitTrunc(text, trunc), err
	}, func(v any) {
		if text, ok := v.(string); ok {
			s.gitOpenText(title, text)
		}
	})
}

// stashCheck is what a stash Apply or Pop reads before it decides to ask.
type stashCheck struct {
	st        *gitrepo.Status
	untracked int
	clashes   []string // untracked files of the stash that exist already
	partial   bool     // not every untracked name of the stash was checked
}

// maxStashFilesShown bounds the file names a refused stash puts in a message.
const maxStashFilesShown = 8

func (s *state) gitStashOp(op string) {
	gp := &s.gp
	if gp.ssel >= len(gp.stashes) {
		return
	}
	s.gitStashOpOn(op, gp.stashes[gp.ssel])
}

// gitStashLabel names a stash entry in a question: its index and its
// message, since every quick stash has the same message.
func gitStashLabel(st gitrepo.Stash) string {
	return "stash@{" + strconv.Itoa(st.Index) + "}: " + st.Message
}

// gitStashOpOn applies, pops or drops the stash entry st. Every git step
// first checks that stash@{Index} still is st (by its commit): the list
// may have changed since it was read, and the index would then name
// another entry.
func (s *state) gitStashOpOn(op string, entry gitrepo.Stash) {
	gp := &s.gp
	idx, name := entry.Index, gitStashLabel(entry)
	ok := s.tr.T("git_ok_stash_drop")
	switch op {
	case "apply":
		ok = s.tr.T("git_ok_stash_apply")
	case "pop":
		ok = s.tr.T("git_ok_stash_pop")
	}
	run := func() {
		s.gitJob("stash", ok, false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
			if err := c.StashVerify(ctx, entry); err != nil {
				return nil, err
			}
			var err error
			switch op {
			case "apply":
				err = c.StashApply(ctx, idx)
			case "pop":
				err = c.StashPop(ctx, idx)
			default:
				err = c.StashDrop(ctx, idx)
			}
			return nil, stashConflicts(ctx, c, stashRefusal(err, op), op)
		}, nil)
	}
	if op == "drop" {
		s.showModal(s.tr.T("git_stash_drop_title"), s.tr.TF("git_stash_drop_message", map[string]any{"Name": name}),
			modalBtn{label: s.tr.T("git_delete_yes"), danger: true, act: run},
			modalBtn{label: s.tr.T("btn_cancel"), def: true, cancel: true})
		return
	}
	// The status on screen can be old: read it again, and what the stash
	// holds, before deciding whether to ask.
	s.gitJob("stashcheck", "", false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		if err := c.StashVerify(ctx, entry); err != nil {
			return nil, err
		}
		st, err := c.Status(ctx)
		if err != nil {
			return nil, err
		}
		_, n, err := c.StashUntracked(ctx, idx)
		if err != nil {
			return nil, err
		}
		clashes, partial, err := c.StashClashes(ctx, idx, maxStashFilesShown+1)
		if err != nil {
			return nil, err
		}
		return stashCheck{st: st, untracked: n, clashes: clashes, partial: partial}, nil
	}, func(v any) {
		chk, _ := v.(stashCheck)
		if chk.st == nil {
			return
		}
		gp.st = chk.st
		if len(chk.clashes) > 0 {
			// Git would apply the tracked part and then refuse: do not start.
			d := map[string]any{"Files": joinShown(chk.clashes)}
			msg := s.tr.TF("git_stash_clash_apply", d)
			if op == "pop" {
				msg = s.tr.TF("git_stash_clash_pop", d)
			}
			s.gitNote(msg, true)
			return
		}
		dirty := func() {
			if chk.st.Clean() {
				run()
				return
			}
			d := map[string]any{"Name": name, "Files": chk.st.Total()}
			title, msg, yes := s.tr.T("git_stash_dirty_title"), s.tr.TF("git_stash_dirty_message", d), s.tr.T("git_stash_dirty_yes")
			if op == "pop" {
				title, msg, yes = s.tr.T("git_stash_dirty_pop_title"), s.tr.TF("git_stash_dirty_pop_message", d), s.tr.T("git_stash_dirty_pop_yes")
			}
			if chk.untracked > 0 {
				msg += s.tr.TF("git_stash_dirty_untracked", map[string]any{"Untracked": chk.untracked})
			}
			s.showModal(title, msg,
				modalBtn{label: yes, act: run},
				modalBtn{label: s.tr.T("btn_cancel"), def: true, cancel: true})
		}
		if chk.partial {
			// Too many names to look at them all: ask before git half applies.
			msg, yes := s.tr.T("git_stash_toolarge_apply"), s.tr.T("git_stash_toolarge_apply_yes")
			if op == "pop" {
				msg, yes = s.tr.T("git_stash_toolarge_pop"), s.tr.T("git_stash_toolarge_pop_yes")
			}
			s.showModal(s.tr.T("git_stash_toolarge_title"), msg,
				modalBtn{label: yes, act: dirty},
				modalBtn{label: s.tr.T("btn_cancel"), def: true, cancel: true})
			return
		}
		dirty()
	})
}

// stashConflicts turns the error of a stash Apply or Pop that merged with
// conflicts into one that names the conflicted files (read from the status,
// bounded). Any other error stays as it is.
func stashConflicts(ctx context.Context, c *gitrepo.Client, err error, op string) error {
	var ge *gitrepo.Error
	if err == nil || !errors.As(err, &ge) || ge.Reason != gitrepo.StashConflictReason {
		return err
	}
	st, serr := c.Status(ctx)
	if serr != nil || len(st.Conflicted) == 0 {
		return err
	}
	names := make([]string, len(st.Conflicted))
	for i, e := range st.Conflicted {
		names[i] = e.Path
	}
	return &gitrepo.Error{Op: ge.Op, Kind: ge.Kind, Code: ge.Code, Reason: "stash_conflict:" + op,
		Msg: strconv.Itoa(len(names)) + "\n" + joinShown(names)}
}

// stashNameMax caps one shown file name (its end stays, the start becomes
// "..."); stashListMax caps the characters of the whole list, so a note with
// the list in it still wraps to a few rows.
const (
	stashNameMax = 40
	stashListMax = 180
)

// joinShown joins the file names: each is capped in length and the list stops
// at maxStashFilesShown names or stashListMax characters (at least one name),
// with ", ..." after the last one shown when names were left out.
func joinShown(files []string) string {
	var b strings.Builder
	shown := 0
	for _, f := range files {
		if r := []rune(f); len(r) > stashNameMax {
			f = "..." + string(r[len(r)-stashNameMax+3:])
		}
		if shown > 0 && (shown >= maxStashFilesShown || b.Len()+2+len(f) > stashListMax) {
			break
		}
		if shown > 0 {
			b.WriteString(", ")
		}
		b.WriteString(f)
		shown++
	}
	if shown < len(files) {
		b.WriteString(", ...")
	}
	return b.String()
}

// stashRefusal turns the refusal of a stash Apply or Pop into an error that
// names the files in the way (bounded, parsed from what git said); any other
// error stays as it is.
func stashRefusal(err error, op string) error {
	var ge *gitrepo.Error
	if err == nil || !errors.As(err, &ge) || ge.Kind == gitrepo.KindCanceled || ge.Kind == gitrepo.KindTimeout || ge.Kind == gitrepo.KindUsage || ge.Reason == gitrepo.StashConflictReason {
		return err
	}
	files := gitrepo.StashRefusalFiles(ge.Msg, maxStashFilesShown+1)
	if len(files) == 0 {
		return err
	}
	return &gitrepo.Error{Op: ge.Op, Kind: ge.Kind, Code: ge.Code, Reason: "stash_files:" + op, Msg: joinShown(files)}
}

// ---- hunks and lines ----

// gitHunkAction stages, unstages or discards the hunk at the caret of a diff
// tab, or only the changed lines of the selection.
func (s *state) gitHunkAction(mode gitrepo.PatchMode) {
	t := s.fgroup().cur()
	if t == nil || t.od == nil || t.od.gitDiff == nil {
		s.gitNote(s.tr.T("git_hunk_no_diff"), true)
		return
	}
	info := t.od.gitDiff
	if (mode == gitrepo.PatchUnstage) != info.staged {
		s.gitNote(s.tr.T("git_hunk_wrong_diff"), true)
		return
	}
	var d *gitrepo.FileDiff
	var err error
	if info.cut {
		d, err = gitrepo.ParseDiffCut(info.raw)
	} else {
		d, err = gitrepo.ParseDiff(info.raw)
	}
	if err != nil {
		s.gitNote(s.tr.T("git_hunk_unsupported"), true)
		return
	}
	buf := t.od.doc.Buf
	lo, hi := t.ed.Selection()
	reverse := mode != gitrepo.PatchStage
	var patch string
	if lo == hi {
		line, _ := t.ed.Caret()
		h := d.HunkAt(line)
		if h < 0 {
			s.gitNote(s.tr.T("git_hunk_header"), true)
			return
		}
		patch, err = d.Patch(h, nil, reverse)
	} else {
		first, _ := buf.LineOf(lo)
		last, col := buf.LineOf(hi)
		if col == 0 && last > first {
			last-- // a selection that ends at the start of a line does not take it
		}
		// One patch for all the hunks the selection touches: one git apply.
		patch, err = d.PatchRange(first, last, reverse)
	}
	if errors.Is(err, gitrepo.ErrWholeFileOnly) {
		s.gitNote(s.tr.T("git_hunk_whole_file"), true)
		return
	}
	if err != nil {
		s.gitNote(s.tr.T("git_hunk_nothing"), true)
		return
	}
	patches := []string{patch}
	path, staged := info.path, info.staged
	od := t.od
	run := func() {
		s.gitJob("apply", s.tr.T("git_ok_hunk"), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
			if mode == gitrepo.PatchDiscard {
				s.histKeepFileMode(filepath.Join(c.Root, filepath.FromSlash(path)), localhist.ActionDiscard, true)
			}
			for _, p := range patches {
				if err := c.ApplyPatch(ctx, p, mode); err != nil {
					return nil, err
				}
			}
			return gitFileDiff(ctx, c, []string{path}, staged)
		}, func(v any) {
			r, _ := v.(gitDiffResult)
			txt := r.text
			if strings.TrimSpace(txt) == "" {
				txt = s.tr.T("git_diff_empty")
			}
			if s.hasDocument(od) && od.gitDiff != nil {
				od.gitDiff.raw, od.gitDiff.cut = r.raw, r.cut
			}
			s.gitSetDocText(od, txt)
		})
	}
	if mode != gitrepo.PatchDiscard {
		run()
		return
	}
	s.showModal(s.tr.T("git_discard_title"), s.tr.T("git_hunk_discard_message"),
		modalBtn{label: s.tr.T("git_discard_yes"), danger: true, act: run},
		modalBtn{label: s.tr.T("btn_cancel"), def: true, cancel: true})
}

// gitSetDocText replaces the text of a read-only document.
func (s *state) gitSetDocText(od *openDoc, text string) {
	if !s.hasDocument(od) {
		return
	}
	buf := od.doc.Buf
	buf.SetReadOnly(false)
	_, _ = buf.Edit(0, buf.Len(), []byte(text), buffer.Other)
	buf.MarkSaved()
	buf.SetReadOnly(true)
}

// ---- rebase ----

// gitRebaseSelected rebases the current branch onto the branch selected in
// the Branches tab, after a question. A conflict leaves the rebase under
// way, and the panel continues as for a pull with conflicts.
func (s *state) gitRebaseSelected() {
	gp := &s.gp
	if gp.state != gpsOK || gp.st == nil || gp.bsel >= len(gp.branches) {
		s.gitNote(s.tr.T("git_not_ready"), true)
		return
	}
	s.gitRebaseBranch(gp.branches[gp.bsel])
}

// gitRebaseBranch is gitRebaseSelected for the branch b.
func (s *state) gitRebaseBranch(b gitrepo.Branch) {
	gp := &s.gp
	if gp.state != gpsOK || gp.st == nil {
		s.gitNote(s.tr.T("git_not_ready"), true)
		return
	}
	if gp.st.Detached {
		s.gitNote(s.tr.T("git_rebase_detached"), true)
		return
	}
	if b.Current {
		s.gitNote(s.tr.T("git_rebase_what"), true)
		return
	}
	onto := gp.st.Branch
	s.showModal(s.tr.T("git_rebase_title"), s.tr.TF("git_rebase_message", map[string]any{"Name": b.Name, "Into": onto}),
		modalBtn{label: s.tr.T("git_rebase_yes"), act: func() {
			s.gitJob("rebase", s.tr.TF("git_ok_rebase", map[string]any{"Name": b.Name}), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
				return noValue(c.Rebase(ctx, gitBranchKind(b), b.Name))
			}, nil)
		}, def: true},
		modalBtn{label: s.tr.T("btn_cancel"), cancel: true})
}

// ---- submodules ----

// gitSubmodulesAsk is Enter or a double click on the Submodules tab: it may
// clone from the network, so it asks first (default Cancel) and names how
// many submodules it will update.
func (s *state) gitSubmodulesAsk() {
	n := len(s.gp.mods)
	if n == 0 {
		return
	}
	s.showModal(s.tr.T("git_mod_ask_title"), s.tr.TF("git_mod_ask_message", map[string]any{"N": n}),
		modalBtn{label: s.tr.T("git_mod_ask_yes"), act: func() { s.gitSubmodules(false) }},
		modalBtn{label: s.tr.T("btn_cancel"), def: true, cancel: true})
}

// gitSubmodules initialises and updates the submodules (all levels when
// recursive). It fetches over the network, so it can be cancelled.
func (s *state) gitSubmodules(recursive bool) {
	s.gitJob("submodule", s.tr.T("git_ok_submodules"), true, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		return noValue(c.SubmoduleUpdate(ctx, recursive))
	}, nil)
}
