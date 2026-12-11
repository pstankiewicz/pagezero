package gfxed

import (
	"errors"
	"image"
	"image/color"
	"path/filepath"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/c64/screen"
	"pagezero/internal/gfx"
)

// The tile/map editor works on a gfx.TileMap (a CharPad project): characters,
// tiles of N x M characters and a map of tiles. It is the same Editor as the
// others: the character pixels are edited with the shared drawing tools on
// the character canvas, the rest (sheet, tile, map) is drawn here.

// tileState is the state of the view of a tile/map project.
type tileState struct {
	char, tile  int
	cellColour  int // per tile cell colour put with a character (versions 1-4, method 2)
	sheetScroll int // first visible row of the character sheet
	mapX, mapY  int // first visible map cell
	mapZoom     int // 1 or 2 screen pixels per pixel
	painting    int // 0 none, 1 tile cell stroke, 2 map stroke, 3 map shape
	sheetZoom   int // wanted zoom of the sheet (reduced to fit)
	tileZoom    int // wanted zoom of the tile, 0 for the largest that fits
	mapTool     MapTool
	dragA       image.Point // map cells of a drag with a shape tool
	dragB       image.Point
	mapSel      *image.Rectangle // selected map cells, Max exclusive
	clip        *mapClip
	nameEd      widget.Editor
	nameTile    int
	nameRev     int
	nameInit    bool
	depth0      int

	// The tile sheet below the map, the tile operations and the map keys.
	anchor    int // other end of the selected range of tiles, -1 for none
	tsScroll  int // first visible row of the tile sheet
	tileClip  *gfx.TileClip
	turnChars bool // flip and rotate turn the characters too
	mapFocus  bool // the map was clicked last: the arrow keys scroll it
	frame     int  // screen frame over the map: 0 off, 1 40x25, 2 38x24
	viewW     int  // map cells visible in the last frame
	viewH     int
	sizeEd    widget.Editor
	sizeRev   int
	sizeInit  bool
	// The tile size field and the change it asked about (see SetTileSize).
	tsizeEd   widget.Editor
	tsizeRev  int
	tsizeInit bool
	sizePlan  *[2]int
	sizeGens  gfx.Gens
	// Live editing: what was written last (see tiles_live.go), and whether
	// the character colours are written too.
	liveData, liveCol []byte
	liveColours       bool

	// What the pictures were drawn for: each is drawn again only when the
	// parts it shows (see Core.Gen), the view or the palette changed.
	kSheet, kTile, kMap, kTS picKey
	okSheet, okTile, okMap   bool
	okTS                     bool
	sheet                    paint.ImageOp
	tileP                    paint.ImageOp
	mapP                     paint.ImageOp
	mapImg                   *image.RGBA // the map picture, kept to paint single cells into
	// The map cells changed since the map picture was made, when the edit
	// said which they are (see noteMapCells); dirtyFrom and dirtyTo are the
	// change counters of the map before the first and after the last of them.
	dirty              []image.Rectangle
	dirtyFrom, dirtyTo uint32
	dirtyAll           bool
	pix                []uint8 // scratch picture of colour indexes
	// Counts of the pictures drawn from scratch, for tests.
	sheetBuilds, mapBuilds int
	// What the sheets say about use: the counts, and what they were made for.
	usageChars, usageTiles []int
	usageKey               [4]uint32
	usageOK                bool
	// optimise asks twice: the plan is kept after the first press.
	optPlan *gfx.OptimiseReport
	optGens gfx.Gens
	// Where the three areas were drawn in the last frame, relative to the
	// editor.
	sheetR, tileR, mapR image.Rectangle
	sheetZ, tileZ       int
	tsR                 image.Rectangle // the tile sheet
	tsP                 paint.ImageOp
	tsZ, tsCols, tsRows int
	tsCellW, tsCellH    int // size of a tile cell of the sheet in screen pixels, with the gap
	mapCellPx           int // screen pixels of one map cell
}

// picKey says what a picture was drawn for: the change counters of the parts
// it shows (the others zero), the palette and a few numbers of the view.
type picKey struct {
	g                  gfx.Gens
	pal                *screen.Palette
	n0, n1, n2, n3, n4 int
}

// MapTool is what a click or drag on the map does.
type MapTool int

// The map tools.
const (
	MapPaint  MapTool = iota // put the tile under the pointer
	MapRect                  // fill the rectangle that is dragged
	MapFlood                 // replace the connected cells that have the clicked value
	MapSelect                // select a rectangle of cells to copy
)

// mapClip is a copied area of the map.
type mapClip struct {
	w, h  int
	cells []int
}

func (t *tileState) init(m *gfx.TileMap) {
	t.mapZoom, t.sheetZoom = 2, 3
	t.nameEd.SingleLine, t.nameEd.Submit = true, true
	t.sizeEd.SingleLine, t.sizeEd.Submit = true, true
	t.tsizeEd.SingleLine, t.tsizeEd.Submit = true, true
	t.anchor = -1
	t.cellColour = int(m.Colours()[gfx.TileChar])
}

// clamp keeps the selections inside the project after a structural change.
func (t *tileState) clamp(m *gfx.TileMap) {
	t.char = min(max(t.char, 0), m.Chars()-1)
	t.tile = min(max(t.tile, 0), max(m.Tiles()-1, 0))
	if t.anchor >= m.Tiles() {
		t.anchor = -1
	}
	mw, mh := m.MapSize()
	t.mapX = min(max(t.mapX, 0), max(mw-1, 0))
	t.mapY = min(max(t.mapY, 0), max(mh-1, 0))
	t.sheetScroll = min(max(t.sheetScroll, 0), max((m.Chars()+15)/16-1, 0))
	if t.mapZoom < 1 {
		t.mapZoom = 1
	}
}

// charMulti reports whether the selected character is multicolour in the
// project's mode (multicolour mode, colour 8-15).
func (t *tileState) charMulti(m *gfx.TileMap) bool {
	return m.CharMulti(charColour(m, t.char))
}

// charColour is the colour a character is drawn in when edited: its own with
// the colour per character, else the project colour.
func charColour(m *gfx.TileMap, ch int) int {
	if m.Method() == gfx.ColourPerChar && m.Version() >= 5 {
		return int(m.CharAttr(ch) & 15)
	}
	return int(m.Colours()[gfx.TileChar])
}

// ---- actions ----

// TileState returns the selected character, the selected tile and the first
// visible map cell, for tests and the status bar.
func (e *Editor) TileState() (char, tile, mapX, mapY int) {
	return e.tiles.char, e.tiles.tile, e.tiles.mapX, e.tiles.mapY
}

// SelectTile selects a tile of a tile/map project.
func (e *Editor) SelectTile(i int) {
	if e.tm != nil && i >= 0 && i < e.tm.Tiles() {
		e.tiles.tile = i
	}
}

// FocusTilePart puts the view on the area a generated file comes from: the
// map for "map", the tile (and its sheet) for the tile parts, the character
// sheet for "chars" and "attribs". It reports whether the editor is a
// tile/map project.
func (e *Editor) FocusTilePart(part string) bool {
	if e.tm == nil {
		return false
	}
	switch part {
	case "map":
		e.tiles.mapFocus = true
	case "tiles", "tilecolours", "tiletags":
		e.tiles.mapFocus = false
		e.SelectTile(0)
	default:
		e.tiles.mapFocus = false
	}
	return true
}

// SetMapOrigin scrolls the map view to cell (x, y).
func (e *Editor) SetMapOrigin(x, y int) {
	if e.tm == nil {
		return
	}
	e.tiles.mapX, e.tiles.mapY = x, y
	e.tiles.clamp(e.tm)
}

// mapValue is what a click on the map puts: the selected tile, or the
// selected character without a tile system.
func (e *Editor) mapValue() int {
	if e.tm.TileSystem() {
		return e.tiles.tile
	}
	return e.tiles.char
}

// PutMapCell puts the selected tile (or character) at a map cell as one undo
// step.
func (e *Editor) PutMapCell(x, y int) {
	v, gen := e.mapValue(), e.tm.Gen(gfx.PartMap)
	e.assign(func() error { return e.tm.SetMapCell(x, y, v) })
	e.noteMapCells(image.Rect(x, y, x+1, y+1), gen)
}

// PutTileCell puts the selected character at cell (x, y) of the selected tile
// as one undo step; with a colour per tile cell it sets the cell colour too.
func (e *Editor) PutTileCell(x, y int) {
	e.assign(func() error { return e.setTileCell(x, y) })
}

func (e *Editor) setTileCell(x, y int) error {
	t := e.tm
	t.Begin()
	defer t.End()
	if err := t.SetTileCell(e.tiles.tile, x, y, e.tiles.char); err != nil {
		t.Abort()
		return err
	}
	if t.Method() == gfx.ColourPerChar && t.Version() < 5 {
		if err := t.SetCellAttr(e.tiles.tile, x, y, byte(e.tiles.cellColour)); err != nil {
			t.Abort()
			return err
		}
	}
	return nil
}

// FillMap fills the whole map with the selected tile (or character).
func (e *Editor) FillMap() {
	w, h := e.tm.MapSize()
	v := e.mapValue()
	e.assign(func() error { return e.tm.FillMap(0, 0, w, h, v) })
}

// ResizeMap changes the map size by (dw, dh) cells.
func (e *Editor) ResizeMap(dw, dh int) {
	w, h := e.tm.MapSize()
	e.assign(func() error { return e.tm.ResizeMap(max(w+dw, 1), max(h+dh, 1)) })
	e.tiles.clamp(e.tm)
}

// AddChar adds a blank character and selects it.
func (e *Editor) AddChar() {
	e.assign(func() error {
		n, err := e.tm.AddChar()
		if err == nil {
			e.tiles.char = n
		}
		return err
	})
}

// DeleteChar removes the selected character.
func (e *Editor) DeleteChar() {
	i := e.tiles.char
	e.assign(func() error { return e.tm.DeleteChar(i) })
	e.tiles.clamp(e.tm)
}

// AddTile adds a blank tile and selects it.
func (e *Editor) AddTile() {
	e.assign(func() error {
		n, err := e.tm.AddTile()
		if err == nil {
			e.tiles.tile = n
		}
		return err
	})
}

// DeleteTile removes the selected tile.
func (e *Editor) DeleteTile() {
	i := e.tiles.tile
	e.assign(func() error { return e.tm.DeleteTile(i) })
	e.tiles.clamp(e.tm)
}

// NextVersion tries the next file format version that can hold the project
// (7 wraps to 1). A project that no version up to 7 can hold is refused with
// the rule that stops it.
func (e *Editor) NextVersion() {
	cur := e.tm.Version()
	var first error
	for i := 1; i <= gfx.TileVersionMax; i++ {
		v := (cur-1+i)%gfx.TileVersionMax + 1
		err := e.tm.CheckVersion(v)
		if err == nil {
			e.assign(func() error { return e.tm.SetVersion(v) })
			return
		}
		if first == nil && v == cur%gfx.TileVersionMax+1 {
			first = err
		}
	}
	e.refuse(first)
}

func (e *Editor) setTileMode(m gfx.TileMode) {
	e.assign(func() error { return e.tm.SetMode(m) })
}

func (e *Editor) setTileMethod(m int) {
	e.assign(func() error { return e.tm.SetMethod(m) })
}

// ---- exports ----

// ExportTileBins writes the raw files of a tile/map project next to base
// (the path without extension): base_chars.bin, base_attribs.bin, and with
// the tile system base_tiles.bin, and base_map.bin. It returns the names of
// the files written.
func (e *Editor) ExportTileBins(base string) ([]string, error) {
	if e.tm == nil {
		return nil, errors.New("not a tile/map project")
	}
	base = strings.TrimSuffix(base, filepath.Ext(base))
	type f struct {
		suffix string
		data   []byte
	}
	files := []f{{"_chars.bin", e.tm.CharsBin()}, {"_attribs.bin", e.tm.AttribsBin()}}
	if e.tm.TileSystem() {
		files = append(files, f{"_tiles.bin", e.tm.TilesBin()})
	}
	files = append(files, f{"_map.bin", e.tm.MapBin()})
	var out []string
	for _, x := range files {
		if err := WriteFileAtomic(base+x.suffix, x.data); err != nil {
			return out, err
		}
		out = append(out, base+x.suffix)
	}
	return out, nil
}

// ---- drawing ----

// renderTileChar draws the selected character at one pixel per hires pixel.
func (e *Editor) renderTileChar(img *image.NRGBA) {
	pix := e.tm.RenderChar(e.tiles.char, charColour(e.tm, e.tiles.char))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.SetNRGBA(x, y, e.rgb(int(pix[y*8+x])))
		}
	}
}

// layoutTiles draws the body of the tile/map editor: the character canvas,
// the character sheet and the selected tile, and the map.
func (e *Editor) layoutTiles(gtx layout.Context, th *material.Theme, body image.Rectangle) {
	t := &e.tiles
	t.clamp(e.tm)
	w := body.Dx()
	a := image.Rect(body.Min.X, body.Min.Y, body.Min.X+w*24/100, body.Max.Y)
	b := image.Rect(a.Max.X, body.Min.Y, a.Max.X+w*36/100, body.Max.Y)
	c := image.Rect(b.Max.X, body.Min.Y, body.Max.X, body.Max.Y)
	e.layoutCanvas(gtx, th, a)

	fill(gtx, b, colPanel())
	fill(gtx, c, colPanel())
	// Sheet on top of the middle column, the tile below it.
	sheetH := min(b.Dy()/2, 8*2*10+24)
	t.sheetZ = max(1, min(t.sheetZoom, (b.Dx()-8)/128))
	cols := 16
	rows := min(max((sheetH-22)/(8*t.sheetZ), 1), max((e.tm.Chars()+15)/16, 1))
	t.sheetR = image.Rect(b.Min.X+4, b.Min.Y+4, b.Min.X+4+cols*8*t.sheetZ, b.Min.Y+4+rows*8*t.sheetZ)
	tw, thh := 1, 1
	if e.tm.TileSystem() {
		tw, thh = e.tm.TileSize()
	}
	tileTop := t.sheetR.Max.Y + 62
	t.tileZ = max(1, min(min((b.Dx()-8)/(8*tw), (b.Max.Y-tileTop-22)/(8*thh)), 16))
	if t.tileZoom > 0 {
		t.tileZ = min(t.tileZ, t.tileZoom)
	}
	t.tileR = image.Rect(b.Min.X+4, tileTop, min(b.Min.X+4+8*tw*t.tileZ, b.Max.X-4), min(tileTop+8*thh*t.tileZ, b.Max.Y-22))
	t.mapCellPx = 8 * tw * t.mapZoom
	// The tile sheet takes the lower part of the right column.
	mapBottom := c.Max.Y - 22
	t.tsR, t.tsRows, t.tsCols = image.Rectangle{}, 0, 0
	if e.tm.TileSystem() {
		area := min(c.Dy()*30/100, c.Dy()-120)
		// The largest zoom (up to 4) that leaves room for two rows.
		for z := max(1, min(64/(8*max(tw, thh)), 4)); ; z-- {
			t.tsZ = z
			t.tsCellW, t.tsCellH = 8*tw*z+z, 8*thh*z+z
			if z == 1 || area >= 2*t.tsCellH {
				break
			}
		}
		if rows := area / t.tsCellH; rows >= 1 && c.Dx() >= t.tsCellW+8 {
			t.tsRows = min(rows, (e.tm.Tiles()+max((c.Dx()-8)/t.tsCellW, 1)-1)/max((c.Dx()-8)/t.tsCellW, 1))
			t.tsCols = max((c.Dx()-8)/t.tsCellW, 1)
			t.tsR = image.Rect(c.Min.X+4, c.Max.Y-4-t.tsRows*t.tsCellH, c.Min.X+4+t.tsCols*t.tsCellW, c.Max.Y-4)
			mapBottom = t.tsR.Min.Y - 22
		}
	}
	mr := image.Rect(c.Min.X+4, c.Min.Y+4, c.Max.X-4, mapBottom)
	t.mapR = mr
	vw := max(mr.Dx()/t.mapCellPx, 1)
	vh := max(mr.Dy()/(8*thh*t.mapZoom), 1)
	mw, mh := e.tm.MapSize()
	t.viewW, t.viewH = vw, vh
	vw, vh = min(vw, mw-t.mapX), min(vh, mh-t.mapY)
	t.tsScroll = min(max(t.tsScroll, 0), max(e.tilesTotalRows()-t.tsRows, 0))

	e.syncTilePictures(rows, vw, vh)

	e.tileSheetInput(gtx)
	e.tileCellInput(gtx)
	e.tileMapInput(gtx)
	e.tileListInput(gtx)

	drawImage(gtx, t.sheet, t.sheetR.Min, float32(t.sheetZ), float32(t.sheetZ))
	if r := t.sheetScroll; t.char/16 >= r && t.char/16 < r+rows {
		o := image.Pt(t.sheetR.Min.X+(t.char%16)*8*t.sheetZ, t.sheetR.Min.Y+(t.char/16-r)*8*t.sheetZ)
		cell := image.Rectangle{Min: o, Max: o.Add(image.Pt(8*t.sheetZ, 8*t.sheetZ))}
		outline(gtx, cell, colSelect, 1)
	}
	uc, ut := e.usage()
	// Characters that nothing shows are dimmed.
	for i := range rows * 16 {
		ch := t.sheetScroll*16 + i
		if ch >= len(uc) {
			break
		}
		if uc[ch] == 0 {
			o := t.sheetR.Min.Add(image.Pt(i%16*8*t.sheetZ, i/16*8*t.sheetZ))
			fill(gtx, image.Rectangle{Min: o, Max: o.Add(image.Pt(8*t.sheetZ, 8*t.sheetZ))}, colUnused)
		}
	}
	text(gtx, th, e.tr.TF("gfx_tm_char_info", map[string]any{"Char": hex4(t.char), "N": e.tm.Chars(), "Uses": e.usesText(uc, t.char)}),
		image.Pt(t.sheetR.Min.X, t.sheetR.Max.Y+3), colDim(), 12)
	text(gtx, th, e.usageSummary(uc, ut), image.Pt(t.sheetR.Min.X, t.sheetR.Max.Y+21), colDim(), 12)

	if e.tm.TileSystem() {
		fill(gtx, t.tileR, e.rgb(int(e.tm.Colours()[gfx.TileBg1])))
		drawImage(gtx, t.tileP, t.tileR.Min, float32(t.tileZ), float32(t.tileZ))
		text(gtx, th, e.tr.TF("gfx_tm_tile_info", map[string]any{"Tile": t.tile, "N": e.tm.Tiles(), "Name": e.tm.TileName(t.tile), "Uses": e.usesText(ut, t.tile)}),
			image.Pt(b.Min.X+4, tileTop-20), colDim(), 12)
	} else {
		text(gtx, th, e.tr.T("gfx_tm_no_tiles"), image.Pt(b.Min.X+4, tileTop-20), colDim(), 12)
	}

	fill(gtx, mr, e.rgb(int(e.tm.Colours()[gfx.TileBg1])))
	drawImage(gtx, t.mapP, mr.Min, float32(t.mapZoom), float32(t.mapZoom))
	if e.gridChar {
		for x := 0; x <= vw; x++ {
			xx := mr.Min.X + x*t.mapCellPx
			fill(gtx, image.Rect(xx, mr.Min.Y, xx+1, min(mr.Min.Y+vh*8*thh*t.mapZoom, mr.Max.Y)), colCell)
		}
		for y := 0; y <= vh; y++ {
			yy := mr.Min.Y + y*8*thh*t.mapZoom
			fill(gtx, image.Rect(mr.Min.X, yy, min(mr.Min.X+vw*t.mapCellPx, mr.Max.X), yy+1), colCell)
		}
	}
	cellRect := func(x0, y0, x1, y1 int) image.Rectangle {
		return image.Rect(mr.Min.X+(x0-t.mapX)*t.mapCellPx, mr.Min.Y+(y0-t.mapY)*8*thh*t.mapZoom,
			mr.Min.X+(x1-t.mapX)*t.mapCellPx, mr.Min.Y+(y1-t.mapY)*8*thh*t.mapZoom).Intersect(mr)
	}
	if t.mapSel != nil {
		outline(gtx, cellRect(t.mapSel.Min.X, t.mapSel.Min.Y, t.mapSel.Max.X, t.mapSel.Max.Y), colSelect, 1)
	}
	if t.painting == 3 {
		r := dragRect(t.dragA, t.dragB)
		outline(gtx, cellRect(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y), colSelect, 2)
	}
	if t.frame > 0 {
		z := t.mapZoom
		fr := image.Rect(0, 0, 40*8*z, 25*8*z)
		if t.frame == 2 {
			fr = image.Rect(8*z, 4*z, 39*8*z, 24*8*z+4*z)
		}
		func() {
			defer clip.Rect(mr).Push(gtx.Ops).Pop()
			outline(gtx, fr.Add(mr.Min), colFrame, 2)
		}()
	}
	if !t.tsR.Empty() {
		drawImage(gtx, t.tsP, t.tsR.Min, float32(t.tsZ), float32(t.tsZ))
		lo, hi := e.tileRange()
		for i := max(lo, t.tsScroll*t.tsCols); i <= hi && i < (t.tsScroll+t.tsRows)*t.tsCols; i++ {
			col, row := i%t.tsCols, i/t.tsCols-t.tsScroll
			o := t.tsR.Min.Add(image.Pt(col*t.tsCellW, row*t.tsCellH))
			cell := image.Rectangle{Min: o, Max: o.Add(image.Pt(t.tsCellW-t.tsZ, t.tsCellH-t.tsZ))}
			if i < len(ut) && ut[i] == 0 {
				fill(gtx, cell, colUnused)
			}
			if i == t.tile {
				outline(gtx, cell, colSelect, 2)
			} else {
				outline(gtx, cell, colFrame, 1)
			}
		}
	}
	text(gtx, th, e.tr.TF("gfx_tm_map_info", map[string]any{"W": mw, "H": mh, "X": t.mapX, "Y": t.mapY}),
		image.Pt(c.Min.X+4, mr.Max.Y+3), colDim(), 12)
}

// colUnused dims what nothing uses.
var colUnused = color.NRGBA{A: 150}

// usage returns how much each character and tile is used (see
// gfx.TileMap.Usage). It is worked out again when the map, the tiles or the
// characters changed, but not in the middle of a stroke on the map.
func (e *Editor) usage() (chars, tiles []int) {
	t := &e.tiles
	g := e.tm.Gens()
	key := [4]uint32{g[gfx.PartMap], g[gfx.PartTiles], g[gfx.PartData], g[gfx.PartMeta]}
	if !t.usageOK || (key != t.usageKey && t.painting == 0) {
		t.usageChars, t.usageTiles = e.tm.Usage()
		t.usageKey, t.usageOK = key, true
	}
	return t.usageChars, t.usageTiles
}

// Usage returns the number of cells that use each character and each tile
// (see gfx.TileMap.Usage).
func (e *Editor) Usage() (chars, tiles []int) {
	if e.tm == nil {
		return nil, nil
	}
	return e.usage()
}

func (e *Editor) usesText(uses []int, i int) string {
	if i < 0 || i >= len(uses) || uses[i] == 0 {
		return e.tr.T("gfx_tm_unused")
	}
	return e.tr.TF("gfx_tm_used", map[string]any{"N": uses[i]})
}

func countUsed(uses []int) (n int) {
	for _, u := range uses {
		if u > 0 {
			n++
		}
	}
	return n
}

// usageSummary is the line under the character sheet: what is in use, and the
// size of the exports.
func (e *Editor) usageSummary(chars, tiles []int) string {
	m := map[string]any{"CU": countUsed(chars), "CN": e.tm.Chars(), "B": e.tm.DataBytes()}
	if !e.tm.TileSystem() {
		return e.tr.TF("gfx_tm_usage_nt", m)
	}
	m["TU"], m["TN"] = countUsed(tiles), e.tm.Tiles()
	return e.tr.TF("gfx_tm_usage", m)
}

// ---- optimise ----

// OptimiseTiles is the Optimise button. The first press says what would
// change (the question); the second, when nothing changed meanwhile, does it
// as one undo step. See gfx.TileMap.Optimise.
func (e *Editor) OptimiseTiles() {
	t := &e.tiles
	if t.optPlan != nil && t.optGens == e.tm.Gens() {
		e.OptimiseNow()
		return
	}
	t.optPlan = nil
	rep := e.tm.PlanOptimise()
	e.rev++
	if rep.Nothing() {
		e.msg = e.tr.T("gfx_tm_opt_nothing")
		return
	}
	t.optPlan, t.optGens = &rep, e.tm.Gens()
	args := map[string]any{
		"Chars": rep.CharsRemoved, "CharsDup": rep.CharsDup, "CharsUnused": rep.CharsRemoved - rep.CharsDup,
		"Tiles": rep.TilesRemoved, "TilesDup": rep.TilesDup, "TilesUnused": rep.TilesRemoved - rep.TilesDup,
		"Bytes": rep.BytesSaved}
	if e.tm.TileSystem() {
		e.msg = e.tr.TF("gfx_tm_opt_ask", args)
	} else {
		e.msg = e.tr.TF("gfx_tm_opt_ask_nt", args)
	}
	e.addOptWarn(rep)
}

func (e *Editor) addOptWarn(rep gfx.OptimiseReport) {
	if rep.Over {
		e.msg += " " + e.tr.TF("gfx_tm_opt_warn", map[string]any{"N": rep.CharsLeft, "Limit": rep.CharLimit})
	}
}

// OptimisePending reports that the Optimise question was asked and is waiting
// for the second press.
func (e *Editor) OptimisePending() bool {
	return e.tiles.optPlan != nil && e.tiles.optGens == e.tm.Gens()
}

// OptimiseNow optimises without asking.
func (e *Editor) OptimiseNow() {
	t := &e.tiles
	t.optPlan = nil
	var rep gfx.OptimiseReport
	e.assign(func() (err error) { rep, err = e.tm.Optimise(); return err })
	if rep.Nothing() {
		return
	}
	if t.char < len(rep.CharMap) {
		t.char = max(rep.CharMap[t.char], 0)
	}
	if t.tile < len(rep.TileMap) {
		t.tile = max(rep.TileMap[t.tile], 0)
	}
	t.anchor, t.mapSel = -1, nil
	t.clamp(e.tm)
	e.msg = e.tr.TF("gfx_tm_opt_done", map[string]any{"Chars": rep.CharsRemoved, "Tiles": rep.TilesRemoved, "Bytes": rep.BytesSaved})
	e.addOptWarn(rep)
}

func hex4(v int) string {
	const hex = "0123456789ABCDEF"
	return "$" + string([]byte{hex[v>>12&15], hex[v>>8&15], hex[v>>4&15], hex[v&15]})
}

// palTable is the palette as bytes of NRGBA pixels.
func (e *Editor) palTable() (pal [16][4]uint8) {
	for i := range pal {
		c := e.rgb(i)
		pal[i] = [4]uint8{c.R, c.G, c.B, 255}
	}
	return pal
}

// newRGBAOp makes an image operation of a picture that is kept by the editor:
// Gio uses an RGBA image as it is, where it copies any other kind. The
// pictures are opaque or transparent black, which RGBA holds as it is.
func newRGBAOp(img *image.RGBA) paint.ImageOp {
	op := paint.NewImageOp(img)
	op.Filter = paint.FilterNearest
	return op
}

// putPixels copies a picture of colour indexes (stride pixels wide, w x h of
// it) into img with its top left corner at (ox, oy), writing Pix directly.
func putPixels(img *image.RGBA, pal *[16][4]uint8, pix []uint8, stride, w, h, ox, oy int) {
	for y := 0; y < h; y++ {
		row := pix[y*stride : y*stride+w]
		o := img.PixOffset(ox, oy+y)
		dst := img.Pix[o : o+4*w]
		for x, c := range row {
			copy(dst[4*x:4*x+4], pal[c&15][:])
		}
	}
}

// pictureOf makes an image of colour indexes.
func (e *Editor) pictureOf(pix []uint8, w, h int) paint.ImageOp {
	img := image.NewRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
	pal := e.palTable()
	if w > 0 && h > 0 && len(pix) >= w*h {
		putPixels(img, &pal, pix, w, w, h, 0, 0)
	}
	return newRGBAOp(img)
}

// gensOf keeps the change counters of the given parts and zeroes the rest.
func (e *Editor) gensOf(ps ...gfx.Part) (o gfx.Gens) {
	g := e.tm.Gens()
	for _, p := range ps {
		o[p] = g[p]
	}
	return o
}

// syncTilePictures draws again what changed since the last frame: the
// character sheet when characters, attributes or colours changed, the tile
// and the tile sheet when tiles did, and the map picture when anything it
// shows did. When only map cells changed and the edit named them (see
// noteMapCells) just those cells are painted into the picture.
func (e *Editor) syncTilePictures(rows, vw, vh int) {
	t := &e.tiles
	chars := []gfx.Part{gfx.PartData, gfx.PartColour, gfx.PartRegs, gfx.PartMeta}
	withTiles := []gfx.Part{gfx.PartData, gfx.PartColour, gfx.PartRegs, gfx.PartMeta, gfx.PartTiles, gfx.PartCellAttr, gfx.PartTileColour}
	withMap := append(withTiles[:7:7], gfx.PartMap)
	// The sheet: the visible rows of the character sheet, each character in
	// its own colour.
	if k := (picKey{g: e.gensOf(chars...), pal: e.pal, n0: t.sheetScroll, n1: rows}); !t.okSheet || k != t.kSheet {
		t.kSheet, t.okSheet = k, true
		e.buildSheet(rows)
	}
	if e.tm.TileSystem() {
		if k := (picKey{g: e.gensOf(withTiles...), pal: e.pal, n0: t.tile}); !t.okTile || k != t.kTile {
			t.kTile, t.okTile = k, true
			pix, w, h := e.tm.RenderTile(t.tile)
			t.tileP = e.pictureOf(pix, w, h)
		}
	}
	km := picKey{g: e.gensOf(withMap...), pal: e.pal, n0: t.mapX, n1: t.mapY, n2: vw, n3: vh}
	if !t.okMap || km != t.kMap {
		if !t.okMap || !e.paintDirtyCells(km) {
			e.buildMap(vw, vh)
		}
		t.kMap, t.okMap = km, true
	}
	t.dirty, t.dirtyAll = t.dirty[:0], false
	if t.tsR.Empty() {
		t.tsP, t.okTS = paint.ImageOp{}, false
		return
	}
	if k := (picKey{g: e.gensOf(withTiles...), pal: e.pal, n0: t.tsScroll, n1: t.tsCols, n2: t.tsRows, n3: t.tsZ}); !t.okTS || k != t.kTS {
		t.kTS, t.okTS = k, true
		e.buildTileSheet()
	}
}

func (e *Editor) buildSheet(rows int) {
	t := &e.tiles
	t.sheetBuilds++
	img := image.NewRGBA(image.Rect(0, 0, 128, 8*rows))
	pal := e.palTable()
	var pix [64]uint8
	for r := 0; r < rows; r++ {
		for c := 0; c < 16; c++ {
			ch := (t.sheetScroll+r)*16 + c
			if ch >= e.tm.Chars() {
				continue
			}
			e.tm.DrawChar(pix[:], 8, 0, 0, ch, charColour(e.tm, ch))
			putPixels(img, &pal, pix[:], 8, 8, 8, c*8, r*8)
		}
	}
	t.sheet = newRGBAOp(img)
}

// buildMap draws the visible cells of the map from scratch.
func (e *Editor) buildMap(vw, vh int) {
	t := &e.tiles
	t.mapBuilds++
	pix, w, h := e.tm.RenderMap(t.mapX, t.mapY, vw, vh)
	w, h = max(w, 1), max(h, 1)
	if t.mapImg == nil || t.mapImg.Rect.Dx() != w || t.mapImg.Rect.Dy() != h {
		t.mapImg = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	pal := e.palTable()
	if len(pix) >= w*h {
		putPixels(t.mapImg, &pal, pix, w, w, h, 0, 0)
	}
	t.mapP = newRGBAOp(t.mapImg)
}

// noteMapCells tells the editor that only the map cells of r (Max exclusive)
// were changed since gen, the counter of the map before the edit, so that the
// map picture is mended in place instead of drawn again.
func (e *Editor) noteMapCells(r image.Rectangle, gen uint32) {
	t := &e.tiles
	if len(t.dirty) == 0 {
		t.dirtyFrom = gen
	} else if gen != t.dirtyTo {
		t.dirtyAll = true // something else changed the map in between
	}
	if len(t.dirty) < 64 {
		t.dirty = append(t.dirty, r)
	} else {
		t.dirtyAll = true
	}
	t.dirtyTo = e.tm.Gen(gfx.PartMap)
}

// paintDirtyCells paints the noted map cells into the map picture when they
// are the only change (nk is the new key). It reports false when the picture
// has to be drawn again.
func (e *Editor) paintDirtyCells(nk picKey) bool {
	t := &e.tiles
	old := t.kMap
	nk.g[gfx.PartMap] = old.g[gfx.PartMap]
	if nk != old || t.dirtyAll || len(t.dirty) == 0 || t.mapImg == nil ||
		t.dirtyFrom != old.g[gfx.PartMap] || t.dirtyTo != e.tm.Gen(gfx.PartMap) {
		return false
	}
	tw, th := 1, 1
	if e.tm.TileSystem() {
		tw, th = e.tm.TileSize()
	}
	cw, ch := 8*tw, 8*th
	if cap(t.pix) < cw*ch {
		t.pix = make([]uint8, cw*ch)
	}
	pix := t.pix[:cw*ch]
	pal := e.palTable()
	vis := image.Rect(t.mapX, t.mapY, t.mapX+t.mapImg.Rect.Dx()/cw, t.mapY+t.mapImg.Rect.Dy()/ch)
	for _, r := range t.dirty {
		r = r.Intersect(vis)
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				e.tm.DrawMapCell(pix, cw, 0, 0, x, y)
				putPixels(t.mapImg, &pal, pix, cw, cw, ch, (x-t.mapX)*cw, (y-t.mapY)*ch)
			}
		}
	}
	t.mapP = newRGBAOp(t.mapImg)
	return true
}

func (e *Editor) buildTileSheet() {
	t := &e.tiles
	tw, th := e.tm.TileSize()
	// One pixel between the tiles stays transparent.
	img := image.NewRGBA(image.Rect(0, 0, t.tsCols*(8*tw+1), t.tsRows*(8*th+1)))
	pal := e.palTable()
	for i := 0; i < t.tsCols*t.tsRows; i++ {
		n := t.tsScroll*t.tsCols + i
		if n >= e.tm.Tiles() {
			break
		}
		pix, w, h := e.tm.RenderTile(n)
		putPixels(img, &pal, pix, w, w, h, i%t.tsCols*(8*tw+1), i/t.tsCols*(8*th+1))
	}
	t.tsP = newRGBAOp(img)
}

// tilesTotalRows is the number of rows of the tile sheet.
func (e *Editor) tilesTotalRows() int {
	if e.tiles.tsCols < 1 {
		return 0
	}
	return (e.tm.Tiles() + e.tiles.tsCols - 1) / e.tiles.tsCols
}

// tileRange is the first and last tile of the selection: the tile alone, or
// the tiles between the one clicked first and the one clicked with Shift.
func (e *Editor) tileRange() (lo, hi int) {
	t := &e.tiles
	if t.anchor < 0 {
		return t.tile, t.tile
	}
	return min(t.anchor, t.tile), max(t.anchor, t.tile)
}

// TileRange returns the first and last selected tile.
func (e *Editor) TileRange() (first, last int) { return e.tileRange() }

// SelectTileRange selects the tiles from..to (either way round); the
// operations on tiles work on all of them and the last one is the one edited.
func (e *Editor) SelectTileRange(from, to int) {
	if e.tm == nil || !e.tm.TileSystem() {
		return
	}
	n := e.tm.Tiles()
	if from < 0 || to < 0 || from >= n || to >= n {
		return
	}
	e.tiles.anchor, e.tiles.tile = from, to
	if from == to {
		e.tiles.anchor = -1
	}
	e.rev++
}

// tileListInput handles the tile sheet: a click selects a tile, a click with
// Shift extends the selection to a range, the wheel scrolls.
func (e *Editor) tileListInput(gtx layout.Context) {
	t := &e.tiles
	if t.tsR.Empty() {
		return
	}
	st := op.Offset(t.tsR.Min).Push(gtx.Ops)
	evs := e.area(gtx, "tlist", t.tsR.Size(), true)
	st.Pop()
	for _, ev := range evs {
		switch ev.Kind {
		case pointer.Scroll:
			if ev.Scroll.Y > 0 {
				t.tsScroll++
			} else if ev.Scroll.Y < 0 {
				t.tsScroll--
			}
			t.tsScroll = min(max(t.tsScroll, 0), max(e.tilesTotalRows()-t.tsRows, 0))
			gtx.Execute(op.InvalidateCmd{})
		case pointer.Press:
			gtx.Execute(key.FocusCmd{Tag: e})
			p := ev.Position.Round()
			if p.X < 0 || p.Y < 0 || p.X%t.tsCellW >= t.tsCellW-t.tsZ || p.Y%t.tsCellH >= t.tsCellH-t.tsZ {
				continue
			}
			col := p.X / t.tsCellW
			i := (p.Y/t.tsCellH+t.tsScroll)*t.tsCols + col
			if col < t.tsCols && i < e.tm.Tiles() {
				e.pickTile(i, ev.Modifiers.Contain(key.ModShift))
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
}

// pickTile selects tile i; with extend the tiles between the previous
// selection and i are selected.
func (e *Editor) pickTile(i int, extend bool) {
	t := &e.tiles
	t.mapFocus = false
	switch {
	case extend && t.anchor >= 0:
		t.tile = i
	case extend:
		t.anchor, t.tile = t.tile, i
	default:
		t.anchor, t.tile = -1, i
	}
	if t.anchor == t.tile {
		t.anchor = -1
	}
	e.rev++
}

// ---- tile operations ----

// CopyTile copies the selected tile (its cells, colour and tag).
func (e *Editor) CopyTile() {
	c, err := e.tm.TileContent(e.tiles.tile)
	if err != nil {
		e.refuse(err)
		return
	}
	e.tiles.tileClip = &c
	e.msg = ""
}

// PasteTile puts the copied tile into the selected tile as one undo step.
func (e *Editor) PasteTile() {
	c, i := e.tiles.tileClip, e.tiles.tile
	if c == nil {
		return
	}
	e.assign(func() error { return e.tm.SetTileContent(i, *c) })
}

// DuplicateTile appends a copy of each selected tile as one undo step and
// selects the copies.
func (e *Editor) DuplicateTile() {
	lo, hi := e.tileRange()
	e.assign(func() error {
		n, err := e.tm.DuplicateTiles(lo, hi)
		if err == nil {
			e.tiles.anchor, e.tiles.tile = -1, n+hi-lo
			if hi > lo {
				e.tiles.anchor = n
			}
		}
		return err
	})
}

// FlipTile mirrors the selected tiles (cells, and with TurnChars the
// characters) as one undo step.
func (e *Editor) FlipTile(horizontal bool) {
	lo, hi := e.tileRange()
	added := 0
	e.assign(func() (err error) {
		added, err = e.tm.FlipTiles(lo, hi, horizontal, e.tiles.turnChars)
		return err
	})
	e.sayCharsAdded(added)
}

// RotateTile turns the selected square tiles a quarter turn clockwise (or
// back) as one undo step; tiles of other shapes are refused.
func (e *Editor) RotateTile(clockwise bool) {
	lo, hi := e.tileRange()
	added := 0
	e.assign(func() (err error) {
		added, err = e.tm.RotateTiles(lo, hi, clockwise, e.tiles.turnChars)
		return err
	})
	e.sayCharsAdded(added)
}

func (e *Editor) sayCharsAdded(n int) {
	if n > 0 && e.msg == "" {
		e.msg = e.tr.TF("gfx_tm_chars_added", map[string]any{"N": n})
	}
}

// SetTurnChars chooses whether flipping and rotating tiles also turns the
// characters (which may add characters).
func (e *Editor) SetTurnChars(on bool) { e.tiles.turnChars = on; e.rev++ }

// TurnChars reports the option set by SetTurnChars.
func (e *Editor) TurnChars() bool { return e.tiles.turnChars }

// SetMapSize sets the size of the map as one undo step.
func (e *Editor) SetMapSize(w, h int) {
	e.assign(func() error { return e.tm.ResizeMap(w, h) })
	e.tiles.clamp(e.tm)
}

func (e *Editor) toggleFrame(f int) {
	if e.tiles.frame == f {
		f = 0
	}
	e.SetFrame(f)
}

// SetFrame shows a screen frame over the map: 0 none, 1 for 40x25
// characters, 2 for 38x24 (the visible part with scroll borders).
func (e *Editor) SetFrame(f int) { e.tiles.frame = min(max(f, 0), 2); e.rev++ }

// Frame returns what SetFrame set.
func (e *Editor) Frame() int { return e.tiles.frame }

// ScrollMap moves the first visible map cell by (dx, dy) cells.
func (e *Editor) ScrollMap(dx, dy int) {
	t := &e.tiles
	t.mapX, t.mapY = t.mapX+dx, t.mapY+dy
	t.clamp(e.tm)
	e.rev++
}

// tileHJKL is h, j, k or l of the Vim mode in a tile project: they scroll the
// map when it has the focus (Shift: a screen), else they move the character
// on the sheet.
func (e *Editor) tileHJKL(ke key.Event) {
	t := &e.tiles
	if t.mapFocus {
		name := map[key.Name]key.Name{"H": key.NameLeftArrow, "L": key.NameRightArrow, "K": key.NameUpArrow, "J": key.NameDownArrow}[ke.Name]
		ke.Name = name
		e.mapKey(ke)
		return
	}
	dx, dy := 0, 0
	switch ke.Name {
	case "H":
		dx = -1
	case "L":
		dx = 1
	case "K":
		dy = -1
	case "J":
		dy = 1
	}
	t.char = min(max(t.char+dx+16*dy, 0), e.tm.Chars()-1)
	e.sel = nil
	e.rev++
}

// mapKey handles the keys of the tile editor: the arrows, Home and End scroll
// the map when it has the focus (Shift: a screen), [ and ] choose the
// previous and next tile, comma and full stop the previous and next character.
func (e *Editor) mapKey(ke key.Event) {
	t := &e.tiles
	shift := ke.Modifiers.Contain(key.ModShift)
	step := func(dx, dy int) {
		if shift {
			dx, dy = dx*max(t.viewW, 1), dy*max(t.viewH, 1)
		}
		e.ScrollMap(dx, dy)
	}
	mw, mh := e.tm.MapSize()
	switch ke.Name {
	case key.NameLeftArrow:
		step(-1, 0)
	case key.NameRightArrow:
		step(1, 0)
	case key.NameUpArrow:
		step(0, -1)
	case key.NameDownArrow:
		step(0, 1)
	case key.NameHome:
		t.mapX, t.mapY = 0, 0
		e.rev++
	case key.NameEnd:
		t.mapX, t.mapY = max(mw-t.viewW, 0), max(mh-t.viewH, 0)
		t.clamp(e.tm)
		e.rev++
	case "[", "]":
		if e.tm.TileSystem() {
			d := 1
			if ke.Name == "[" {
				d = -1
			}
			t.tile, t.anchor = min(max(t.tile+d, 0), e.tm.Tiles()-1), -1
			e.rev++
		}
	case ",", ".":
		d := 1
		if ke.Name == "," {
			d = -1
		}
		t.char = min(max(t.char+d, 0), e.tm.Chars()-1)
		e.sel = nil
		e.rev++
	}
}

// ---- input ----

func (e *Editor) tileSheetInput(gtx layout.Context) {
	t := &e.tiles
	sr := t.sheetR
	st := op.Offset(sr.Min).Push(gtx.Ops)
	evs := e.area(gtx, "tsheet", sr.Size(), true)
	st.Pop()
	rows := sr.Dy() / (8 * t.sheetZ)
	total := (e.tm.Chars() + 15) / 16
	for _, ev := range evs {
		switch ev.Kind {
		case pointer.Scroll:
			if ev.Scroll.Y > 0 {
				t.sheetScroll++
			} else if ev.Scroll.Y < 0 {
				t.sheetScroll--
			}
			t.sheetScroll = min(max(t.sheetScroll, 0), max(total-rows, 0))
			gtx.Execute(op.InvalidateCmd{})
		case pointer.Press, pointer.Drag:
			p := ev.Position.Round()
			if p.X < 0 || p.Y < 0 {
				continue
			}
			ch := (p.Y/(8*t.sheetZ)+t.sheetScroll)*16 + p.X/(8*t.sheetZ)
			if p.X/(8*t.sheetZ) < 16 && ch >= 0 && ch < e.tm.Chars() {
				t.char, e.sel, t.mapFocus = ch, nil, false
				e.rev++
				gtx.Execute(key.FocusCmd{Tag: e})
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
}

func (e *Editor) strokeStart(kind int) {
	e.tiles.painting = kind
	e.tm.Begin()
	e.tiles.depth0 = e.h.UndoDepth()
}

func (e *Editor) strokeStop() {
	e.tiles.painting = 0
	e.tm.End()
	if e.h.UndoDepth() != e.tiles.depth0 {
		e.commit()
	}
}

// tileCellInput handles the tile being edited: a click puts the selected
// character in the cell, a click with the secondary button picks the
// character of the cell.
func (e *Editor) tileCellInput(gtx layout.Context) {
	t := &e.tiles
	if !e.tm.TileSystem() || t.tileR.Empty() {
		return
	}
	r := t.tileR
	st := op.Offset(r.Min).Push(gtx.Ops)
	evs := e.area(gtx, "ttile", r.Size(), false)
	st.Pop()
	tw, th := e.tm.TileSize()
	for _, ev := range evs {
		p := ev.Position.Round()
		x, y := floorDiv(p.X, 8*t.tileZ), floorDiv(p.Y, 8*t.tileZ)
		in := x >= 0 && y >= 0 && x < tw && y < th
		switch ev.Kind {
		case pointer.Press:
			gtx.Execute(key.FocusCmd{Tag: e})
			t.mapFocus = false
			if !in {
				continue
			}
			if ev.Buttons.Contain(pointer.ButtonSecondary) {
				t.char = min(max(e.tm.TileCell(t.tile, x, y), 0), e.tm.Chars()-1)
				e.rev++
				continue
			}
			e.strokeStart(1)
			e.paintCell(x, y)
		case pointer.Drag:
			if t.painting == 1 && in {
				e.paintCell(x, y)
			}
		case pointer.Release:
			if t.painting == 1 {
				e.strokeStop()
			}
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (e *Editor) paintCell(x, y int) {
	if err := e.setTileCell(x, y); err != nil {
		e.refuse(err)
	}
}

// tileMapInput handles the map: a click puts the selected tile, a click with
// the secondary button picks the tile of the cell, the wheel scrolls.
func (e *Editor) tileMapInput(gtx layout.Context) {
	t := &e.tiles
	r := t.mapR
	if r.Empty() {
		return
	}
	st := op.Offset(r.Min).Push(gtx.Ops)
	evs := e.area(gtx, "tmap", r.Size(), true)
	st.Pop()
	tw, th := 1, 1
	if e.tm.TileSystem() {
		tw, th = e.tm.TileSize()
	}
	cw, ch := 8*tw*t.mapZoom, 8*th*t.mapZoom
	mw, mh := e.tm.MapSize()
	for _, ev := range evs {
		p := ev.Position.Round()
		x, y := floorDiv(p.X, cw)+t.mapX, floorDiv(p.Y, ch)+t.mapY
		in := x >= 0 && y >= 0 && x < mw && y < mh && p.X >= 0 && p.Y >= 0
		switch ev.Kind {
		case pointer.Scroll:
			dx, dy := int(ev.Scroll.X), int(ev.Scroll.Y)
			if ev.Modifiers.Contain(key.ModShift) {
				dx, dy = dy, dx
			}
			t.mapX, t.mapY = t.mapX+dx, t.mapY+dy
			t.clamp(e.tm)
		case pointer.Press:
			gtx.Execute(key.FocusCmd{Tag: e})
			t.mapFocus = true
			if !in {
				continue
			}
			if ev.Buttons.Contain(pointer.ButtonSecondary) {
				e.pickMap(x, y)
				continue
			}
			switch t.mapTool {
			case MapPaint:
				e.strokeStart(2)
				e.paintMap(x, y)
			case MapFlood:
				e.FloodMap(x, y)
			default:
				t.painting = 3
				t.dragA, t.dragB = image.Pt(x, y), image.Pt(x, y)
			}
		case pointer.Drag:
			switch {
			case t.painting == 2 && in:
				e.paintMap(x, y)
			case t.painting == 3:
				t.dragB = image.Pt(min(max(x, 0), mw-1), min(max(y, 0), mh-1))
			}
		case pointer.Release:
			switch t.painting {
			case 2:
				e.strokeStop()
			case 3:
				t.painting = 0
				t.dragB = image.Pt(min(max(x, 0), mw-1), min(max(y, 0), mh-1))
				r := dragRect(t.dragA, t.dragB)
				if t.mapTool == MapSelect {
					t.mapSel = &r
				} else {
					e.FillMapRect(r)
				}
			}
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (e *Editor) paintMap(x, y int) {
	gen := e.tm.Gen(gfx.PartMap)
	if err := e.tm.SetMapCell(x, y, e.mapValue()); err != nil {
		e.refuse(err)
		return
	}
	e.noteMapCells(image.Rect(x, y, x+1, y+1), gen)
}

func (e *Editor) pickMap(x, y int) {
	v := e.tm.MapCell(x, y)
	if v < 0 {
		return
	}
	if e.tm.TileSystem() {
		e.tiles.tile = min(v, e.tm.Tiles()-1)
	} else {
		e.tiles.char = min(v, e.tm.Chars()-1)
	}
	e.rev++
}

// ---- rows ----

func (e *Editor) tileItems() [][]item {
	tr, t := e.tr, e.tm
	mode, method := t.Mode(), t.Method()
	mw, mh := t.MapSize()
	tw, th := t.TileSize()
	row1 := []item{
		{id: "tmh", label: tr.T("gfx_tm_hires"), on: mode == gfx.TileHires, act: func() { e.setTileMode(gfx.TileHires) }},
		{id: "tmm", label: tr.T("gfx_tm_multi"), on: mode == gfx.TileMulti, act: func() { e.setTileMode(gfx.TileMulti) }},
		{id: "tme", label: tr.T("gfx_tm_ecm"), on: mode == gfx.TileECM, act: func() { e.setTileMode(gfx.TileECM) }},
		{id: "tcg", label: tr.T("gfx_tm_global"), on: method == gfx.ColourGlobal, act: func() { e.setTileMethod(gfx.ColourGlobal) }},
		{id: "tct", label: tr.T("gfx_tm_per_tile"), on: method == gfx.ColourPerTile, act: func() { e.setTileMethod(gfx.ColourPerTile) }},
		{id: "tcc", label: tr.T("gfx_tm_per_char"), on: method == gfx.ColourPerChar, act: func() { e.setTileMethod(gfx.ColourPerChar) }},
		{id: "tver", label: tr.TF("gfx_tm_version", map[string]any{"V": t.Version()}), w: 84, act: e.NextVersion},
	}
	row2 := []item{
		{id: "tcp", label: "<", w: 26, act: func() { e.tiles.char = max(e.tiles.char-1, 0); e.rev++ }},
		{id: "tcl", label: tr.TF("gfx_tm_char_n", map[string]any{"Cur": e.tiles.char, "N": t.Chars()}), w: 110},
		{id: "tcn", label: ">", w: 26, act: func() { e.tiles.char = min(e.tiles.char+1, t.Chars()-1); e.rev++ }},
		{id: "tca", label: tr.T("gfx_tm_add_char"), act: e.AddChar},
		{id: "tcd", label: tr.T("gfx_tm_del_char"), act: e.DeleteChar},
	}
	if t.TileSystem() {
		row2 = append(row2,
			item{id: "ttp", label: "<", w: 26, act: func() { e.tiles.tile = max(e.tiles.tile-1, 0); e.rev++ }},
			item{id: "ttl", label: tr.TF("gfx_tm_tile_n", map[string]any{"Cur": e.tiles.tile, "N": t.Tiles(), "W": tw, "H": th}), w: 150},
			item{id: "ttn", label: ">", w: 26, act: func() { e.tiles.tile = min(e.tiles.tile+1, t.Tiles()-1); e.rev++ }},
			item{id: "tta", label: tr.T("gfx_tm_add_tile"), act: e.AddTile},
			item{id: "ttd", label: tr.T("gfx_tm_del_tile"), act: e.DeleteTile})
	}
	row3 := []item{
		{id: "tmwd", label: tr.T("gfx_tm_w_dec"), act: func() { e.ResizeMap(-1, 0) }},
		{id: "tmwi", label: tr.T("gfx_tm_w_inc"), act: func() { e.ResizeMap(1, 0) }},
		{id: "tmhd", label: tr.T("gfx_tm_h_dec"), act: func() { e.ResizeMap(0, -1) }},
		{id: "tmhi", label: tr.T("gfx_tm_h_inc"), act: func() { e.ResizeMap(0, 1) }},
		{id: "tmsz", label: tr.TF("gfx_tm_map_n", map[string]any{"W": mw, "H": mh}), w: 110},
		{id: "tmfill", label: tr.T("gfx_tm_fill"), act: e.FillMap},
		{id: "tszd", label: "-", w: 26, act: func() { e.SetSheetZoom(e.tiles.sheetZ - 1) }},
		{id: "tszl", label: tr.TF("gfx_tm_sheet_zoom", map[string]any{"Z": e.tiles.sheetZ}), w: 76},
		{id: "tszi", label: "+", w: 26, act: func() { e.SetSheetZoom(e.tiles.sheetZ + 1) }},
		{id: "ttzd", label: "-", w: 26, act: func() { e.SetTileZoom(e.tiles.tileZ - 1) }},
		{id: "ttzl", label: tr.TF("gfx_tm_tile_zoom", map[string]any{"Z": e.tiles.tileZ}), w: 76},
		{id: "ttzi", label: "+", w: 26, act: func() { e.SetTileZoom(e.tiles.tileZ + 1) }},
		{id: "tmzd", label: "-", w: 26, act: func() { e.SetMapZoom(e.tiles.mapZoom - 1) }},
		{id: "tmzl", label: tr.TF("gfx_tm_zoom", map[string]any{"Z": e.tiles.mapZoom}), w: 90},
		{id: "tmzi", label: "+", w: 26, act: func() { e.SetMapZoom(e.tiles.mapZoom + 1) }},
	}
	row4 := []item{
		{id: "tmtp", label: tr.T("gfx_tm_tool_paint"), on: e.tiles.mapTool == MapPaint, act: func() { e.SetMapTool(MapPaint) }},
		{id: "tmtr", label: tr.T("gfx_tm_tool_rect"), on: e.tiles.mapTool == MapRect, act: func() { e.SetMapTool(MapRect) }},
		{id: "tmtf", label: tr.T("gfx_tm_tool_flood"), on: e.tiles.mapTool == MapFlood, act: func() { e.SetMapTool(MapFlood) }},
		{id: "tmts", label: tr.T("gfx_tm_tool_select"), on: e.tiles.mapTool == MapSelect, act: func() { e.SetMapTool(MapSelect) }},
		{id: "tmcp", label: tr.T("gfx_tm_copy"), act: e.CopyMap},
		{id: "tmps", label: tr.T("gfx_tm_paste"), act: e.PasteMap},
		{id: "tmf40", label: tr.T("gfx_tm_frame40"), on: e.tiles.frame == 1, act: func() { e.toggleFrame(1) }},
		{id: "tmf38", label: tr.T("gfx_tm_frame38"), on: e.tiles.frame == 2, act: func() { e.toggleFrame(2) }},
	}
	rows := [][]item{row1, row2, row3, row4}
	if t.TileSystem() {
		rows = append(rows, []item{
			{id: "ttcp", label: tr.T("gfx_tm_tile_copy"), act: e.CopyTile},
			{id: "ttps", label: tr.T("gfx_tm_tile_paste"), act: e.PasteTile},
			{id: "ttdup", label: tr.T("gfx_tm_tile_dup"), act: e.DuplicateTile},
			{id: "ttfh", label: tr.T("gfx_tm_tile_fliph"), act: func() { e.FlipTile(true) }},
			{id: "ttfv", label: tr.T("gfx_tm_tile_flipv"), act: func() { e.FlipTile(false) }},
			{id: "ttrot", label: tr.T("gfx_tm_tile_rot"), act: func() { e.RotateTile(true) }},
			{id: "ttrotl", label: tr.T("gfx_tm_tile_rotl"), act: func() { e.RotateTile(false) }},
			{id: "ttch", label: tr.T("gfx_tm_tile_chars"), on: e.tiles.turnChars, act: func() { e.SetTurnChars(!e.tiles.turnChars) }},
			{id: "topt", label: tr.T("gfx_tm_optimise"), on: e.OptimisePending(), act: e.OptimiseTiles},
		})
	} else {
		rows = append(rows, []item{{id: "topt", label: tr.T("gfx_tm_optimise"), on: e.OptimisePending(), act: e.OptimiseTiles}})
	}
	return rows
}

// tileTargets are the colours the palette strip assigns in a tile/map
// project.
func (e *Editor) tileTargets() []target {
	tr, t := e.tr, e.tm
	multi := e.tiles.charMulti(t)
	proj := func(i int, id string, pen int) target {
		return target{label: tileColourName(tr, id), pen: pen,
			get: func() int { return int(t.Colours()[i]) },
			set: func(c int) error { col := t.Colours(); col[i] = uint8(c); return t.SetColours(col) }}
	}
	out := []target{proj(gfx.TileBg1, "gfx_tm_bg1", 0)}
	if t.Mode() != gfx.TileHires {
		out = append(out, proj(gfx.TileMC1, "gfx_tm_mc1", 1), proj(gfx.TileMC2, "gfx_tm_mc2", 2))
	}
	if t.Mode() == gfx.TileECM {
		out = append(out, proj(gfx.TileBg4, "gfx_tm_bg4", -1))
	}
	ch := e.tiles.char
	charPen := 1
	if multi {
		charPen = 3
	}
	switch {
	case t.Method() == gfx.ColourPerChar && t.Version() >= 5:
		out = append(out, target{label: tr.T("gfx_tm_char_colour"), pen: charPen,
			get: func() int { return int(t.CharAttr(ch) & 15) },
			set: func(c int) error { return t.SetCharAttr(ch, t.CharAttr(ch)&0xF0|byte(c)) }})
	case t.Method() == gfx.ColourPerChar:
		out = append(out, target{label: tr.T("gfx_tm_cell_colour"), pen: charPen,
			get: func() int { return e.tiles.cellColour },
			set: func(c int) error { e.tiles.cellColour = c; return nil }})
	case t.Method() == gfx.ColourPerTile:
		tile := e.tiles.tile
		out = append(out, target{label: tr.T("gfx_tm_tile_colour"), pen: charPen,
			get: func() int { return t.TileColour(tile) },
			set: func(c int) error { return t.SetTileColour(tile, c) }})
	default:
		out = append(out, proj(gfx.TileChar, "gfx_tm_char_colour", charPen))
	}
	return out
}

// dragRect is the rectangle of cells between two corner cells, both included.
func dragRect(a, b image.Point) image.Rectangle {
	r := image.Rectangle{Min: a, Max: b}.Canon()
	r.Max = r.Max.Add(image.Pt(1, 1))
	return r
}

// SetMapTool chooses what the map does with the pointer.
func (e *Editor) SetMapTool(t MapTool) {
	if e.tm != nil {
		e.tiles.mapTool = t
	}
}

// MapTool returns the selected map tool.
func (e *Editor) MapTool() MapTool { return e.tiles.mapTool }

// MapSelection returns the selected cells of the map, nil for none.
func (e *Editor) MapSelection() *image.Rectangle { return e.tiles.mapSel }

// SelectMapCells selects a rectangle of map cells (Max exclusive); the empty
// rectangle clears the selection.
func (e *Editor) SelectMapCells(r image.Rectangle) {
	w, h := e.tm.MapSize()
	r = r.Canon().Intersect(image.Rect(0, 0, w, h))
	if r.Empty() {
		e.tiles.mapSel = nil
		return
	}
	e.tiles.mapSel = &r
}

// FillMapRect fills the cells of r (Max exclusive) with the selected tile (or
// character without tiles) as one undo step.
func (e *Editor) FillMapRect(r image.Rectangle) {
	v, gen := e.mapValue(), e.tm.Gen(gfx.PartMap)
	e.assign(func() error { return e.tm.FillMap(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), v) })
	e.noteMapCells(r, gen)
}

// FloodMap replaces the cells connected to (x, y) that have its value with the
// selected tile. It visits each cell at most once.
func (e *Editor) FloodMap(x, y int) {
	t := e.tm
	w, h := t.MapSize()
	old, v := t.MapCell(x, y), e.mapValue()
	if old < 0 || old == v {
		return
	}
	e.assign(func() error {
		t.Begin()
		defer t.End()
		seen := make([]bool, w*h)
		stack := []int{y*w + x}
		seen[y*w+x] = true
		for len(stack) > 0 {
			c := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			cx, cy := c%w, c/w
			if err := t.SetMapCell(cx, cy, v); err != nil {
				t.Abort()
				return err
			}
			for _, n := range [4][2]int{{cx - 1, cy}, {cx + 1, cy}, {cx, cy - 1}, {cx, cy + 1}} {
				if n[0] < 0 || n[1] < 0 || n[0] >= w || n[1] >= h || seen[n[1]*w+n[0]] || t.MapCell(n[0], n[1]) != old {
					continue
				}
				seen[n[1]*w+n[0]] = true
				stack = append(stack, n[1]*w+n[0])
			}
		}
		return nil
	})
}

// CopyMap copies the selected cells of the map (or the whole map).
func (e *Editor) CopyMap() {
	w, h := e.tm.MapSize()
	r := image.Rect(0, 0, w, h)
	if e.tiles.mapSel != nil {
		r = *e.tiles.mapSel
	}
	c := &mapClip{w: r.Dx(), h: r.Dy(), cells: make([]int, 0, r.Dx()*r.Dy())}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c.cells = append(c.cells, e.tm.MapCell(x, y))
		}
	}
	e.tiles.clip = c
	e.msg = ""
}

// PasteMap puts the copied cells with their top left at the selection (or at
// the first visible cell); what falls outside the map is dropped. It is one
// undo step.
func (e *Editor) PasteMap() {
	c := e.tiles.clip
	if c == nil {
		return
	}
	ox, oy := e.tiles.mapX, e.tiles.mapY
	if s := e.tiles.mapSel; s != nil {
		ox, oy = s.Min.X, s.Min.Y
	}
	limit := e.tm.MapLimit()
	e.assign(func() error {
		e.tm.Begin()
		defer e.tm.End()
		for j := 0; j < c.h; j++ {
			for i := 0; i < c.w; i++ {
				v := c.cells[j*c.w+i]
				if v < 0 || v >= limit || e.tm.MapCell(ox+i, oy+j) < 0 {
					continue
				}
				if err := e.tm.SetMapCell(ox+i, oy+j, v); err != nil {
					e.tm.Abort()
					return err
				}
			}
		}
		return nil
	})
}

// SetTileZoom, SetSheetZoom and SetMapZoom set the zoom of the three areas of
// the tile editor: 1 to 16 for the tile (0: the largest that fits), 1 to 4 for
// the sheet and 1 to 8 for the map.
func (e *Editor) SetTileZoom(z int)  { e.tiles.tileZoom = min(max(z, 0), 16); e.rev++ }
func (e *Editor) SetSheetZoom(z int) { e.tiles.sheetZoom = min(max(z, 1), 4); e.rev++ }
func (e *Editor) SetMapZoom(z int)   { e.tiles.mapZoom = min(max(z, 1), 8); e.rev++ }

// TileZooms returns the zooms in use: sheet, tile and map.
func (e *Editor) TileZooms() (sheet, tile, mp int) {
	return e.tiles.sheetZ, e.tiles.tileZ, e.tiles.mapZoom
}

// SetTileTag sets the tag of the selected tile (a byte the game code reads).
func (e *Editor) SetTileTag(v int) {
	i := e.tiles.tile
	e.assign(func() error { return e.tm.SetTileTag(i, byte(min(max(v, 0), 255))) })
}

// SetCharMaterial sets the material (the high nibble of the attribute) of the
// selected character.
func (e *Editor) SetCharMaterial(v int) {
	ch := e.tiles.char
	e.assign(func() error {
		return e.tm.SetCharAttr(ch, e.tm.CharAttr(ch)&15|byte(min(max(v, 0), 15))<<4)
	})
}

// SetTileName names the selected tile.
func (e *Editor) SetTileName(name string) {
	i := e.tiles.tile
	e.assign(func() error { return e.tm.SetTileName(i, name) })
}

// layoutTileMeta draws the row of the name, tag and material.
func (e *Editor) layoutTileMeta(gtx layout.Context, th *material.Theme, y, h int) {
	t, tm := &e.tiles, e.tm
	x := 4
	if tm.TileSystem() {
		// The text follows the model until the user types in it.
		if !t.nameInit || t.nameTile != t.tile || (t.nameRev != e.rev && !gtx.Focused(&t.nameEd)) {
			t.nameInit, t.nameTile, t.nameRev = true, t.tile, e.rev
			t.nameEd.SetText(tm.TileName(t.tile))
		}
		for {
			ev, ok := t.nameEd.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				e.SetTileName(t.nameEd.Text())
				t.nameRev = e.rev
			}
		}
		text(gtx, th, e.tr.T("gfx_tm_name"), image.Pt(x, y+3), colDim(), 12)
		x += gtx.Dp(unit.Dp(len([]rune(e.tr.T("gfx_tm_name")))*7 + 8))
		box := image.Rect(x, y, x+gtx.Dp(170), y+h)
		e.editorBox(gtx, th, box, &t.nameEd, e.tr.T("gfx_tm_name_hint"))
		x = box.Max.X + gtx.Dp(8)
		tag := int(tm.TileTag(t.tile))
		x = e.row(gtx, th, x, y, h, []item{
			{id: "ttagd", label: "-", w: 26, act: func() { e.SetTileTag(tag - 1) }},
			{id: "ttag", label: e.tr.TF("gfx_tm_tag", map[string]any{"N": tag}), w: 80},
			{id: "ttagi", label: "+", w: 26, act: func() { e.SetTileTag(tag + 1) }},
		}) + gtx.Dp(8)
	}
	mat := int(tm.CharAttr(t.char) >> 4)
	x = e.row(gtx, th, x, y, h, []item{
		{id: "tmatd", label: "-", w: 26, act: func() { e.SetCharMaterial(mat - 1) }},
		{id: "tmat", label: e.tr.TF("gfx_tm_material", map[string]any{"N": mat}), w: 110},
		{id: "tmati", label: "+", w: 26, act: func() { e.SetCharMaterial(mat + 1) }},
	}) + gtx.Dp(8)

	// The size of the map, typed as WxH.
	mw, mh := tm.MapSize()
	if !t.sizeInit || (t.sizeRev != e.rev && !gtx.Focused(&t.sizeEd)) {
		t.sizeInit, t.sizeRev = true, e.rev
		t.sizeEd.SetText(itoa(mw) + "x" + itoa(mh))
	}
	for {
		ev, ok := t.sizeEd.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			if w, hh, ok := parseMapSize(t.sizeEd.Text()); ok {
				e.SetMapSize(w, hh)
			} else {
				e.msg = e.tr.T("gfx_tm_map_size_usage")
			}
			t.sizeRev = -1
		}
	}
	text(gtx, th, e.tr.T("gfx_tm_map_size"), image.Pt(x, y+3), colDim(), 12)
	x += gtx.Dp(unit.Dp(len([]rune(e.tr.T("gfx_tm_map_size")))*7 + 8))
	box := image.Rect(x, y, x+gtx.Dp(90), y+h)
	e.editorBox(gtx, th, box, &t.sizeEd, e.tr.T("gfx_tm_map_size_hint"))
	if !tm.TileSystem() {
		return
	}

	// The size of the tiles, typed as WxH: Enter asks, Enter again changes.
	x = box.Max.X + gtx.Dp(12)
	tw, thh := tm.TileSize()
	if !t.tsizeInit || (t.tsizeRev != e.rev && !gtx.Focused(&t.tsizeEd)) {
		t.tsizeInit, t.tsizeRev = true, e.rev
		t.tsizeEd.SetText(itoa(tw) + "x" + itoa(thh))
	}
	for {
		ev, ok := t.tsizeEd.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			if w, hh, ok := parseMapSize(t.tsizeEd.Text()); ok && w <= gfx.MaxTileSide && hh <= gfx.MaxTileSide {
				e.SetTileSize(w, hh)
			} else {
				e.msg = e.tr.T("gfx_tm_tsize_usage")
			}
			t.tsizeRev = -1
		}
	}
	text(gtx, th, e.tr.T("gfx_tm_tile_size"), image.Pt(x, y+3), colDim(), 12)
	x += gtx.Dp(unit.Dp(len([]rune(e.tr.T("gfx_tm_tile_size")))*7 + 8))
	e.editorBox(gtx, th, image.Rect(x, y, x+gtx.Dp(70), y+h), &t.tsizeEd, e.tr.T("gfx_tm_map_size_hint"))
}

// parseMapSize reads "WxH" (or "W x H", "WXH", "W*H") with W and H from 1 to
// 9999.
func parseMapSize(s string) (w, h int, ok bool) {
	s = strings.TrimSpace(s)
	i := strings.IndexAny(s, "xX*")
	if i <= 0 || i == len(s)-1 {
		return 0, 0, false
	}
	num := func(t string) (int, bool) {
		t = strings.TrimSpace(t)
		if len(t) == 0 || len(t) > 4 {
			return 0, false
		}
		n := 0
		for k := 0; k < len(t); k++ {
			if t[k] < '0' || t[k] > '9' {
				return 0, false
			}
			n = n*10 + int(t[k]-'0')
		}
		return n, n > 0
	}
	w, ok1 := num(s[:i])
	h, ok2 := num(s[i+1:])
	return w, h, ok1 && ok2
}
