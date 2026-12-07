package ui

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/gfxfile"
	"pagezero/internal/ide"
)

func tilesFile(t *testing.T, dir string) string {
	t.Helper()
	m, err := gfx.NewTileMap(gfx.TileHires, 2, 2, 6, 4)
	if err != nil {
		t.Fatal(err)
	}
	b, err := gfxfile.WriteCTM(m)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "level.ctm")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSameAssetInTwoGroupsHasTwoViews(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	h.s.openGfxFile(tilesFile(t, root))
	gt := h.s.curGfx()
	if gt == nil {
		t.Fatalf("no tile editor; status %q", h.s.status)
	}
	h.s.disp.Do(ide.CmdViewSplitRight)
	h.frame()
	groups := h.s.groups()
	if len(groups) != 2 {
		t.Fatalf("%d groups", len(groups))
	}
	var first, second *group
	for _, g := range groups {
		if g.indexOfGfx(gt) >= 0 {
			first = g
		} else {
			second = g
		}
	}
	if first == nil || second == nil {
		t.Fatal("the groups are not as expected")
	}
	h.s.openGfxIn(second, gt)
	h.frame()
	v2 := second.cur().view()
	v1 := first.tabs[first.indexOfGfx(gt)].view()
	if v1 == v2 || v1.Model() != v2.Model() {
		t.Fatal("two groups must have two views of one model")
	}
	// Each group has its own state; the focused group decides what the menu
	// acts on.
	v2.SetTool(3)
	if v1.CurrentTool() == 3 {
		t.Fatal("tool shared between groups")
	}
	h.s.focusGroup(second)
	if h.s.curView() != v2 || h.s.curGfx() != gt {
		t.Fatal("curView does not follow the focused group")
	}
	h.s.focusGroup(first)
	if h.s.curView() != v1 {
		t.Fatal("curView does not follow the focused group")
	}
	// An edit in one view shows in the other and is one asset: one tab of
	// the asset closes without asking for the asset.
	m := gt.ed.Model().(*gfx.TileMap)
	v2.AddChar()
	if m.UndoDepth() != 1 || !gt.ed.Modified() {
		t.Fatal("the edit did not reach the shared model")
	}
	h.s.dropTab(second, second.indexOfGfx(gt))
	h.frame()
	if h.s.curGfx() == nil && len(h.s.gfx.tabs) != 1 {
		t.Fatal("the asset went away with one of its views")
	}
	found := false
	for _, x := range h.s.gfx.tabs {
		found = found || x == gt
	}
	if !found {
		t.Fatal("the asset is gone though a tab still shows it")
	}
}

func TestGroupAtFindsTheGroupUnderThePoint(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	h.s.disp.Do(ide.CmdViewSplitRight)
	h.frame()
	gs := h.s.groups()
	if len(gs) != 2 {
		t.Fatal("no split")
	}
	for _, g := range gs {
		c := g.orgPx.Add(g.sizePx.Div(2))
		if h.s.groupAt(c) != g {
			t.Fatalf("group at %v", c)
		}
	}
	if h.s.groupAt(image.Pt(-5, -5)) != nil {
		t.Fatal("a group outside the window")
	}
	// A tab dropped on the other group shows its document there.
	h.s.showTabIn(gs[1], gs[0].cur())
	if gs[1].indexOfDoc(gs[0].cur().od) < 0 {
		t.Fatal("the tab was not shown in the other group")
	}
}

func TestGraphicsExportAndNewCommands(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	for _, c := range []ide.Command{ide.CmdGfxExportPRG, ide.CmdGfxExportC, ide.CmdGfxExportBins} {
		if h.s.cmdEnabled(c) {
			t.Fatalf("%s enabled without a graphics tab", c)
		}
	}
	h.s.disp.Do(ide.CmdGfxNewTiles)
	h.s.gfx.ask.submit("2x2 5x3")
	gt := h.s.curGfx()
	if gt == nil || gt.ed.Model().(*gfx.TileMap).Tiles() != 1 {
		t.Fatalf("no new project; status %q", h.s.status)
	}
	if !h.s.cmdEnabled(ide.CmdGfxExportBins) || h.s.cmdEnabled(ide.CmdGfxExportC) {
		t.Fatal("export commands do not follow the kind")
	}
	h.s.disp.Do(ide.CmdGfxExportBins)
	h.s.gfx.ask.submit("out/lvl")
	h.s.disp.Do(ide.CmdGfxExportBins)
	h.s.gfx.ask.submit("lvl")
	if b, err := os.ReadFile(filepath.Join(root, "lvl_map.bin")); err != nil || len(b) != 15 {
		t.Fatalf("map.bin: %d bytes, %v", len(b), err)
	}
	h.s.disp.Do(ide.CmdGfxExportPRG)
	h.s.gfx.ask.submit("lvl.prg")
	if b, err := os.ReadFile(filepath.Join(root, "lvl.prg")); err != nil || len(b) < 1000 {
		t.Fatalf("prg: %d bytes, %v (status %q)", len(b), err, h.s.status)
	}
	h.s.disp.Do(ide.CmdGfxNewTiles)
	h.s.gfx.ask.submit("nonsense")
	if h.s.status == "" {
		t.Fatal("a bad size was not explained")
	}

	// The new FLI picture asks for the mode.
	h.s.disp.Do(ide.CmdGfxNewFLI)
	answer(t, h, "ifli")
	if g := h.s.curGfx(); g == nil || g.ed.Model().(*gfx.FLI).Mode() != gfx.IFLI {
		t.Fatal("no IFLI picture")
	}
	h.s.disp.Do(ide.CmdGfxNewFLI)
	answer(t, h, "nufli")
	if g := h.s.curGfx(); g == nil || g.ed.Model().(*gfx.NUFLI) == nil {
		t.Fatal("no NUFLI picture")
	}
	h.s.disp.Do(ide.CmdGfxExportPRG)
	h.s.gfx.ask.submit("nuf.prg")
	if b, err := os.ReadFile(filepath.Join(root, "nuf.prg")); err != nil || len(b) < 20000 {
		t.Fatalf("nufli prg: %d bytes, %v", len(b), err)
	}
}
