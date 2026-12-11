package ui

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/ide/idetest"
	"pagezero/internal/settings"
	"pagezero/internal/sid"
	"pagezero/internal/sidplay"
	"pagezero/internal/ui/gfxed"
)

// TestUXShots renders the main views of the window in every theme named by
// PZ_SHOTS_THEMES (comma separated, default: the default theme) and in
// English and Polish, into PZ_SHOTS/<theme>-<lang>-<view>.png. It runs only
// with PZ_SHOTS=<dir>, because it needs a GPU context. Everything shown is
// made up by the test (the "starfighter" showcase project).
func TestUXShots(t *testing.T) {
	dir := showcaseDir(t)
	themes := []string{uxDefaultTheme}
	if v := os.Getenv("PZ_SHOTS_THEMES"); v != "" {
		themes = strings.Split(v, ",")
	}
	langs := []string{"en", "pl"}
	if v := os.Getenv("PZ_SHOTS_LANGS"); v != "" {
		langs = strings.Split(v, ",")
	}
	for _, th := range themes {
		for _, lang := range langs {
			t.Run(th+"-"+lang, func(t *testing.T) {
				uxShotsMain(t, dir, th, lang)
				uxShotsGit(t, dir, th, lang)
			})
		}
	}
}

func uxShotsMain(t *testing.T, dir, theme, lang string) {
	files := showcaseFiles()
	files["music/neon-skyline.sid"] = string(showcaseTune())
	root := showcaseProject(t, "starfighter", files)
	deps, _ := fakeDeps(t, true)
	fake := idetest.New()
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return fake, nil }
	cfgPath := filepath.Join(t.TempDir(), "settings.toml")
	deps.SettingsPath = func() (string, error) { return cfgPath, nil }
	load := deps.LoadSettings
	deps.LoadSettings = func() (settings.Settings, error) {
		s, err := load()
		s.UI.Language = lang
		return s, err
	}
	tr, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, size: image.Pt(1280, 800)}
	h.s = newState(Options{Tr: tr, Path: filepath.Join(root, "src", "main.asm"), Deps: deps}, func() {})
	out := &uiOut{}
	h.s.sid.newOutput = func(int, int) (sidplay.Output, error) { return out, nil }
	h.s.sid.hv.cacheDir = t.TempDir()
	t.Cleanup(h.s.sidShutdown)
	h.frame()
	h.frame()
	h.waitLoaded()
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	if !uxTheme(h, theme) {
		t.Skipf("no theme %q", theme)
	}
	s := h.s
	s.setGuide(false, false)
	s.setMinimap(true, false)
	name := func(v string) string { return theme + "-" + lang + "-" + v + ".png" }
	settle := func(n int) {
		for i := 0; i < n; i++ {
			h.frame()
			time.Sleep(5 * time.Millisecond)
		}
	}
	settle(10)
	h.shot(t, dir, name("main"))

	s.openTopMenu(3, false)
	settle(2)
	h.shot(t, dir, name("menu"))
	s.closeMenus()

	s.openSettings()
	settle(2)
	h.shot(t, dir, name("settings"))
	s.closeSettings()

	sprites, err := gfxed.NewEditor(s.tr, showcaseSprites(t))
	if err != nil {
		t.Fatal(err)
	}
	sprites.Name = "ship.spr"
	s.addGfx(sprites)
	settle(5)
	h.shot(t, dir, name("sprites"))

	if _, err := sid.NewChip(sid.MOS6581); err == nil {
		s.openPath(filepath.Join(root, "music", "neon-skyline.sid"))
		u := &s.sid
		h.waitFor("tune", func() bool {
			f := u.sess != nil && u.sess.Snapshot().Frame > 60
			return f && len(u.sess.Scope().SIDs) == 1 && len(u.sess.Scope().SIDs[0][2]) > 0
		})
		settle(5)
		h.shot(t, dir, name("sid"))
		s.sidShutdown()
	}

	s.openPath(filepath.Join(root, "src", "main.asm"))
	bp := showcaseLine(t, showcaseAsm, "            jsr read_joystick")
	s.ed.SetCaret(s.doc.Buf.LineStart(bp - 1))
	h.frame()
	h.press("F9", 0)
	r := &debugRig{harness: h, fake: fake}
	r.startDebugging()
	fake.SetRegs(debugger.Registers{A: 0xFF, X: 0x03, Y: 0x00, SP: 0xF6, P: 0x31, Port0: 0x2F, Port1: 0x35, Raster: 250, Cycle: 14, HasRaster: true})
	fake.Mem[0xD020], fake.Mem[0xD021] = 0x03, 0x00
	fake.StopAt(0x085E, debugger.ReasonBreakpoint, "src/main.asm", bp)
	r.waitFor("stop", func() bool { return s.dbgStatus.Stopped() && s.dbg.have })
	settle(10)
	h.shot(t, dir, name("debugger"))
}

func uxShotsGit(t *testing.T, dir, theme, lang string) {
	prog := gitEnvUI(t)
	t.Setenv("GIT_AUTHOR_NAME", "Demo Author")
	t.Setenv("GIT_COMMITTER_NAME", "Demo Author")
	files := showcaseFiles()
	root := showcaseProject(t, "starfighter", map[string]string{"pagezero.toml": files["pagezero.toml"], "readme.md": files["readme.md"]})
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	put := func(name, text string) {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cli(t, prog, root, "init", "-q")
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-qm", "Start the starfighter project")
	put("src/main.asm", showcaseAsm)
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-qm", "Add the raster interrupt and the ship sprite")
	put("src/main.asm", showcaseAsm+"\n; TODO: bullets\n")
	put("src/enemies.asm", "; saucers\n")

	h, cfg := gitWindow(t, root)
	h.size = image.Pt(1280, 800)
	h.s.setUILanguage(lang, false)
	if !uxTheme(h, theme) {
		t.Skipf("no theme %q", theme)
	}
	h.s.setGuide(false, false)
	h.showGit(cfg, root)
	h.refresh()
	for i := 0; i < 5; i++ {
		h.frame()
	}
	h.shot(t, dir, theme+"-"+lang+"-git.png")
}
