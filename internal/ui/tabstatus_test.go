package ui

import (
	"path/filepath"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/ui/gfxed"
)

// A message about what an import or conversion did to one tab goes when
// another tab is shown (audit 60c, B4); other messages stay.
func TestTabStatusGoesWithTheTab(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "; demo\n\tnop\n"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	ss := gfx.NewSpriteSet(1)
	ed, _ := gfxed.NewEditor(h.s.tr, ss)
	h.s.addGfx(ed)
	g := h.s.groups()[0]
	other := (g.active + 1) % len(g.tabs)

	h.s.tabStatus("Converted")
	h.s.activate(g, other)
	if h.s.status != "" {
		t.Errorf("status after a tab switch = %q, want it cleared", h.s.status)
	}
	h.s.status = "Build failed"
	h.s.activate(g, (other+1)%len(g.tabs))
	if h.s.status != "Build failed" {
		t.Errorf("an unrelated status was cleared: %q", h.s.status)
	}
}
