package ui

import (
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
)

// trustHarness opens a project with its own settings file, so nothing of the
// user's is read or written.
func trustHarness(t *testing.T, project map[string]string) (*harness, string) {
	t.Helper()
	h, file := trustWindow(t, project)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	return h, file
}

func trustWindow(t *testing.T, project map[string]string) (*harness, string) {
	t.Helper()
	root := writeProject(t, project)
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
	h := &harness{t: t, size: image.Pt(1100, 640)}
	h.s = newState(Options{Tr: tr, Path: root, Deps: &deps, Config: cfg}, func() {})
	// The git worker reads the settings file on its own goroutine; these
	// tests count the reads, so it must not run.
	h.s.gitMarks = false
	h.frame()
	h.frame()
	h.waitLoaded()
	return h, cfg.SettingsPath()
}

// The compiler of the target is oscar64: where it is not installed the
// outcome says so, and the tests do not depend on it.
const trustCProject = "name = \"demo\"\n[[targets]]\nlanguage = \"c\"\ncompiler = \"oscar64\"\nsources = [\"main.c\"]\n"

func trustC(t *testing.T) (*harness, string) {
	t.Helper()
	return trustHarness(t, map[string]string{
		"pagezero.toml": trustCProject,
		"main.c":        "int main(void) {\n    return 0;\n}\n",
	})
}

func (h *harness) seq() uint64 { return h.s.prev.out.Seq }

// trustNow trusts the project folder through the command and its dialog.
func trustNow(t *testing.T, h *harness) {
	t.Helper()
	h.s.disp.Do(ide.CmdTrustFolder)
	h.frame()
	if h.s.modal == nil {
		t.Fatalf("no confirmation; status %q", h.s.status)
	}
	h.s.answerModal(0)
	h.frame()
}

func TestTrustDialogExplainsAndCancelChangesNothing(t *testing.T) {
	h, file := trustC(t)
	h.s.disp.Do(ide.CmdTrustFolder)
	h.frame()
	m := h.s.modal
	if m == nil {
		t.Fatal("no dialog")
	}
	root := h.s.ws.Project.Root
	if !strings.Contains(m.msg, root) || !strings.Contains(m.msg, "compilers") || !strings.Contains(m.msg, "by itself") {
		t.Errorf("the dialog does not explain: %q", m.msg)
	}
	h.s.cancelModal()
	h.frame()
	if h.s.trustedBy(root) != "" {
		t.Error("cancel trusted the folder")
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("cancel wrote the settings")
	}
}

func TestPreviewCompilesLiveOnlyInATrustedFolder(t *testing.T) {
	h, file := trustC(t)
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	h.frame()
	p := &h.s.prev
	if !p.waiting || p.have {
		t.Fatalf("untrusted: a compiler ran (waiting=%v have=%v)", p.waiting, p.have)
	}
	// Edits and a save compile nothing there.
	h.s.ed.SetCaret(h.s.doc.Buf.Len())
	h.typeText("\n")
	h.s.saveDoc(h.s.cur)
	h.frame()
	if p.have || !p.waiting {
		t.Fatal("an edit or a save started a compiler in an untrusted folder")
	}

	trustNow(t, h)
	root := h.s.ws.Project.Root
	data, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(data), "[trust]") {
		t.Fatalf("settings: %v %q", err, data)
	}
	if h.s.trustedBy(root) == "" || !h.s.docTrusted(h.s.cur) {
		t.Fatal("not trusted after the dialog")
	}
	// The panel on screen builds by itself now.
	h.waitFor("build after the trust", func() bool { return p.have })
	if p.waiting {
		t.Error("still waiting")
	}
	first := h.seq()

	// An edit builds again, after the debounce.
	h.typeText("\n")
	h.waitFor("build after an edit", func() bool { return h.seq() > first })
	second := h.seq()

	// So does a save.
	h.s.saveDoc(h.s.cur)
	h.waitFor("build after a save", func() bool { return h.seq() > second })

	// Untrusting puts the panel back to on demand.
	h.s.disp.Do(ide.CmdUntrustFolder)
	h.frame()
	h.frame()
	if h.s.trustedBy(root) != "" {
		t.Fatal("still trusted")
	}
	if !p.waiting || p.have {
		t.Fatalf("after untrust: waiting=%v have=%v", p.waiting, p.have)
	}
	before := h.seq()
	h.typeText("\n")
	h.s.saveDoc(h.s.cur)
	h.frame()
	if p.have || h.seq() != before {
		t.Error("compiled after the trust was taken back")
	}
}

func TestTrustChangeBuildsOnlyAPanelOnScreen(t *testing.T) {
	h, _ := trustC(t)
	p := &h.s.prev
	// Panel never shown: trusting builds nothing and creates no service.
	trustNow(t, h)
	h.frame()
	if p.svc != nil || p.have {
		t.Fatal("a hidden panel built after the trust changed")
	}
	// Shown: it builds at once (the folder is trusted).
	h.s.disp.Do(ide.CmdTogglePreview)
	h.waitFor("build when shown", func() bool { return p.have })
	n := h.seq()

	// Hidden: a change of trust builds nothing.
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	h.s.disp.Do(ide.CmdUntrustFolder)
	trustNow(t, h)
	h.frame()
	h.frame()
	if p.have || p.svc.Visible() {
		t.Fatal("a hidden panel built")
	}
	if got, ok := p.svc.Take(); ok {
		t.Fatalf("a hidden panel has an outcome: %+v", got)
	}
	// Shown again: it compiles.
	h.s.disp.Do(ide.CmdTogglePreview)
	h.waitFor("build when shown again", func() bool { return p.have })
	if h.seq() <= n {
		t.Error("no new build")
	}
	// A trust change on screen builds again.
	n = h.seq()
	h.s.disp.Do(ide.CmdUntrustFolder)
	h.frame()
	h.frame()
	trustNow(t, h)
	h.waitFor("build after the change", func() bool { return p.have && h.seq() > n })
}

func TestTrustCommandsAreGreyedByTheState(t *testing.T) {
	h, _ := trustC(t)
	if !h.s.cmdEnabled(ide.CmdTrustFolder) || h.s.cmdEnabled(ide.CmdUntrustFolder) {
		t.Error("untrusted folder: trust on, untrust off expected")
	}
	trustNow(t, h)
	if h.s.cmdEnabled(ide.CmdTrustFolder) || !h.s.cmdEnabled(ide.CmdUntrustFolder) {
		t.Error("trusted folder: trust off, untrust on expected")
	}
	h.s.disp.Do(ide.CmdTrustFolder)
	if h.s.modal != nil || !strings.Contains(h.s.status, h.s.ws.Project.Root) {
		t.Errorf("trusting twice: modal %v status %q", h.s.modal != nil, h.s.status)
	}
}

func TestAProjectCannotTrustItself(t *testing.T) {
	h, _ := trustWindow(t, map[string]string{
		"pagezero.toml": trustCProject + "[trust]\nfolders = [\".\"]\n",
		"main.c":        "int main(void) { return 0; }\n",
	})
	// The project file is refused as a whole: it has no such key. And the list
	// is the user's settings, which are empty.
	h.waitFor("project", func() bool { return h.s.wsLoaded })
	if h.s.ws.Err == nil {
		t.Error("a project with a trust table was accepted")
	}
	if h.s.trustedBy(h.s.ws.Root) != "" {
		t.Error("trusted without the user's say")
	}
}

// Without a readable list nothing is trusted: the panel compiles only when
// asked, as in an untrusted folder.
func TestWithoutAReadableListTheCompilerRunsOnlyWhenAsked(t *testing.T) {
	h, file := trustC(t)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	trustNow(t, h) // the list now has the folder
	if !h.s.docTrusted(h.s.cur) {
		t.Fatal("fixture: not trusted")
	}
	if err := os.WriteFile(file, []byte("[trust\nbroken"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.s.lsp.load = func() (settings.Settings, error) { set, _, err := settings.Load(file); return set, err }
	h.s.reloadTrust() // what showing the panel does
	if h.s.docTrusted(h.s.cur) {
		t.Fatal("trusted although the settings cannot be read")
	}
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	h.frame()
	p := &h.s.prev
	if !p.waiting || p.have {
		t.Fatalf("a compiler ran by itself: waiting=%v have=%v", p.waiting, p.have)
	}
	h.typeText("\n")
	h.s.saveDoc(h.s.cur)
	h.frame()
	if p.have {
		t.Fatal("an edit or a save started a compiler")
	}
	previewClick(h, previewBtnPos(t, h, btnRefresh))
	h.waitFor("build on demand", func() bool { return p.have })
}

func TestTrustWithoutAFolderOrConfig(t *testing.T) {
	h := newHarness(t, "", nil)
	h.s.disp.Do(ide.CmdTrustFolder)
	if h.s.modal != nil || h.s.status != h.s.tr.T("status_trust_no_folder") {
		t.Errorf("modal %v status %q", h.s.modal != nil, h.s.status)
	}
}

// A KickAssembler build in an untrusted folder does not start: the user is
// asked, and "Trust and Build" trusts the folder and builds.
func TestKickAssemblerBuildAsksToTrust(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script tools")
	}
	h, file := trustHarness(t, map[string]string{
		"pagezero.toml": "name = \"k\"\n[[targets]]\nassembler = \"kickass\"\nsources = [\"a.asm\"]\n",
		"a.asm":         "BasicUpstart2(start)\nstart: inc $d020\n  jmp start\n",
	})
	dir := t.TempDir()
	marker := filepath.Join(dir, "ran")
	java := filepath.Join(dir, "java")
	jar := filepath.Join(dir, "KickAss.jar")
	if err := os.WriteFile(java, []byte("#!/bin/sh\ntouch '"+marker+"'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jar, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := "[tools]\njava = '" + java + "'\nkickass_jar = '" + jar + "'\n"
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	ran := func() bool { _, err := os.Stat(marker); return err == nil }

	h.s.disp.Do(ide.CmdBuild)
	h.waitFor("the question", func() bool { return h.s.modal != nil })
	if ran() {
		t.Fatal("KickAssembler started in an untrusted folder")
	}
	if m := h.s.modal.msg; !strings.Contains(m, "KickAssembler") || !strings.Contains(m, "Java plugins") || !strings.Contains(m, h.s.ws.Project.Root) {
		t.Errorf("the dialog does not explain: %q", m)
	}
	// Cancel: nothing runs, nothing is trusted.
	h.s.cancelModal()
	h.frame()
	if ran() || h.s.trustedBy(h.s.ws.Project.Root) != "" {
		t.Fatal("cancel started the build or trusted the folder")
	}
	if h.s.status != h.s.tr.T("status_trust_kick_refused") {
		t.Errorf("status %q", h.s.status)
	}

	// Trust and build.
	h.s.disp.Do(ide.CmdBuild)
	h.waitFor("the question again", func() bool { return h.s.modal != nil })
	h.s.answerModal(0)
	h.waitFor("the build", ran)
	if h.s.trustedBy(h.s.ws.Project.Root) == "" {
		t.Error("the folder is not trusted")
	}
	if data, _ := os.ReadFile(file); !strings.Contains(string(data), "kickass_jar") || !strings.Contains(string(data), "[trust]") {
		t.Errorf("settings: %q", data)
	}
}

func TestSiblingFolderIsNotTrusted(t *testing.T) {
	h, _ := trustC(t)
	trustNow(t, h)
	root := h.s.ws.Project.Root
	sibling := root + "x"
	if err := os.MkdirAll(filepath.Join(sibling, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if h.s.trustedBy(sibling) != "" {
		t.Error("a sibling with a shared prefix is trusted")
	}
	if h.s.trustedBy(filepath.Join(root, "sub", "deeper")) == "" {
		t.Error("a subfolder is not trusted")
	}
}

func TestTrustBrokenSettingsAreReadOnce(t *testing.T) {
	h, file := trustC(t)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("[trust\nfolders = \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	loads := 0
	real := h.s.lsp.load
	h.s.lsp.load = func() (settings.Settings, error) {
		loads++
		return real()
	}
	h.s.reloadTrust()
	if h.s.trust.set.Trusts(h.s.ws.Project.Root) {
		t.Fatal("a broken file trusts a folder")
	}
	loads = 0
	for range 30 {
		h.frame()
		h.s.trustedBy(h.s.ws.Project.Root)
		h.s.docTrusted(h.s.cur)
	}
	if loads != 0 {
		t.Fatalf("%d settings reads in 30 frames with a broken file, want 0", loads)
	}
}

func TestTrustFollowsAnExternalEditOnFocus(t *testing.T) {
	h, file := trustC(t)
	root := h.s.ws.Project.Root
	if h.s.trustedBy(root) != "" {
		t.Fatal("trusted before any edit")
	}
	loads := 0
	real := h.s.lsp.load
	h.s.lsp.load = func() (settings.Settings, error) {
		loads++
		return real()
	}
	h.s.onFocus()
	if loads != 0 {
		t.Fatalf("focus without a change read the settings %d times", loads)
	}
	if _, err := settings.AddTrustedFolder(file, root); err != nil {
		t.Fatal(err)
	}
	// Same size and time cannot hide the edit: the stat differs at least in
	// size from the empty state (no file).
	if h.s.trustedBy(root) != "" {
		t.Fatal("cache changed before the focus")
	}
	h.s.onFocus()
	h.s.pumpBg(func() bool { return h.s.trustedBy(root) != "" })
	if loads != 1 { // the list is read from the snapshot, which was loaded off the UI thread
		t.Fatalf("focus after an edit read the settings %d times, want 1", loads)
	}
	if h.s.trustedBy(root) == "" {
		t.Fatal("the edited list is not in effect after the focus")
	}
	h.s.onFocus()
	if loads != 1 {
		t.Fatalf("second focus read again: %d", loads)
	}
}
