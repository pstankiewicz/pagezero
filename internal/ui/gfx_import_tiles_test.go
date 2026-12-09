package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/ui/gfxed"
)

// writeMotifs writes a synthetic picture: a few small motifs repeated on a
// black ground, so that characters and tiles repeat.
func writeMotifs(t *testing.T, path string) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	black, white, red := color.NRGBA{0, 0, 0, 255}, color.NRGBA{255, 255, 255, 255}, color.NRGBA{136, 0, 0, 255}
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			c := black
			px, py := x%16, y%16
			switch (x/16 + 2*(y/16)) % 3 {
			case 1:
				if px >= 4 && px < 12 && py >= 4 && py < 12 {
					c = white
				}
			case 2:
				if (px/4+py/4)%2 == 0 {
					c = red
				}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	writePNG(t, path, img)
}

func writeNoise(t *testing.T, path string) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	r := rand.New(rand.NewSource(5))
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			c := color.NRGBA{0, 0, 0, 255}
			if r.Intn(2) == 0 {
				c = color.NRGBA{255, 255, 255, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	writePNG(t, path, img)
}

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runTilesImport(t *testing.T, h *harness, pic string, target int) *importDlg {
	t.Helper()
	h.s.startImport()
	d := h.s.gfx.imp
	if d == nil {
		t.Fatal("no import dialog")
	}
	if target >= 0 {
		d.target = target
	}
	h.s.loadImage(pic)
	h.waitFor("conversion", func() bool {
		h.s.pollImport(d)
		return d.res != nil && !d.busy
	})
	if d.res.err != nil {
		t.Fatal(d.res.err)
	}
	return d
}

func TestImportIntoTileProjectIsOneUndoStep(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "\trts\n"})
	pic := filepath.Join(root, "motifs.png")
	writeMotifs(t, pic)
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })

	ed, err := gfxed.NewTiles(h.s.tr, gfx.TileHires, 2, 2, 20, 13)
	if err != nil {
		t.Fatal(err)
	}
	h.s.addGfx(ed)
	blank := ed.Bytes(gfx.PartData)

	h.s.startImport()
	if tg := h.s.gfx.imp.target; tg != 10 {
		t.Fatalf("target %d, want the hires tiles of the open project", tg)
	}
	h.s.cancelImport()

	d := runTilesImport(t, h, pic, -1)
	rep := d.res.tiles.rep
	if rep.Chars < 2 || rep.Chars > 40 || rep.Tiles < 2 || rep.Tiles >= 20*13/2 || rep.Over {
		t.Fatalf("report %+v", rep)
	}
	if d.res.preview == nil {
		t.Fatal("no preview")
	}
	h.s.applyImport()
	if h.s.gfx.imp != nil {
		t.Fatal("dialog still open")
	}
	tm := ed.Model().(*gfx.TileMap)
	if tm.Chars() != rep.Chars || tm.Tiles() != rep.Tiles {
		t.Fatalf("project has %d chars %d tiles, dialog said %+v", tm.Chars(), tm.Tiles(), rep)
	}
	if mw, mh := tm.MapSize(); mw != rep.MapW || mh != rep.MapH {
		t.Fatalf("map %dx%d, report %+v", mw, mh, rep)
	}
	if !ed.Undo() {
		t.Fatal("no undo step")
	}
	if !bytes.Equal(ed.Bytes(gfx.PartData), blank) || tm.Tiles() != 1 {
		t.Fatal("one undo did not revert the import")
	}
	if ed.Undo() {
		t.Fatal("the import took more than one undo step")
	}
}

func TestImportMakesNewTileProjectAndWarnsOverLimit(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "\trts\n"})
	pic := filepath.Join(root, "noise.png")
	writeNoise(t, pic)
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })

	n := len(h.s.gfx.tabs)
	d := runTilesImport(t, h, pic, 11)
	rep := d.res.tiles.rep
	if !rep.Over || rep.Chars <= 256 {
		t.Fatalf("report %+v: noise must need more than 256 characters", rep)
	}
	h.s.applyImport()
	if len(h.s.gfx.tabs) != n+1 {
		t.Fatalf("%d tabs, want a new one", len(h.s.gfx.tabs))
	}
	tab := h.s.curGfx()
	if tab == nil || tab.ed.Kind != gfxed.KindTiles {
		t.Fatal("no tile project")
	}
	tm := tab.ed.Model().(*gfx.TileMap)
	if tm.Mode() != gfx.TileMulti || tm.Chars() != rep.Chars {
		t.Fatalf("mode %d, %d chars, report %+v", tm.Mode(), tm.Chars(), rep)
	}
	if h.s.status == "" || !bytes.Contains([]byte(h.s.status), []byte("256")) {
		t.Fatalf("status %q does not warn about 256 characters", h.s.status)
	}
}
