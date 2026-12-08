package gfxed

import (
	"errors"

	"pagezero/internal/c64/screen"
	"pagezero/internal/gfx"
)

// Picture import and change of the tile size of a tile/map project.

// importPalette is the colours the import matches against, as RGB.
func importPalette(p *screen.Palette) *[16][3]uint8 {
	if p == nil {
		return nil
	}
	var out [16][3]uint8
	for i, c := range p {
		out[i] = [3]uint8{c.R, c.G, c.B}
	}
	return &out
}

// ImportPicture replaces the characters, tiles and map with the picture pix
// (w x h colour indexes, a multicolour picture with doubled pixels). The
// characters and tiles that come out the same are kept once; the status bar
// says how many characters and tiles the project has now, and warns when
// there are more characters than a screen addresses. It is one undo step.
func (e *Editor) ImportPicture(pix []uint8, w, h int, o gfx.TileImportOptions) (gfx.TileImportReport, error) {
	var rep gfx.TileImportReport
	if e.Kind != KindTiles {
		return rep, errors.New("not a tile project")
	}
	var ierr error
	e.assign(func() error {
		if o.Pal == nil {
			o.Pal = importPalette(e.pal)
		}
		rep, ierr = e.tm.ImportPicture(pix, w, h, o)
		return ierr
	})
	if ierr != nil {
		return rep, ierr
	}
	t := &e.tiles
	t.char, t.tile, t.mapX, t.mapY = 0, 0, 0, 0
	t.anchor, t.mapSel, t.optPlan, t.sizePlan = -1, nil, nil, nil
	t.clamp(e.tm)
	e.msg = ImportSummary(e.tr, rep)
	return rep, nil
}

// ImportSummary says what an import made, with the warning for more
// characters than a screen addresses.
func ImportSummary(tr Translator, rep gfx.TileImportReport) string {
	data := map[string]any{"Chars": rep.Chars, "Tiles": rep.Tiles, "W": rep.MapW, "H": rep.MapH}
	msg := tr.TF("gfx_tm_imp_done", data)
	if rep.Tiles == 0 {
		msg = tr.TF("gfx_tm_imp_done_nt", data)
	}
	if rep.Over {
		msg += " " + tr.TF("gfx_tm_imp_warn", map[string]any{"N": rep.Chars, "Limit": rep.CharLimit})
	}
	return msg
}

// SetTileSize changes the size of the tiles. The first call only asks (the
// status bar says what would happen); the same call again, when nothing
// changed meanwhile, does it as one undo step. See gfx.TileMap.ChangeTileSize.
func (e *Editor) SetTileSize(w, h int) {
	t := &e.tiles
	if t.sizePlan != nil && *t.sizePlan == [2]int{w, h} && t.sizeGens == e.tm.Gens() {
		e.SetTileSizeNow(w, h)
		return
	}
	t.sizePlan = nil
	e.rev++
	if !e.tm.TileSystem() {
		e.msg = e.tr.T("gfx_tm_tsize_none")
		return
	}
	if ow, oh := e.tm.TileSize(); ow == w && oh == h {
		e.msg = e.tr.T("gfx_tm_tsize_same")
		return
	}
	rep, err := e.tm.PlanTileSize(w, h)
	if err != nil {
		e.refuse(err)
		return
	}
	t.sizePlan, t.sizeGens = &[2]int{w, h}, e.tm.Gens()
	e.msg = e.tr.TF("gfx_tm_tsize_ask", sizeArgs(rep))
}

// TileSizePending reports that the question about a tile size was asked and
// waits for the second call.
func (e *Editor) TileSizePending() bool {
	return e.tiles.sizePlan != nil && e.tiles.sizeGens == e.tm.Gens()
}

// SetTileSizeNow changes the tile size without asking.
func (e *Editor) SetTileSizeNow(w, h int) {
	t := &e.tiles
	t.sizePlan = nil
	var rep gfx.TileSizeReport
	var cerr error
	e.assign(func() error {
		rep, cerr = e.tm.ChangeTileSize(w, h)
		return cerr
	})
	if cerr != nil {
		return
	}
	t.optPlan = nil
	t.tile, t.anchor, t.mapSel = 0, -1, nil
	t.clamp(e.tm)
	e.msg = e.tr.TF("gfx_tm_tsize_done", sizeArgs(rep))
}

func sizeArgs(r gfx.TileSizeReport) map[string]any {
	return map[string]any{"OW": r.OldW, "OH": r.OldH, "W": r.W, "H": r.H,
		"OldTiles": r.OldTiles, "Tiles": r.Tiles, "Dropped": r.Dropped,
		"MapW": r.MapW, "MapH": r.MapH}
}

// NewTilesFromPicture makes the model of a new tile/map project of tiles tw x
// th (0 for no tile system) with the colouring method given, filled from the
// picture (see ImportPicture); the project has no undo history.
func NewTilesFromPicture(pix []uint8, w, h, tw, th, method int, o gfx.TileImportOptions) (*gfx.TileMap, gfx.TileImportReport, error) {
	mode := gfx.TileHires
	if o.Multi {
		mode = gfx.TileMulti
	}
	m, err := gfx.NewTileMap(mode, tw, th, 1, 1)
	if err != nil {
		return nil, gfx.TileImportReport{}, err
	}
	if err := m.SetMethod(method); err != nil {
		return nil, gfx.TileImportReport{}, err
	}
	rep, err := m.ImportPicture(pix, w, h, o)
	if err != nil {
		return nil, rep, err
	}
	m.ClearHistory()
	m.ClearChanges()
	return m, rep, nil
}

// ImportPalette converts a palette to the RGB table an import matches against.
func ImportPalette(p *screen.Palette) *[16][3]uint8 { return importPalette(p) }
