package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/sfx"
)

func isLink(t *testing.T, p string) bool {
	t.Helper()
	fi, err := os.Lstat(p)
	return err == nil && fi.Mode()&os.ModeSymlink != 0
}

// Routines "Add as File" over a link: the link stays, its target is written;
// a link out of the project is refused.
func TestRoutinesWriteFollowsLinkInsideAndRefusesOutside(t *testing.T) {
	h, root := rtHarness(t, "")
	s := h.s
	s.openRoutines()
	h.frame()
	must(t, os.MkdirAll(filepath.Join(root, "lib"), 0o755))
	real := filepath.Join(root, "real.asm")
	must(t, os.WriteFile(real, []byte("mine\n"), 0o644))
	link := filepath.Join(root, "lib", "joystick.asm")
	if err := os.Symlink(real, link); err != nil {
		t.Skip(err)
	}
	s.rtAdd()
	s.gfx.ask.buttons[0].act() // Overwrite
	if !isLink(t, link) {
		t.Fatal("the link was replaced")
	}
	if b, _ := os.ReadFile(real); string(b) == "mine\n" {
		t.Fatal("the target was not written")
	}

	outside := filepath.Join(t.TempDir(), "out.asm")
	must(t, os.WriteFile(outside, []byte("shared\n"), 0o644))
	must(t, os.Remove(link))
	must(t, os.Symlink(outside, link))
	s.openRoutines()
	s.rtAdd()
	s.gfx.ask.buttons[0].act()
	if b, _ := os.ReadFile(outside); string(b) != "shared\n" {
		t.Fatalf("wrote outside the project: %q", b)
	}
	if !strings.Contains(s.status, "outside the project") {
		t.Fatalf("status %q", s.status)
	}
}

// The sound effects file saved through a link.
func TestSfxSaveFollowsLink(t *testing.T) {
	h, root := rtHarness(t, "")
	s := h.s
	path, ok := s.sfxPath()
	if !ok {
		t.Skip("no sfx path")
	}
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	real := filepath.Join(root, "real.sfx")
	must(t, os.WriteFile(real, []byte("old\n"), 0o644))
	if err := os.Symlink(real, path); err != nil {
		t.Skip(err)
	}
	s.mus.sfx.bank = &sfx.Bank{}
	s.sfxSave()
	if !isLink(t, path) {
		t.Fatal("the link was replaced")
	}
	if b, _ := os.ReadFile(real); string(b) == "old\n" {
		t.Fatalf("the target was not written; note %q", s.mus.note)
	}
	outside := filepath.Join(t.TempDir(), "o.sfx")
	must(t, os.WriteFile(outside, []byte("shared\n"), 0o644))
	must(t, os.Remove(path))
	must(t, os.Symlink(outside, path))
	s.sfxSave()
	if b, _ := os.ReadFile(outside); string(b) != "shared\n" {
		t.Fatalf("wrote outside the project: %q", b)
	}
}

// Export of a disassembly over a link inside the project.
func TestBinExportFollowsLink(t *testing.T) {
	h, root := rtHarness(t, "")
	s := h.s
	bin := filepath.Join(root, "d.prg")
	must(t, os.WriteFile(bin, []byte{0x01, 0x08, 0xea, 0x60}, 0o644))
	if !s.openBin(bin, true) {
		t.Fatal("open")
	}
	t.Cleanup(func() { s.dlg.saveFile = nil })
	real := filepath.Join(root, "real.asm")
	must(t, os.WriteFile(real, []byte("old\n"), 0o644))
	link := filepath.Join(root, "out.asm")
	if err := os.Symlink(real, link); err != nil {
		t.Skip(err)
	}
	s.dlg.saveFile = func(string) (string, error) { return link, nil }
	var bt *binTab
	for _, g := range s.groups() {
		for _, tb := range g.tabs {
			if tb.bt != nil {
				bt = tb.bt
			}
		}
	}
	if bt == nil {
		t.Skip("no bin tab")
	}
	s.binExport(bt)
	s.gfx.ask.buttons[0].act()
	h.waitFor("export", func() bool { b, _ := os.ReadFile(real); return string(b) != "old\n" })
	if !isLink(t, link) {
		t.Fatal("the link was replaced")
	}
}
