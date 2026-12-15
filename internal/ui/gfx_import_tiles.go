package ui

import (
	"context"
	"image"
	"path/filepath"
	"strings"

	"pagezero/internal/c64/screen"
	"pagezero/internal/gfx"
	"pagezero/internal/gfx/convert"
	"pagezero/internal/ui/gfxed"
)

// Import of a picture into a tile/map project: the picture is converted as a
// bitmap (hires or multicolour, with the palette, dithering and fit chosen in
// the dialog), cut into characters, and the characters and tiles that are the
// same are kept once (see gfx.TileMap.ImportPicture). The dialog builds the
// project in a scratch model to show the result and the counts; Apply does the
// same on the project of the tab, as one undo step, or makes a new project.

// tileParams are the settings of the tile project the picture goes into.
type tileParams struct {
	tw, th, method int // tile size (0 for no tile system) and colouring method
}

// defaultTileParams are the tiles of a project made from a picture.
var defaultTileParams = tileParams{tw: 2, th: 2, method: gfx.ColourPerChar}

// tilesResult is a converted picture for a tile project.
type tilesResult struct {
	pix  []uint8 // 320x200 colour indexes
	opts gfx.TileImportOptions
	rep  gfx.TileImportReport
}

// tileImportParams returns the tile settings of the project in the tab that is
// shown, or the defaults.
func (s *state) tileImportParams() tileParams {
	tp := defaultTileParams
	if t := s.curGfx(); t != nil && t.ed.Kind == gfxed.KindTiles {
		tm := t.ed.Model().(*gfx.TileMap)
		tp = tileParams{method: tm.Method()}
		if tm.TileSystem() {
			tp.tw, tp.th = tm.TileSize()
		}
	}
	return tp
}

// convertTiles converts the picture and builds the project from it in a
// scratch model.
func convertTiles(ctx context.Context, img image.Image, t impTarget, o convert.Options, tp tileParams) *importResult {
	res := &importResult{}
	var r *convert.BitmapResult
	var err error
	if t.multi {
		r, err = convert.ConvertMulticolourBitmap(ctx, img, o)
	} else {
		r, err = convert.ConvertHiresBitmap(ctx, img, o)
	}
	if err != nil {
		res.err = err
		return res
	}
	bm, err := gfx.NewBitmapFrom(t.multi, r.Bitmap.Bitmap[:], r.Bitmap.Screen[:], r.Bitmap.Colour[:], 14, r.Bitmap.Background)
	if err != nil {
		res.err = err
		return res
	}
	pal := o.Palette
	if pal == nil {
		pal = &screen.Pepto
	}
	// The background of a multicolour bitmap is the one the converter chose;
	// a hires picture has none, so the project takes the most used colour.
	opts := gfx.TileImportOptions{Multi: t.multi, Pal: gfxed.ImportPalette(pal),
		FixedBackground: o.FixedBackground, Background: o.Background}
	pix := gfxed.BitmapColours(bm)
	m, rep, err := gfxed.NewTilesFromPicture(pix, 320, 200, tp.tw, tp.th, tp.method, opts)
	if err != nil {
		res.err = err
		return res
	}
	res.errv = r.Error
	res.tiles = &tilesResult{pix: pix, opts: opts, rep: rep}
	res.preview = renderTilesPreview(m, pal)
	return res
}

// renderTilesPreview draws the top left 320x200 pixels of the map.
func renderTilesPreview(m *gfx.TileMap, pal *screen.Palette) *image.NRGBA {
	mw, mh := m.MapSize()
	pix, w, h := m.RenderMap(0, 0, mw, mh)
	out := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	for y := 0; y < min(h, 200); y++ {
		for x := 0; x < min(w, 320); x++ {
			out.SetNRGBA(x, y, pal[pix[y*w+x]&15])
		}
	}
	return out
}

// applyTilesImport puts a converted picture into the project of the tab, or
// into a new project.
func (s *state) applyTilesImport(res *importResult, path string) {
	tr := res.tiles
	if cur := s.curGfx(); cur != nil && cur.ed.Kind == gfxed.KindTiles {
		rep, err := cur.ed.ImportPicture(tr.pix, 320, 200, tr.opts)
		if err != nil {
			s.status = s.tr.TF("gfx_import_failed", map[string]any{"Err": s.osErrText(err)})
			return
		}
		s.status = gfxed.ImportSummary(s.tr, rep)
		return
	}
	tp := defaultTileParams
	m, rep, err := gfxed.NewTilesFromPicture(tr.pix, 320, 200, tp.tw, tp.th, tp.method, tr.opts)
	if err != nil {
		s.status = s.tr.TF("gfx_import_failed", map[string]any{"Err": s.osErrText(err)})
		return
	}
	ed, err := gfxed.NewEditor(s.tr, m)
	if err != nil {
		s.status = s.tr.TF("gfx_import_failed", map[string]any{"Err": s.osErrText(err)})
		return
	}
	ed.Name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	s.addGfx(ed)
	s.status = gfxed.ImportSummary(s.tr, rep)
}
