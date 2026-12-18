package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/gfx"
)

// binRig opens a project folder with a source file, so the harness has a
// window, and returns the folder.
func binRig(t *testing.T) (*harness, string) {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "main.asm")
	must(t, os.WriteFile(src, []byte("nop\n"), 0o644))
	return newHarness(t, src, nil), dir
}

func writeCharset(t *testing.T, path string) {
	t.Helper()
	b := []byte{0x00, 0x20}
	for i := 0; i < gfx.CharsetBytes; i++ {
		b = append(b, byte(i*7%251))
	}
	must(t, os.WriteFile(path, b, 0o644))
}

func openHexTab(t *testing.T, h *harness, path string) *binTab {
	t.Helper()
	if !h.s.openBin(path, false) {
		t.Fatal("openBin")
	}
	for _, g := range h.s.groups() {
		for _, x := range g.tabs {
			if x.bt != nil && x.bt.doc.Path == filepath.Clean(path) {
				return x.bt
			}
		}
	}
	t.Fatal("no hex tab")
	return nil
}

func openGfxTab(t *testing.T, h *harness, path string) *gfxTab {
	t.Helper()
	h.s.openGfxFile(path)
	for _, g := range h.s.gfx.tabs {
		if g.ed.File.Path == path {
			return g
		}
	}
	t.Fatal("no graphics tab")
	return nil
}

func TestHexSaveKeepsSymlink(t *testing.T) {
	h, dir := binRig(t)
	real, link := filepath.Join(dir, "real.bin"), filepath.Join(dir, "link.bin")
	must(t, os.WriteFile(real, []byte{1, 2, 3, 4}, 0o644))
	if err := os.Symlink(real, link); err != nil {
		t.Skip(err)
	}
	bt := openHexTab(t, h, link)
	must(t, bt.doc.Set(0, 9))
	if !h.s.saveBin(bt) {
		t.Fatalf("save: %q", h.s.status)
	}
	if !isLink(t, link) {
		t.Fatal("link replaced by a file")
	}
	if got, _ := os.ReadFile(real); got[0] != 9 {
		t.Fatalf("target %v", got)
	}
}

func TestGfxSaveKeepsSymlink(t *testing.T) {
	h, dir := binRig(t)
	real, link := filepath.Join(dir, "real.64c"), filepath.Join(dir, "link.64c")
	writeCharset(t, real)
	if err := os.Symlink(real, link); err != nil {
		t.Skip(err)
	}
	g := openGfxTab(t, h, link)
	g.ed.FlipH()
	if !g.ed.Modified() {
		t.Skip("edit did not change the charset")
	}
	h.s.saveGfx(g)
	if !isLink(t, link) {
		t.Fatal("link replaced by a file")
	}
	if g.ed.Modified() {
		t.Fatalf("not saved: %q", h.s.status)
	}
}

func TestHexSaveReadOnlyAsksOnce(t *testing.T) {
	h, dir := binRig(t)
	p := filepath.Join(dir, "ro.bin")
	must(t, os.WriteFile(p, []byte{1, 2, 3, 4}, 0o644))
	must(t, os.Chmod(p, 0o444))
	bt := openHexTab(t, h, p)
	must(t, bt.doc.Set(0, 9))
	if h.s.saveBin(bt) || h.s.modal == nil {
		t.Fatal("no question for a read-only file")
	}
	if got, _ := os.ReadFile(p); got[0] != 1 {
		t.Fatal("written before the answer")
	}
	h.s.modal.btns[0].act()
	if got, _ := os.ReadFile(p); got[0] != 9 {
		t.Fatalf("not saved after yes: %v", got)
	}
	h.s.modal = nil
	must(t, bt.doc.Set(1, 8))
	if !h.s.saveBin(bt) || h.s.modal != nil {
		t.Fatal("asked twice")
	}
}

func TestHexCleanTabFollowsOutsideChange(t *testing.T) {
	h, dir := binRig(t)
	p := filepath.Join(dir, "o.bin")
	must(t, os.WriteFile(p, []byte{1, 2, 3, 4}, 0o644))
	bt := openHexTab(t, h, p)
	extOutside(t, p, "ZZZZ")
	extFocus(h)
	if !bytes.Equal(bt.doc.Bytes(), []byte("ZZZZ")) {
		t.Fatalf("tab holds %v", bt.doc.Bytes())
	}
}

func TestHexDirtyTabAsksAndSaveOverChangedFileAsks(t *testing.T) {
	h, dir := binRig(t)
	p := filepath.Join(dir, "o.bin")
	must(t, os.WriteFile(p, []byte{1, 2, 3, 4}, 0o644))
	bt := openHexTab(t, h, p)
	must(t, bt.doc.Set(0, 9))
	extOutside(t, p, "ZZZZ")
	extFocus(h)
	if !bytes.Equal(bt.doc.Bytes(), []byte{9, 2, 3, 4}) {
		t.Fatalf("dirty tab was reloaded: %v", bt.doc.Bytes())
	}
	if got, _ := os.ReadFile(p); string(got) != "ZZZZ" {
		t.Fatal("file changed")
	}
	// Save over the changed file asks; Cancel keeps the outside version.
	if h.s.saveBin(bt) || h.s.modal == nil {
		t.Fatal("no question")
	}
	h.s.modal = nil // Cancel
	if got, _ := os.ReadFile(p); string(got) != "ZZZZ" {
		t.Fatal("outside version lost")
	}
	// Take the disk version.
	h.s.modal = nil
	h.s.saveBin(bt)
	h.s.modal.btns[0].act()
	if !bytes.Equal(bt.doc.Bytes(), []byte("ZZZZ")) || bt.doc.Modified() {
		t.Fatalf("not reloaded: %v", bt.doc.Bytes())
	}
}

func TestHexSaveOverChangedFileOverwrite(t *testing.T) {
	h, dir := binRig(t)
	p := filepath.Join(dir, "o.bin")
	must(t, os.WriteFile(p, []byte{1, 2, 3, 4}, 0o644))
	bt := openHexTab(t, h, p)
	must(t, bt.doc.Set(0, 9))
	extOutside(t, p, "ZZZZ")
	if h.s.saveBin(bt) || h.s.modal == nil {
		t.Fatal("no question")
	}
	h.s.modal.btns[1].act()
	if got, _ := os.ReadFile(p); got[0] != 9 {
		t.Fatalf("not overwritten: %v", got)
	}
}

func TestGfxCleanTabReloadsAndDirtySaveAsks(t *testing.T) {
	h, dir := binRig(t)
	p := filepath.Join(dir, "f.64c")
	writeCharset(t, p)
	g := openGfxTab(t, h, p)
	before := g.ed
	b2 := append([]byte{0x00, 0x20}, bytes.Repeat([]byte{5}, gfx.CharsetBytes)...)
	must(t, os.WriteFile(p, b2, 0o644))
	extOutside(t, p, string(b2))
	extFocus(h)
	if g.ed == before {
		t.Fatal("clean graphics tab not reloaded")
	}
	g.ed.FlipH()
	if !g.ed.Modified() {
		t.Skip("edit did not change the charset")
	}
	b3 := append([]byte{0x00, 0x20}, bytes.Repeat([]byte{6}, gfx.CharsetBytes)...)
	extOutside(t, p, string(b3))
	h.s.saveGfx(g)
	if h.s.modal == nil {
		t.Fatal("no question over a changed file")
	}
	if got, _ := os.ReadFile(p); !bytes.Equal(got, b3) {
		t.Fatal("outside version lost")
	}
}

func TestBuildSavesDirtyGfxAndHexTabs(t *testing.T) {
	h, dir := binRig(t)
	p := filepath.Join(dir, "f.64c")
	writeCharset(t, p)
	g := openGfxTab(t, h, p)
	g.ed.FlipH()
	if !g.ed.Modified() {
		t.Skip("edit did not change the charset")
	}
	hp := filepath.Join(dir, "d.bin")
	must(t, os.WriteFile(hp, []byte{1, 2, 3, 4}, 0o644))
	bt := openHexTab(t, h, hp)
	must(t, bt.doc.Set(0, 9))
	if !h.s.saveAll() {
		t.Fatalf("saveAll: %q", h.s.status)
	}
	if g.ed.Modified() || bt.doc.Modified() {
		t.Fatal("tabs still dirty")
	}
	if got, _ := os.ReadFile(hp); got[0] != 9 {
		t.Fatal("hex not written")
	}
}

func TestBuildStopsWhenBinarySaveNeedsAnswer(t *testing.T) {
	h, dir := binRig(t)
	p := filepath.Join(dir, "ro.bin")
	must(t, os.WriteFile(p, []byte{1, 2, 3, 4}, 0o644))
	must(t, os.Chmod(p, 0o444))
	bt := openHexTab(t, h, p)
	must(t, bt.doc.Set(0, 9))
	if h.s.saveAll() || h.s.modal == nil {
		t.Fatal("build went on")
	}
}

func TestWriteBlockedCountsDirtyHexTab(t *testing.T) {
	h, dir := binRig(t)
	p := filepath.Join(dir, "d.bin")
	must(t, os.WriteFile(p, []byte{1, 2, 3, 4}, 0o644))
	bt := openHexTab(t, h, p)
	if h.s.writeBlocked(p) != "" {
		t.Fatal("clean tab blocks")
	}
	must(t, bt.doc.Set(0, 9))
	if h.s.writeBlocked(p) == "" {
		t.Fatal("dirty hex tab does not block")
	}
}

func TestHexSaveAsFollowsNewFile(t *testing.T) {
	h, dir := binRig(t)
	p := filepath.Join(dir, "a.bin")
	must(t, os.WriteFile(p, []byte{1, 2, 3, 4}, 0o644))
	bt := openHexTab(t, h, p)
	must(t, bt.doc.Set(0, 9))
	h.s.binSaveAs(bt)
	if h.s.gfx.ask == nil {
		t.Fatal("no path question")
	}
	h.s.gfx.ask.submit(filepath.Join(dir, "b.bin"))
	if bt.doc.Path != filepath.Join(dir, "b.bin") || bt.doc.Modified() {
		t.Fatalf("tab did not follow: %q", bt.doc.Path)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "b.bin")); got[0] != 9 {
		t.Fatal("new file not written")
	}
	if got, _ := os.ReadFile(p); got[0] != 1 {
		t.Fatal("old file changed")
	}
}
