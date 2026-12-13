package ui

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/gfx"
)

// writeSheet writes a sheet of cols x rows cells of 24x21 pixels with gap
// pixels between them and off before the first. Every cell but the blank ones
// (listed) has a white bar of a different width on a black ground.
func writeSheet(t *testing.T, path string, cols, rows, off, gap int, blank map[int]bool) {
	t.Helper()
	w, h := off+cols*(24+gap), off+rows*(21+gap)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		if i%4 == 3 {
			img.Pix[i] = 255
		}
	}
	for n := 0; n < cols*rows; n++ {
		if blank[n] {
			continue
		}
		x0, y0 := off+(n%cols)*(24+gap), off+(n/cols)*(21+gap)
		for y := 4; y < 17; y++ {
			for x := 2; x < 2+n+3 && x < 22; x++ {
				img.SetNRGBA(x0+x, y0+y, color.NRGBA{255, 255, 255, 255})
			}
		}
	}
	writePNG(t, path, img)
}

func toastLabels(s *state) (out []string) {
	for _, tt := range s.toasts.list {
		for _, a := range tt.acts {
			out = append(out, a.label)
		}
	}
	return out
}

func TestImportSettingsAreRememberedForTheSession(t *testing.T) {
	h, root := gfxExportWindow(t)
	pic := filepath.Join(root, "stripes.png")
	writeStripes(t, pic)
	h.s.startImport()
	d := h.s.gfx.imp
	h.s.loadImage(pic)
	h.waitFor("picture", func() bool { h.s.pollImport(d); return d.img != nil })
	d.target, d.pal, d.dither, d.fit, d.sheetOff, d.sheetGap = 3, 1, 2, 1, 5, 2
	d.fixedBg, d.bg = true, 6
	h.s.runImport()
	h.s.cancelImport()

	h.s.startImport()
	n := h.s.gfx.imp
	if n.target != 3 || n.pal != 1 || n.dither != 2 || n.fit != 1 || n.sheetOff != 5 || n.sheetGap != 2 || !n.fixedBg || n.bg != 6 {
		t.Fatalf("the settings were not kept: %+v", n)
	}
}

func TestImportedSpriteOpensTheSaveStripAndOffersBinary(t *testing.T) {
	h, root := gfxExportWindow(t)
	pic := filepath.Join(root, "ship.png")
	writeStripes(t, pic)
	d := runTilesImport(t, h, pic, 2)
	h.s.applyImport()
	if d != nil && h.s.gfx.imp != nil {
		t.Fatal("dialog still open")
	}
	a := h.s.gfx.ask
	if a == nil || a.ed.Text() != "assets/ship.spd" {
		t.Fatalf("the Save strip is not prefilled: %+v", a)
	}
	a.submit(a.ed.Text())
	if _, err := os.Stat(filepath.Join(root, "assets", "ship.spd")); err != nil {
		t.Fatalf("not saved: %v (%q)", err, h.s.status)
	}
	if h.s.gfx.lastExport != filepath.Join(root, "assets", "ship.spd") {
		t.Fatalf("lastExport %q", h.s.gfx.lastExport)
	}
	found := false
	for _, l := range toastLabels(h.s) {
		found = found || l == h.s.tr.T("gfx_act_binary")
	}
	if !found {
		t.Fatal("no Insert !binary offer after the save")
	}
}

func TestSheetGrid(t *testing.T) {
	for _, c := range []struct{ w, h, off, gap, cols, rows int }{
		{24, 21, 0, 0, 1, 1},
		{100, 10, 0, 0, 4, 1}, // smaller than a row of cells still gives one
		{72, 42, 0, 0, 3, 2},
		{80, 46, 2, 2, 3, 2},
		{10, 10, 0, 0, 1, 1},
		{10, 10, 30, 0, 1, 1},
		{24 * 30, 21 * 30, 0, 0, 30, 8}, // capped at 256 sprites
	} {
		cols, rows := sheetGrid(c.w, c.h, c.off, c.gap)
		if cols != c.cols || rows != c.rows {
			t.Errorf("%+v: got %dx%d", c, cols, rows)
		}
	}
}

func TestImportSpriteSheetIsCutIntoFrames(t *testing.T) {
	h, root := gfxExportWindow(t)
	pic := filepath.Join(root, "walk.png")
	// 3x2 cells with 2 pixels of gap and 3 of offset; the last cell is blank.
	writeSheet(t, pic, 3, 2, 3, 2, map[int]bool{5: true})
	h.s.startImport()
	d := h.s.gfx.imp
	d.target, d.sheetOff, d.sheetGap = 12, 3, 2
	h.s.loadImage(pic)
	h.waitFor("conversion", func() bool { h.s.pollImport(d); return d.res != nil && !d.busy })
	if d.res.err != nil || len(d.res.sheet) != 5 || d.res.cols != 3 || d.res.rows != 2 {
		t.Fatalf("sheet: %d frames, %dx%d, %v", len(d.res.sheet), d.res.cols, d.res.rows, d.res.err)
	}
	h.s.applyImport()
	ss, ok := h.s.curGfx().ed.Model().(*gfx.SpriteSet)
	if !ok || ss.Len() != 5 {
		t.Fatalf("the editor holds %v", h.s.curGfx().ed.Model())
	}
	// The bars grow from frame to frame, so the frames differ.
	seen := map[[63]byte]bool{}
	for i := 0; i < ss.Len(); i++ {
		var b [63]byte
		copy(b[:], ss.Sprite(i).Bytes())
		seen[b] = true
	}
	if len(seen) != 5 {
		t.Fatalf("%d different frames, want 5", len(seen))
	}
	if h.s.gfx.ask == nil || h.s.gfx.ask.ed.Text() != "assets/walk.spd" {
		t.Fatal("no Save strip for the sheet")
	}
}

func TestImportedBitmapIsSavedAndShownInVICE(t *testing.T) {
	h, root := gfxExportWindow(t)
	pic := filepath.Join(root, "logo.png")
	writeStripes(t, pic)
	runTilesImport(t, h, pic, 1) // multicolour bitmap
	h.s.applyImport()
	a := h.s.gfx.ask
	if a == nil || a.ed.Text() != "assets/logo.koa" {
		t.Fatalf("Save strip %+v", a)
	}
	a.submit(a.ed.Text())
	var show func()
	for _, tt := range h.s.toasts.list {
		for _, ac := range tt.acts {
			if ac.label == h.s.tr.T("gfx_act_show") {
				show = ac.act
			}
		}
	}
	if show == nil {
		t.Fatalf("no Show in VICE action: %v", toastLabels(h.s))
	}
	if _, err := os.Stat(filepath.Join(root, "assets", "logo.koa")); err != nil {
		t.Fatalf("picture not saved: %v", err)
	}
	show()
	b, err := os.ReadFile(filepath.Join(root, "build", "logo-view.prg"))
	if err != nil || len(b) < 1000 {
		t.Fatalf("program not written: %d bytes, %v", len(b), err)
	}

	// A hires bitmap is an Art Studio file.
	pic2 := filepath.Join(root, "hi.png")
	writeStripes(t, pic2)
	runTilesImport(t, h, pic2, 0)
	h.s.applyImport()
	if a := h.s.gfx.ask; a == nil || a.ed.Text() != "assets/hi.art" {
		t.Fatalf("hires Save strip %+v", a)
	}
}
