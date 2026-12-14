package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/project"
)

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

// modalAct returns the action of the modal button with the label, or nil.
func modalAct(s *state, label string) func() {
	if s.modal == nil {
		return nil
	}
	for _, b := range s.modal.btns {
		if b.label == label {
			return b.act
		}
	}
	return nil
}

func TestFreeSetBaseNumbersTheStem(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "hero")
	suf := tileSetSuffixes()
	if got := freeSetBase(base, suf); got != base+"-2" {
		t.Fatalf("got %q", got)
	}
	if err := os.WriteFile(base+"-2_tiles.bin", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := freeSetBase(base, suf); got != base+"-3" {
		t.Fatalf("one file of the set taken: got %q", got)
	}
}

// BUG-1/2 of audit 5: any file of the set triggers the question, and "Use
// name" numbers the stem so that every suffix and pagezero.toml stay right.
func TestTilesExportSetQuestionAndNumberedStem(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml":  "name = \"t\"\n[[targets]]\nsources = [\"a.asm\"]\n",
		"a.asm":          "nop\n",
		"gfx/lv_map.bin": "MINE", // only the map exists
	})
	ctm := tilesFile(t, root)
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	h.waitFor("project", func() bool { return h.s.ws.Project != nil })
	h.s.openGfxFile(ctm)
	h.s.disp.Do(ide.CmdGfxExportBins)
	h.s.gfx.ask.submit("gfx/lv")
	if h.s.modal == nil || !strings.Contains(h.s.modal.msg, "lv_map.bin") {
		t.Fatalf("no set question for a lone map file; status %q", h.s.status)
	}
	if readStr(t, filepath.Join(root, "gfx", "lv_map.bin")) != "MINE" {
		t.Fatal("replaced before the answer")
	}
	use := modalAct(h.s, h.s.tr.TF("btn_use_name", map[string]any{"Name": "lv-2"}))
	if use == nil {
		t.Fatalf("no Use lv-2 button: %+v", h.s.modal.btns)
	}
	h.s.modal = nil
	use()
	for _, n := range []string{"gfx/lv-2_chars.bin", "gfx/lv-2_map.bin", "gfx/lv-2.inc"} {
		if !exists(filepath.Join(root, filepath.FromSlash(n))) {
			t.Errorf("%s missing", n)
		}
	}
	if exists(filepath.Join(root, "gfx", "lv-2_chars.bin_chars.bin")) || exists(filepath.Join(root, "gfx", "lv_chars.bin")) {
		t.Error("odd file names written")
	}
	if readStr(t, filepath.Join(root, "gfx", "lv_map.bin")) != "MINE" {
		t.Error("the old map was replaced")
	}
	p, err := project.Load(root)
	if err != nil || len(p.Tiles) != 1 || p.Tiles[0].Out != "gfx/lv-2" {
		t.Fatalf("%v %+v", err, p.Tiles)
	}
}

func TestBinsExportSetQuestion(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n", "lvl_attribs.bin": "MINE"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	h.s.disp.Do(ide.CmdGfxNewTiles)
	h.s.gfx.ask.submit("2x2 5x3")
	h.s.disp.Do(ide.CmdGfxExportBins)
	h.s.gfx.ask.submit("lvl")
	if h.s.modal == nil || !strings.Contains(h.s.modal.msg, "lvl_attribs.bin") {
		t.Fatalf("no set question; status %q", h.s.status)
	}
	use := modalAct(h.s, h.s.tr.TF("btn_use_name", map[string]any{"Name": "lvl-2"}))
	if use == nil {
		t.Fatal("no Use lvl-2 button")
	}
	h.s.modal = nil
	use()
	for _, n := range []string{"lvl-2_chars.bin", "lvl-2_attribs.bin", "lvl-2_map.bin"} {
		if !exists(filepath.Join(root, n)) {
			t.Errorf("%s missing", n)
		}
	}
	if readStr(t, filepath.Join(root, "lvl_attribs.bin")) != "MINE" {
		t.Error("old file replaced")
	}
}

// One style of numbered names everywhere: the number goes on the stem.
func TestNumberedNameStyle(t *testing.T) {
	for _, c := range []struct {
		stem, ext string
		n         int
		want      string
	}{{"hero", ".prg", 1, "hero.prg"}, {"hero", ".prg", 2, "hero-2.prg"}, {"hero", "", 3, "hero-3"}} {
		if got := numbered(c.stem, c.ext, c.n); got != c.want {
			t.Errorf("%q", got)
		}
	}
	dir := t.TempDir()
	a, err := writeNew(dir, "x.prg", []byte("1"))
	b, err2 := writeNew(dir, "x.prg", []byte("2"))
	if err != nil || err2 != nil || filepath.Base(a) != "x.prg" || filepath.Base(b) != "x-2.prg" {
		t.Fatalf("%q %q %v %v", a, b, err, err2)
	}
}

// A typed absolute path outside the open project is refused; inside it is fine.
func TestExportRefusesAbsolutePathOutsideProject(t *testing.T) {
	h, root := gfxExportWindow(t)
	s := h.s
	s.newGfx("assets/hero", s.gfxNewKinds()[0])
	outside := filepath.Join(t.TempDir(), "hero.prg")
	s.disp.Do(ide.CmdGfxExportPRG)
	s.gfx.ask.submit(outside)
	if exists(outside) || s.modal != nil || !strings.Contains(s.status, s.tr.T("err_file_outside_project")) {
		t.Fatalf("outside: written %v, status %q", exists(outside), s.status)
	}
	inside := filepath.Join(root, "build", "hero.prg")
	s.disp.Do(ide.CmdGfxExportPRG)
	s.gfx.ask.submit(inside)
	if !exists(inside) {
		t.Fatalf("inside not written; status %q", s.status)
	}
}
