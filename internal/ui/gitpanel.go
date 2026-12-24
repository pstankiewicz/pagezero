package ui

import (
	"context"
	"errors"
	"image"
	"os"
	"pagezero/internal/localhist"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gioui.org/widget"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/document"
	"pagezero/internal/gitrepo"
	"pagezero/internal/settings"
	"pagezero/internal/templates"
)

// The Git panel: the user's own git program (tools.git) run by a worker, in
// a trusted folder only. Nothing here asks for a password: git uses its
// credential helpers, ssh agent or keychain, and a git that would have to ask
// fails with its own message, which the panel shows with a hint. While the
// panel is hidden nothing runs and nothing is drawn; while it is shown a
// refresh happens on show, on save, on focus and after each operation, never
// on a timer.

type gitTab int

const (
	gitTabChanges gitTab = iota
	gitTabBranches
	gitTabHistory
	gitTabTags
	gitTabStash
	gitTabModules
	gitTabCount
)

// gitPState is what the panel can say about the folder.
type gitPState int

const (
	gpsUnknown gitPState = iota
	gpsNoFolder
	gpsNoGit
	gpsUntrusted
	gpsNotRepo
	gpsOK
	gpsError
)

type gitGroup int

const (
	ggConflict gitGroup = iota
	ggStaged
	ggUnstaged
	ggUntracked
)

// gitRow is one line of the list of changes: a group header or a file.
type gitRow struct {
	header bool
	group  gitGroup
	count  int
	e      gitrepo.Entry
}

type gitPanel struct {
	visible bool
	// menuReq asks for the context menu of the selected Changes row at menuAt
	// (panel coordinates); yOff is the panel's offset in the column.
	menuReq bool
	menuAt  image.Point
	yOff    int
	// selRow is the selected row drawn in the last frame; clicks tell a
	// double click on a row.
	selRow image.Rectangle
	clicks rowClicks
	// listRows is how many list rows fit in the height the shell gives the
	// panel; 0 means gitRows.
	listRows int
	// footExtra is how many rows beyond the first the buttons under the
	// list take in a narrow panel.
	footExtra int
	// opExtra is how many rows above its buttons the banner of an operation in
	// progress needs for its text (0 when the text fits beside them).
	opExtra int
	// mouse is where the pointer is over the panel (mouseIn), for the
	// hover look of its buttons.
	mouse    image.Point
	mouseIn  bool
	tips     map[string]*btnState // tooltip state of the header buttons, by label
	focusReq bool
	closeReq bool
	tab      gitTab

	w      *gitrepo.Worker
	root   string
	gen    uint64 // changes with the folder; results of an older one are dropped
	state  gitPState
	client *gitrepo.Client
	st     *gitrepo.Status
	rows   []gitRow
	sel    int
	top    int
	dirty  bool // a refresh is wanted
	// diverged: the last pull was refused because the branches diverged; the
	// panel offers Merge and Rebase.
	diverged bool

	branches []gitrepo.Branch
	// branchesRead: the Branches tab got its first result since the last reset.
	branchesRead bool
	bsel, btop   int
	commits      []gitrepo.Commit
	histRef      string            // the branch the history shows; "" is the current one
	histKind     gitrepo.StartKind // whether histRef is a local or a remote-tracking branch
	csel, ctop   int
	moreCommits  bool
	tags         []gitrepo.Tag
	tsel, ttop   int
	stashes      []gitrepo.Stash
	ssel, stop   int
	mods         []gitrepo.Submodule
	msel, mtop   int
	msg          widget.Editor
	amendTag     hit  // the keyboard stop of the Amend toggle
	amendFocus   bool // focus the Amend stop at the next frame
	drawAmend    bool // the button being drawn is the Amend toggle
	listFocus    bool // focus the list at the next frame (leaving the message box)
	amend        bool
	amendedPush  bool // the push that follows is of an amended commit
	commitFocus  bool
	note         string
	noteBad      bool
	noteLines    []string // the note wrapped to the panel width
	noteRows     int      // rows the note takes now
	errText      string
	zones        []zone
	tag          hit
	rowH, cw     int
	body         int // rows of the list at the last frame
	msgSubmitReq bool
	refreshes    int // refreshes taken in so far (tests wait on it)
	hd           histDetail
}

// gitData is what a refresh job brings.
type gitData struct {
	state    gitPState
	client   *gitrepo.Client
	st       *gitrepo.Status
	branches []gitrepo.Branch
	commits  []gitrepo.Commit
	more     bool
	tags     []gitrepo.Tag
	stashes  []gitrepo.Stash
	mods     []gitrepo.Submodule
	err      string
}

// gitWorker returns the worker, made on first use.
func (s *state) gitWorker() *gitrepo.Worker {
	if s.gp.w == nil {
		s.gp.w = gitrepo.NewWorker(s.wake)
	}
	return s.gp.w
}

// gitPanelShutdown stops git processes at exit.
func (s *state) gitPanelShutdown() {
	if s.gp.w != nil {
		s.gp.w.Close()
	}
}

// gitSettings reads the user's settings (empty ones when unreadable).
func (s *state) gitSettings() settings.Settings {
	if s.lsp.load != nil {
		if v, err := s.lsp.load(); err == nil {
			return v
		}
	}
	return settings.Default()
}

// gitDirty asks for a refresh of the panel; it happens when the panel is
// shown.
func (s *state) gitDirty() { s.gp.dirty = true }

// gitPanelFrame runs once per frame: it takes in finished jobs and starts a
// refresh when one is wanted. It does nothing at all while the panel is
// hidden and no job runs.
func (s *state) gitPanelFrame() {
	gp := &s.gp
	if gp.w != nil {
		for _, f := range gp.w.Poll() {
			if f.Job.Done != nil {
				f.Job.Done(f.Val, f.Err)
			}
		}
	}
	if !gp.visible {
		return
	}
	if root := s.trustTarget(); root != gp.root {
		gp.reset(root)
		gp.dirty = true
	}
	if gp.dirty && !(gp.w != nil && gp.w.Pending("status")) {
		s.gitRefresh()
	}
}

// reset forgets what was read for another folder.
func (gp *gitPanel) reset(root string) {
	gp.gen++
	gp.root, gp.state, gp.client, gp.st, gp.rows = root, gpsUnknown, nil, nil, nil
	gp.branches, gp.commits, gp.moreCommits, gp.tags, gp.stashes = nil, nil, false, nil, nil
	gp.branchesRead = false
	gp.sel, gp.top, gp.bsel, gp.btop, gp.csel, gp.ctop = 0, 0, 0, 0, 0, 0
	gp.tsel, gp.ttop, gp.ssel, gp.stop = 0, 0, 0, 0
	gp.mods, gp.msel, gp.mtop = nil, 0, 0
	gp.histRef, gp.histKind = "", gitrepo.StartBranch
	gp.hd = histDetail{}
	gp.note, gp.errText = "", ""
	gp.diverged = false
}

// toggleGit shows or hides the panel.
func (s *state) toggleGit() {
	gp := &s.gp
	if gp.visible && s.capst.collapsed["git"] {
		// The command that opens a collapsed panel expands it.
		s.capst.raise("git")
		gp.focusReq = true
		return
	}
	if gp.visible {
		gp.visible = false
		s.focus = true
		return
	}
	gp.visible, gp.dirty, gp.focusReq = true, true, true
}

// showGitTab shows the panel on a tab.
func (s *state) showGitTab(t gitTab) {
	gp := &s.gp
	if !gp.visible {
		gp.visible, gp.focusReq = true, true
	} else if s.capst.collapsed["git"] {
		s.capst.raise("git")
		gp.focusReq = true
	}
	if gp.tab != t {
		gp.tab = t
	}
	gp.dirty = true
}

// gitRefresh starts reading the state of the repository.
func (s *state) gitRefresh() {
	gp := &s.gp
	gp.dirty = false
	root := gp.root
	switch {
	case root == "":
		gp.state = gpsNoFolder
		return
	case s.trustedBy(root) == "":
		gp.state, gp.client, gp.st, gp.rows = gpsUntrusted, nil, nil, nil
		return
	}
	gen, tab := gp.gen, gp.tab
	keep := max(len(gp.commits), gitrepo.PageSize)
	histRef, histKind := gp.histRef, gp.histKind
	s.gitWorker().Submit(&gitrepo.Job{Name: "status", Key: "status", Run: func(ctx context.Context) (any, error) {
		prog := s.gitProgram()
		if prog == "" {
			return &gitData{state: gpsNoGit}, nil
		}
		c, err := gitrepo.Open(ctx, prog, root)
		if err != nil {
			if gitrepo.IsKind(err, gitrepo.KindNotRepo) {
				return &gitData{state: gpsNotRepo}, nil
			}
			if gitrepo.IsKind(err, gitrepo.KindNoGit) {
				return &gitData{state: gpsNoGit}, nil
			}
			return nil, err
		}
		d := &gitData{state: gpsOK, client: c}
		if d.st, err = c.Status(ctx); err != nil {
			return nil, err
		}
		switch tab {
		case gitTabBranches:
			if d.branches, err = c.Branches(ctx); err != nil {
				return nil, err
			}
		case gitTabHistory:
			for len(d.commits) < keep {
				page, err := c.LogRef(ctx, histKind, histRef, len(d.commits), gitrepo.PageSize)
				if err != nil {
					return nil, err
				}
				d.commits = append(d.commits, page...)
				if len(page) < gitrepo.PageSize {
					break
				}
				if len(d.commits) >= gitrepo.MaxCommits {
					break
				}
			}
			d.more = len(d.commits) >= keep && len(d.commits) < gitrepo.MaxCommits
		case gitTabTags:
			if d.tags, err = c.Tags(ctx); err != nil {
				return nil, err
			}
		case gitTabStash:
			if d.stashes, err = c.Stashes(ctx); err != nil {
				return nil, err
			}
		case gitTabModules:
			if d.mods, err = c.Submodules(ctx); err != nil {
				return nil, err
			}
		}
		return d, nil
	}, Done: func(v any, err error) { s.gitApplyRefresh(gen, tab, v, err) }})
}

func (s *state) gitApplyRefresh(gen uint64, tab gitTab, v any, err error) {
	gp := &s.gp
	if gen != gp.gen {
		return
	}
	gp.refreshes++
	if err != nil {
		gp.state, gp.errText = gpsError, gitrepo.Clean(err.Error())
		var ge *gitrepo.Error
		if errors.As(err, &ge) && ge.Kind == gitrepo.KindNoGit {
			gp.state = gpsNoGit
		}
		return
	}
	d, _ := v.(*gitData)
	if d == nil {
		return
	}
	gp.state, gp.client, gp.errText = d.state, d.client, ""
	if d.state != gpsOK {
		gp.st, gp.rows = nil, nil
		return
	}
	gp.st = d.st
	gp.buildRows()
	// The selection follows its branch, tag or stash entry (by name or
	// commit), not its index: a row added above would move it otherwise.
	if tab == gitTabBranches {
		old := gitSelected(gp.branches, gp.bsel)
		gp.branches, gp.branchesRead = d.branches, true
		gp.bsel = gitKeepSel(gp.branches, gp.bsel, func(b gitrepo.Branch) bool {
			return old != nil && b.Name == old.Name && b.Remote == old.Remote
		})
	}
	if tab == gitTabHistory {
		gp.commits, gp.moreCommits = d.commits, d.more
		gp.csel = min(gp.csel, max(len(gp.commits)-1, 0))
	}
	if tab == gitTabTags {
		old := gitSelected(gp.tags, gp.tsel)
		gp.tags = d.tags
		gp.tsel = gitKeepSel(gp.tags, gp.tsel, func(t gitrepo.Tag) bool { return old != nil && t.Name == old.Name })
	}
	if tab == gitTabStash {
		old := gitSelected(gp.stashes, gp.ssel)
		gp.stashes = d.stashes
		gp.ssel = gitKeepSel(gp.stashes, gp.ssel, func(st gitrepo.Stash) bool { return old != nil && st.Hash == old.Hash })
	}
	if tab == gitTabModules {
		gp.mods = d.mods
		gp.msel = min(gp.msel, max(len(gp.mods)-1, 0))
	}
}

// gitSelected returns a copy of the selected element of list, or nil.
func gitSelected[T any](list []T, sel int) *T {
	if sel < 0 || sel >= len(list) {
		return nil
	}
	v := list[sel]
	return &v
}

// gitKeepSel returns the index of the first element of list that same
// accepts, or sel clamped to the list when none does.
func gitKeepSel[T any](list []T, sel int, same func(T) bool) int {
	for i, v := range list {
		if same(v) {
			return i
		}
	}
	return min(sel, max(len(list)-1, 0))
}

// buildRows flattens the groups, keeping the selection on the same file.
func (gp *gitPanel) buildRows() {
	var keepPath string
	var keepGroup gitGroup
	if gp.sel >= 0 && gp.sel < len(gp.rows) && !gp.rows[gp.sel].header {
		keepPath, keepGroup = gp.rows[gp.sel].e.Path, gp.rows[gp.sel].group
	}
	gp.rows = gp.rows[:0]
	add := func(g gitGroup, es []gitrepo.Entry) {
		if len(es) == 0 {
			return
		}
		gp.rows = append(gp.rows, gitRow{header: true, group: g, count: len(es)})
		for _, e := range es {
			gp.rows = append(gp.rows, gitRow{group: g, e: e})
		}
	}
	st := gp.st
	add(ggConflict, st.Conflicted)
	add(ggStaged, st.Staged)
	add(ggUnstaged, st.Unstaged)
	add(ggUntracked, st.Untracked)
	found := false
	for i, r := range gp.rows {
		if !r.header && keepPath != "" && r.e.Path == keepPath && r.group == keepGroup {
			gp.sel, found = i, true
		}
	}
	if !found {
		gp.sel = 0
		for i, r := range gp.rows {
			if !r.header {
				gp.sel = i
				break
			}
		}
	}
	gp.top = min(gp.top, max(len(gp.rows)-1, 0))
}

// ---- running operations ----

// amendedPushMsg marks a refused push of an amended commit.
const amendedPushMsg = "amended commit"

// gitErrText says what went wrong in the words of the window.
func (s *state) gitErrText(err error) string {
	var ge *gitrepo.Error
	if !errors.As(err, &ge) {
		return gitrepo.Clean(err.Error())
	}
	if ge.Reason == "diverged" {
		return s.tr.T("git_err_diverged")
	}
	if ge.Reason == "behind" && ge.Msg == amendedPushMsg {
		return s.tr.T("git_err_push_amended")
	}
	if ge.Reason == "behind" {
		return s.tr.T("git_err_push_behind")
	}
	if op, ok := strings.CutPrefix(ge.Reason, "stash_files:"); ok {
		if op == "pop" {
			return s.tr.TF("git_err_stash_files_pop", map[string]any{"Files": ge.Msg})
		}
		return s.tr.TF("git_err_stash_files_apply", map[string]any{"Files": ge.Msg})
	}
	if op, ok := strings.CutPrefix(ge.Reason, "stash_conflict:"); ok {
		count, files, _ := strings.Cut(ge.Msg, "\n")
		n, _ := strconv.Atoi(count)
		d := map[string]any{"Count": n, "Files": files}
		if op == "pop" {
			return s.tr.TF("git_err_stash_conflict_pop", d)
		}
		return s.tr.TF("git_err_stash_conflict_apply", d)
	}
	if ge.Reason == "conflicts" {
		return s.tr.TF("git_err_pull_conflicts", map[string]any{"Count": ge.Msg})
	}
	switch ge.Kind {
	case gitrepo.KindAuth:
		return s.tr.TF("git_err_auth", map[string]any{"Msg": ge.Msg})
	case gitrepo.KindHostKey:
		return s.tr.TF("git_err_hostkey", map[string]any{"Msg": ge.Msg})
	case gitrepo.KindTimeout:
		return s.tr.T("git_err_timeout")
	case gitrepo.KindCanceled:
		return s.tr.T("git_err_canceled")
	case gitrepo.KindNoGit:
		return s.tr.T("status_git_no_git")
	case gitrepo.KindNotRepo:
		return s.tr.T("status_git_not_repo")
	case gitrepo.KindUsage:
		switch ge.Reason {
		case "path":
			return s.tr.T("git_err_path")
		case "ref":
			return s.tr.T("git_err_ref")
		case "commit":
			return s.tr.T("git_err_message")
		case "no_remote":
			return s.tr.T("git_err_no_remote")
		case "detached":
			return s.tr.T("git_err_detached")
		case "clone":
			return s.tr.T("git_err_url")
		case "name":
			return s.tr.T("git_err_name")
		case "exists":
			return s.tr.T("git_err_exists")
		case "submodule":
			return s.tr.T("git_err_not_submodule")
		case gitrepo.StashChangedReason:
			return s.tr.T("git_err_stash_changed")
		}
	}
	if ge.Msg == "" {
		return s.tr.TF("git_err_failed", map[string]any{"Op": ge.Op})
	}
	if ge.Op == "apply" {
		return s.tr.TF("git_err_apply", map[string]any{"Detail": ge.Msg})
	}
	return s.tr.TF("git_err_failed_detail", map[string]any{"Op": ge.Op, "Detail": ge.Msg})
}

// gitNote shows a message in the panel and the status bar.
func (s *state) gitNote(msg string, bad bool) {
	s.gp.note, s.gp.noteBad = msg, bad
	line, _, _ := strings.Cut(msg, "\n")
	s.status = line
}

// gitTreeJobs are the jobs that can change the files of the work tree. After
// one of them, on success and on error (a conflict is an error and still
// writes files), the open tabs and the explorer look at the disk again.
var gitTreeJobs = map[string]bool{
	"switch": true, "branch": true, "checkout": true, "merge": true, "rebase": true,
	"pull": true, "stash": true, "apply": true, "cherry-pick": true, "revert": true,
	"submodule": true,
}

// gitJob runs fn on the repository in the worker. ok is the message of
// success; after runs on the UI goroutine when it worked. The panel
// refreshes in both cases, and so do the open files after a job in
// gitTreeJobs.
func (s *state) gitJob(name, ok string, net bool, fn func(ctx context.Context, c *gitrepo.Client) (any, error), after func(v any)) {
	gp := &s.gp
	c := gp.client
	if c == nil || gp.state != gpsOK {
		s.gitNote(s.tr.T("git_not_ready"), true)
		return
	}
	gen := gp.gen
	s.gitWorker().Submit(&gitrepo.Job{Name: name, Network: net, Run: func(ctx context.Context) (any, error) {
		return fn(ctx, c)
	}, Done: func(v any, err error) {
		if gen == gp.gen {
			gp.dirty = true
			if gitTreeJobs[name] {
				s.gitReloadOpen()
			}
		}
		switch name {
		case "pull":
			gp.diverged = gitReason(err) == "diverged"
		case "push":
			// A push the remote refused as behind offers the same Merge and
			// Rebase; the user then pushes again. Never forced.
			gp.diverged = gitReason(err) == "behind"
		}
		if err != nil {
			s.gitNote(s.gitErrText(err), !gitrepo.IsKind(err, gitrepo.KindCanceled))
			if net && !gitrepo.IsKind(err, gitrepo.KindCanceled) {
				acts := []toastAct{{label: s.tr.T("toast_open_git"), act: s.openGitPanel, primary: true}}
				if gp.diverged {
					acts = []toastAct{
						{label: s.tr.T("git_btn_pull_merge"), act: s.gitPullMerge, primary: true},
						{label: s.tr.T("git_btn_pull_rebase"), act: s.gitPullRebase},
						acts[0],
					}
					acts[2].primary = false
				}
				s.notify(notice{kind: toastError, key: "git", text: s.status, acts: acts})
			}
			return
		}
		if ok != "" {
			s.gitNote(ok, false)
			if net {
				s.notify(notice{kind: toastSuccess, key: "git", text: s.status})
			}
		}
		if after != nil {
			after(v)
		}
	}})
}

func noValue(err error) (any, error) { return nil, err }

func (s *state) gitStage(e gitrepo.Entry) {
	s.gitJob("add", "", false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		return noValue(c.Stage(ctx, []string{e.Path}))
	}, nil)
}

func (s *state) gitUnstage(e gitrepo.Entry) {
	initial := s.gp.st != nil && s.gp.st.Initial
	s.gitJob("reset", "", false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		paths := []string{e.Path}
		if e.Orig != "" {
			paths = append(paths, e.Orig)
		}
		return noValue(c.Unstage(ctx, paths, initial))
	}, nil)
}

func (s *state) gitStageAll() {
	s.gitJob("add", s.tr.T("git_ok_stage_all"), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		return noValue(c.StageAll(ctx))
	}, nil)
}

func (s *state) gitUnstageAll() {
	initial := s.gp.st != nil && s.gp.st.Initial
	s.gitJob("reset", s.tr.T("git_ok_unstage_all"), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		return noValue(c.UnstageAll(ctx, initial))
	}, nil)
}

// gitToggleStage stages an unstaged or untracked file, unstages a staged
// one, and stages a conflicted one (which marks it resolved).
func (s *state) gitToggleStage(r gitRow) {
	if r.header {
		switch r.group {
		case ggStaged:
			s.gitUnstageAll()
		default:
			s.gitStageAll()
		}
		return
	}
	if r.group == ggStaged {
		s.gitUnstage(r.e)
	} else {
		s.gitStage(r.e)
	}
}

// gitDiscard asks, then throws the changes of the file away.
func (s *state) gitDiscard(r gitRow) {
	if r.header || (r.group != ggUnstaged && r.group != ggUntracked) {
		s.gitNote(s.tr.T("git_discard_what"), true)
		return
	}
	e := r.e
	msg := s.tr.TF("git_discard_message", map[string]any{"Name": e.Path})
	if r.group == ggUntracked {
		msg = s.tr.TF("git_discard_untracked_message", map[string]any{"Name": e.Path})
	}
	untracked := r.group == ggUntracked
	if fi, err := os.Stat(filepath.Join(s.gp.root, filepath.FromSlash(e.Path))); err == nil && fi.Mode().IsRegular() && fi.Size() > localhist.MaxFileBytes {
		msg += s.tr.TF("git_discard_nocopy", map[string]any{"MB": localhist.MaxFileBytes >> 20})
	}
	s.showModal(s.tr.T("git_discard_title"), msg,
		modalBtn{label: s.tr.T("git_discard_yes"), danger: true, act: func() {
			s.gitJob("checkout", s.tr.TF("git_ok_discard", map[string]any{"Name": e.Path}), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
				s.histKeepFileMode(filepath.Join(c.Root, filepath.FromSlash(e.Path)), localhist.ActionDiscard, true)
				if untracked {
					return noValue(c.DiscardUntracked(ctx, []string{e.Path}))
				}
				return noValue(c.Discard(ctx, []string{e.Path}))
			}, nil)
		}},
		modalBtn{label: s.tr.T("btn_cancel"), def: true, cancel: true})
}

// gitReloadOpen is called after git changed files under the editor (gitJob
// calls it for every job in gitTreeJobs): the change markers are read again,
// the open tabs take the new text through the outside-change check (a tab
// with unsaved edits keeps them and asks), and the explorer lists the
// folders again. The window keeping the focus would otherwise leave all of
// them on the old text.
func (s *state) gitReloadOpen() {
	for _, od := range s.docs {
		od.gitStale = true
	}
	s.extCheck(true)
	s.exp.lastRefresh = time.Time{}
	s.expRefresh()
}

// gitOpenDiff shows the diff of a file in a read-only tab.
func (s *state) gitOpenDiff(r gitRow) {
	if r.header {
		return
	}
	e, grp := r.e, r.group
	title := s.tr.TF("git_diff_title", map[string]any{"Name": filepath.Base(e.Path)})
	s.gitJob("diff", "", false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		switch grp {
		case ggUntracked:
			return c.DiffUntracked(e.Path)
		case ggStaged:
			paths := []string{e.Path}
			if e.Orig != "" {
				paths = []string{e.Orig, e.Path}
			}
			return gitFileDiff(ctx, c, paths, true)
		}
		return gitFileDiff(ctx, c, []string{e.Path}, false)
	}, func(v any) {
		if r, ok := v.(gitDiffResult); ok {
			t := r.text
			if strings.TrimSpace(t) == "" {
				t = s.tr.T("git_diff_empty")
			}
			od := s.gitOpenText(title, t)
			if grp != ggUntracked && grp != ggConflict {
				od.gitDiff = &gitDiffInfo{path: e.Path, staged: grp == ggStaged, raw: r.raw, cut: r.cut}
			}
			if src, ok := assetSrcOfEntry(e, grp); ok {
				s.attachAssetDiff(od, src)
			}
		} else if t, ok := v.(string); ok {
			if strings.TrimSpace(t) == "" {
				t = s.tr.T("git_diff_empty")
			}
			od := s.gitOpenText(title, t)
			if src, ok := assetSrcOfEntry(e, grp); ok {
				s.attachAssetDiff(od, src)
			}
		}
	})
}

// gitDiffResult is a diff for a tab: the text shown, and the raw bytes of
// git's output that hunk and line staging build their patches from.
type gitDiffResult struct {
	text, raw string
	cut       bool // git's output was cut at its size limit
}

// gitFileDiff reads the diff of a file in both forms.
func gitFileDiff(ctx context.Context, c *gitrepo.Client, paths []string, staged bool) (any, error) {
	raw, trunc, err := c.DiffRaw(ctx, paths, staged)
	if err != nil {
		return nil, err
	}
	return gitDiffResult{text: gitTrunc(gitrepo.Printable2(raw), trunc), raw: string(raw), cut: trunc}, nil
}

func gitTrunc(t string, trunc bool) string {
	if trunc {
		t += "\n... (truncated)\n"
	}
	return t
}

// gitOpenText opens a read-only tab with a text.
func (s *state) gitOpenText(title, text string) *openDoc {
	doc := document.New()
	doc.Buf = buffer.New([]byte(text))
	doc.Buf.SetReadOnly(true)
	od := s.add(doc)
	od.title = title
	s.insertTab(s.fgroup(), &tab{od: od, ed: od.ed})
	return od
}

// gitOpenFile opens the file and compares it with HEAD.
func (s *state) gitOpenFile(r gitRow) {
	if r.header || s.gp.client == nil {
		return
	}
	abs := filepath.Join(s.gp.client.Root, filepath.FromSlash(r.e.Path))
	if _, err := os.Stat(abs); err != nil {
		s.gitOpenDiff(r) // a deleted file: its diff is all there is
		return
	}
	if s.openPath(abs) && r.group != ggUntracked {
		s.compareWithHEAD()
	}
}

// ---- commit, remote operations, branches ----

// gitCommitAll says a commit would stage the changes of the tracked files
// first: nothing is staged, something tracked is changed, and it is no amend.
func (s *state) gitCommitAll() bool {
	st := s.gp.st
	return st != nil && !s.gp.amend && len(st.Staged) == 0 && len(st.Unstaged) > 0 && len(st.Conflicted) == 0
}

// gitCommit commits the staged files with the message of the panel. With
// nothing staged it stages the changes of the tracked files first (Commit
// All). Open files of the repository with unsaved changes are saved first,
// after one question.
func (s *state) gitCommit() { s.gitCommitWith(false) }

// gitCommitPush commits and, when the commit is made, pushes in the same step.
func (s *state) gitCommitPush() { s.gitCommitWith(true) }

// gitCommitWith is the commit; push asks for a push after it.
func (s *state) gitCommitWith(push bool) {
	gp := &s.gp
	msg := strings.TrimRight(gp.msg.Text(), " \t\r\n")
	amend := gp.amend
	all := s.gitCommitAll()
	names := s.gitUnsavedDocs()
	// With nothing staged the unsaved files may still make a commit: they are
	// saved first and the state is read again.
	recheck := false
	if gp.st != nil && !amend && !all {
		if len(gp.st.Conflicted) > 0 {
			s.gitNote(s.tr.T("git_continue_conflicts"), true)
			return
		}
		if len(gp.st.Staged) == 0 {
			if len(names) == 0 {
				s.gitNote(s.tr.T("git_commit_nothing"), true)
				return
			}
			recheck = true
		}
	}
	if strings.TrimSpace(msg) == "" && !amend {
		s.gitNote(s.tr.T("git_err_message"), true)
		gp.commitFocus = true
		return
	}
	if len(names) > 0 {
		s.showModal(s.tr.T("git_save_title"), s.tr.TF("git_save_message", map[string]any{"Names": strings.Join(names, "\n")}),
			modalBtn{label: s.tr.T("git_btn_save_commit"), def: true, act: func() {
				if s.gitSaveDocs() {
					s.gitCommitRun(msg, amend, all, recheck, push)
				}
			}},
			modalBtn{label: s.tr.T("git_btn_commit_unsaved"), act: func() { s.gitCommitRun(msg, amend, all, recheck, push) }},
			modalBtn{label: s.tr.T("btn_cancel"), cancel: true})
		return
	}
	s.gitCommitRun(msg, amend, all, recheck, push)
}

// gitCommitRun stages the tracked changes when all is set and commits. With
// recheck it reads the state of the repository first (the files were just
// saved): tracked changes are staged, and nothing to commit is said so.
// After a commit that leaves the branch ahead of its upstream a toast offers
// Push.
func (s *state) gitCommitRun(msg string, amend, all, recheck, push bool) {
	gp := &s.gp
	s.gitJob("commit", s.tr.T("git_ok_commit"), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		if recheck {
			st, err := c.Status(ctx)
			if err != nil {
				return nil, err
			}
			switch {
			case len(st.Conflicted) > 0:
				return nil, errors.New(s.tr.T("git_continue_conflicts"))
			case len(st.Staged) == 0 && len(st.Unstaged) == 0:
				return nil, errors.New(s.tr.T("git_commit_nothing"))
			case len(st.Staged) == 0:
				all = true
			}
		}
		if all {
			if err := c.StageTracked(ctx); err != nil {
				return nil, err
			}
		}
		if err := c.Commit(ctx, msg, amend); err != nil {
			return nil, err
		}
		if amend {
			return nil, nil
		}
		st, err := c.Status(ctx)
		if err != nil {
			return nil, nil // the commit is made; the offer is optional
		}
		return st, nil
	}, func(v any) {
		gp.msg.SetText("")
		gp.amend = false
		if push {
			gp.amendedPush = amend
			s.gitPush()
			return
		}
		if st, ok := v.(*gitrepo.Status); ok && st.Upstream != "" && st.HasAB && st.Ahead > 0 {
			s.notify(notice{kind: toastSuccess, key: "git", acts: []toastAct{{label: s.tr.T("git_btn_push"), act: s.gitPush, primary: true}},
				text: s.tr.TF("git_commit_ahead", map[string]any{"Count": st.Ahead, "Upstream": st.Upstream})})
		}
	})
}

// gitRepoDocs lists the open documents with unsaved changes whose file is
// inside the repository.
func (s *state) gitRepoDocs() []*openDoc {
	c := s.gp.client
	if c == nil {
		return nil
	}
	var out []*openDoc
	for _, d := range s.docs {
		if d.doc.Path == "" || !d.doc.Buf.Modified() {
			continue
		}
		rel, err := filepath.Rel(c.Root, d.doc.Path)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		out = append(out, d)
	}
	return out
}

// gitUnsavedDocs is the list of names for the question, at most 8 long.
func (s *state) gitUnsavedDocs() []string {
	var names []string
	docs := s.gitRepoDocs()
	for i, d := range docs {
		if i == 8 {
			names = append(names, "…")
			break
		}
		names = append(names, d.doc.Name())
	}
	return names
}

// gitSaveDocs saves the open files of the repository; false when one fails
// (the status says which).
func (s *state) gitSaveDocs() bool {
	for _, d := range s.gitRepoDocs() {
		if !s.saveDoc(d) {
			return false // a question or an error; saveDoc says which
		}
	}
	return true
}

// gitCommitCommand is the command: go to the message, or commit when there
// is one.
func (s *state) gitCommitCommand() {
	gp := &s.gp
	s.showGitTab(gitTabChanges)
	if strings.TrimSpace(gp.msg.Text()) != "" && gp.state == gpsOK {
		s.gitCommit()
		return
	}
	gp.commitFocus = true
}

func (s *state) gitFetch() {
	s.gitJob("fetch", s.tr.T("git_ok_fetch"), true, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		return noValue(c.Fetch(ctx))
	}, nil)
}

func (s *state) gitPull() {
	mode, _ := gitrepo.ParsePullMode(s.gitSettings().Git.Pull)
	s.gitPullWith(mode)
}

// gitPullMerge and gitPullRebase are the answers to a refused pull of
// diverged branches: they pull with `git pull --no-rebase` or `--rebase`.
func (s *state) gitPullMerge()  { s.gitPullWith(gitrepo.PullMerge) }
func (s *state) gitPullRebase() { s.gitPullWith(gitrepo.PullRebase) }

// gitPullWith pulls in the given mode. A merge or rebase that stops on
// conflicts is reported as such; the panel then lists the conflicts.
func (s *state) gitPullWith(mode gitrepo.PullMode) {
	s.gitJob("pull", s.tr.T("git_ok_pull"), true, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		err := c.Pull(ctx, mode)
		if err != nil && mode != gitrepo.PullFFOnly && !gitrepo.IsKind(err, gitrepo.KindCanceled) {
			if st, e := c.Status(ctx); e == nil && (st.Operation != "" || len(st.Conflicted) > 0) {
				return nil, &gitrepo.Error{Op: "pull", Kind: gitrepo.KindOther, Code: -1,
					Reason: "conflicts", Msg: strconv.Itoa(max(len(st.Conflicted), 1))}
			}
		}
		return noValue(err)
	}, nil)
}

// gitReason is the Reason of a git error, "" for any other error.
func gitReason(err error) string {
	var ge *gitrepo.Error
	if errors.As(err, &ge) {
		return ge.Reason
	}
	return ""
}

func (s *state) gitPush() {
	st := s.gp.st
	if st == nil {
		s.gitNote(s.tr.T("git_not_ready"), true)
		return
	}
	branch, up := st.Branch, st.Upstream != ""
	amended := s.gp.amendedPush
	s.gp.amendedPush = false
	s.gitJob("push", s.tr.T("git_ok_push"), true, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		err := c.Push(ctx, branch, up)
		if gitReason(err) == "behind" {
			// Learn how far behind the branch is, for the banner.
			_ = c.Fetch(ctx)
			var ge *gitrepo.Error
			if amended && errors.As(err, &ge) {
				// The remote has the commit that Amend replaced: it needs a force push.
				d := *ge
				d.Msg = amendedPushMsg
				err = &d
			}
		}
		return noValue(err)
	}, nil)
}

// gitCancel stops the running operation.
func (s *state) gitCancel() {
	if s.gp.w != nil {
		s.gp.w.Cancel()
	}
}

// maxAbortCopies bounds how many files an Abort keeps a local history copy of.
const maxAbortCopies = 500

// abortFiles lists the files whose index or working tree differs from HEAD
// (conflicted, staged and changed ones, each once): what an Abort resets.
func abortFiles(st *gitrepo.Status) []string {
	if st == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, g := range [][]gitrepo.Entry{st.Conflicted, st.Staged, st.Unstaged} {
		for _, e := range g {
			if !seen[e.Path] {
				seen[e.Path] = true
				out = append(out, e.Path)
			}
		}
	}
	return out
}

// gitOpName is the operation of a half done merge, rebase, cherry-pick or
// revert in the words of the window.
func (s *state) gitOpName(op string) string {
	switch op {
	case "merge":
		return s.tr.T("git_op_merge")
	case "rebase":
		return s.tr.T("git_op_rebase")
	case "revert":
		return s.tr.T("git_op_revert")
	case "cherry-pick":
		return s.tr.T("git_op_cherry_pick")
	}
	return op
}

func (s *state) gitAbort() {
	st := s.gp.st
	if st == nil || st.Operation == "" {
		return
	}
	op := st.Operation
	msg := s.tr.TF("git_abort_message", map[string]any{"Op": s.gitOpName(op)})
	if n := len(abortFiles(st)); n > 0 {
		msg += s.tr.TF("git_abort_files", map[string]any{"Count": n})
		big := 0
		for i, p := range abortFiles(st) {
			if i >= maxAbortCopies {
				break
			}
			if fi, err := os.Stat(filepath.Join(s.gp.root, filepath.FromSlash(p))); err == nil && fi.Mode().IsRegular() && fi.Size() > localhist.MaxFileBytes {
				big++
			}
		}
		switch {
		case s.lh.isOff():
			msg += s.tr.T("git_abort_copies_off")
		case big > 0:
			msg += s.tr.TF("git_abort_copies_some", map[string]any{"Count": big, "MB": localhist.MaxFileBytes >> 20})
		default:
			msg += s.tr.T("git_abort_copies")
		}
		if n > maxAbortCopies && !s.lh.isOff() {
			msg += s.tr.TF("git_abort_files_cap", map[string]any{"Max": maxAbortCopies})
		}
	}
	if op == "rebase" && st.Replayed > 0 {
		msg += s.tr.TF("git_abort_replayed", map[string]any{"Count": st.Replayed})
	}
	s.showModal(s.tr.T("git_abort_title"), msg,
		modalBtn{label: s.tr.T("git_abort_yes"), danger: true, act: func() {
			s.gitJob(op, s.tr.T("git_ok_abort"), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
				// The abort resets the index and the files: keep what the
				// user made of them first (hand-resolved text, staged work).
				if fresh, err := c.Status(ctx); err == nil {
					for i, p := range abortFiles(fresh) {
						if i >= maxAbortCopies {
							break
						}
						s.histKeepFileMode(filepath.Join(c.Root, filepath.FromSlash(p)), localhist.ActionDiscard, true)
					}
				}
				return noValue(c.Abort(ctx, op))
			}, nil)
		}},
		modalBtn{label: s.tr.T("btn_cancel"), def: true, cancel: true})
}

func (s *state) gitContinue() {
	st := s.gp.st
	if st == nil || st.Operation == "" {
		return
	}
	if len(st.Conflicted) > 0 {
		s.gitNote(s.tr.T("git_continue_conflicts"), true)
		return
	}
	op := st.Operation
	s.gitJob(op, s.tr.T("git_ok_continue"), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		return noValue(c.Continue(ctx, op))
	}, nil)
}

func (s *state) gitNewBranch() {
	s.showGitTab(gitTabBranches)
	s.ask(s.tr.T("git_new_branch_prompt"), "", nil, func(name string) {
		name = strings.TrimSpace(name)
		if err := gitrepo.ValidRef(name); err != nil {
			s.gitNote(s.gitErrText(err), true)
			return
		}
		s.gitJob("switch", s.tr.TF("git_ok_switch", map[string]any{"Name": name}), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
			return noValue(c.CreateBranch(ctx, name))
		}, nil)
	})
}

func (s *state) gitSwitch(b gitrepo.Branch) {
	if b.Current {
		return
	}
	s.gitJob("switch", s.tr.TF("git_ok_switch", map[string]any{"Name": b.Name}), false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		return noValue(c.SwitchBranch(ctx, b.Name, b.Remote))
	}, nil)
}

func (s *state) gitDeleteBranch(b gitrepo.Branch) {
	if b.Remote || b.Current {
		s.gitNote(s.tr.T("git_delete_what"), true)
		return
	}
	s.showModal(s.tr.T("git_delete_title"), s.tr.TF("git_delete_message", map[string]any{"Name": b.Name}),
		modalBtn{label: s.tr.T("git_delete_yes"), danger: true, act: func() { s.gitDeleteRun(b, false) }},
		modalBtn{label: s.tr.T("btn_cancel"), def: true, cancel: true})
}

func (s *state) gitDeleteRun(b gitrepo.Branch, force bool) {
	gp := &s.gp
	c := gp.client
	if c == nil {
		return
	}
	gen := gp.gen
	s.gitWorker().Submit(&gitrepo.Job{Name: "branch", Run: func(ctx context.Context) (any, error) {
		return nil, c.DeleteBranch(ctx, b.Name, force)
	}, Done: func(_ any, err error) {
		if gen == gp.gen {
			gp.dirty = true
		}
		var ge *gitrepo.Error
		if err != nil && !force && errors.As(err, &ge) && strings.Contains(ge.Msg, "not fully merged") {
			s.showModal(s.tr.T("git_delete_title"), s.tr.TF("git_delete_force_message", map[string]any{"Name": b.Name}),
				modalBtn{label: s.tr.T("git_delete_force_yes"), danger: true, act: func() { s.gitDeleteRun(b, true) }},
				modalBtn{label: s.tr.T("btn_cancel"), def: true, cancel: true})
			return
		}
		if err != nil {
			s.gitNote(s.gitErrText(err), true)
			return
		}
		s.gitNote(s.tr.TF("git_ok_delete", map[string]any{"Name": b.Name}), false)
	}})
}

func (s *state) gitShowCommit(cm gitrepo.Commit) {
	title := s.tr.TF("git_commit_title", map[string]any{"Hash": cm.Short()})
	s.gitJob("show", "", false, func(ctx context.Context, c *gitrepo.Client) (any, error) {
		t, trunc, err := c.Show(ctx, cm.Hash)
		return gitTrunc(t, trunc), err
	}, func(v any) {
		if t, ok := v.(string); ok {
			s.gitOpenText(title, t)
		}
	})
}

func (s *state) gitMoreCommits() {
	gp := &s.gp
	skip, ref, kind := len(gp.commits), gp.histRef, gp.histKind
	gen := gp.gen
	c := gp.client
	if c == nil {
		return
	}
	s.gitWorker().Submit(&gitrepo.Job{Name: "log", Run: func(ctx context.Context) (any, error) {
		return c.LogRef(ctx, kind, ref, skip, gitrepo.PageSize)
	}, Done: func(v any, err error) {
		if gen != gp.gen || ref != gp.histRef || kind != gp.histKind || err != nil {
			if err != nil {
				s.gitNote(s.gitErrText(err), true)
			}
			return
		}
		page, _ := v.([]gitrepo.Commit)
		gp.commits = append(gp.commits, page...)
		gp.moreCommits = len(page) == gitrepo.PageSize && len(gp.commits) < gitrepo.MaxCommits
	}})
}

// ---- init and clone ----

// gitInit makes a repository of the project folder and writes a default
// .gitignore when there is none.
func (s *state) gitInit() {
	root := s.trustTarget()
	if root == "" {
		s.gitNote(s.tr.T("status_trust_no_folder"), true)
		return
	}
	gen := s.gp.gen
	s.gitWorker().Submit(&gitrepo.Job{Name: "init", Run: func(ctx context.Context) (any, error) {
		prog := s.gitProgram()
		if err := gitrepo.Init(ctx, prog, root); err != nil {
			return nil, err
		}
		p := filepath.Join(root, ".gitignore")
		if f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644); err == nil {
			_, _ = f.WriteString(templates.GitIgnore)
			_ = f.Close()
		}
		return nil, nil
	}, Done: func(_ any, err error) {
		if gen == s.gp.gen {
			s.gp.dirty = true
		}
		if err != nil {
			s.gitNote(s.gitErrText(err), true)
			return
		}
		s.gitNote(s.tr.T("git_ok_init"), false)
		s.expReload(root)
	}})
}

// gitClone asks for an address and a folder, copies the repository and
// opens it as the project.
func (s *state) gitClone() {
	s.ask(s.tr.T("git_clone_prompt"), "", nil, func(url string) {
		url = strings.TrimSpace(url)
		if err := gitrepo.ValidURL(url); err != nil {
			s.gitNote(s.gitErrText(err), true)
			return
		}
		name := gitrepo.RepoNameFromURL(url)
		if err := templates.ValidateName(name); err != nil {
			s.gitNote(s.tr.TF("git_clone_name", map[string]any{"Name": name}), true)
			return
		}
		s.ask1(s.dlg.chooseFolder, func(parent string) { s.gitCloneInto(url, parent, name) })
	})
}

func (s *state) gitCloneInto(url, parent, name string) {
	s.gitNote(s.tr.TF("git_cloning", map[string]any{"Url": url}), false)
	s.gitWorker().Submit(&gitrepo.Job{Name: "clone", Network: true, Timeout: gitrepo.CloneTimeout, Run: func(ctx context.Context) (any, error) {
		prog := s.gitProgram()
		dest, err := gitrepo.Clone(ctx, prog, url, parent, name)
		return dest, err
	}, Done: func(v any, err error) {
		if err != nil {
			s.gitNote(s.gitErrText(err), true)
			return
		}
		dest, _ := v.(string)
		s.gitNote(s.tr.TF("git_ok_clone", map[string]any{"Dir": dest}), false)
		s.openFolderPath(dest)
	}})
}

// gitBusy returns the name of the job that runs, "" for none.
func (s *state) gitBusy() (string, bool) {
	if s.gp.w == nil {
		return "", false
	}
	j, _ := s.gp.w.Busy()
	if j == nil || j.Key == "status" || j.Key == "commitdetail" {
		return "", false
	}
	return j.Name, j.Network
}

// gitToggleAmend turns "amend the last commit" on or off for the next commit.
func (s *state) gitToggleAmend() {
	s.gp.amend = !s.gp.amend
}

// gitToggleAmendCommand is the command: it shows the Changes tab and puts the
// keyboard on the Amend toggle, which it flips.
func (s *state) gitToggleAmendCommand() {
	s.showGitTab(gitTabChanges)
	s.gitToggleAmend()
	if s.gp.amend {
		s.status = s.tr.T("git_amend_on")
	} else {
		s.status = s.tr.T("git_amend_off")
	}
}
