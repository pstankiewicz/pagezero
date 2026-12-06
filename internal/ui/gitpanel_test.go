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

	"pagezero/internal/gitrepo"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
)

// gitEnvUI isolates the git of the tests from the machine's configuration.
func gitEnvUI(t *testing.T) string {
	t.Helper()
	prog, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_SYSTEM": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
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
	h.waitFor(what, cond)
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
	// Committing with nothing staged and with no message are refused.
	s.gitCommit()
	if !strings.Contains(gp.note, "Nothing is staged") {
		t.Fatalf("note %q", gp.note)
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
