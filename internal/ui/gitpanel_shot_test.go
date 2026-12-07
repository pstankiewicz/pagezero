package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/gpu/headless"

	"pagezero/internal/ide"
)

// TestGitPanelScreenshots renders the Git panel of a synthetic repository (a
// temporary folder with made-up files and commits). It runs only with
// PZ_SHOTS=<dir>, because it needs a GPU context.
func TestGitPanelScreenshots(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	prog := gitEnvUI(t)
	root := gitProject(t)
	bare := t.TempDir()
	cli(t, prog, bare, "init", "-q", "--bare")
	cli(t, prog, root, "remote", "add", "origin", "file://"+filepath.ToSlash(bare))
	cli(t, prog, root, "push", "-q", "-u", "origin", "main")
	put := func(name, text string) {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("src/irq.asm", "irq\tinc $d020\n\trti\n")
	put("src/music.asm", "play\tjsr $1003\n\trts\n")
	put("data/sprites.bin", "x\n")
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-qm", "Add the raster interrupt and the music player")
	cli(t, prog, root, "branch", "feature/sprites")
	cli(t, prog, root, "tag", "-a", "-m", "First playable demo", "v0.1")
	// A submodule (git's default forbids file:// ones; the test allows it).
	t.Setenv("GIT_CONFIG_COUNT", "2")
	t.Setenv("GIT_CONFIG_KEY_1", "protocol.file.allow")
	t.Setenv("GIT_CONFIG_VALUE_1", "always")
	lib := gitProject(t)
	cli(t, prog, root, "submodule", "add", "-q", "file://"+filepath.ToSlash(lib), "lib/sid")
	cli(t, prog, root, "commit", "-qm", "Add the SID library")
	put("main.asm", "\t* = $0801\nstart\tlda #$01\n\tsta $d020\n\tjmp start\n")
	put("src/irq.asm", "irq\tinc $d021\n\trti\n")
	cli(t, prog, root, "add", "src/irq.asm")
	put("notes.txt", "todo: sprites\n")
	put("build-notes/log.txt", "ok\n")
	cli(t, prog, root, "stash", "push", "-q", "-u", "-m", "Try a different border colour")
	put("main.asm", "\t* = $0801\nstart\tlda #$01\n\tsta $d020\n\tjmp start\n")
	put("src/irq.asm", "irq\tinc $d021\n\trti\n")
	cli(t, prog, root, "add", "src/irq.asm")
	put("notes.txt", "todo: sprites\n")
	// One commit ahead of the remote, one behind it.
	other := filepath.Join(t.TempDir(), "other")
	cli(t, prog, t.TempDir(), "clone", "-q", "file://"+filepath.ToSlash(bare), other)
	put2 := filepath.Join(other, "remote.asm")
	if err := os.WriteFile(put2, []byte("r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, other, "add", "-A")
	cli(t, prog, other, "commit", "-qm", "A change from the other machine")
	cli(t, prog, other, "push", "-q")

	h, cfg := gitWindow(t, root)
	h.size = image.Pt(1280, 800)
	s := h.s
	h.showGit(cfg, root)
	cli(t, prog, root, "fetch", "-q")
	h.refresh()
	w, err := headless.NewWindow(h.size.X, h.size.Y)
	if err != nil {
		t.Skipf("no headless GPU context: %v", err)
	}
	defer w.Release()
	shot := func(name string) {
		h.frame()
		h.frame()
		if err := w.Frame(&h.ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: w.Size()})
		if err := w.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
	shot("git-changes.png")
	for name, c := range map[string]ide.Command{
		"git-branches.png": ide.CmdGitBranches, "git-history.png": ide.CmdGitHistory,
		"git-tags.png": ide.CmdGitTags, "git-stash.png": ide.CmdGitStashes, "git-submodules.png": ide.CmdGitSubmodules,
	} {
		s.disp.Do(c)
		h.refresh()
		shot(name)
	}
	s.disp.Do(ide.CmdGitRefresh)
	s.gp.tab = gitTabChanges
	s.gp.msg.SetText("Switch the border to light blue")
	h.refresh()
	// A diff tab beside the panel.
	for i, r := range s.gp.rows {
		if !r.header && r.e.Path == "main.asm" {
			s.gp.sel = i
		}
	}
	s.gitOpenDiff(s.gp.rows[s.gp.sel])
	h.waitFor("the diff", func() bool { return s.cur != nil && s.cur.gitDiff != nil })
	shot("git-diff.png")
}
