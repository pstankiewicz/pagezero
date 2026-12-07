package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
	"pagezero/internal/sid"
	"pagezero/internal/sidplay"
)

// showcaseTune is a made-up PSID tune for the SID player: three voices that
// sweep their frequencies, so the oscilloscopes show something. It has no
// relation to any real tune.
func showcaseTune() []byte {
	h := make([]byte, 0x7C)
	copy(h, "PSID")
	h[5], h[7] = 2, 0x7C
	h[0x0A], h[0x0B] = 0x10, 0x00 // init $1000
	h[0x0C], h[0x0D] = 0x10, 0x38 // play $1038
	h[0x0E], h[0x0F] = 0, 3       // three songs
	h[0x11] = 1
	copy(h[0x16:0x36], "Neon Skyline")
	copy(h[0x36:0x56], "Demo Composer")
	copy(h[0x56:0x76], "2026 Demo Studio")
	init := []byte{
		0xA9, 0x0F, 0x8D, 0x18, 0xD4, // volume 15
		0xA9, 0x41, 0x8D, 0x04, 0xD4, // voice 1: pulse, gate
		0xA9, 0x08, 0x8D, 0x03, 0xD4, // pulse width
		0xA9, 0x09, 0x8D, 0x05, 0xD4, // attack, decay
		0xA9, 0xF0, 0x8D, 0x06, 0xD4, // sustain, release
		0xA9, 0x21, 0x8D, 0x0B, 0xD4, // voice 2: sawtooth, gate
		0xA9, 0x0A, 0x8D, 0x0C, 0xD4,
		0xA9, 0xA2, 0x8D, 0x0D, 0xD4,
		0xA9, 0x11, 0x8D, 0x12, 0xD4, // voice 3: triangle, gate
		0xA9, 0x05, 0x8D, 0x13, 0xD4,
		0xA9, 0x69, 0x8D, 0x14, 0xD4,
		0x60,
	}
	play := []byte{
		0xEE, 0x50, 0x10, // inc counter
		0xAD, 0x50, 0x10, // lda counter
		0x8D, 0x01, 0xD4, // voice 1 frequency
		0x4A,             // lsr
		0x8D, 0x08, 0xD4, // voice 2 frequency
		0xAD, 0x50, 0x10, // lda counter
		0x49, 0xFF, // eor #$ff
		0x4A,             // lsr
		0x8D, 0x0F, 0xD4, // voice 3 frequency
		0x60,
	}
	data := append([]byte{0x00, 0x10}, init...)
	data = append(data, play...)
	return append(h, data...)
}

func TestShowcaseSID(t *testing.T) {
	dir := showcaseDir(t)
	if _, err := sid.NewChip(sid.MOS6581); err != nil {
		t.Skip("built without cgo")
	}
	files := showcaseFiles()
	files["music/neon-skyline.sid"] = string(showcaseTune())
	root := showcaseProject(t, "starfighter", files)
	deps := ide.DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) { return settings.Default(), nil }
	deps.SettingsPath = func() (string, error) { return filepath.Join(t.TempDir(), "settings.toml"), nil }
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	out := &uiOut{}
	h := &harness{t: t, size: image.Pt(1440, 900)}
	h.s = newState(Options{Tr: tr, Path: filepath.Join(root, "src", "main.asm"), Deps: &deps}, func() {})
	h.s.sid.newOutput = func(int, int) (sidplay.Output, error) { return out, nil }
	h.s.sid.hv.cacheDir = t.TempDir()
	t.Cleanup(h.s.sidShutdown)
	h.frame()
	h.frame()
	h.waitLoaded()
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.s.setGuide(false, false)
	h.s.setMinimap(true, false)
	h.s.openPath(filepath.Join(root, "music", "neon-skyline.sid"))
	u := &h.s.sid
	h.waitFor("tune", func() bool {
		f := u.sess != nil && u.sess.Snapshot().Frame > 60
		return f && len(u.sess.Scope().SIDs) == 1 && len(u.sess.Scope().SIDs[0][2]) > 0
	})
	time.Sleep(100 * time.Millisecond)
	for i := 0; i < 10; i++ {
		h.frame()
	}
	h.shot(t, dir, "sid-player.png")
}

func TestShowcaseGit(t *testing.T) {
	dir := showcaseDir(t)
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
	commit := func(msg string) {
		cli(t, prog, root, "add", "-A")
		cli(t, prog, root, "commit", "-qm", msg)
	}
	cli(t, prog, root, "init", "-q")
	commit("Start the starfighter project")
	put("src/main.asm", showcaseAsm)
	commit("Add the raster interrupt and the ship sprite")
	cli(t, prog, root, "tag", "-a", "-m", "The ship flies", "v0.1")
	put("src/music.asm", "; the music player is linked from here\n")
	commit("Call the music player from the interrupt")
	cli(t, prog, root, "branch", "feature/enemies")
	put("assets/ship.spr", "sprites\n")
	commit("Draw the ship, a saucer and an explosion")
	put("assets/scene.ctm", "scene\n")
	commit("Add a night landscape for the background")
	// Work in progress: one staged file, one changed, one new.
	put("src/main.asm", showcaseAsm+"\n; TODO: bullets\n")
	put("src/enemies.asm", "; saucers\n")
	put("assets/ship.spr", "sprites v2\n")
	cli(t, prog, root, "add", "assets/ship.spr")

	h, cfg := gitWindow(t, root)
	h.size = image.Pt(1440, 900)
	h.s.setGuide(false, false)
	h.showGit(cfg, root)
	h.s.disp.Do(ide.CmdGitHistory)
	h.refresh()
	for i := 0; i < 5; i++ {
		h.frame()
	}
	h.shot(t, dir, "git.png")
}

func TestShowcaseTutorial(t *testing.T) {
	dir := showcaseDir(t)
	h := memProject(t, "pl", map[string]string{"main.asm": "; scratch\n"}, "main.asm")
	h.size = image.Pt(1440, 900)
	h.s.beginTutorial("asm", filepath.Join(t.TempDir(), "tutorial"))
	if h.s.tut.run == nil {
		t.Fatalf("tutorial not started: %q", h.s.status)
	}
	h.waitFor("the tutorial file", func() bool { return strings.HasSuffix(filepath.ToSlash(h.s.doc.Path), "src/main.asm") })
	h.s.tutInsertSolution()
	for i := 0; i < 10; i++ {
		h.frame()
		time.Sleep(5 * time.Millisecond)
	}
	// Back to the first step, now with its goal met.
	h.s.tut.run.Step = 0
	h.s.status = ""
	h.frame()
	h.shot(t, dir, "tutorial-pl.png")
}
