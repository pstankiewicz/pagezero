package ui

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/ide"
	"pagezero/internal/ui/gfxed"
)

// TestGraphicsScreenshots renders the tile/map editor, the FLI and NUFLI
// editors, the multiplexer panel and a split view of one asset with
// synthetic data. It runs only with PZ_SHOTS=<dir>.
func TestGraphicsScreenshots(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	root := writeProject(t, map[string]string{"a.asm": "; demo\n\tnop\n"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.size = image.Pt(1280, 800)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })

	// Tile/map project: bricks and stripes, a small level.
	m, _ := gfx.NewTileMap(gfx.TileMulti, 3, 3, 24, 12)
	for i := 0; i < 11; i++ {
		_, _ = m.AddChar()
	}
	for c := 0; c < m.Chars(); c++ {
		var g [8]byte
		for y := range g {
			g[y] = byte(0x1B<<(c%3)) ^ byte(y*c*17)
		}
		_ = m.SetGlyph(c, g)
		_ = m.SetCharAttr(c, byte(8+c%7))
	}
	_ = m.SetMethod(gfx.ColourPerChar)
	for i := 0; i < 5; i++ {
		_, _ = m.AddTile()
	}
	for tile := 0; tile < m.Tiles(); tile++ {
		for k := 0; k < 9; k++ {
			_ = m.SetTileCell(tile, k%3, k/3, (tile*3+k)%m.Chars())
		}
	}
	for y := 0; y < 12; y++ {
		for x := 0; x < 24; x++ {
			_ = m.SetMapCell(x, y, (x/2+y/3)%m.Tiles())
		}
	}
	m.ClearHistory()
	ed, err := gfxed.NewEditor(h.s.tr, m)
	if err != nil {
		t.Fatal(err)
	}
	ed.Name = "level.ctm"
	ed.SetChar(3)
	ed.SelectTile(2)
	h.s.addGfx(ed)
	h.frame()
	h.frame()
	h.shot(t, dir, "gfx-tiles.png")

	// The map tools: a selection with the rectangle tool, a copied area.
	ed.SetMapTool(gfxed.MapSelect)
	ed.SelectMapCells(image.Rect(2, 2, 8, 6))
	ed.CopyMap()
	ed.SetTileTag(3)
	ed.SetTileName("brick")
	ed.SetMapZoom(3)
	h.frame()
	h.frame()
	h.shot(t, dir, "gfx-tiles-tools.png")

	// The tile sheet with a range selected, the screen frame over the map
	// and the New Tile/Map Project question with its presets.
	ed.SetMapTool(gfxed.MapPaint)
	ed.SetMapZoom(2)
	ed.SelectTileRange(1, 3)
	ed.SetFrame(1)
	h.frame()
	h.frame()
	h.shot(t, dir, "gfx-tiles-sheet.png")
	h.s.disp.Do(ide.CmdGfxNewTiles)
	h.frame()
	h.frame()
	h.shot(t, dir, "gfx-new-tiles.png")
	h.s.closeAsk()

	// IFLI picture with coloured bands, the blend view.
	h.s.disp.Do(ide.CmdGfxNewFLI)
	answer(t, h, "ifli")
	h.s.closeAsk()
	gt := h.s.curGfx()
	fl := gt.ed.Model().(*gfx.FLI)
	for fr := 0; fr < 2; fr++ {
		fl.SetFrame(fr)
		for y := 0; y < 200; y += 1 {
			for x := 12; x < 160; x++ {
				_ = fl.Set(x, y, 2+(x/20+y/14+fr*3)%6)
			}
		}
	}
	fl.SetFrame(0)
	gt.ed.Name = "demo.gun"
	gt.ed.SetFLIPreview(gfxed.FLIBlend)
	h.frame()
	h.frame()
	h.shot(t, dir, "gfx-ifli.png")

	// The same picture converted to FLI: a new tab with the marked cells.
	h.s.disp.Do(ide.CmdGfxConvertFLI)
	answer(t, h, "nufli")
	h.s.closeAsk()
	h.frame()
	h.frame()
	h.shot(t, dir, "gfx-convert.png")

	// The import dialog with its ten targets, converting to IFLI.
	pic := filepath.Join(root, "stripes.png")
	writeStripes(t, pic)
	h.s.startImport()
	d := h.s.gfx.imp
	d.target = 8
	h.s.loadImage(pic)
	h.waitFor("picture", func() bool {
		h.s.pollImport(d)
		return d.img != nil
	})
	h.s.runImport()
	h.waitFor("conversion", func() bool {
		h.s.pollImport(d)
		return d.res != nil && !d.busy
	})
	h.frame()
	h.frame()
	h.shot(t, dir, "gfx-import.png")
	h.s.cancelImport()

	// NUFLI.
	h.s.disp.Do(ide.CmdGfxNewFLI)
	answer(t, h, "nufli")
	h.s.closeAsk()
	h.s.curGfx().ed.Name = "demo.nuf"
	h.frame()
	h.frame()
	h.shot(t, dir, "gfx-nufli.png")

	// Sprites with the multiplexer panel.
	ss := gfx.NewSpriteSet(3)
	for i := 0; i < 3; i++ {
		sp := ss.Sprite(i)
		_ = sp.SetColour(uint8(2 + i*3))
		for y := 2; y < 19; y++ {
			for x := 4 + i; x < 20-i; x++ {
				if (x+y)%3 != 0 {
					_ = sp.Set(x, y, 1)
				}
			}
		}
	}
	ss.ClearHistory()
	sed, _ := gfxed.NewEditor(h.s.tr, ss)
	sed.Name = "ships.spd"
	for i := 0; i < 14; i++ {
		sed.MuxAdd(i%3, 70+i*3+(i%4)*2)
	}
	sed.SetMuxOpen(true)
	sed.MuxSelectLine(100)
	h.s.addGfx(sed)
	h.frame()
	h.frame()
	h.shot(t, dir, "gfx-mux.png")

	// The same asset in two groups, each with its own view.
	h.s.disp.Do(ide.CmdViewSplitRight)
	h.frame()
	var gts *gfxTab
	for _, x := range h.s.gfx.tabs {
		if x.ed == sed {
			gts = x
		}
	}
	for _, g := range h.s.groups() {
		if g.indexOfGfx(gts) < 0 {
			h.s.openGfxIn(g, gts)
		}
	}
	for _, g := range h.s.groups() {
		if tb := g.cur(); tb != nil && tb.gt != nil && tb.view() != gts.ed {
			tb.view().SetMuxOpen(false)
			tb.view().SetZoom(6)
			tb.view().SetSprite(1)
		}
	}
	h.frame()
	h.frame()
	h.shot(t, dir, "gfx-split.png")
}
