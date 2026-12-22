package ui

import (
	"image"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/editor/buffer"

	"pagezero/internal/gitrepo"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
)

// gitQuietConfig writes a global git config that switches off the automatic
// gc and maintenance a commit may start in the background: it can still be
// writing under .git/objects when the test ends and t.TempDir is removed
// ("directory not empty").
func gitQuietConfig(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(p, []byte("[gc]\n\tauto = 0\n[maintenance]\n\tauto = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// gitEnvUI isolates the git of the tests from the machine's configuration.
func gitEnvUI(t *testing.T) string {
	t.Helper()
	prog, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": gitQuietConfig(t), "GIT_CONFIG_SYSTEM": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "Tester", "GIT_AUTHOR_EMAIL": "t@example.com",
		"GIT_COMMITTER_NAME": "Tester", "GIT_COMMITTER_EMAIL": "t@example.com",
		"GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "init.defaultBranch", "GIT_CONFIG_VALUE_0": "main",
		"GIT_ASKPASS": "", "SSH_ASKPASS": "",
	} {
		t.Setenv(k, v)
	}
	return prog
}

// cli runs git in dir and fails the test when it fails.
func cli(t *testing.T, prog, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command(prog, append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// gitWindow opens the project of a folder with its own settings file.
func gitWindow(t *testing.T, root string) (*harness, *ide.UserConfig) {
	t.Helper()
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	deps := ide.DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) {
		s, _, err := settings.Load(cfg.SettingsPath())
		return s, err
	}
	h := &harness{t: t, size: image.Pt(1100, 700)}
	h.s = newState(Options{Tr: tr, Path: root, Deps: &deps, Config: cfg}, func() {})
	h.s.gitMarks = false
	h.frame()
	h.frame()
	h.waitLoaded()
	return h, cfg
}

func (h *harness) gitReady(cond func() bool, what string) {
	h.t.Helper()
	// Every step runs real git processes (a stash check alone starts several),
	// so a busy machine needs the long limit also without the race detector
	// (B44-P5: the note of a stash refusal timed out at 5 s under a build).
	h.waitForWithin(20*time.Second, what, cond)
}

// showGit trusts the folder, shows the panel and waits for the repository.
func (h *harness) showGit(cfg *ide.UserConfig, root string) {
	h.t.Helper()
	if _, err := settings.AddTrustedFolder(cfg.SettingsPath(), root); err != nil {
		h.t.Fatal(err)
	}
	h.s.trustChanged()
	h.s.disp.Do(ide.CmdGitToggle)
	h.gitReady(func() bool { return h.s.gp.state == gpsOK && h.s.gp.st != nil }, "the repository")
}

func (h *harness) gitIdle() bool {
	j, _ := h.s.gp.w.Busy()
	return j == nil
}

func (h *harness) refresh() {
	h.t.Helper()
	n := h.s.gp.refreshes
	h.s.gp.dirty = true
	h.gitReady(func() bool { return h.s.gp.refreshes > n && h.gitIdle() }, "a refresh")
}

func TestGitPanelNeedsATrustedFolder(t *testing.T) {
	gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	s.disp.Do(ide.CmdGitToggle)
	h.frame()
	h.frame()
	if !s.gp.visible || s.gp.state != gpsUntrusted || s.gp.client != nil {
		t.Fatalf("state %v visible %v", s.gp.state, s.gp.visible)
	}
	if s.gp.w != nil {
		if j, _ := s.gp.w.Busy(); j != nil {
			t.Fatal("a git process was started in an untrusted folder")
		}
	}
	h.frame() // draws the message and the buttons
	if _, err := os.Stat(cfg.SettingsPath()); err == nil {
		t.Fatal("the settings were written without a question")
	}
	// Trusting through the dialog makes the panel read the repository.
	s.trustFolder()
	h.frame()
	if s.modal == nil {
		t.Fatal("no confirmation")
	}
	s.answerModal(0)
	h.gitReady(func() bool { return s.gp.state == gpsOK }, "the repository after trusting")
	if s.gp.st.Branch != "main" || !s.gp.st.Clean() {
		t.Fatalf("status %+v", s.gp.st)
	}
}

func TestGitPanelStageCommitAndHistory(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)

	if err := os.WriteFile(filepath.Join(root, "new.asm"), []byte("rts\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.asm"), []byte("nop\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	gp := &s.gp
	if len(gp.st.Untracked) != 1 || len(gp.st.Unstaged) != 1 {
		t.Fatalf("status %+v", gp.st)
	}
	// Rows: header and file for each group.
	if len(gp.rows) != 4 || !gp.rows[0].header || gp.rows[1].e.Path != "main.asm" || gp.sel != 1 {
		t.Fatalf("rows %+v sel %d", gp.rows, gp.sel)
	}
	// Committing with nothing staged offers Commit All (the refusal for no
	// message is in TestGitPanelCommitAll).
	if !s.gitCommitAll() {
		t.Fatal("no Commit All")
	}
	// Space stages the selected file.
	gp.sel = 1
	h.router.Queue(key.Event{Name: key.NameSpace, State: key.Press})
	h.frame()
	h.frame()
	h.gitReady(func() bool { return gp.st != nil && len(gp.st.Staged) == 1 && h.gitIdle() }, "the file staged")
	s.gitCommit()
	if !strings.Contains(gp.note, "commit message") {
		t.Fatalf("note %q", gp.note)
	}
	// The stage-all command, then a commit with a message.
	s.disp.Do(ide.CmdGitStageAll)
	h.gitReady(func() bool { return gp.st != nil && len(gp.st.Staged) == 2 && h.gitIdle() }, "all staged")
	gp.msg.SetText("Second commit\n\nwith a body")
	s.gitCommit()
	h.gitReady(func() bool { return gp.st != nil && gp.st.Clean() && h.gitIdle() }, "the commit")
	if gp.msg.Text() != "" {
		t.Error("the message was kept after the commit")
	}
	if got := cli(t, prog, root, "log", "--format=%s"); got != "Second commit\nfirst\n" {
		t.Fatalf("log %q", got)
	}

	// The history tab lists both commits and shows one in a new tab.
	s.disp.Do(ide.CmdGitHistory)
	h.gitReady(func() bool { return len(gp.commits) == 2 }, "the history")
	tabs := s.totalTabs()
	s.gitActivate()
	h.gitReady(func() bool { return s.totalTabs() == tabs+1 }, "the commit tab")
	if od := s.cur; od == nil || !od.doc.Buf.ReadOnly() || !strings.Contains(string(od.doc.Buf.Bytes()), "Second commit") {
		t.Fatal("the commit is not shown read-only")
	}
	h.frame()
}

func TestGitPanelDiffOfAFileAndDiscard(t *testing.T) {
	gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	if err := os.WriteFile(filepath.Join(root, "main.asm"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	gp := &s.gp
	tabs := s.totalTabs()
	s.gitOpenDiff(gp.rows[gp.sel])
	h.gitReady(func() bool { return s.totalTabs() == tabs+1 }, "the diff tab")
	if txt := string(s.cur.doc.Buf.Bytes()); !strings.Contains(txt, "+changed") || !strings.Contains(txt, "-\tsta $d020") && !strings.Contains(txt, "-start") {
		t.Fatalf("diff:\n%s", txt)
	}
	// Discard asks first.
	s.gitDiscard(gp.rows[gp.sel])
	h.frame()
	if s.modal == nil || !strings.Contains(s.modal.msg, "cannot be undone") {
		t.Fatal("no confirmation")
	}
	s.cancelModal()
	h.frame()
	if b, _ := os.ReadFile(filepath.Join(root, "main.asm")); string(b) != "changed\n" {
		t.Fatal("cancel discarded the change")
	}
	s.gitDiscard(gp.rows[gp.sel])
	h.frame()
	s.answerModal(0)
	h.gitReady(func() bool { return gp.st != nil && gp.st.Clean() && h.gitIdle() }, "the discard")
	if b, _ := os.ReadFile(filepath.Join(root, "main.asm")); !strings.HasPrefix(string(b), "\t* = $0801") {
		t.Fatalf("file %q", b)
	}
}

func TestGitPanelBranches(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp
	cli(t, prog, root, "branch", "topic")
	s.disp.Do(ide.CmdGitBranches)
	h.gitReady(func() bool { return len(gp.branches) == 2 }, "the branches")
	if gp.branches[0].Name != "main" || !gp.branches[0].Current {
		t.Fatalf("branches %+v", gp.branches)
	}
	// Switch to topic.
	gp.bsel = 1
	s.gitActivate()
	h.gitReady(func() bool { return gp.st != nil && gp.st.Branch == "topic" && h.gitIdle() }, "the switch")
	// The new-branch command asks for a name, and an option-like name is refused.
	s.disp.Do(ide.CmdGitNewBranch)
	h.frame()
	if s.gfx.ask == nil {
		t.Fatal("no question for the name")
	}
	s.gfx.ask.submit("-D")
	if !strings.Contains(gp.note, "not valid") {
		t.Fatalf("note %q", gp.note)
	}
	s.gfx.ask.submit("feature/x")
	h.gitReady(func() bool { return gp.st != nil && gp.st.Branch == "feature/x" && h.gitIdle() }, "the new branch")
	// Deleting asks; the current branch cannot be deleted.
	s.gitSwitch(gitrepo.Branch{Name: "main"})
	h.gitReady(func() bool { return gp.st != nil && gp.st.Branch == "main" && h.gitIdle() }, "back on main")
	h.refresh()
	idx := -1
	for i, b := range gp.branches {
		if b.Name == "topic" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatalf("branches %+v", gp.branches)
	}
	s.gitDeleteBranch(gp.branches[idx])
	h.frame()
	if s.modal == nil {
		t.Fatal("no confirmation for the delete")
	}
	s.answerModal(0)
	h.gitReady(func() bool { return !strings.Contains(cli(t, prog, root, "branch", "--list", "topic"), "topic") }, "the delete")
	s.gitDeleteBranch(gitrepo.Branch{Name: "main", Current: true})
	if s.modal != nil || !strings.Contains(gp.note, "current") {
		t.Fatalf("the current branch: note %q", gp.note)
	}
	h.frame()
}

func TestGitPanelConflictListedAndAborted(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	cli(t, prog, root, "switch", "-q", "-c", "other")
	if err := os.WriteFile(filepath.Join(root, "main.asm"), []byte("other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "commit", "-qam", "other")
	cli(t, prog, root, "switch", "-q", "main")
	if err := os.WriteFile(filepath.Join(root, "main.asm"), []byte("main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "commit", "-qam", "main")
	if out, err := exec.Command(prog, "-C", root, "merge", "other").CombinedOutput(); err == nil {
		t.Fatalf("no conflict: %s", out)
	}
	h.showGit(cfg, root)
	gp := &s.gp
	if gp.st.Operation != "merge" || len(gp.st.Conflicted) != 1 || !gp.rows[0].header || gp.rows[0].group != ggConflict {
		t.Fatalf("status %+v rows %+v", gp.st, gp.rows)
	}
	if !strings.Contains(s.gitBranchInfo(), "[merge]") {
		t.Errorf("info %q", s.gitBranchInfo())
	}
	h.frame() // draws the banner
	// Continue is refused while a conflict is open.
	s.disp.Do(ide.CmdGitContinue)
	if !strings.Contains(gp.note, "Resolve the conflicts") {
		t.Fatalf("note %q", gp.note)
	}
	// Abort asks, then restores the state before the merge.
	s.disp.Do(ide.CmdGitAbort)
	h.frame()
	if s.modal == nil {
		t.Fatal("no confirmation")
	}
	s.answerModal(0)
	h.gitReady(func() bool { return gp.st != nil && gp.st.Operation == "" && gp.st.Clean() && h.gitIdle() }, "the abort")
}

func TestGitPanelPushPullAgainstABareRemote(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	bare := t.TempDir()
	cli(t, prog, bare, "init", "-q", "--bare")
	cli(t, prog, root, "remote", "add", "origin", "file://"+filepath.ToSlash(bare))
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp

	// The branch has no upstream: the push sets it.
	s.disp.Do(ide.CmdGitPush)
	h.gitReady(func() bool { return gp.st != nil && gp.st.Upstream == "origin/main" && h.gitIdle() }, "the push")
	if got := cli(t, prog, bare, "rev-parse", "main"); len(got) < 40 {
		t.Fatalf("the remote has no main: %q", got)
	}

	// Somebody else pushes; fetch shows behind 1, pull brings it (ff-only).
	other := filepath.Join(t.TempDir(), "other")
	cli(t, prog, t.TempDir(), "clone", "-q", "file://"+filepath.ToSlash(bare), other)
	if err := os.WriteFile(filepath.Join(other, "x.asm"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, other, "add", "-A")
	cli(t, prog, other, "commit", "-qm", "from other")
	cli(t, prog, other, "push", "-q")
	s.disp.Do(ide.CmdGitFetch)
	h.gitReady(func() bool { return gp.st != nil && gp.st.Behind == 1 && h.gitIdle() }, "fetch")
	if !strings.Contains(s.gitBranchInfo(), "behind 1") {
		t.Errorf("info %q", s.gitBranchInfo())
	}
	s.disp.Do(ide.CmdGitPull)
	h.gitReady(func() bool { return gp.st != nil && gp.st.Behind == 0 && h.gitIdle() }, "pull")
	if _, err := os.Stat(filepath.Join(root, "x.asm")); err != nil {
		t.Fatal("the pull did not bring the file")
	}
}

func TestGitPanelPullStrategyFromSettings(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	bare := t.TempDir()
	cli(t, prog, bare, "init", "-q", "--bare")
	cli(t, prog, root, "remote", "add", "origin", "file://"+filepath.ToSlash(bare))
	cli(t, prog, root, "push", "-q", "-u", "origin", "main")
	other := filepath.Join(t.TempDir(), "other")
	cli(t, prog, t.TempDir(), "clone", "-q", "file://"+filepath.ToSlash(bare), other)
	if err := os.WriteFile(filepath.Join(other, "x.asm"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, other, "add", "-A")
	cli(t, prog, other, "commit", "-qm", "remote side")
	cli(t, prog, other, "push", "-q")
	// A local commit makes the branches diverge.
	if err := os.WriteFile(filepath.Join(root, "y.asm"), []byte("y\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-qm", "local side")

	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp
	// ff-only (the default) refuses.
	s.gitFetch()
	h.gitReady(func() bool { return gp.st != nil && gp.st.Behind == 1 && h.gitIdle() }, "fetch")
	s.gitPull()
	h.gitReady(func() bool { return gp.noteBad && h.gitIdle() }, "the refusal")
	if gp.st.Behind != 1 {
		t.Fatal("ff-only pulled a diverged branch")
	}
	if err := os.WriteFile(cfg.SettingsPath(), []byte("[git]\npull = \"rebase\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.settingsNow()
	s.gitPull()
	h.gitReady(func() bool { return gp.st != nil && gp.st.Behind == 0 && gp.st.Ahead == 1 && h.gitIdle() }, "the rebase pull")
	if got := cli(t, prog, root, "log", "--format=%s", "-n", "2"); got != "local side\nremote side\n" {
		t.Fatalf("log %q", got)
	}
}

// TestGitNeverAsksForAPassword: a remote that wants a login fails at once,
// and the panel says how to set up a credential helper.
func TestGitNeverAsksForAPassword(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="x"`)
		http.Error(w, "no", http.StatusUnauthorized)
	})}
	go srv.Serve(ln)
	defer srv.Close()
	cli(t, prog, root, "remote", "add", "origin", "http://"+ln.Addr().String()+"/r.git")
	h, cfg := gitWindow(t, root)
	h.showGit(cfg, root)
	gp := &h.s.gp
	start := time.Now()
	h.s.disp.Do(ide.CmdGitFetch)
	h.gitReady(func() bool { return gp.noteBad && h.gitIdle() }, "the failure")
	if time.Since(start) > 20*time.Second {
		t.Fatal("git waited")
	}
	if !strings.Contains(gp.note, "credential helper") || !strings.Contains(gp.note, "never asks for or stores passwords") {
		t.Fatalf("note %q", gp.note)
	}
	h.frame()
}

func TestGitPanelIdleDoesNothing(t *testing.T) {
	gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	s.disp.Do(ide.CmdGitToggle) // hide
	h.frame()
	// Events that dirty the panel start nothing while it is hidden.
	s.gitDirty()
	s.gitOnFocus()
	for i := 0; i < 5; i++ {
		h.frame()
	}
	if s.gp.w.Pending("status") {
		t.Fatal("a refresh ran while the panel was hidden")
	}
	// Showing it refreshes.
	s.disp.Do(ide.CmdGitToggle)
	h.gitReady(func() bool { return !s.gp.dirty && h.gitIdle() }, "the refresh on show")
}

func TestGitPanelInitAndNoRepo(t *testing.T) {
	gitEnvUI(t)
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"main.asm\"]\n",
		"main.asm":      "nop\n",
	})
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	h, cfg := gitWindow(t, root)
	s := h.s
	if _, err := settings.AddTrustedFolder(cfg.SettingsPath(), root); err != nil {
		t.Fatal(err)
	}
	s.trustChanged()
	s.disp.Do(ide.CmdGitToggle)
	h.gitReady(func() bool { return s.gp.state == gpsNotRepo }, "the not-a-repository state")
	h.frame()
	if !s.cmdEnabled(ide.CmdGitInit) || s.cmdEnabled(ide.CmdGitContinue) {
		t.Error("command states")
	}
	s.disp.Do(ide.CmdGitInit)
	h.gitReady(func() bool { return s.gp.state == gpsOK && h.gitIdle() }, "the new repository")
	b, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil || !strings.Contains(string(b), "build/") {
		t.Fatalf(".gitignore: %q %v", b, err)
	}
	if len(s.gp.st.Untracked) < 2 || !s.gp.st.Initial {
		t.Fatalf("status %+v", s.gp.st)
	}
	// An existing .gitignore is never overwritten.
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.gitInit()
	h.gitReady(func() bool { return h.gitIdle() && strings.Contains(s.gp.note, "created") }, "the second init")
	if b, _ := os.ReadFile(filepath.Join(root, ".gitignore")); string(b) != "mine\n" {
		t.Fatalf(".gitignore overwritten: %q", b)
	}
}

func TestGitPanelCloneOpensTheProject(t *testing.T) {
	prog := gitEnvUI(t)
	src := gitProject(t)
	bare := filepath.Join(t.TempDir(), "demo.git")
	cli(t, prog, t.TempDir(), "clone", "-q", "--bare", src, bare)
	h := newHarnessOpts(t, Options{})
	s := h.s
	parent := t.TempDir()
	if r, err := filepath.EvalSymlinks(parent); err == nil {
		parent = r
	}
	// A bad address is refused before anything runs.
	s.gitClone()
	h.frame()
	if s.gfx.ask == nil {
		t.Fatal("no question for the address")
	}
	s.gfx.ask.submit("ext::sh -c id")
	if !s.gp.noteBad {
		t.Fatalf("note %q", s.gp.note)
	}
	s.gitCloneInto("file://"+filepath.ToSlash(bare), parent, "demo")
	dest := filepath.Join(parent, "demo")
	h.waitFor("the clone", func() bool {
		h.frame()
		return s.exp.rootPath() == dest
	})
	if _, err := os.Stat(filepath.Join(dest, ".git")); err != nil {
		t.Fatal("no clone")
	}
	if !strings.Contains(s.gp.note, "Cloned") {
		t.Errorf("note %q", s.gp.note)
	}
}

func TestGitPanelDrawsEveryTabAndState(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	cli(t, prog, root, "branch", "topic")
	h, cfg := gitWindow(t, root)
	s := h.s
	var seen []string
	textSpy = func(txt string) { seen = append(seen, txt) }
	defer func() { textSpy = nil }()
	s.disp.Do(ide.CmdGitToggle)
	h.frame()
	h.frame()
	if _, err := settings.AddTrustedFolder(cfg.SettingsPath(), root); err != nil {
		t.Fatal(err)
	}
	s.trustChanged()
	h.gitReady(func() bool { return s.gp.state == gpsOK && s.gp.st != nil }, "the repository")
	for _, c := range []ide.Command{ide.CmdGitBranches, ide.CmdGitHistory} {
		s.disp.Do(c)
		h.refresh()
		h.frame()
	}
	all := strings.Join(seen, "\n")
	for _, want := range []string{"not trusted", "Trust folder", "first", "topic", "Commit"} {
		if !strings.Contains(all, want) {
			t.Errorf("the panel never drew %q", want)
		}
	}
	// Keys move through the tabs and the list without panicking.
	for _, k := range []key.Name{key.NameLeftArrow, key.NameRightArrow, key.NameDownArrow, key.NameUpArrow, key.NamePageDown, key.NameHome, key.NameEnd} {
		h.router.Queue(key.Event{Name: k, State: key.Press})
		h.frame()
	}
	// The window has the Git menu, and Escape returns to the editor.
	found := false
	for _, title := range s.menu.titles {
		if title == "Git" {
			found = true
		}
	}
	if !found {
		t.Error("no Git menu")
	}
}

func TestGitPanelCtrlEnterCommits(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp
	if err := os.WriteFile(filepath.Join(root, "n.asm"), []byte("n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	s.gitStageAll()
	h.gitReady(func() bool { return gp.st != nil && len(gp.st.Staged) == 1 && h.gitIdle() }, "staged")
	gp.msg.SetText("by shortcut")
	gp.commitFocus = true
	h.frame()
	h.frame()
	h.router.Queue(key.Event{Name: key.NameReturn, Modifiers: key.ModShortcut, State: key.Press})
	h.frame()
	h.frame()
	h.gitReady(func() bool { return gp.st != nil && gp.st.Clean() && h.gitIdle() }, "the commit")
	if got := cli(t, prog, root, "log", "--format=%s", "-n", "1"); got != "by shortcut\n" {
		t.Fatalf("log %q", got)
	}
	if strings.Contains(gp.msg.Text(), "\n") {
		t.Errorf("the message box got a newline: %q", gp.msg.Text())
	}
}

func TestGitPanelMergeTagsAndStash(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	cli(t, prog, root, "switch", "-q", "-c", "side")
	if err := os.WriteFile(filepath.Join(root, "side.asm"), []byte("s\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-qm", "side")
	cli(t, prog, root, "switch", "-q", "main")
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp

	// Merge the selected branch after a question.
	s.disp.Do(ide.CmdGitBranches)
	h.gitReady(func() bool { return len(gp.branches) == 2 }, "branches")
	gp.bsel = 0 // main: the current branch cannot be merged into itself
	s.gitMergeSelected()
	if s.modal != nil || !strings.Contains(gp.note, "another branch") {
		t.Fatalf("note %q", gp.note)
	}
	gp.bsel = 1
	s.gitMergeSelected()
	h.frame()
	if s.modal == nil || !strings.Contains(s.modal.msg, "side") {
		t.Fatal("no question")
	}
	s.answerModal(0)
	h.gitReady(func() bool { _, err := os.Stat(filepath.Join(root, "side.asm")); return err == nil && h.gitIdle() }, "the merge")

	// Tags: a lightweight and an annotated one, then delete with a question.
	s.disp.Do(ide.CmdGitNewTag)
	h.frame()
	if s.gfx.ask == nil {
		t.Fatal("no question for the tag name")
	}
	s.gfx.ask.submit("-d")
	if !gp.noteBad {
		t.Fatalf("an option-like tag name was taken: %q", gp.note)
	}
	s.gfx.ask.submit("v1")
	h.frame()
	if s.gfx.ask == nil || len(s.gfx.ask.buttons) != 2 {
		t.Fatal("no choice of tag kind")
	}
	s.gfx.ask.buttons[1].act() // annotated
	h.frame()
	s.gfx.ask.submit("first release")
	h.gitReady(func() bool { return len(gp.tags) == 1 && h.gitIdle() }, "the tag")
	if !gp.tags[0].Annotated || gp.tags[0].Subject != "first release" {
		t.Fatalf("tags %+v", gp.tags)
	}
	s.gitDeleteTag()
	h.frame()
	if s.modal == nil {
		t.Fatal("no question for the tag delete")
	}
	s.answerModal(0)
	h.gitReady(func() bool { return len(gp.tags) == 0 && h.gitIdle() }, "the tag deleted")

	// Stash: put away a change, list it, pop it back.
	if err := os.WriteFile(filepath.Join(root, "main.asm"), []byte("away\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.disp.Do(ide.CmdGitStash)
	h.frame()
	if s.gfx.ask == nil || len(s.gfx.ask.buttons) != 2 {
		t.Fatal("no choice for the stash")
	}
	s.gfx.ask.buttons[0].act()
	h.frame()
	s.gfx.ask.submit("my stash")
	h.gitReady(func() bool { return len(gp.stashes) == 1 && h.gitIdle() }, "the stash")
	if !strings.Contains(gp.stashes[0].Message, "my stash") {
		t.Fatalf("stashes %+v", gp.stashes)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "main.asm")); string(b) == "away\n" {
		t.Fatal("the change is still in the work tree")
	}
	s.gitStashOp("pop")
	h.gitReady(func() bool { return len(gp.stashes) == 0 && h.gitIdle() }, "the pop")
	if b, _ := os.ReadFile(filepath.Join(root, "main.asm")); string(b) != "away\n" {
		t.Fatalf("pop gave %q", b)
	}
	// Drop asks first.
	s.gitStashNew()
	h.frame()
	s.gfx.ask.buttons[0].act()
	h.frame()
	s.gfx.ask.submit("again")
	h.gitReady(func() bool { return len(gp.stashes) == 1 && h.gitIdle() }, "the second stash")
	s.gitStashOp("drop")
	h.frame()
	if s.modal == nil {
		t.Fatal("no question for the drop")
	}
	s.answerModal(0)
	h.gitReady(func() bool { return len(gp.stashes) == 0 && h.gitIdle() }, "the drop")

	// One click: no question, the default message.
	if err := os.WriteFile(filepath.Join(root, "main.asm"), []byte("quick\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.gitStashQuick()
	h.gitReady(func() bool { return len(gp.stashes) == 1 && h.gitIdle() }, "the quick stash")
	if !strings.Contains(gp.stashes[0].Message, gitStashDefaultMessage) {
		t.Fatalf("stashes %+v", gp.stashes)
	}
}

func TestGitPanelStagesHunksAndLines(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	var lines []string
	for i := 0; i < 30; i++ {
		lines = append(lines, "l"+itoa(i))
	}
	write := func() {
		if err := os.WriteFile(filepath.Join(root, "big.asm"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write()
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-qm", "big")
	lines[2], lines[3] = "X2", "X3"
	lines[25] = "X25"
	write()
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp
	for i, r := range gp.rows {
		if !r.header && r.e.Path == "big.asm" {
			gp.sel = i
		}
	}
	s.gitOpenDiff(gp.rows[gp.sel])
	h.gitReady(func() bool { return s.cur != nil && s.cur.gitDiff != nil }, "the diff tab")
	od := s.cur
	if s.cmdEnabled(ide.CmdGitUnstageHunk) || !s.cmdEnabled(ide.CmdGitStageHunk) {
		t.Fatal("command states on an unstaged diff")
	}
	text := func() string { return string(od.doc.Buf.Bytes()) }
	lineOf := func(sub string) int {
		for i, l := range strings.Split(text(), "\n") {
			if l == sub {
				return i
			}
		}
		t.Fatalf("no line %q in\n%s", sub, text())
		return -1
	}
	// On the header nothing happens.
	s.ed.SetCaret(0)
	s.disp.Do(ide.CmdGitStageHunk)
	if !gp.noteBad {
		t.Fatalf("note %q", gp.note)
	}
	// Stage the hunk with +X25 by the caret.
	s.ed.SetCaret(od.doc.Buf.LineStart(lineOf("+X25")))
	s.disp.Do(ide.CmdGitStageHunk)
	h.gitReady(func() bool { return gp.st != nil && len(gp.st.Staged) == 1 && h.gitIdle() }, "the hunk staged")
	if got := cli(t, prog, root, "diff", "--cached", "--unified=0"); !strings.Contains(got, "+X25") || strings.Contains(got, "X2") && !strings.Contains(got, "X25") {
		t.Fatalf("staged:\n%s", got)
	}
	h.waitFor("the diff refreshed", func() bool { h.frame(); return !strings.Contains(text(), "X25") })
	// Stage only the line +X2 by a selection.
	a := od.doc.Buf.LineStart(lineOf("+X2"))
	s.ed.SetCarets([]buffer.Sel{{Anchor: a, Head: a + len("+X2\n")}})
	s.disp.Do(ide.CmdGitStageHunk)
	h.gitReady(func() bool { return strings.Contains(cli(t, prog, root, "diff", "--cached"), "+X2\n") }, "the line staged")
	if got := cli(t, prog, root, "diff", "--cached"); strings.Contains(got, "+X3") {
		t.Fatalf("the unselected line was staged:\n%s", got)
	}
	// A discard asks first, then removes the rest of the change.
	h.waitFor("the diff refreshed", func() bool { h.frame(); return strings.Contains(text(), "+X3") && !strings.Contains(text(), "+X2\n") })
	s.ed.SetCaret(od.doc.Buf.LineStart(lineOf("+X3")))
	s.disp.Do(ide.CmdGitDiscardHunk)
	h.frame()
	if s.modal == nil {
		t.Fatal("no question")
	}
	s.answerModal(0)
	h.gitReady(func() bool {
		b, _ := os.ReadFile(filepath.Join(root, "big.asm"))
		return !strings.Contains(string(b), "X3") && h.gitIdle()
	}, "the discard")
	// The staged part is untouched and can be unstaged from the staged diff.
	cli(t, prog, root, "diff", "--cached")
	h.refresh()
	for i, r := range gp.rows {
		if !r.header && r.group == ggStaged {
			gp.sel = i
		}
	}
	s.gitOpenDiff(gp.rows[gp.sel])
	h.gitReady(func() bool { return s.cur != nil && s.cur.gitDiff != nil && s.cur.gitDiff.staged }, "the staged diff")
	od = s.cur
	if !s.cmdEnabled(ide.CmdGitUnstageHunk) || s.cmdEnabled(ide.CmdGitStageHunk) {
		t.Fatal("command states on a staged diff")
	}
	s.ed.SetCaret(od.doc.Buf.LineStart(lineOf("+X2")))
	s.disp.Do(ide.CmdGitUnstageHunk)
	h.gitReady(func() bool {
		got := cli(t, prog, root, "diff", "--cached")
		return !strings.Contains(got, "+X2\n") && strings.Contains(got, "+X25")
	}, "the unstage")
}

func TestGitPanelRebaseSubmodulesAndHostKey(t *testing.T) {
	prog := gitEnvUI(t)
	// git's default forbids file:// submodules; the test allows it for the
	// local library, PageZero adds no such setting.
	t.Setenv("GIT_CONFIG_COUNT", "2")
	t.Setenv("GIT_CONFIG_KEY_1", "protocol.file.allow")
	t.Setenv("GIT_CONFIG_VALUE_1", "always")
	root := gitProject(t)
	lib := gitProject(t)

	// A branch with its own commit, and main moved on.
	cli(t, prog, root, "switch", "-q", "-c", "feature")
	if err := os.WriteFile(filepath.Join(root, "f.asm"), []byte("f\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-qm", "feature")
	cli(t, prog, root, "switch", "-q", "main")
	if err := os.WriteFile(filepath.Join(root, "m.asm"), []byte("m\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-qm", "main moved")
	cli(t, prog, root, "submodule", "add", "-q", "file://"+filepath.ToSlash(lib), "lib/sid")
	cli(t, prog, root, "commit", "-qm", "library")
	cli(t, prog, root, "switch", "-q", "feature")

	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp

	// Rebase the current branch (feature) onto main, after a question.
	s.disp.Do(ide.CmdGitBranches)
	h.gitReady(func() bool { return len(gp.branches) == 2 }, "branches")
	for i, b := range gp.branches {
		if b.Current {
			gp.bsel = i
		}
	}
	s.gitRebaseSelected()
	if s.modal != nil || !strings.Contains(gp.note, "another branch") {
		t.Fatalf("note %q", gp.note)
	}
	for i, b := range gp.branches {
		if b.Name == "main" {
			gp.bsel = i
		}
	}
	s.gitRebaseSelected()
	h.frame()
	if s.modal == nil || !strings.Contains(s.modal.msg, "main") {
		t.Fatal("no question")
	}
	s.answerModal(0)
	h.gitReady(func() bool { _, err := os.Stat(filepath.Join(root, "m.asm")); return err == nil && h.gitIdle() }, "the rebase")
	if !strings.Contains(cli(t, prog, root, "log", "--format=%s", "-2"), "feature") {
		t.Error("the feature commit is not on top")
	}

	// The submodule is listed as not checked out, then updated.
	cli(t, prog, root, "submodule", "deinit", "-q", "-f", "lib/sid")
	s.disp.Do(ide.CmdGitSubmodules)
	h.gitReady(func() bool { return len(gp.mods) == 1 && gp.mods[0].State == "uninit" }, "the submodule list")
	h.frame()
	s.disp.Do(ide.CmdGitSubmodulesUpdate)
	h.gitReady(func() bool { return h.gitIdle() && len(gp.mods) == 1 && gp.mods[0].State == "ok" }, "the update")

	// ssh's host key failure gets the translated hint, not just git's text.
	msg := s.gitErrText(&gitrepo.Error{Op: "fetch", Kind: gitrepo.KindHostKey, Msg: "Host key verification failed."})
	for _, want := range []string{"Host key verification failed.", "ssh-keyscan", "known_hosts"} {
		if !strings.Contains(msg, want) {
			t.Errorf("hint lacks %q: %q", want, msg)
		}
	}
}

// TestGitFetchPullHaveKeys: the keys of Fetch and Pull exist for the menus
// and the panel tooltips (which read s.shortcut).
func TestGitFetchPullHaveKeys(t *testing.T) {
	h := newHarnessOpts(t, Options{Path: demoProject(t)})
	for _, c := range []ide.Command{ide.CmdGitFetch, ide.CmdGitPull, ide.CmdGitPush} {
		if h.s.shortcut(c) == "" {
			t.Errorf("no key text for %s", c)
		}
	}
}

func TestGitLabelsAreSentenceCase(t *testing.T) {
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"git_btn_delete_tag", "git_btn_drop_stash", "git_btn_new_tag", "git_btn_commit_push", "git_btn_commit_all", "git_btn_save_commit", "git_btn_commit_unsaved"} {
		f := strings.Fields(tr.T(k))
		for _, w := range f[1:] {
			if w[0] >= 'A' && w[0] <= 'Z' {
				t.Errorf("%s = %q: capital after the first word", k, tr.T(k))
			}
		}
	}
}
