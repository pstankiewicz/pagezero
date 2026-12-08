package gfx

import (
	"bytes"
	"errors"
)

// Limits of a tile/map project. The file format allows 65536 characters, 65536
// tiles, tiles of 255x255 cells and maps of 65535x65535 cells; the editor
// keeps the memory bounded.
const (
	MaxTileChars = 65536
	MaxTiles     = 65536
	MaxTileSide  = 255
	MaxMapCells  = 1 << 22
	MaxTileName  = 32
)

// TileMode is the display mode of a tile/map project.
type TileMode uint8

// The modes of CharPad projects.
const (
	TileHires TileMode = iota
	TileMulti
	TileECM
)

// Colour methods. Method 2 is "per tile cell" in versions 1-4 and "per
// character" from version 5 on.
const (
	ColourGlobal  = 0
	ColourPerTile = 1
	ColourPerChar = 2
)

// The versions of the CharPad file format the model keeps.
const (
	TileVersionMin = 1
	TileVersionMax = 7
)

// TileMap meta layout.
const (
	tmVersion = iota
	tmMethod
	tmMode
	tmTiles               // 1: the tile system is on
	tmCharEx              // the file left out the tile data (it is the plain sequence)
	tmTileW               // tile width in cells
	tmTileH               // tile height
	tmFlags               // the raw flags byte of the file (unknown bits are kept)
	tmRes                 // four reserved header bytes of versions 1-4
	tmHdrTile = tmRes + 4 // version 5 without tiles: the tile count of the header (16 bit)
	tmMetaLen = tmHdrTile + 2
)

// Indexes of Colours.
const (
	TileBg1 = iota
	TileMC1
	TileMC2
	TileBg4
	TileChar
	tileColours
)

// TileMap is a CharPad project: a set of character images with an attribute
// each, optional tiles of N x M characters, and a map of any size whose cells
// name tiles (or characters, when the tile system is off). Everything is bytes
// in the parts, as in the file, so edits are undoable byte pokes; structural
// edits (adding or removing characters, tiles and map rows) are undone by
// snapshots.
//
// Parts: PartData holds the character images (8 bytes each), PartColour the
// attribute byte of each character (high nibble material, low nibble colour),
// PartTiles the tile cells (16 bit, little endian), PartMap the map cells (16
// bit), PartCellAttr the attribute of each tile cell (versions 1-4),
// PartTileColour, PartTileTag and PartTileName the per-tile data, PartRegs
// the project colours (see the Tile* indexes).
type TileMap struct {
	Core
	// MapW is the map width in cells; the height follows from the size of
	// PartMap.
	mapW int
}

var errTileSize = errors.New("gfx: the project does not fit the limits of the editor")

// NewTileMap makes a project in file format version 7: one blank character,
// and when tw and th are positive one blank tile of tw x th characters; a map
// of mw x mh cells.
func NewTileMap(mode TileMode, tw, th, mw, mh int) (*TileMap, error) {
	if mode > TileECM || mw < 1 || mh < 1 || mw*mh > MaxMapCells || tw > MaxTileSide || th > MaxTileSide {
		return nil, ErrRange
	}
	t := &TileMap{mapW: mw}
	t.init()
	m := make([]byte, tmMetaLen)
	m[tmVersion], m[tmMode] = 7, byte(mode)
	if tw > 0 && th > 0 {
		m[tmTiles], m[tmTileW], m[tmTileH] = 1, byte(tw), byte(th)
		t.parts[PartTiles] = make([]byte, 2*tw*th)
		t.parts[PartTileColour] = make([]byte, 1)
		t.parts[PartTileTag] = make([]byte, 1)
		t.parts[PartTileName] = []byte{0}
	} else {
		m[tmTileW], m[tmTileH] = 1, 1
	}
	t.parts[PartMeta] = m
	t.parts[PartData] = make([]byte, 8)
	t.parts[PartColour] = make([]byte, 1)
	t.parts[PartRegs] = []byte{6, 2, 7, 0, 1}
	t.parts[PartMap] = make([]byte, 2*mw*mh)
	return t, nil
}

// NewTileMapEmpty returns a project with no data for a file reader to fill
// through Set.
func NewTileMapEmpty() *TileMap {
	t := &TileMap{}
	t.init()
	return t
}

func (t *TileMap) init() {
	t.Core.init(PartData)
	t.capHistory(HistoryCap)
	t.parts[PartMeta] = make([]byte, tmMetaLen)
}

// TileMapData is everything a file reader gives to Load.
type TileMapData struct {
	Version, Method, Mode byte
	TileSystem, CharEx    bool
	TileW, TileH          int
	// HdrTiles is the tile count - 1 the header of a version 5 file says when
	// the project has no tile system (the field is meaningless then, but is
	// kept).
	HdrTiles            int
	Flags               byte
	Reserved            [4]byte
	Colours             [5]byte
	Chars               []byte // 8 bytes per character
	CharAttr            []byte // one per character
	Tiles               []byte // 16 bit little endian cells, tile after tile
	CellAttr            []byte // one per tile cell, or nil
	TileColour, TileTag []byte // one per tile, or nil
	TileNames           []byte // zero terminated, or nil
	MapW, MapH          int
	Map                 []byte // 16 bit little endian cells
}

// Load fills an empty project from file data. It checks that the sizes agree.
func (t *TileMap) Load(d TileMapData) error {
	nc := len(d.Chars) / 8
	if len(d.Chars)%8 != 0 || nc < 1 || nc > MaxTileChars || len(d.CharAttr) != nc {
		return errTileSize
	}
	cells := d.TileW * d.TileH
	if d.TileW < 0 || d.TileH < 0 || d.TileW > MaxTileSide || d.TileH > MaxTileSide || d.HdrTiles < 0 || d.HdrTiles > 0xFFFF {
		return errTileSize
	}
	nt := 0
	if d.TileSystem {
		if cells < 1 || len(d.Tiles)%(2*cells) != 0 {
			return errTileSize
		}
		nt = len(d.Tiles) / (2 * cells)
	} else if len(d.Tiles) != 0 || d.CellAttr != nil || d.TileColour != nil || d.TileTag != nil {
		return errTileSize
	}
	if nt > MaxTiles || (d.CellAttr != nil && len(d.CellAttr) != nt*cells) ||
		(d.TileColour != nil && len(d.TileColour) != nt) || (d.TileTag != nil && len(d.TileTag) != nt) {
		return errTileSize
	}
	if d.MapW < 0 || d.MapH < 0 || d.MapW*d.MapH > MaxMapCells || len(d.Map) != 2*d.MapW*d.MapH || d.Version < TileVersionMin || d.Version > TileVersionMax {
		return errTileSize
	}
	m := make([]byte, tmMetaLen)
	m[tmVersion], m[tmMethod], m[tmMode] = d.Version, d.Method, d.Mode
	m[tmTileW], m[tmTileH], m[tmFlags] = byte(d.TileW), byte(d.TileH), d.Flags
	if d.TileSystem {
		m[tmTiles] = 1
	}
	if d.CharEx {
		m[tmCharEx] = 1
	}
	copy(m[tmRes:], d.Reserved[:])
	m[tmHdrTile], m[tmHdrTile+1] = byte(d.HdrTiles), byte(d.HdrTiles>>8)
	t.parts[PartMeta] = m
	t.parts[PartRegs] = append([]byte(nil), d.Colours[:]...)
	t.parts[PartData] = append([]byte(nil), d.Chars...)
	t.parts[PartColour] = append([]byte(nil), d.CharAttr...)
	t.parts[PartTiles] = append([]byte(nil), d.Tiles...)
	t.parts[PartCellAttr] = append([]byte(nil), d.CellAttr...)
	t.parts[PartTileColour] = append([]byte(nil), d.TileColour...)
	t.parts[PartTileTag] = append([]byte(nil), d.TileTag...)
	t.parts[PartTileName] = append([]byte(nil), d.TileNames...)
	t.parts[PartMap] = append([]byte(nil), d.Map...)
	t.mapW = d.MapW
	t.bumpAll()
	t.ClearHistory()
	t.ClearChanges()
	return nil
}

// Data returns the project as a reader or writer sees it (copies).
func (t *TileMap) Data() TileMapData {
	m := t.parts[PartMeta]
	d := TileMapData{
		Version: m[tmVersion], Method: m[tmMethod], Mode: m[tmMode],
		TileSystem: m[tmTiles] != 0, CharEx: m[tmCharEx] != 0,
		TileW: int(m[tmTileW]), TileH: int(m[tmTileH]), Flags: m[tmFlags],
		Chars:    t.Bytes(PartData),
		CharAttr: t.Bytes(PartColour),
		Tiles:    t.Bytes(PartTiles),
		CellAttr: nilIfEmpty(t.Bytes(PartCellAttr)),
		Map:      t.Bytes(PartMap),
		MapW:     t.mapW, MapH: t.MapH(),
	}
	copy(d.Reserved[:], m[tmRes:tmRes+4])
	d.HdrTiles = int(m[tmHdrTile]) | int(m[tmHdrTile+1])<<8
	copy(d.Colours[:], t.parts[PartRegs])
	d.TileColour = nilIfEmpty(t.Bytes(PartTileColour))
	d.TileTag = nilIfEmpty(t.Bytes(PartTileTag))
	d.TileNames = nilIfEmpty(t.Bytes(PartTileName))
	return d
}

func nilIfEmpty(b []byte) []byte {
	if len(b) == 0 {
		return nil
	}
	return b
}

// ---- snapshots for structural edits ----

// HistoryCap is the most memory the undo and redo steps of a project may
// hold; the oldest steps are dropped beyond it, so that a huge map cannot make
// the history grow without bound.
const HistoryCap = 32 << 20

// tmSnap holds the parts a structural edit may change (has says which).
type tmSnap struct {
	parts [numParts][]byte
	has   [numParts]bool
	mapW  int
}

func (t *TileMap) snap(ps []Part) *tmSnap {
	s := &tmSnap{mapW: t.mapW}
	for _, p := range ps {
		s.parts[p] = append([]byte(nil), t.parts[p]...)
		s.has[p] = true
	}
	return s
}

func (t *TileMap) restore(s *tmSnap) {
	for p := range t.parts {
		if s.has[p] {
			t.parts[p] = append([]byte(nil), s.parts[p]...)
			t.gens[p]++
		}
	}
	t.mapW = s.mapW
}

func (s *tmSnap) bytes() int {
	n := 0
	for p := range s.parts {
		n += len(s.parts[p])
	}
	return n
}

// structural runs f as one undoable step; on an error nothing changes. ps
// are the parts f may change (the meta part is always included); only the
// ones that did change are kept in the step.
func (t *TileMap) structural(ps []Part, f func() error) error {
	ps = append([]Part{PartMeta}, ps...)
	before := t.snap(ps)
	if err := f(); err != nil {
		t.restore(before)
		return err
	}
	after := t.snap(ps)
	for _, p := range ps {
		if bytes.Equal(before.parts[p], after.parts[p]) {
			before.parts[p], after.parts[p] = nil, nil
			before.has[p], after.has[p] = false, false
		}
	}
	t.bumpAll()
	t.open = append(t.open, entry{fn: &fnPair{
		undo: func() { t.restore(before) },
		redo: func() { t.restore(after) },
		size: before.bytes() + after.bytes(),
	}})
	if t.depth == 0 {
		t.commit()
	}
	return nil
}

// ---- properties ----

func (t *TileMap) meta(i int) int { return int(t.parts[PartMeta][i]) }

// Version is the CharPad file format version the project is saved in.
func (t *TileMap) Version() int { return t.meta(tmVersion) }

// Mode is the display mode.
func (t *TileMap) Mode() TileMode { return TileMode(t.meta(tmMode)) }

// Method is the colouring method (ColourGlobal, ColourPerTile, ColourPerChar).
func (t *TileMap) Method() int { return t.meta(tmMethod) }

// TileSystem reports whether the map names tiles (else characters).
func (t *TileMap) TileSystem() bool { return t.meta(tmTiles) != 0 }

// CharEx reports whether the file keeps its tile data out (the tiles are the
// plain character sequence).
func (t *TileMap) CharEx() bool { return t.meta(tmCharEx) != 0 }

// Flags is the raw flags byte of the file.
func (t *TileMap) Flags() byte { return byte(t.meta(tmFlags)) }

// Chars is the number of character images.
func (t *TileMap) Chars() int { return len(t.parts[PartData]) / 8 }

// TileSize is the size of a tile in cells.
func (t *TileMap) TileSize() (w, h int) { return t.meta(tmTileW), t.meta(tmTileH) }

// Tiles is the number of tiles.
func (t *TileMap) Tiles() int {
	w, h := t.TileSize()
	if w*h == 0 {
		return 0
	}
	return len(t.parts[PartTiles]) / (2 * w * h)
}

// MapSize is the size of the map in cells.
func (t *TileMap) MapSize() (w, h int) { return t.mapW, t.MapH() }

// MapH is the height of the map.
func (t *TileMap) MapH() int {
	if t.mapW == 0 {
		return 0
	}
	return len(t.parts[PartMap]) / 2 / t.mapW
}

// MapLimit is the number of things a map cell may name: tiles or characters.
func (t *TileMap) MapLimit() int {
	if t.TileSystem() {
		return t.Tiles()
	}
	return t.Chars()
}

// Colours returns the project colours: the backgrounds, the two multicolour
// colours and the character colour (see TileBg1...).
func (t *TileMap) Colours() [5]uint8 {
	var c [5]uint8
	for i := range c {
		c[i] = t.parts[PartRegs][i] & 15
	}
	return c
}

// SetColours sets the project colours.
func (t *TileMap) SetColours(c [5]uint8) error {
	for _, v := range c {
		if v > 15 {
			return ErrRange
		}
	}
	t.Begin()
	for i, v := range c {
		t.poke(PartRegs, i, v)
	}
	t.End()
	return nil
}

// SetMode changes the display mode.
func (t *TileMap) SetMode(m TileMode) error {
	if m > TileECM {
		return ErrRange
	}
	t.poke(PartMeta, tmMode, byte(m))
	return nil
}

// SetMethod changes the colouring method. Method 1 needs the tile system.
func (t *TileMap) SetMethod(m int) error {
	if m < 0 || m > 2 || (m == ColourPerTile && !t.TileSystem()) {
		return ErrRange
	}
	t.poke(PartMeta, tmMethod, byte(m))
	return nil
}

// SetVersion changes the file format version the project is saved in. It
// refuses a version that cannot hold the project (see CheckVersion).
func (t *TileMap) SetVersion(v int) error {
	if err := t.CheckVersion(v); err != nil {
		return err
	}
	t.Begin()
	t.poke(PartMeta, tmVersion, byte(v))
	t.End()
	return nil
}

// CheckVersion says whether the project can be written in version v: nil, or
// a *ConstraintError naming what does not fit.
func (t *TileMap) CheckVersion(v int) error {
	if v < TileVersionMin || v > TileVersionMax {
		return ErrRange
	}
	old, nt, nc := t.Version(), t.Tiles(), t.Chars()
	tw, th := t.TileSize()
	hasAttr := false
	for _, a := range t.parts[PartColour] {
		if a != 0 {
			hasAttr = true
			break
		}
	}
	switch {
	case v <= 4 && !t.TileSystem():
		return constraint("gfx_rule_tm_tiles", "versions 1-4 always have tiles", "")
	case v <= 4 && t.Method() == ColourPerChar && old >= 5:
		return constraint("gfx_rule_tm_method", "versions 1-4 colour per tile cell, not per character", "")
	case v >= 5 && t.Method() == ColourPerChar && old <= 4:
		return constraint("gfx_rule_tm_method", "versions 5-7 colour per character, not per tile cell", "")
	case v == 1 && (tw != 4 || th != 4 || nt > 256 || nc > 256):
		return constraint("gfx_rule_tm_v1", "version 1 has 4x4 tiles, 256 tiles and 256 characters at most", "")
	case v <= 3 && tw != th:
		return constraint("gfx_rule_tm_square", "versions 1-3 have square tiles", "")
	case v <= 4 && (nt > 256 || tw > 5 || th > 5):
		return constraint("gfx_rule_tm_v4", "versions 1-4 have 256 tiles of 5x5 cells at most", "")
	case v <= 4 && t.mapMax() > 255:
		return constraint("gfx_rule_tm_map8", "versions 1-4 have 8-bit map cells", "")
	case v == 3 && hasAttr:
		return constraint("gfx_rule_tm_attr", "version 3 has no attribute per character", "")
	case v <= 2 && t.anyColourAttr():
		return constraint("gfx_rule_tm_attr", "version 1 and 2 have no colour attribute per character", "")
	case v == 1 && t.anyMaterial():
		return constraint("gfx_rule_tm_material", "version 1 has no material", "")
	case v != 7 && t.Mode() == TileECM:
		return constraint("gfx_rule_tm_ecm", "only version 7 has the extended colour mode", "")
	}
	return nil
}

func (t *TileMap) mapMax() int {
	mx := 0
	m := t.parts[PartMap]
	for i := 0; i+1 < len(m); i += 2 {
		mx = max(mx, int(m[i])|int(m[i+1])<<8)
	}
	return mx
}

func (t *TileMap) anyColourAttr() bool {
	for _, a := range t.parts[PartColour] {
		if a&15 != 0 {
			return true
		}
	}
	return false
}

func (t *TileMap) anyMaterial() bool {
	for _, a := range t.parts[PartColour] {
		if a>>4 != 0 {
			return true
		}
	}
	return false
}

// ---- characters ----

// Glyph returns the 8 bytes of character i.
func (t *TileMap) Glyph(i int) [8]byte {
	var g [8]byte
	if i >= 0 && i < t.Chars() {
		copy(g[:], t.parts[PartData][i*8:])
	}
	return g
}

// SetGlyph replaces the 8 bytes of character i.
func (t *TileMap) SetGlyph(i int, g [8]byte) error {
	if i < 0 || i >= t.Chars() {
		return ErrRange
	}
	t.Begin()
	for k, b := range g {
		t.poke(PartData, i*8+k, b)
	}
	t.End()
	return nil
}

// CharAttr is the attribute byte of character i: material in the high nibble,
// colour in the low.
func (t *TileMap) CharAttr(i int) byte {
	if i < 0 || i >= t.Chars() {
		return 0
	}
	return t.parts[PartColour][i]
}

// SetCharAttr sets the attribute byte of character i.
func (t *TileMap) SetCharAttr(i int, a byte) error {
	if i < 0 || i >= t.Chars() {
		return ErrRange
	}
	t.poke(PartColour, i, a)
	return nil
}

// AddChar appends a blank character and returns its number.
func (t *TileMap) AddChar() (int, error) {
	n := t.Chars()
	if n >= MaxTileChars {
		return 0, ErrRange
	}
	err := t.structural([]Part{PartData, PartColour}, func() error {
		t.parts[PartData] = append(t.parts[PartData], make([]byte, 8)...)
		t.parts[PartColour] = append(t.parts[PartColour], t.defaultAttr())
		return nil
	})
	return n, err
}

func (t *TileMap) defaultAttr() byte {
	if t.Method() == ColourPerChar {
		return byte(t.Colours()[TileChar])
	}
	return 0
}

// DeleteChar removes character i. Tile cells and map cells (without tiles)
// that used it show character 0; higher characters move down by one. The last
// character cannot be removed.
func (t *TileMap) DeleteChar(i int) error {
	if i < 0 || i >= t.Chars() || t.Chars() < 2 {
		return ErrRange
	}
	ps := []Part{PartData, PartColour, PartTiles}
	if !t.TileSystem() {
		ps = append(ps, PartMap)
	}
	return t.structural(ps, func() error {
		d := t.parts[PartData]
		t.parts[PartData] = append(d[:i*8:i*8], d[i*8+8:]...)
		a := t.parts[PartColour]
		t.parts[PartColour] = append(a[:i:i], a[i+1:]...)
		remap := func(p Part) {
			b := t.parts[p]
			for k := 0; k+1 < len(b); k += 2 {
				v := int(b[k]) | int(b[k+1])<<8
				switch {
				case v == i:
					v = 0
				case v > i:
					v--
				}
				b[k], b[k+1] = byte(v), byte(v>>8)
			}
		}
		remap(PartTiles)
		if !t.TileSystem() {
			remap(PartMap)
		}
		t.parts[PartMeta][tmCharEx] = 0
		return nil
	})
}

// ---- tiles ----

func (t *TileMap) cellOff(tile, x, y int) int {
	w, h := t.TileSize()
	if tile < 0 || tile >= t.Tiles() || x < 0 || y < 0 || x >= w || y >= h {
		return -1
	}
	return tile*w*h + y*w + x
}

// TileCell is the character at cell (x, y) of a tile, or -1.
func (t *TileMap) TileCell(tile, x, y int) int {
	o := t.cellOff(tile, x, y)
	if o < 0 {
		return -1
	}
	return int(t.parts[PartTiles][2*o]) | int(t.parts[PartTiles][2*o+1])<<8
}

// SetTileCell puts character ch at cell (x, y) of a tile.
func (t *TileMap) SetTileCell(tile, x, y, ch int) error {
	o := t.cellOff(tile, x, y)
	if o < 0 || ch < 0 || ch >= t.Chars() {
		return ErrRange
	}
	t.Begin()
	t.poke(PartTiles, 2*o, byte(ch))
	t.poke(PartTiles, 2*o+1, byte(ch>>8))
	t.poke(PartMeta, tmCharEx, 0)
	t.End()
	return nil
}

// CellAttr is the attribute of a tile cell (versions 1-4; 0 when there is none).
func (t *TileMap) CellAttr(tile, x, y int) byte {
	o := t.cellOff(tile, x, y)
	if o < 0 || o >= len(t.parts[PartCellAttr]) {
		return 0
	}
	return t.parts[PartCellAttr][o]
}

// SetCellAttr sets the attribute of a tile cell.
func (t *TileMap) SetCellAttr(tile, x, y int, a byte) error {
	o := t.cellOff(tile, x, y)
	if o < 0 || o >= len(t.parts[PartCellAttr]) {
		return ErrRange
	}
	t.poke(PartCellAttr, o, a)
	return nil
}

// TileColour is the colour of a tile (colouring method per tile).
func (t *TileMap) TileColour(tile int) int {
	if tile < 0 || tile >= len(t.parts[PartTileColour]) {
		return int(t.Colours()[TileChar])
	}
	return int(t.parts[PartTileColour][tile] & 15)
}

// SetTileColour sets the colour of a tile.
func (t *TileMap) SetTileColour(tile, c int) error {
	if tile < 0 || tile >= len(t.parts[PartTileColour]) || c < 0 || c > 15 {
		return ErrRange
	}
	t.poke(PartTileColour, tile, byte(c))
	return nil
}

// TileTag is the tag byte of a tile (versions 6 and 7).
func (t *TileMap) TileTag(tile int) byte {
	if tile < 0 || tile >= len(t.parts[PartTileTag]) {
		return 0
	}
	return t.parts[PartTileTag][tile]
}

// SetTileTag sets the tag byte of a tile.
func (t *TileMap) SetTileTag(tile int, v byte) error {
	if tile < 0 || tile >= len(t.parts[PartTileTag]) {
		return ErrRange
	}
	t.poke(PartTileTag, tile, v)
	return nil
}

func (t *TileMap) names() [][]byte {
	n := t.parts[PartTileName]
	if len(n) == 0 {
		return nil
	}
	parts := bytes.Split(n, []byte{0})
	return parts[:len(parts)-1]
}

// TileName is the name of a tile ("" for none).
func (t *TileMap) TileName(tile int) string {
	n := t.names()
	if tile < 0 || tile >= len(n) {
		return ""
	}
	return string(n[tile])
}

// SetTileName names a tile (up to 32 ASCII characters without a zero byte).
func (t *TileMap) SetTileName(tile int, name string) error {
	if tile < 0 || tile >= t.Tiles() || len(name) > MaxTileName || bytes.IndexByte([]byte(name), 0) >= 0 {
		return ErrRange
	}
	for i := 0; i < len(name); i++ {
		if name[i] >= 0x80 {
			return ErrRange
		}
	}
	return t.structural([]Part{PartTileName}, func() error {
		n := t.names()
		for len(n) < t.Tiles() {
			n = append(n, nil)
		}
		n[tile] = []byte(name)
		var out []byte
		for _, s := range n {
			out = append(append(out, s...), 0)
		}
		t.parts[PartTileName] = out
		return nil
	})
}

// AddTile appends a tile of character 0 and returns its number.
func (t *TileMap) AddTile() (int, error) {
	if !t.TileSystem() || t.Tiles() >= MaxTiles {
		return 0, ErrRange
	}
	n := t.Tiles()
	w, h := t.TileSize()
	err := t.structural([]Part{PartTiles, PartCellAttr, PartTileColour, PartTileTag, PartTileName}, func() error {
		t.parts[PartTiles] = append(t.parts[PartTiles], make([]byte, 2*w*h)...)
		if len(t.parts[PartCellAttr]) > 0 {
			t.parts[PartCellAttr] = append(t.parts[PartCellAttr], make([]byte, w*h)...)
		}
		t.parts[PartTileColour] = append(t.parts[PartTileColour], byte(t.Colours()[TileChar]))
		t.parts[PartTileTag] = append(t.parts[PartTileTag], 0)
		if len(t.parts[PartTileName]) > 0 {
			for len(t.names()) < n {
				t.parts[PartTileName] = append(t.parts[PartTileName], 0)
			}
			t.parts[PartTileName] = append(t.parts[PartTileName], 0)
		}
		t.parts[PartMeta][tmCharEx] = 0
		return nil
	})
	return n, err
}

// DeleteTile removes tile i; map cells that showed it show tile 0, higher
// tiles move down by one. The last tile cannot be removed.
func (t *TileMap) DeleteTile(i int) error {
	if !t.TileSystem() || i < 0 || i >= t.Tiles() || t.Tiles() < 2 {
		return ErrRange
	}
	w, h := t.TileSize()
	cut := func(b []byte, unit int) []byte { return append(b[:i*unit:i*unit], b[(i+1)*unit:]...) }
	return t.structural([]Part{PartTiles, PartCellAttr, PartTileColour, PartTileTag, PartTileName, PartMap}, func() error {
		t.parts[PartTiles] = cut(t.parts[PartTiles], 2*w*h)
		if len(t.parts[PartCellAttr]) > 0 {
			t.parts[PartCellAttr] = cut(t.parts[PartCellAttr], w*h)
		}
		if len(t.parts[PartTileColour]) > 0 {
			t.parts[PartTileColour] = cut(t.parts[PartTileColour], 1)
		}
		if len(t.parts[PartTileTag]) > 0 {
			t.parts[PartTileTag] = cut(t.parts[PartTileTag], 1)
		}
		if n := t.names(); len(n) > 0 {
			var out []byte
			for k, s := range n {
				if k != i {
					out = append(append(out, s...), 0)
				}
			}
			t.parts[PartTileName] = out
		}
		b := t.parts[PartMap]
		for k := 0; k+1 < len(b); k += 2 {
			v := int(b[k]) | int(b[k+1])<<8
			switch {
			case v == i:
				v = 0
			case v > i:
				v--
			}
			b[k], b[k+1] = byte(v), byte(v>>8)
		}
		t.parts[PartMeta][tmCharEx] = 0
		return nil
	})
}

// ---- map ----

// MapCell is the tile (or character) at map cell (x, y), or -1.
func (t *TileMap) MapCell(x, y int) int {
	w, h := t.MapSize()
	if x < 0 || y < 0 || x >= w || y >= h {
		return -1
	}
	o := 2 * (y*w + x)
	return int(t.parts[PartMap][o]) | int(t.parts[PartMap][o+1])<<8
}

// SetMapCell puts a tile (or a character without tiles) at a map cell.
func (t *TileMap) SetMapCell(x, y, v int) error {
	w, h := t.MapSize()
	if x < 0 || y < 0 || x >= w || y >= h || v < 0 || v >= t.MapLimit() {
		return ErrRange
	}
	o := 2 * (y*w + x)
	t.Begin()
	t.poke(PartMap, o, byte(v))
	t.poke(PartMap, o+1, byte(v>>8))
	t.End()
	return nil
}

// FillMap sets the cells of a rectangle of the map to v.
func (t *TileMap) FillMap(x, y, w, h, v int) error {
	mw, mh := t.MapSize()
	if x < 0 || y < 0 || w < 0 || h < 0 || x+w > mw || y+h > mh || v < 0 || v >= t.MapLimit() {
		return ErrRange
	}
	t.Begin()
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			_ = t.SetMapCell(i, j, v)
		}
	}
	t.End()
	return nil
}

// ResizeMap changes the size of the map; new cells are tile 0, and the cells
// that stay keep their place from the top left corner.
func (t *TileMap) ResizeMap(w, h int) error {
	if w < 1 || h < 1 || w*h > MaxMapCells {
		return ErrRange
	}
	ow, oh := t.MapSize()
	return t.structural([]Part{PartMap}, func() error {
		nm := make([]byte, 2*w*h)
		for y := 0; y < min(h, oh); y++ {
			copy(nm[2*y*w:2*(y*w+min(w, ow))], t.parts[PartMap][2*y*ow:])
		}
		t.parts[PartMap] = nm
		t.mapW = w
		return nil
	})
}

// ---- drawing a character ----

// CharCanvas is a Canvas on one character image: 8x8 hires pixels, or 4x8
// multicolour pixels when multi is set. Values are pixel indexes (0/1 or
// 0-3).
func (t *TileMap) CharCanvas(i int, multi bool) Canvas {
	if i < 0 || i >= t.Chars() {
		i = 0
	}
	return &tmChar{t: t, i: i, multi: multi}
}

type tmChar struct {
	t     *TileMap
	i     int
	multi bool
}

func (v *tmChar) Kind() string {
	if v.multi {
		return "tilemap-char-mc"
	}
	return "tilemap-char"
}

func (v *tmChar) Size() (int, int) {
	if v.multi {
		return 4, 8
	}
	return 8, 8
}

func (v *tmChar) PixelW() int {
	if v.multi {
		return 2
	}
	return 1
}
func (v *tmChar) Begin() { v.t.Begin() }
func (v *tmChar) End()   { v.t.End() }
func (v *tmChar) Abort() { v.t.Abort() }

func (v *tmChar) at(x, y int) (off, sh int, mask byte) {
	off = v.i*8 + y
	if v.multi {
		return off, 6 - 2*x, 3
	}
	return off, 7 - x, 1
}

func (v *tmChar) At(x, y int) int {
	if !inGrid(v, x, y) {
		return -1
	}
	off, sh, m := v.at(x, y)
	return int(v.t.peek(PartData, off)>>sh) & int(m)
}

func (v *tmChar) Check(x, y, val int) error {
	mx := 1
	if v.multi {
		mx = 3
	}
	if !inGrid(v, x, y) || val < 0 || val > mx {
		return ErrRange
	}
	return nil
}

func (v *tmChar) Set(x, y, val int) error {
	if err := v.Check(x, y, val); err != nil {
		return err
	}
	off, sh, m := v.at(x, y)
	b := v.t.peek(PartData, off)
	v.t.poke(PartData, off, b&^(m<<sh)|byte(val)<<sh)
	return nil
}

func (v *tmChar) Write(x, y, w, h int, vals []int) error { return writeEach(v, x, y, w, h, vals) }

// ---- rendering ----

// cellColour is the colour a character is drawn in at cell k of tile (the
// tile is -1 when the map names characters).
func (t *TileMap) cellColour(tile, k, ch int) int {
	switch t.Method() {
	case ColourPerTile:
		if tile >= 0 {
			return t.TileColour(tile)
		}
	case ColourPerChar:
		if t.Version() >= 5 {
			return int(t.CharAttr(ch) & 15)
		}
		if tile >= 0 && tile < t.Tiles() && k < len(t.parts[PartCellAttr]) {
			return int(t.parts[PartCellAttr][tile*t.cellsPerTile()+k] & 15)
		}
	}
	return int(t.Colours()[TileChar])
}

func (t *TileMap) cellsPerTile() int { w, h := t.TileSize(); return w * h }

// CharMulti reports whether a character drawn in colour col is multicolour.
func (t *TileMap) CharMulti(col int) bool { return t.Mode() == TileMulti && col >= 8 }

// drawChar paints character ch in colour col at (ox, oy) of a picture stride
// pixels wide, 8x8 hires pixels; pixels are colour indexes 0-15.
func (t *TileMap) drawChar(dst []uint8, stride, ox, oy, ch, col int) {
	c := t.Colours()
	var g [8]byte
	glyph := ch
	if t.Mode() == TileECM {
		glyph = ch & 63
	}
	if glyph >= 0 && glyph < t.Chars() {
		g = t.Glyph(glyph)
	}
	var pen [4]uint8
	multi := false
	switch {
	case t.Mode() == TileECM:
		pen[0], pen[1] = c[ch>>6&3], uint8(col&15)
	case t.CharMulti(col):
		multi = true
		pen = [4]uint8{c[TileBg1], c[TileMC1], c[TileMC2], uint8(col & 7)}
	default:
		pen[0], pen[1] = c[TileBg1], uint8(col&15)
	}
	for y := 0; y < 8; y++ {
		row := dst[(oy+y)*stride+ox:]
		if multi {
			for x := 0; x < 4; x++ {
				v := pen[g[y]>>(6-2*x)&3]
				row[2*x], row[2*x+1] = v, v
			}
			continue
		}
		for x := 0; x < 8; x++ {
			row[x] = pen[g[y]>>(7-x)&1]
		}
	}
}

// DrawChar draws character ch in colour col at (ox, oy) of a picture of
// colour indexes that is stride pixels wide; the picture must have room for
// the 8x8 pixels.
func (t *TileMap) DrawChar(dst []uint8, stride, ox, oy, ch, col int) {
	t.drawChar(dst, stride, ox, oy, ch, col)
}

// RenderChar draws character ch in colour col (8x8 pixels of colour indexes).
func (t *TileMap) RenderChar(ch, col int) []uint8 {
	out := make([]uint8, 64)
	t.drawChar(out, 8, 0, 0, ch, col)
	return out
}

// RenderTile draws a tile; the picture is 8*w x 8*h pixels.
func (t *TileMap) RenderTile(tile int) (pix []uint8, w, h int) {
	tw, th := t.TileSize()
	w, h = 8*tw, 8*th
	pix = make([]uint8, w*h)
	if tile < 0 || tile >= t.Tiles() {
		return
	}
	for y := 0; y < th; y++ {
		for x := 0; x < tw; x++ {
			ch := t.TileCell(tile, x, y)
			t.drawChar(pix, w, 8*x, 8*y, ch, t.cellColour(tile, y*tw+x, ch))
		}
	}
	return
}

// RenderMap draws the map cells x..x+cw-1, y..y+ch-1; the picture is
// 8*cw*tw x 8*ch*th pixels of colour indexes (0 beyond the map).
func (t *TileMap) RenderMap(x, y, cw, ch int) (pix []uint8, w, h int) {
	tw, th := 1, 1
	if t.TileSystem() {
		tw, th = t.TileSize()
	}
	w, h = 8*cw*tw, 8*ch*th
	if cw < 0 || ch < 0 || w*h > 1<<26 {
		return nil, 0, 0
	}
	pix = make([]uint8, w*h)
	for j := 0; j < ch; j++ {
		for i := 0; i < cw; i++ {
			t.DrawMapCell(pix, w, 8*i*tw, 8*j*th, x+i, y+j)
		}
	}
	return
}

// DrawMapCell draws map cell (mx, my) (a tile, or a character without tiles)
// into a picture of colour indexes that is stride pixels wide, with its top
// left corner at (ox, oy). Nothing is drawn beyond the map. The picture must
// have room for the whole cell.
func (t *TileMap) DrawMapCell(dst []uint8, stride, ox, oy, mx, my int) {
	v := t.MapCell(mx, my)
	if v < 0 {
		return
	}
	if !t.TileSystem() {
		t.drawChar(dst, stride, ox, oy, v, t.cellColour(-1, 0, v))
		return
	}
	tw, th := t.TileSize()
	for cy := 0; cy < th; cy++ {
		for cx := 0; cx < tw; cx++ {
			c := t.TileCell(v, cx, cy)
			t.drawChar(dst, stride, ox+8*cx, oy+8*cy, c, t.cellColour(v, cy*tw+cx, c))
		}
	}
}

// ---- raw exports ----

// CharsBin is the character images as a raw .bin (8 bytes each).
func (t *TileMap) CharsBin() []byte { return t.Bytes(PartData) }

// AttribsBin is one attribute byte per character, with the colour method
// applied: the colour nibble is the character's own colour.
func (t *TileMap) AttribsBin() []byte { return t.Bytes(PartColour) }

// TilesBin is the tile data as a raw .bin: per tile its characters, cell
// after cell left to right and top to bottom, one byte each when there are at
// most 256 characters, else 16 bit little endian.
func (t *TileMap) TilesBin() []byte {
	b := t.parts[PartTiles]
	if t.Chars() > 256 {
		return append([]byte(nil), b...)
	}
	out := make([]byte, len(b)/2)
	for i := range out {
		out[i] = b[2*i]
	}
	return out
}

// MapBin is the map as a raw .bin, row after row: one byte per cell when
// there are at most 256 tiles (or characters), else 16 bit little endian.
func (t *TileMap) MapBin() []byte {
	b := t.parts[PartMap]
	if t.MapLimit() > 256 {
		return append([]byte(nil), b...)
	}
	out := make([]byte, len(b)/2)
	for i := range out {
		out[i] = b[2*i]
	}
	return out
}
