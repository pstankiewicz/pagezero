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

// The language server follows the trust of the project folder: it starts as
// the folder is (not) trusted and is started again when that changes.
func TestLSPFollowsTheTrustOfTheFolder(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nlanguage = \"c\"\ncompiler = \"cc65\"\nsources = [\"src/main.c\"]\n",
		"src/main.c":    "int BAD;\n",
	})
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
	var starts atomic.Int32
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
