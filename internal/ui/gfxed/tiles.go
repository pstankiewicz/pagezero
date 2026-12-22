package gfxed

import (
	"errors"
	"image"
	"image/color"
	"path/filepath"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/c64/screen"
	"pagezero/internal/fsutil"
	"pagezero/internal/gfx"
	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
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
	anchor     int // other end of the selected range of tiles, -1 for none
	tsScroll   int // first visible row of the tile sheet
	tileClip   *gfx.TileClip
	turnChars  bool // flip and rotate turn the characters too
	mapFocus   bool // the map was clicked last (or is a stop of the ring): the arrow keys move its cursor
	curX, curY int  // the map cursor of the keyboard, in map cells
	kbdPaint   bool // Space is down on the map: a stroke made with the keyboard
	frame      int  // screen frame over the map: 0 off, 1 40x25, 2 38x24
	viewW      int  // map cells visible in the last frame
	viewH      int
	sizeEd     widget.Editor
	sizeRev    int
	sizeInit   bool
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
	barsHit             struct{} // pointer target of the bars' wheel
	barsScroll, barsNat int      // scroll of the bars and their full height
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
	set := make([]fsutil.SetFile, len(files))
	out := make([]string, len(files))
	for i, x := range files {
		out[i] = base + x.suffix
		set[i] = fsutil.SetFile{Path: out[i], Data: x.data}
	}
	// All files go to temporary names first, so a failure leaves the old set.
	if err := fsutil.WriteSet(set, 0o644); err != nil {
		return nil, err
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
	pa, pb := 24, 36
	if w < 640 {
		// A narrow window gives the map half of the width.
		pa, pb = 20, 30
	}
	a := image.Rect(body.Min.X, body.Min.Y, body.Min.X+w*pa/100, body.Max.Y)
	b := image.Rect(a.Max.X, body.Min.Y, a.Max.X+w*pb/100, body.Max.Y)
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
	// The two captions wrap; every extra line pushes the tile down.
	uc0, ut0 := e.usage()
	capW := b.Dx() - 8
	extraLines := len(e.wrapLabel(gtx, th, e.tr.TF("gfx_tm_char_info", map[string]any{"Char": hex4(t.char), "N": e.tm.Chars(), "Uses": e.usesText(uc0, t.char)}), capW)) - 1
	if e.tm.TileSystem() {
		extraLines += len(e.wrapLabel(gtx, th, e.tr.TF("gfx_tm_tile_info", map[string]any{"Tile": t.tile, "N": e.tm.Tiles(), "Name": e.tm.TileName(t.tile), "Uses": e.usesText(ut0, t.tile)}), capW)) - 1
	}
	tileTop := t.sheetR.Max.Y + 62 + max(extraLines, 0)*15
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
	avail := b.Max.X - t.sheetR.Min.X - 2
	// The caption wraps in the panel's width: the counts are the point.
	extra := e.wrapped(gtx, th, e.tr.TF("gfx_tm_char_info", map[string]any{"Char": hex4(t.char), "N": e.tm.Chars(), "Uses": e.usesText(uc, t.char)}),
		image.Pt(t.sheetR.Min.X, t.sheetR.Max.Y+3), avail, false)
	usage := e.usageSummaryLevel(uc, ut, 0)
	for lv := 1; lv < usageLevels && e.textW(gtx, th, usage, 12) > avail; lv++ {
		usage = e.usageSummaryLevel(uc, ut, lv) // a shorter wording, so no count is cut off
	}
	textW(gtx, th, usage, image.Pt(t.sheetR.Min.X, t.sheetR.Max.Y+21+extra), colDim(), 12, avail)

	if e.tm.TileSystem() {
		fill(gtx, t.tileR, e.rgb(int(e.tm.Colours()[gfx.TileBg1])))
		drawImage(gtx, t.tileP, t.tileR.Min, float32(t.tileZ), float32(t.tileZ))
		e.wrapped(gtx, th, e.tr.TF("gfx_tm_tile_info", map[string]any{"Tile": t.tile, "N": e.tm.Tiles(), "Name": e.tm.TileName(t.tile), "Uses": e.usesText(ut, t.tile)}),
			image.Pt(b.Min.X+4, tileTop-20), b.Dx()-8, true)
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
	e.addMapStop(gtx, mr)
	e.drawMapCursor(gtx, mr, func(x, y int) image.Rectangle { return cellRect(x, y, x+1, y+1) })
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
func (e *Editor) usageSummary(chars, tiles []int) string { return e.usageSummaryLevel(chars, tiles, 0) }

// usageLevels is how many wordings of the usage line exist, from the full one
// to the shortest (only the numbers).
const usageLevels = 3

// usageSummaryLevel is usageSummary in the wording of a level: 0 is the full
// line, higher levels are shorter, for a narrow window.
func (e *Editor) usageSummaryLevel(chars, tiles []int, level int) string {
	m := map[string]any{"CU": countUsed(chars), "CN": e.tm.Chars(), "B": e.tm.DataBytes()}
	level = min(max(level, 0), usageLevels-1)
	if !e.tm.TileSystem() {
		switch level {
		case 1:
			return e.tr.TF("gfx_tm_usage_nt_s1", m)
		case 2:
			return e.tr.TF("gfx_tm_usage_nt_s2", m)
		}
		return e.tr.TF("gfx_tm_usage_nt", m)
	}
	m["TU"], m["TN"] = countUsed(tiles), e.tm.Tiles()
	switch level {
	case 1:
		return e.tr.TF("gfx_tm_usage_s1", m)
	case 2:
		return e.tr.TF("gfx_tm_usage_s2", m)
	}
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

// tileHJKL is h, j, k or l of the Vim mode in a tile project: they move the
// map cursor when the map has the focus (Shift: a screen), else they move the character
// on the sheet.
func (e *Editor) tileHJKL(ke key.Event) {
	t := &e.tiles
	if e.mapActive() {
		name := map[key.Name]key.Name{"H": key.NameLeftArrow, "L": key.NameRightArrow, "K": key.NameUpArrow, "J": key.NameDownArrow}[ke.Name]
		ke.Name = name
		e.mapArrow(ke)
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

// mapKey handles [ and ] (the previous and next tile) and comma and full
// stop (the previous and next character) of the tile editor; the arrows of
// the map are mapArrow's.
func (e *Editor) mapKey(ke key.Event) {
	t := &e.tiles
	switch ke.Name {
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
			e.setRing(-1)
			t.mapFocus = true
			if !in {
				continue
			}
			if ev.Buttons.Contain(pointer.ButtonSecondary) {
				e.pickMap(x, y)
				continue
			}
			t.curX, t.curY = min(max(x, 0), mw-1), min(max(y, 0), mh-1)
			e.mapPressAt(x, y)
		case pointer.Drag:
			switch {
			case t.painting == 2 && in:
				e.paintMap(x, y)
			case t.painting == 3:
				t.dragB = image.Pt(min(max(x, 0), mw-1), min(max(y, 0), mh-1))
			}
		case pointer.Release:
			e.mapReleaseAt(min(max(x, 0), mw-1), min(max(y, 0), mh-1))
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

// ---- bars ----

// tileCtls appends the bar of a tile/map project: the mode and colour
// method, the colours, the characters, the tiles, the map, the zooms, the
// screen frames and the tile operations.
func (e *Editor) tileCtls(cs []ctl) []ctl {
	tr, t := e.tr, e.tm
	mode, method := t.Mode(), t.Method()
	mw, mh := t.MapSize()
	seg := func(id, l string, s, arg int, on bool, act actFn) ctl {
		c := b(id, cSeg, icons.None, l, act, arg)
		c.on, c.seg = on, s
		return c
	}
	step := func(id, dec, inc string, v, of int, act actFn) ctl {
		return ctl{id: id, kind: cStep, idDec: dec, idInc: inc, num: v, num2: of, act: act, join: true}
	}
	ver := b("tver", cButton, icons.None, tr.T("gfx_tm_version_l"), actTile, 0)
	ver.num = t.Version()
	ver.tip = tr.T("gfx_tm_version_tip")
	cs = append(cs,
		tip(seg("tmh", tr.T("gfx_tm_hires"), 10, int(gfx.TileHires), mode == gfx.TileHires, actTileMode), tr.T("gfx_tm_tip_hires"), "", 0),
		tip(seg("tmm", tr.T("gfx_tm_multi"), 10, int(gfx.TileMulti), mode == gfx.TileMulti, actTileMode), tr.T("gfx_tm_tip_multi"), "", 0),
		tip(seg("tme", tr.T("gfx_tm_ecm"), 10, int(gfx.TileECM), mode == gfx.TileECM, actTileMode), tr.T("gfx_tm_tip_ecm"), "", 0),
		gap(),
		label(tr.T("gfx_tm_colour_method")),
		tip(seg("tcg", tr.T("gfx_tm_m_one"), 11, gfx.ColourGlobal, method == gfx.ColourGlobal, actTileMethod), tr.T("gfx_tm_tip_m_one"), "", 0),
		tip(seg("tct", tr.T("gfx_tm_m_tile"), 11, gfx.ColourPerTile, method == gfx.ColourPerTile, actTileMethod), tr.T("gfx_tm_tip_m_tile"), "", 0),
		tip(seg("tcc", tr.T("gfx_tm_m_char"), 11, gfx.ColourPerChar, method == gfx.ColourPerChar, actTileMethod), tr.T("gfx_tm_tip_m_char"), "", 0),
		ver,
		gap(),
	)
	// The colours: compact slots, then the 16 colours.
	cs = e.slotCtls(cs)
	cs = e.swatchCtls(cs, false)
	cs = append(cs, gap(), ctl{kind: cBreak},
		label(tr.T("gfx_tm_chars_l")), tip(step("tcl", "tcp", "tcn", e.tiles.char, t.Chars(), actTileChar), tr.T("gfx_tm_tip_char"), "", 0),
		tip(b("tca", cIcon, icons.Plus, "", actTile, 1), tr.T("gfx_tm_add_char"), "", 0),
		tip(b("tcd", cIcon, icons.Trash2, "", actTile, 2), tr.T("gfx_tm_del_char"), "", 0),
		softGap(),
	)
	if t.TileSystem() {
		cs = append(cs,
			label(tr.T("gfx_tm_tile_l")), tip(step("ttl", "ttp", "ttn", e.tiles.tile, t.Tiles(), actTileTile), tr.T("gfx_tm_tip_tile"), "", 0),
			tip(b("tta", cIcon, icons.Plus, "", actTile, 3), tr.T("gfx_tm_add_tile"), "", 0),
			tip(b("ttd", cIcon, icons.Trash2, "", actTile, 4), tr.T("gfx_tm_del_tile"), "", 0),
			softGap(),
		)
	}
	cs = append(cs,
		label(tr.T("gfx_tm_width")), tip(step("tmsw", "tmwd", "tmwi", mw, noNum, actTileMapW), tr.T("gfx_tm_tip_width"), "", 0),
		label(tr.T("gfx_tm_height")), tip(step("tmsh", "tmhd", "tmhi", mh, noNum, actTileMapH), tr.T("gfx_tm_tip_height"), "", 0),
		tip(b("tmfill", cIcon, icons.PaintBucket, "", actTile, 5), tr.T("gfx_tm_fill"), "", 0),
		softGap(),
		label(tr.T("gfx_tm_zoom_l")),
		label(tr.T("gfx_tm_sheet_z")), tip(step("tszl", "tszd", "tszi", e.tiles.sheetZ, noNum, actSheetZoom), tr.T("gfx_tm_tip_sheet_z"), "", 0),
		label(tr.T("gfx_tm_tile_z")), tip(step("ttzl", "ttzd", "ttzi", e.tiles.tileZ, noNum, actTileZoom), tr.T("gfx_tm_tip_tile_z"), "", 0),
		label(tr.T("gfx_tm_map_z")), tip(step("tmzl", "tmzd", "tmzi", e.tiles.mapZoom, noNum, actMapZoom), tr.T("gfx_tm_tip_map_z"), "", 0),
		softGap(),
		tip(b("tmcp", cIcon, icons.Copy, "", actTile, 6), tr.T("gfx_tm_copy_map"), "", 0),
		tip(b("tmps", cIcon, icons.ClipboardPaste, "", actTile, 7), tr.T("gfx_tm_paste_map"), "", 0),
		tip(tog(b("tmf40", cButton, icons.Monitor, "40x25", actTile, 8), e.tiles.frame == 1), tr.T("gfx_tm_frame40"), "", 0),
		tip(tog(b("tmf38", cButton, icons.Monitor, "38x24", actTile, 9), e.tiles.frame == 2), tr.T("gfx_tm_frame38"), "", 0),
	)
	if t.TileSystem() {
		cs = append(cs, softGap(),
			tip(b("ttcp", cIcon, icons.Copy, "", actTile, 10), tr.T("gfx_tm_tile_copy"), "", 0),
			tip(b("ttps", cIcon, icons.ClipboardPaste, "", actTile, 11), tr.T("gfx_tm_tile_paste"), "", 0),
			tip(b("ttdup", cIcon, icons.Layers, "", actTile, 12), tr.T("gfx_tm_tile_dup"), "", 0),
			tip(b("ttfh", cIcon, icons.FlipHorizontal2, "", actTile, 13), tr.T("gfx_tm_tile_fliph"), "", 0),
			tip(b("ttfv", cIcon, icons.FlipVertical2, "", actTile, 14), tr.T("gfx_tm_tile_flipv"), "", 0),
			tip(b("ttrot", cIcon, icons.RotateCw, "", actTile, 15), tr.T("gfx_tm_tile_rot"), "", 0),
			tip(b("ttrotl", cIcon, icons.RotateCcw, "", actTile, 16), tr.T("gfx_tm_tile_rotl"), "", 0),
			tip(tog(b("ttch", cButton, icons.None, tr.T("gfx_tm_tile_chars"), actTile, 17), e.tiles.turnChars), tr.T("gfx_tm_tip_turn_chars"), "", 0),
		)
	}
	return append(cs, softGap(), tip(tog(b("topt", cButton, icons.None, tr.T("gfx_tm_optimise"), actTile, 18), e.OptimisePending()), tr.T("gfx_tm_tip_optimise"), "", 0))
}

func actTileMode(e *Editor, m int)   { e.setTileMode(gfx.TileMode(m)) }
func actTileMethod(e *Editor, m int) { e.setTileMethod(m) }
func actTileChar(e *Editor, d int) {
	e.tiles.char = min(max(e.tiles.char+d, 0), e.tm.Chars()-1)
	e.rev++
}
func actTileTile(e *Editor, d int) {
	e.tiles.tile = min(max(e.tiles.tile+d, 0), e.tm.Tiles()-1)
	e.rev++
}
func actTileMapW(e *Editor, d int) { e.ResizeMap(d, 0) }
func actTileMapH(e *Editor, d int) { e.ResizeMap(0, d) }

func actSheetZoom(e *Editor, d int) { e.SetSheetZoom(e.tiles.sheetZ + d) }
func actTileZoom(e *Editor, d int)  { e.SetTileZoom(e.tiles.tileZ + d) }
func actMapZoom(e *Editor, d int)   { e.SetMapZoom(e.tiles.mapZoom + d) }

func actTile(e *Editor, a int) {
	switch a {
	case 0:
		e.NextVersion()
	case 1:
		e.AddChar()
	case 2:
		e.DeleteChar()
	case 3:
		e.AddTile()
	case 4:
		e.DeleteTile()
	case 5:
		e.FillMap()
	case 6:
		e.CopyMap()
	case 7:
		e.PasteMap()
	case 8:
		e.toggleFrame(1)
	case 9:
		e.toggleFrame(2)
	case 10:
		e.CopyTile()
	case 11:
		e.PasteTile()
	case 12:
		e.DuplicateTile()
	case 13:
		e.FlipTile(true)
	case 14:
		e.FlipTile(false)
	case 15:
		e.RotateTile(true)
	case 16:
		e.RotateTile(false)
	case 17:
		e.SetTurnChars(!e.tiles.turnChars)
	case 18:
		e.OptimiseTiles()
	}
}

// layoutTileBars draws the bars of a tile/map project in r: the controls,
// the row of the tile's name, tag and material and the sizes, and live
// editing. The bars take at most the height that leaves the map its room
// (see tileBarsMax); when they are taller they scroll with the wheel and
// with the keyboard ring. winH is the height of the editor. It returns the
// bottom.
func (e *Editor) layoutTileBars(gtx layout.Context, th *material.Theme, r image.Rectangle, h, winH int) int {
	t := &e.tiles
	maxH := tileBarsMax(gtx, r.Min.Y, winH, h)
	vh := maxH
	if t.barsNat > 0 {
		vh = min(t.barsNat, maxH)
	}
	view := image.Rect(r.Min.X-gtx.Dp(6), r.Min.Y, r.Max.X+gtx.Dp(6), r.Min.Y+vh)
	f := pointer.Filter{Target: &t.barsHit, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}}
	for {
		ev, ok := gtx.Event(f)
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok && pe.Kind == pointer.Scroll {
			t.barsScroll += int(pe.Scroll.Y)
		}
	}
	defer clip.Rect(view).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &t.barsHit)
	oldVis := e.visR
	e.visR = view
	defer func() { e.visR = oldVis }()
	e.grp, e.scrollTo, e.scrollVis = grpTiles, &t.barsScroll, view
	defer func() { e.scrollTo = nil }()

	t.barsScroll = min(max(t.barsScroll, 0), max(t.barsNat-vh, 0))
	in := image.Rect(r.Min.X, r.Min.Y-t.barsScroll, r.Max.X, r.Max.Y)
	e.cTile = e.tileCtls(e.cTile[:0])
	y := e.flow(gtx, th, in, h, e.cTile) + gtx.Dp(4)
	e.grp = grpMeta
	y = e.layoutTileMeta(gtx, th, image.Rect(in.Min.X, y, in.Max.X, in.Max.Y), h) + gtx.Dp(4)
	y = e.layoutTileLive(gtx, th, image.Rect(in.Min.X, y, in.Max.X, in.Max.Y), h)
	nat := y - in.Min.Y
	if nat != t.barsNat {
		t.barsNat = nat
		gtx.Execute(op.InvalidateCmd{})
	}
	if nat > vh {
		// A thin bar at the right edge shows that the bars scroll.
		th0 := max(vh*vh/nat, gtx.Dp(12))
		off := (vh - th0) * t.barsScroll / max(nat-vh, 1)
		kit.FillRRect(gtx.Ops, image.Rect(view.Max.X-gtx.Dp(3), view.Min.Y+off, view.Max.X, view.Min.Y+off+th0), gtx.Dp(2), barsMarkColour())
	}
	return r.Min.Y + min(nat, vh)
}

// barsMarkColour is the colour of the scroll mark of the tile/map bars: the
// shared scroll mark colour (as in the palette, the encyclopedia and the
// settings).
func barsMarkColour() color.NRGBA { return theme.Active().TextSecondary }

// tileBarsMax is the largest height the bars of a tile/map project may take
// from y: what is left leaves the map at least 40 % of the editor or 160 dp
// high, whichever is smaller, and the bars always keep two rows of h.
func tileBarsMax(gtx layout.Context, y, winH, h int) int {
	mapMin := min(winH*40/100, gtx.Dp(160))
	// The map has the right column minus the tile list below it, 22 px for
	// its caption and the margins.
	bodyMin := (mapMin+gtx.Dp(30))*10/7 + gtx.Dp(8)
	return max(winH-y-bodyMin-gtx.Dp(14), 2*h)
}

// layoutTileLive draws the live editing row of a tile/map project: the
// characters go to the address, the colours only when asked.
func (e *Editor) layoutTileLive(gtx layout.Context, th *material.Theme, r image.Rectangle, h int) int {
	if !e.addrFed {
		if e.LiveAddr >= 0 {
			e.addrEd.SetText(formatAddr(e.LiveAddr))
		}
		e.scrEd.SetText(formatAddr(e.ScreenAddr))
		e.addrFed = true
	}
	tr := e.tr
	state := label(tr.T("gfx_live_off"))
	if e.Live {
		state.label = tr.T("gfx_live_active")
	}
	e.grp = grpTileLive
	e.cLive = append(e.cLive[:0],
		tip(tog(b("live", cButton, icons.Monitor, tr.T("gfx_live"), actLive, 0), e.Live), tr.T("gfx_live_tip"), "", 0), state)
	x := r.Min.X
	for i := range e.cLive {
		w := e.ctlW(gtx, th, &e.cLive[i])
		e.drawCtl(gtx, th, image.Rect(x, r.Min.Y, x+w, r.Min.Y+h), &e.cLive[i])
		x += w + gtx.Dp(8)
	}
	y := r.Min.Y
	next := func(w int) {
		if x > r.Min.X && x+w > r.Max.X {
			x, y = r.Min.X, y+h+gtx.Dp(4)
		}
	}
	lw := e.textW(gtx, th, tr.T("gfx_live_addr"), ctlSp) + gtx.Dp(8)
	next(lw + gtx.Dp(110))
	e.field(gtx, th, x, x+lw+gtx.Dp(110), y, h, tr.T("gfx_live_addr"), &e.addrEd, tr.T("gfx_live_addr_hint"))
	x += lw + gtx.Dp(110) + gtx.Dp(12)
	col := tog(b("livecol", cButton, icons.Palette, tr.T("gfx_live_colours"), actLive, 1), e.tiles.liveColours)
	cw := e.ctlW(gtx, th, &col)
	next(cw)
	e.cLive = append(e.cLive, col)
	e.drawCtl(gtx, th, image.Rect(x, y, x+cw, y+h), &e.cLive[len(e.cLive)-1])
	x += cw + gtx.Dp(8)
	lw = e.textW(gtx, th, tr.T("gfx_live_colour_addr"), ctlSp) + gtx.Dp(8)
	next(lw + gtx.Dp(90))
	e.field(gtx, th, x, x+lw+gtx.Dp(90), y, h, tr.T("gfx_live_colour_addr"), &e.scrEd, "")
	x += lw + gtx.Dp(90) + gtx.Dp(12)
	hw := e.textW(gtx, th, tr.T("gfx_live_tiles_hint"), ctlSp)
	next(min(hw, r.Dx()))
	textW(gtx, th, tr.T("gfx_live_tiles_hint"), image.Pt(x, y+(h-gtx.Sp(14))/2), colDim(), ctlSp, r.Max.X-x)
	return y + h
}

// tileTargets appends the colour slots of a tile/map project.
func (e *Editor) tileTargets(ts []target) []target {
	tr, t := e.tr, e.tm
	multi := e.tiles.charMulti(t)
	add := func(label string, pen int, what slotKind, idx int) {
		ts = append(ts, target{label: label, num: noNum, pen: pen, what: what, idx: idx})
	}
	add(tileColourName(tr, "gfx_tm_bg1"), 0, sTileProj, gfx.TileBg1)
	if t.Mode() != gfx.TileHires {
		add(tileColourName(tr, "gfx_tm_mc1"), 1, sTileProj, gfx.TileMC1)
		add(tileColourName(tr, "gfx_tm_mc2"), 2, sTileProj, gfx.TileMC2)
	}
	if t.Mode() == gfx.TileECM {
		add(tileColourName(tr, "gfx_tm_bg4"), -1, sTileProj, gfx.TileBg4)
	}
	charPen := 1
	if multi {
		charPen = 3
	}
	switch {
	case t.Method() == gfx.ColourPerChar && t.Version() >= 5:
		add(tr.T("gfx_tm_char_colour"), charPen, sTileCharAttr, 0)
	case t.Method() == gfx.ColourPerChar:
		add(tr.T("gfx_tm_cell_colour"), charPen, sTileCell, 0)
	case t.Method() == gfx.ColourPerTile:
		add(tr.T("gfx_tm_tile_colour"), charPen, sTileTile, 0)
	default:
		add(tileColourName(tr, "gfx_tm_char_colour"), charPen, sTileProj, gfx.TileChar)
	}
	return ts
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

// layoutTileMeta draws the row of the tile's name and tag, the character's
// material and the sizes of the map and the tiles in r, wrapping when the
// row is too narrow. It returns the bottom.
func (e *Editor) layoutTileMeta(gtx layout.Context, th *material.Theme, r image.Rectangle, h int) int {
	t, tm := &e.tiles, e.tm
	x, y := r.Min.X, r.Min.Y
	gap := gtx.Dp(12)
	next := func(w int) {
		if x > r.Min.X && x+w > r.Max.X {
			x, y = r.Min.X, y+h+gtx.Dp(4)
		}
	}
	// stepper draws a label and a stepper; it returns nothing.
	stepper := func(c ctl, name string) {
		lw := e.textW(gtx, th, name, ctlSp) + gtx.Dp(6)
		w := e.ctlW(gtx, th, &c)
		next(lw + w)
		text(gtx, th, name, image.Pt(x, y+(h-gtx.Sp(14))/2), colDim(), ctlSp)
		e.cMeta = append(e.cMeta, c)
		e.drawCtl(gtx, th, image.Rect(x+lw, y, x+lw+w, y+h), &e.cMeta[len(e.cMeta)-1])
		x += lw + w + gap
	}
	e.cMeta = e.cMeta[:0]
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
		lw := e.textW(gtx, th, e.tr.T("gfx_tm_name"), ctlSp) + gtx.Dp(8)
		next(lw + gtx.Dp(170))
		e.field(gtx, th, x, x+lw+gtx.Dp(170), y, h, e.tr.T("gfx_tm_name"), &t.nameEd, e.tr.T("gfx_tm_name_hint"))
		x += lw + gtx.Dp(170) + gap
		stepper(ctl{id: "ttag", kind: cStep, idDec: "ttagd", idInc: "ttagi", num: int(tm.TileTag(t.tile)), num2: noNum, act: actTileTag, join: true}, e.tr.T("gfx_tm_tag_l"))
	}
	stepper(ctl{id: "tmat", kind: cStep, idDec: "tmatd", idInc: "tmati", num: int(tm.CharAttr(t.char) >> 4), num2: noNum, act: actTileMaterial, join: true}, e.tr.T("gfx_tm_material_l"))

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
	lw := e.textW(gtx, th, e.tr.T("gfx_tm_map_size"), ctlSp) + gtx.Dp(8)
	next(lw + gtx.Dp(90))
	e.fieldTip(gtx, th, x, x+lw+gtx.Dp(90), y, h, e.tr.T("gfx_tm_map_size"), &t.sizeEd, e.tr.T("gfx_tm_map_size_hint"), "tmsize", e.tr.T("gfx_tm_map_size_tip"))
	x += lw + gtx.Dp(90) + gap
	if !tm.TileSystem() {
		return y + h
	}

	// The size of the tiles, typed as WxH: Enter asks, Enter again changes.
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
	lw = e.textW(gtx, th, e.tr.T("gfx_tm_tile_size"), ctlSp) + gtx.Dp(8)
	next(lw + gtx.Dp(70))
	e.fieldTip(gtx, th, x, x+lw+gtx.Dp(70), y, h, e.tr.T("gfx_tm_tile_size"), &t.tsizeEd, e.tr.T("gfx_tm_map_size_hint"), "ttsize", e.tr.T("gfx_tm_tile_size_tip"))
	return y + h
}

func actTileTag(e *Editor, d int)      { e.SetTileTag(int(e.tm.TileTag(e.tiles.tile)) + d) }
func actTileMaterial(e *Editor, d int) { e.SetCharMaterial(int(e.tm.CharAttr(e.tiles.char)>>4) + d) }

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

// wrapped draws s at p in lines no wider than w and returns the height the
// lines take beyond the first. With up set the block grows upward from p, so
// the last line stays at p.
func (e *Editor) wrapped(gtx layout.Context, th *material.Theme, s string, p image.Point, w int, up bool) int {
	lines := e.wrapLabel(gtx, th, s, max(w, 1))
	if len(lines) == 0 {
		return 0
	}
	const lh = 15
	y := p.Y
	if up {
		y -= (len(lines) - 1) * lh
	}
	for _, l := range lines {
		text(gtx, th, l, image.Pt(p.X, y), colDim(), 12)
		y += lh
	}
	return (len(lines) - 1) * lh
}
