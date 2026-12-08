package ui

import (
	"os"

	"pagezero/internal/ide"
	"pagezero/internal/project"
	"path/filepath"
	"testing"

	"pagezero/internal/gfx/source"
)

// TestExportTilesDialogWritesEntryAndFiles drives the export dialog: a button
// changes the layout, Enter exports and the project file gets its entry.
func TestExportTilesDialogWritesEntryAndFiles(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"t\"\n[[targets]]\nsources = [\"a.asm\"]\n",
		"a.asm":         "nop\n",
	})
	ctm := tilesFile(t, root)
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	h.waitFor("project", func() bool { return h.s.ws.Project != nil })
	h.s.openGfxFile(ctm)
	h.s.disp.Do(ide.CmdGfxExportBins)
	a := h.s.gfx.ask
	if a == nil || len(a.buttons) != 4 {
		t.Fatalf("no export dialog: %+v", a)
	}
	a.buttons[0].act() // map: columns
	a = h.s.gfx.ask
	a.ed.SetText("gfx/lv")
	a.submit("gfx/lv")
	p, err := project.Load(root)
	if err != nil || len(p.Tiles) != 1 {
		t.Fatalf("%v %+v (status %q)", err, p.Tiles, h.s.status)
	}
	if e := p.Tiles[0]; e.File != "level.ctm" || e.Out != "gfx/lv" || e.Map != "columns" || e.Include != "acme" {
		t.Errorf("%+v", e)
	}
	for _, n := range []string{"gfx/lv_map.bin", "gfx/lv_chars.bin", "gfx/lv.inc"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(n))); err != nil {
			t.Errorf("%s: %v", n, err)
		}
	}
	// A path that leaves the project is refused and writes nothing.
	h.s.disp.Do(ide.CmdGfxExportBins)
	h.s.gfx.ask.submit("../outside")
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "outside_map.bin")); err == nil {
		t.Error("a file was written outside the project")
	}
}

// TestF4OnGeneratedTilePartOpensTheCTM checks that !binary on a part of a
// tile export opens the CharPad project it comes from: through the [[tiles]]
// entry, and by the naming convention without one.
func TestF4OnGeneratedTilePartOpensTheCTM(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml":   "name = \"t\"\n[[targets]]\nsources = [\"a.asm\"]\n[[tiles]]\nfile = \"level.ctm\"\nout = \"gfx/lv\"\n",
		"a.asm":           "nop\n",
		"gfx/lv_map.bin":  "\x00\x01\x02",
		"level_chars.bin": "\x00\x00\x00\x00\x00\x00\x00\x00",
	})
	ctm := tilesFile(t, root)
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	h.waitFor("project", func() bool { return h.s.ws.Project != nil })
	for _, ref := range []string{"gfx/lv_map.bin", "level_chars.bin"} {
		h.s.editBinary(h.s.cur, source.BinaryRef{Path: ref, Size: -1})
		g := h.s.curGfx()
		if g == nil || g.ed.File.Path != ctm {
			t.Fatalf("%s: no CharPad project opened; status %q", ref, h.s.status)
		}
	}
}
