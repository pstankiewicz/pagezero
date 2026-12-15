package ui

import (
	"image"
	"os"
	"pagezero/internal/i18n"
	"path/filepath"
	"testing"

	"pagezero/internal/disk"
)

// TestDiskScreenshots renders the disk tab and the explorer with an image
// node from synthetic data. It runs only with PZ_SHOTS=<dir>.
func TestDiskScreenshots(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	root := writeProject(t, map[string]string{"pagezero.toml": "name = \"demo\"\n[[targets]]\nsources = [\"main.asm\"]\n", "main.asm": "nop\n", "data/level1.bin": "x"})
	im, err := disk.Create(disk.D64, disk.Options{Name: "demo disk", ID: "dm"})
	if err != nil {
		t.Fatal(err)
	}
	add := func(name string, typ disk.FileType, n int) {
		pn, _ := disk.ParseName(name)
		if _, err := im.AddFile(pn, typ, make([]byte, n)); err != nil {
			t.Fatal(err)
		}
	}
	sep, _ := disk.ParseName("{$c0}{$c0}{$c0}{$c0}{$c0}{$c0}{$c0}{$c0}{$c0}{$c0}{$c0}{$c0}")
	add("loader", disk.PRG, 900)
	add("main", disk.PRG, 4200)
	if _, err := im.AddSeparator(sep); err != nil {
		t.Fatal(err)
	}
	add("level 1", disk.SEQ, 1500)
	add("level 2", disk.SEQ, 2600)
	add("sprites", disk.USR, 700)
	_ = im.SetLocked(1, true)
	if err := os.WriteFile(filepath.Join(root, "demo.d64"), im.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, root, nil)
	h.size = image.Pt(1280, 720)
	h.waitFor("tree", func() bool { return h.s.expFind(filepath.Join(root, "demo.d64")) != nil })
	n := h.s.expFind(filepath.Join(root, "demo.d64"))
	h.s.openPath(filepath.Join(root, "demo.d64"))
	h.s.expToggle(n)
	h.waitFor("entries", func() bool { return n.loaded && len(n.kids) == 6 })
	h.s.disk.cur.sel = 1
	h.frame()
	h.shot(t, dir, "disk-1-tab-and-explorer.png")

	d := h.s.disk.cur
	h.s.diskMove(d, 1)
	h.frame()
	h.shot(t, dir, "disk-2-after-move.png")

	// Polish labels are longer: the toolbar must wrap, not clip.
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	h.s.applyLanguage(pl)
	h.frame()
	h.shot(t, dir, "disk-3-polish.png")
}
