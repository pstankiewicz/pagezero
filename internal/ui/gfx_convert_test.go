package ui

import (
	"path/filepath"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/source"
	"pagezero/internal/ide"
)

func TestConvertCommandOpensTheOtherModeInANewTab(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	if h.s.cmdEnabled(ide.CmdGfxConvertFLI) {
		t.Fatal("convert enabled without a picture")
	}
	h.s.disp.Do(ide.CmdGfxNewFLI)
	answer(t, h, "afli")
	first := h.s.curGfx()
	if first == nil || !h.s.cmdEnabled(ide.CmdGfxConvertFLI) {
		t.Fatal("no AFLI picture or convert disabled")
	}
	h.s.disp.Do(ide.CmdGfxConvertFLI)
	answer(t, h, "ifli")
	second := h.s.curGfx()
	if second == first || second.ed.Model().(*gfx.FLI).Mode() != gfx.IFLI {
		t.Fatal("no IFLI tab")
	}
	if first.ed.Model().(*gfx.FLI).Mode() != gfx.AFLI {
		t.Fatal("the source picture changed")
	}
	if h.s.status == "" {
		t.Fatal("no report")
	}
	// A bitmap is not converted by this command.
	h.s.disp.Do(ide.CmdGfxNewTiles)
	h.s.gfx.ask.submit("2x2 5x3")
	if h.s.cmdEnabled(ide.CmdGfxConvertFLI) {
		t.Fatal("convert enabled for a tile project")
	}
}

func TestNewPicturesAreAskedAboutOnExit(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	for _, c := range []struct {
		cmd  ide.Command
		word string
	}{{ide.CmdGfxNewFLI, "nufli"}, {ide.CmdGfxNewFLI, "ifli"}} {
		h.s.disp.Do(c.cmd)
		answer(t, h, c.word)
		g := h.s.curGfx()
		if g == nil || !h.s.needsSave(h.s.fgroup().cur()) {
			t.Fatalf("%s: an unsaved new picture needs no save", c.word)
		}
	}
	h.s.disp.Do(ide.CmdGfxNewTiles)
	h.s.gfx.ask.submit("2x2 5x3")
	if len(h.s.unsavedNames()) < 3 {
		t.Fatalf("unsaved: %v", h.s.unsavedNames())
	}
}

func TestEditDataInSourceOpensOwnFormats(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n"})
	tilesFile(t, root)
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	h.waitFor("project", func() bool { return h.s.ws.Project != nil })
	h.s.editBinary(h.s.cur, source.BinaryRef{Path: "level.ctm", Size: -1})
	g := h.s.curGfx()
	if g == nil || g.ed.Model().(*gfx.TileMap) == nil {
		t.Fatalf("no tile project; status %q", h.s.status)
	}
}
