package ui

import (
	"path/filepath"
	"testing"

	"pagezero/internal/gfx/source"
)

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
