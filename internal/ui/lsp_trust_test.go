package ui

import (
	"image"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/lsp"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// lspTrustWindow opens a path with a fake clangd that counts its starts and
// settings of its own.
func lspTrustWindow(t *testing.T, root string) (*harness, *atomic.Int32, *ide.UserConfig) {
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
	starts := new(atomic.Int32)
	h := &harness{t: t, size: image.Pt(1100, 640)}
	h.s = newState(Options{Tr: tr, Path: root, Deps: &deps, Config: cfg}, func() {})
	h.s.lsp.mk = func(_ settings.Settings, ws ide.Workspace, wake func()) (*lsp.Manager, error) {
		return lsp.NewManager(lsp.Config{
			Root: ws.Root, Debounce: 10 * time.Millisecond, RequestTimeout: 3 * time.Second,
			Toolchain: ide.ClangdToolchain(settings.Default(), toolchain.Programs{}, ws),
			Wake:      wake,
			Launch: func() (lsp.Server, error) {
				starts.Add(1)
				return newFakeServer(), nil
			},
		}), nil
	}
	t.Cleanup(h.s.lspShutdown)
	h.frame()
	h.frame()
	h.waitLoaded()
	return h, starts, cfg
}

// The language server follows the trust of the project folder: it starts as
// the folder is (not) trusted and is started again when that changes.
func TestLSPFollowsTheTrustOfTheFolder(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nlanguage = \"c\"\ncompiler = \"cc65\"\nsources = [\"src/main.c\"]\n",
		"src/main.c":    "int BAD;\n",
	})
	h, starts, _ := lspTrustWindow(t, root)
	h.waitFor("clangd", func() bool { return h.s.lspStatusText() == "clangd" })
	if h.s.lsp.mgr.Trusted() || starts.Load() != 1 {
		t.Fatalf("untrusted start: trusted=%v starts=%d", h.s.lsp.mgr.Trusted(), starts.Load())
	}

	trustNow(t, h)
	h.waitFor("a second start", func() bool { return starts.Load() == 2 })
	if !h.s.lsp.mgr.Trusted() {
		t.Error("the manager is not told the folder is trusted")
	}
	h.waitFor("clangd again", func() bool { return h.s.lspStatusText() == "clangd" })

	h.s.disp.Do(ide.CmdUntrustFolder)
	h.waitFor("a third start", func() bool { return starts.Load() == 3 })
	if h.s.lsp.mgr.Trusted() {
		t.Error("the manager still thinks the folder is trusted")
	}
}

// With no project the folder the explorer shows is the trust target, so
// showing other files does not restart clangd.
func TestLSPNoProjectUsesTheExplorerFolder(t *testing.T) {
	root := writeProject(t, map[string]string{"a.c": "int BAD;\n", "sub/b.c": "int BAD;\n"})
	h, starts, _ := lspTrustWindow(t, root)
	h.waitFor("the folder", func() bool { return h.s.wsLoaded && h.s.exp.root != nil })
	if h.s.ws.Project != nil {
		t.Fatal("fixture: there is a project")
	}
	a, err := h.s.openFile(filepath.Join(root, "a.c"))
	if err != nil {
		t.Fatal(err)
	}
	h.s.show(a)
	h.waitFor("clangd", func() bool { return h.s.lspStatusText() == "clangd" })
	if got := h.s.trustTarget(); got != h.s.exp.root.path {
		t.Fatalf("target %q, want the explorer folder %q", got, h.s.exp.root.path)
	}
	trustNow(t, h)
	h.waitFor("a restart", func() bool { return starts.Load() == 2 })
	b, err := h.s.openFile(filepath.Join(root, "sub", "b.c"))
	if err != nil {
		t.Fatal(err)
	}
	for _, od := range []*openDoc{b, a, b} {
		h.s.show(od)
		h.frame()
		h.frame()
	}
	// Wait for the debounced restart (a late timer only makes this longer).
	for end := time.Now().Add(20 * time.Second); starts.Load() < 2 && time.Now().Before(end); {
		time.Sleep(20 * time.Millisecond)
		h.frame()
	}
	h.frame()
	if starts.Load() != 2 || !h.s.lsp.mgr.Trusted() {
		t.Errorf("starts %d, trusted %v", starts.Load(), h.s.lsp.mgr.Trusted())
	}
}

// With no project and no folder, the trust of the shown file's folder counts
// but restarts clangd only once it has stayed the same for a debounce time.
func TestLSPShownFileTrustIsDebounced(t *testing.T) {
	root := writeProject(t, map[string]string{"x/a.c": "int BAD;\n", "y/b.c": "int BAD;\n"})
	h, starts, cfg := lspTrustWindow(t, "")
	if _, err := settings.AddTrustedFolder(cfg.SettingsPath(), filepath.Join(root, "y")); err != nil {
		t.Fatal(err)
	}
	h.s.reloadTrust()
	h.s.wsLoaded = true
	h.s.exp.root = nil
	a, err := h.s.openFile(filepath.Join(root, "x", "a.c"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := h.s.openFile(filepath.Join(root, "y", "b.c"))
	if err != nil {
		t.Fatal(err)
	}
	h.s.show(a)
	h.waitFor("clangd", func() bool { return h.s.lspStatusText() == "clangd" })
	if _, from := h.s.trustTargetKind(); !from {
		t.Fatal("fixture: the target is not the shown file's folder")
	}
	if h.s.lsp.mgr.Trusted() || starts.Load() != 1 {
		t.Fatalf("start: trusted %v starts %d", h.s.lsp.mgr.Trusted(), starts.Load())
	}
	// Flipping between the files faster than the debounce restarts nothing.
	// The sleeps only space the flips; a slow machine makes them slower, never
	// faster than the debounce can fire, so a late timer cannot hide a restart
	// that happens (the check below also runs after the debounce passed).
	for range 4 {
		h.s.show(b)
		h.frame()
		time.Sleep(50 * time.Millisecond)
		h.s.show(a)
		h.frame()
		time.Sleep(50 * time.Millisecond)
	}
	if starts.Load() != 1 || h.s.lsp.mgr.Trusted() {
		t.Fatalf("a quick switch changed clangd: starts %d trusted %v", starts.Load(), h.s.lsp.mgr.Trusted())
	}
	// Staying on the trusted file does, once.
	h.s.show(b)
	h.waitFor("the restart", func() bool { h.frame(); return starts.Load() == 2 })
	if !h.s.lsp.mgr.Trusted() {
		t.Error("not trusted after the debounce")
	}
}

// An edit of settings.toml outside the window (the user trusts the folder by
// hand) is noticed when the window gets the focus, and clangd restarts.
func TestLSPFollowsAnExternalSettingsEditOnFocus(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nlanguage = \"c\"\ncompiler = \"cc65\"\nsources = [\"src/main.c\"]\n",
		"src/main.c":    "int BAD;\n",
	})
	h, starts, cfg := lspTrustWindow(t, root)
	h.waitFor("clangd", func() bool { return h.s.lspStatusText() == "clangd" })
	if _, err := settings.AddTrustedFolder(cfg.SettingsPath(), root); err != nil {
		t.Fatal(err)
	}
	h.frame()
	if starts.Load() != 1 || h.s.lsp.mgr.Trusted() {
		t.Fatalf("clangd followed the edit before the focus: starts=%d", starts.Load())
	}
	h.s.onFocus()
	h.frame()
	h.waitFor("a second start", func() bool { return starts.Load() == 2 })
	if !h.s.lsp.mgr.Trusted() {
		t.Error("the manager is not told the folder is trusted")
	}
}
