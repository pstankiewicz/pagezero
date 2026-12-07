package gfxed

import (
	"errors"
	"image"
	"path/filepath"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget/material"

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
	painting    int // 0 none, 1 tile cell stroke, 2 map stroke
	depth0      int

	// What the pictures were drawn for.
	key   tileKey
	valid bool
	sheet paint.ImageOp
	tileP paint.ImageOp
	mapP  paint.ImageOp
	// Where the three areas were drawn in the last frame, relative to the
	// editor.
	sheetR, tileR, mapR image.Rectangle
	sheetZ, tileZ       int
	mapCellPx           int // screen pixels of one map cell
}

type tileKey struct {
	rev, scroll, tile, mx, my, mz int
	sheetRows, tw, th, vw, vh     int
}

func (t *tileState) init(m *gfx.TileMap) {
	t.mapZoom = 1
	t.cellColour = int(m.Colours()[gfx.TileChar])
}

// clamp keeps the selections inside the project after a structural change.
func (t *tileState) clamp(m *gfx.TileMap) {
	t.char = min(max(t.char, 0), m.Chars()-1)
	t.tile = min(max(t.tile, 0), max(m.Tiles()-1, 0))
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
	v := e.mapValue()
	e.assign(func() error { return e.tm.SetMapCell(x, y, v) })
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

// pictureOf makes an image of colour indexes.
func (e *Editor) pictureOf(pix []uint8, w, h int) paint.ImageOp {
	img := image.NewNRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
	for i, c := range pix {
		if i >= w*h {
			break
		}
		img.SetNRGBA(i%w, i/w, e.rgb(int(c)))
	}
	return newOp(img)
}

// layoutTiles draws the body of the tile/map editor: the character canvas,
// the character sheet and the selected tile, and the map.
func (e *Editor) layoutTiles(gtx layout.Context, th *material.Theme, body image.Rectangle) {
	t := &e.tiles
	t.clamp(e.tm)
	w := body.Dx()
	a := image.Rect(body.Min.X, body.Min.Y, body.Min.X+w*30/100, body.Max.Y)
	b := image.Rect(a.Max.X, body.Min.Y, a.Max.X+w*32/100, body.Max.Y)
	c := image.Rect(b.Max.X, body.Min.Y, body.Max.X, body.Max.Y)
	e.layoutCanvas(gtx, th, a)

	fill(gtx, b, colPanel)
	fill(gtx, c, colPanel)
	// Sheet on top of the middle column, the tile below it.
	sheetH := min(b.Dy()/2, 8*2*10+24)
	t.sheetZ = 2
	cols := 16
	rows := min(max((sheetH-22)/(8*t.sheetZ), 1), max((e.tm.Chars()+15)/16, 1))
	t.sheetR = image.Rect(b.Min.X+4, b.Min.Y+4, b.Min.X+4+cols*8*t.sheetZ, b.Min.Y+4+rows*8*t.sheetZ)
	tw, thh := 1, 1
	if e.tm.TileSystem() {
		tw, thh = e.tm.TileSize()
	}
	tileTop := t.sheetR.Max.Y + 44
	t.tileZ = max(1, min(8, min((b.Dx()-8)/(8*tw), (b.Max.Y-tileTop-22)/(8*thh))))
	t.tileR = image.Rect(b.Min.X+4, tileTop, min(b.Min.X+4+8*tw*t.tileZ, b.Max.X-4), min(tileTop+8*thh*t.tileZ, b.Max.Y-22))
	t.mapCellPx = 8 * tw * t.mapZoom
	mr := image.Rect(c.Min.X+4, c.Min.Y+4, c.Max.X-4, c.Max.Y-22)
	t.mapR = mr
	vw := max(mr.Dx()/t.mapCellPx, 1)
	vh := max(mr.Dy()/(8*thh*t.mapZoom), 1)
	mw, mh := e.tm.MapSize()
	vw, vh = min(vw, mw-t.mapX), min(vh, mh-t.mapY)

	k := tileKey{e.rev, t.sheetScroll, t.tile, t.mapX, t.mapY, t.mapZoom, rows, tw, thh, vw, vh}
	if !t.valid || k != t.key {
		t.key, t.valid = k, true
		e.buildTilePictures(rows, vw, vh)
	}

	e.tileSheetInput(gtx)
	e.tileCellInput(gtx)
	e.tileMapInput(gtx)

	drawImage(gtx, t.sheet, t.sheetR.Min, float32(t.sheetZ), float32(t.sheetZ))
	if r := t.sheetScroll; t.char/16 >= r && t.char/16 < r+rows {
		o := image.Pt(t.sheetR.Min.X+(t.char%16)*8*t.sheetZ, t.sheetR.Min.Y+(t.char/16-r)*8*t.sheetZ)
		cell := image.Rectangle{Min: o, Max: o.Add(image.Pt(8*t.sheetZ, 8*t.sheetZ))}
		outline(gtx, cell, colSelect, 1)
	}
	text(gtx, th, e.tr.TF("gfx_tm_char_info", map[string]any{"Char": hex4(t.char), "N": e.tm.Chars()}),
		image.Pt(t.sheetR.Min.X, t.sheetR.Max.Y+3), colDim, 12)

	if e.tm.TileSystem() {
		fill(gtx, t.tileR, e.rgb(int(e.tm.Colours()[gfx.TileBg1])))
		drawImage(gtx, t.tileP, t.tileR.Min, float32(t.tileZ), float32(t.tileZ))
		text(gtx, th, e.tr.TF("gfx_tm_tile_info", map[string]any{"Tile": t.tile, "N": e.tm.Tiles(), "Name": e.tm.TileName(t.tile)}),
			image.Pt(b.Min.X+4, tileTop-20), colDim, 12)
	} else {
		text(gtx, th, e.tr.T("gfx_tm_no_tiles"), image.Pt(b.Min.X+4, tileTop-20), colDim, 12)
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
	text(gtx, th, e.tr.TF("gfx_tm_map_info", map[string]any{"W": mw, "H": mh, "X": t.mapX, "Y": t.mapY}),
		image.Pt(c.Min.X+4, mr.Max.Y+3), colDim, 12)
}

func hex4(v int) string {
	const hex = "0123456789ABCDEF"
	return "$" + string([]byte{hex[v>>12&15], hex[v>>8&15], hex[v>>4&15], hex[v&15]})
}

func (e *Editor) buildTilePictures(rows, vw, vh int) {
	t := &e.tiles
	// The sheet: the visible rows of the character sheet, each character in
	// its own colour.
	img := image.NewNRGBA(image.Rect(0, 0, 128, 8*rows))
	for r := 0; r < rows; r++ {
		for c := 0; c < 16; c++ {
			ch := (t.sheetScroll+r)*16 + c
			if ch >= e.tm.Chars() {
				continue
			}
			pix := e.tm.RenderChar(ch, charColour(e.tm, ch))
			for y := 0; y < 8; y++ {
				for x := 0; x < 8; x++ {
					img.SetNRGBA(c*8+x, r*8+y, e.rgb(int(pix[y*8+x])))
				}
			}
		}
	}
	t.sheet = newOp(img)
	if e.tm.TileSystem() {
		pix, w, h := e.tm.RenderTile(t.tile)
		t.tileP = e.pictureOf(pix, w, h)
	}
	pix, w, h := e.tm.RenderMap(t.mapX, t.mapY, vw, vh)
	t.mapP = e.pictureOf(pix, w, h)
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
				t.char, e.sel = ch, nil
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
			if !in {
				continue
			}
			if ev.Buttons.Contain(pointer.ButtonSecondary) {
				e.pickMap(x, y)
				continue
			}
			e.strokeStart(2)
			e.paintMap(x, y)
		case pointer.Drag:
			if t.painting == 2 && in {
				e.paintMap(x, y)
			}
		case pointer.Release:
			if t.painting == 2 {
				e.strokeStop()
			}
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (e *Editor) paintMap(x, y int) {
	if err := e.tm.SetMapCell(x, y, e.mapValue()); err != nil {
		e.refuse(err)
	}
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
		{id: "tmz", label: tr.TF("gfx_tm_zoom", map[string]any{"Z": e.tiles.mapZoom}), w: 90, act: func() {
			e.tiles.mapZoom = e.tiles.mapZoom%2 + 1
			e.rev++
		}},
	}
	return [][]item{row1, row2, row3}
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
