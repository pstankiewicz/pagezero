package gfx

// Tile operations of a tile/map project: copy, paste, duplicate, flip and
// rotate. Each is one undo step.

// TileClip is the copied content of one tile.
type TileClip struct {
	W, H   int
	Cells  []int  // characters, row by row
	Attrs  []byte // attribute of each cell (versions 1-4), nil when there is none
	Colour int
	Tag    byte
}

// TileContent copies the cells, cell attributes, colour and tag of a tile.
func (t *TileMap) TileContent(tile int) (TileClip, error) {
	if !t.TileSystem() || tile < 0 || tile >= t.Tiles() {
		return TileClip{}, ErrRange
	}
	w, h := t.TileSize()
	c := TileClip{W: w, H: h, Cells: make([]int, 0, w*h), Colour: t.TileColour(tile), Tag: t.TileTag(tile)}
	hasAttr := len(t.parts[PartCellAttr]) > 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c.Cells = append(c.Cells, t.TileCell(tile, x, y))
			if hasAttr {
				c.Attrs = append(c.Attrs, t.CellAttr(tile, x, y))
			}
		}
	}
	return c, nil
}

// SetTileContent replaces the content of a tile with a copy of the same tile
// size (the name stays). Characters the project does not have are refused.
func (t *TileMap) SetTileContent(tile int, c TileClip) error {
	w, h := t.TileSize()
	if !t.TileSystem() || tile < 0 || tile >= t.Tiles() || c.W != w || c.H != h || len(c.Cells) != w*h {
		return ErrRange
	}
	for _, ch := range c.Cells {
		if ch < 0 || ch >= t.Chars() {
			return ErrRange
		}
	}
	t.Begin()
	defer t.End()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if err := t.SetTileCell(tile, x, y, c.Cells[y*w+x]); err != nil {
				t.Abort()
				return err
			}
			if len(c.Attrs) == w*h && len(t.parts[PartCellAttr]) > 0 {
				if err := t.SetCellAttr(tile, x, y, c.Attrs[y*w+x]); err != nil {
					t.Abort()
					return err
				}
			}
		}
	}
	if err := t.SetTileColour(tile, c.Colour); err != nil {
		t.Abort()
		return err
	}
	if err := t.SetTileTag(tile, c.Tag); err != nil {
		t.Abort()
		return err
	}
	return nil
}

// DuplicateTiles appends a copy of each tile first..last (the name is not
// copied) and returns the number of the first copy.
func (t *TileMap) DuplicateTiles(first, last int) (int, error) {
	if !t.TileSystem() || first < 0 || last < first || last >= t.Tiles() || t.Tiles()+last-first+1 > MaxTiles {
		return 0, ErrRange
	}
	clips := make([]TileClip, 0, last-first+1)
	for i := first; i <= last; i++ {
		c, err := t.TileContent(i)
		if err != nil {
			return 0, err
		}
		clips = append(clips, c)
	}
	n := t.Tiles()
	t.Begin()
	defer t.End()
	for _, c := range clips {
		i, err := t.AddTile()
		if err == nil {
			err = t.SetTileContent(i, c)
		}
		if err != nil {
			t.Abort()
			return 0, err
		}
	}
	return n, nil
}

// glyphTurn changes the 8 bytes of a character; it reports false when it
// cannot (a multicolour character cannot be rotated).
type glyphTurn func(g [8]byte, multi bool) ([8]byte, bool)

func reverseBits(b byte) byte {
	b = b>>4 | b<<4
	b = (b&0xCC)>>2 | (b&0x33)<<2
	return (b&0xAA)>>1 | (b&0x55)<<1
}

// reversePairs reverses the four 2-bit pixels of a multicolour byte.
func reversePairs(b byte) byte {
	b = b>>4 | b<<4
	return (b&0xCC)>>2 | (b&0x33)<<2
}

func glyphFlipH(g [8]byte, multi bool) ([8]byte, bool) {
	for i, b := range g {
		if multi {
			g[i] = reversePairs(b)
		} else {
			g[i] = reverseBits(b)
		}
	}
	return g, true
}

func glyphFlipV(g [8]byte, _ bool) ([8]byte, bool) {
	for i := 0; i < 4; i++ {
		g[i], g[7-i] = g[7-i], g[i]
	}
	return g, true
}

// glyphRotate turns a hires glyph a quarter turn clockwise (cw) or back.
func glyphRotate(cw bool) glyphTurn {
	return func(g [8]byte, multi bool) ([8]byte, bool) {
		if multi {
			return g, false
		}
		var out [8]byte
		for ny := 0; ny < 8; ny++ {
			for nx := 0; nx < 8; nx++ {
				ox, oy := ny, 7-nx
				if !cw {
					ox, oy = 7-ny, nx
				}
				if g[oy]>>(7-ox)&1 != 0 {
					out[ny] |= 1 << (7 - nx)
				}
			}
		}
		return out, true
	}
}

// turnTiles rearranges the cells of tiles first..last: the cell at (nx, ny)
// of the new tile is the old cell src(nx, ny). With chars, the characters are
// turned too (glyph); a turned character that does not exist yet is added.
// It returns how many characters were added.
func (t *TileMap) turnTiles(first, last int, src func(nx, ny int) (int, int), glyph glyphTurn, chars bool) (int, error) {
	if !t.TileSystem() || first < 0 || last < first || last >= t.Tiles() {
		return 0, ErrRange
	}
	w, h := t.TileSize()
	before := t.Chars()
	limit := MaxTileChars
	if t.Mode() == TileECM {
		limit = 64
	}
	type key struct {
		ch    int
		multi bool
	}
	memo := map[key]int{}
	t.Begin()
	defer t.End()
	fail := func(err error) (int, error) { t.Abort(); return 0, err }
	for tile := first; tile <= last; tile++ {
		oldCh := make([]int, w*h)
		oldAt := make([]byte, w*h)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				oldCh[y*w+x] = t.TileCell(tile, x, y)
				oldAt[y*w+x] = t.CellAttr(tile, x, y)
			}
		}
		for ny := 0; ny < h; ny++ {
			for nx := 0; nx < w; nx++ {
				ox, oy := src(nx, ny)
				ch := oldCh[oy*w+ox]
				if chars {
					k := key{ch, t.CharMulti(t.cellColour(tile, oy*w+ox, ch))}
					nc, ok := memo[k]
					if !ok {
						var err error
						if nc, err = t.turnedChar(ch, k.multi, glyph, limit); err != nil {
							return fail(err)
						}
						memo[k] = nc
					}
					ch = nc
				}
				if err := t.SetTileCell(tile, nx, ny, ch); err != nil {
					return fail(err)
				}
				if len(t.parts[PartCellAttr]) > 0 {
					if err := t.SetCellAttr(tile, nx, ny, oldAt[oy*w+ox]); err != nil {
						return fail(err)
					}
				}
			}
		}
	}
	if t.Chars() > before {
		if err := t.CheckVersion(t.Version()); err != nil {
			return fail(err)
		}
	}
	return t.Chars() - before, nil
}

// turnedChar is the character that shows ch turned by glyph: ch itself when
// the picture does not change, an existing identical one, or a new one.
func (t *TileMap) turnedChar(ch int, multi bool, glyph glyphTurn, limit int) (int, error) {
	base := ch
	if t.Mode() == TileECM {
		base = ch & 63
	}
	if base >= t.Chars() {
		return ch, nil
	}
	g, ok := glyph(t.Glyph(base), multi)
	if !ok {
		return 0, constraint("gfx_rule_tm_rot_multi", "multicolour characters cannot be rotated", "")
	}
	if g == t.Glyph(base) {
		return ch, nil
	}
	attr := t.CharAttr(base)
	found := -1
	for i := 0; i < t.Chars() && i < limit; i++ {
		if t.Glyph(i) == g && t.CharAttr(i) == attr {
			found = i
			break
		}
	}
	if found < 0 {
		if t.Chars() >= limit {
			return 0, constraint("gfx_rule_tm_char_limit", "no room for the turned characters", "")
		}
		n, err := t.AddChar()
		if err != nil {
			return 0, constraint("gfx_rule_tm_char_limit", "no room for the turned characters", "")
		}
		if err := t.SetGlyph(n, g); err != nil {
			return 0, err
		}
		if err := t.SetCharAttr(n, attr); err != nil {
			return 0, err
		}
		found = n
	}
	if t.Mode() == TileECM {
		return ch&^63 | found, nil
	}
	return found, nil
}

// FlipTiles mirrors the cells of tiles first..last (horizontal: left to
// right, else top to bottom). With chars the characters are mirrored too; it
// returns the number of characters added for that.
func (t *TileMap) FlipTiles(first, last int, horizontal, chars bool) (int, error) {
	w, h := t.TileSize()
	if horizontal {
		return t.turnTiles(first, last, func(nx, ny int) (int, int) { return w - 1 - nx, ny }, glyphFlipH, chars)
	}
	return t.turnTiles(first, last, func(nx, ny int) (int, int) { return nx, h - 1 - ny }, glyphFlipV, chars)
}

// RotateTiles turns square tiles first..last a quarter turn (clockwise or
// back). Other tile shapes are refused. With chars the characters are turned
// too, which hires characters only can do.
func (t *TileMap) RotateTiles(first, last int, clockwise, chars bool) (int, error) {
	w, h := t.TileSize()
	if w != h {
		return 0, constraint("gfx_rule_tm_rot_square", "only square tiles can be rotated", "")
	}
	n := w
	src := func(nx, ny int) (int, int) { return ny, n - 1 - nx }
	if !clockwise {
		src = func(nx, ny int) (int, int) { return n - 1 - ny, nx }
	}
	return t.turnTiles(first, last, src, glyphRotate(clockwise), chars)
}

// ---- usage ----

// CharLimit is the number of characters a C64 screen can address: 256, or 64
// in the extended colour mode.
func (t *TileMap) CharLimit() int {
	if t.Mode() == TileECM {
		return 64
	}
	return 256
}

// glyphOf is the character image a cell value shows: its own number, or its
// low six bits in the extended colour mode.
func (t *TileMap) glyphOf(v int) int {
	if t.Mode() == TileECM {
		return v & 63
	}
	return v
}

// Usage says how much each tile and character is used. tiles[i] is the number
// of map cells that show tile i (nil without the tile system). chars[i] is
// the number of tile cells that show character i, counting the tiles that are
// on the map only (the map cells themselves without the tile system).
func (t *TileMap) Usage() (chars, tiles []int) {
	nc, nt := t.Chars(), t.Tiles()
	chars = make([]int, nc)
	m := t.parts[PartMap]
	if !t.TileSystem() {
		for i := 0; i+1 < len(m); i += 2 {
			if g := t.glyphOf(int(m[i]) | int(m[i+1])<<8); g < nc {
				chars[g]++
			}
		}
		return chars, nil
	}
	tiles = make([]int, nt)
	for i := 0; i+1 < len(m); i += 2 {
		if v := int(m[i]) | int(m[i+1])<<8; v < nt {
			tiles[v]++
		}
	}
	w, h := t.TileSize()
	tc := t.parts[PartTiles]
	for i, n := range tiles {
		if n == 0 {
			continue
		}
		for k := i * w * h; k < (i+1)*w*h; k++ {
			if g := t.glyphOf(int(tc[2*k]) | int(tc[2*k+1])<<8); g < nc {
				chars[g]++
			}
		}
	}
	return chars, tiles
}

// exportBytes is the size of the raw .bin exports (characters, attributes,
// tiles and map) for the given numbers: cells take a byte while there are at
// most 256 characters (tiles, or characters without tiles) to name.
func (t *TileMap) exportBytes(chars, tiles, mapCells int) int {
	n := chars * 9
	unit := 1
	if chars > 256 {
		unit = 2
	}
	if !t.TileSystem() {
		return n + mapCells*unit
	}
	w, h := t.TileSize()
	n += tiles * w * h * unit
	unit = 1
	if tiles > 256 {
		unit = 2
	}
	return n + mapCells*unit
}

// DataBytes is the size in bytes of the raw .bin exports of the project.
func (t *TileMap) DataBytes() int {
	w, h := t.MapSize()
	return t.exportBytes(t.Chars(), t.Tiles(), w*h)
}

// ---- optimise ----

// OptimiseReport tells what Optimise removes (or removed).
type OptimiseReport struct {
	CharsRemoved, TilesRemoved int
	// How many of those are copies of another one (the others are unused).
	CharsDup, TilesDup int
	BytesSaved         int
	// CharsLeft and TilesLeft are the numbers after the removal; Over says
	// that more characters than CharLimit remain.
	CharsLeft, TilesLeft int
	CharLimit            int
	Over                 bool
	// CharMap and TileMap give the new number of every old character and
	// tile, -1 for one that is removed.
	CharMap, TileMap []int
}

// Nothing reports that there is nothing to remove.
func (r OptimiseReport) Nothing() bool { return r.CharsRemoved == 0 && r.TilesRemoved == 0 }

type optPlan struct {
	OptimiseReport
	keepChars, keepTiles []int // old numbers of what stays, in order
	oldChars, oldTiles   int
}

// charKey identifies what a character looks like and means: its image, and
// its attribute where that matters. The colour nibble matters with the colour
// per character from version 5 on (it decides hires or multicolour); the
// material (high nibble) always does, as game code can read it.
type charKey struct {
	g    [8]byte
	attr byte
}

func (t *TileMap) charKey(i int) charKey {
	a := t.CharAttr(i)
	if !(t.Method() == ColourPerChar && t.Version() >= 5) {
		a &= 0xF0
	}
	return charKey{t.Glyph(i), a}
}

// PlanOptimise works out what Optimise would remove, without changing
// anything.
func (t *TileMap) PlanOptimise() OptimiseReport { return t.plan().OptimiseReport }

func (t *TileMap) plan() *optPlan {
	nc, nt := t.Chars(), t.Tiles()
	p := &optPlan{oldChars: nc, oldTiles: nt}
	ecm := t.Mode() == TileECM
	// Characters that look and mean the same share the first of them.
	canon := make([]int, nc)
	seen := make(map[charKey]int, nc)
	for i := 0; i < nc; i++ {
		k := t.charKey(i)
		if j, ok := seen[k]; ok {
			canon[i] = j
			p.CharsDup++
		} else {
			seen[k], canon[i] = i, i
		}
	}
	canonVal := func(v int) int {
		g := t.glyphOf(v)
		if g >= nc {
			return v
		}
		if ecm {
			return v&^63 | canon[g]
		}
		return canon[g]
	}
	m := t.parts[PartMap]
	w, h := t.TileSize()
	if t.TileSystem() {
		perCell := t.Method() == ColourPerChar && t.Version() < 5 && len(t.parts[PartCellAttr]) > 0
		perTile := t.Method() == ColourPerTile
		tcanon := make([]int, nt)
		seenTile := make(map[string]int, nt)
		key := make([]byte, 0, 3*w*h+2)
		for i := 0; i < nt; i++ {
			key = key[:0]
			for k := i * w * h; k < (i+1)*w*h; k++ {
				v := canonVal(int(t.parts[PartTiles][2*k]) | int(t.parts[PartTiles][2*k+1])<<8)
				key = append(key, byte(v), byte(v>>8))
				if perCell {
					key = append(key, t.parts[PartCellAttr][k]&15)
				}
			}
			if perTile {
				key = append(key, byte(t.TileColour(i)))
			}
			key = append(key, t.TileTag(i))
			if j, ok := seenTile[string(key)]; ok {
				tcanon[i] = j
				p.TilesDup++
			} else {
				seenTile[string(key)] = i
				tcanon[i] = i
			}
		}
		usedTile := make([]bool, nt)
		for i := 0; i+1 < len(m); i += 2 {
			if v := int(m[i]) | int(m[i+1])<<8; v < nt {
				usedTile[tcanon[v]] = true
			}
		}
		if !anyTrue(usedTile) {
			usedTile[0] = true
		}
		newTile := make([]int, nt)
		for i := 0; i < nt; i++ {
			newTile[i] = -1
			if usedTile[i] {
				newTile[i] = len(p.keepTiles)
				p.keepTiles = append(p.keepTiles, i)
			}
		}
		p.TileMap = make([]int, nt)
		for i := range p.TileMap {
			p.TileMap[i] = newTile[tcanon[i]]
		}
		p.TilesLeft = len(p.keepTiles)
		p.TilesRemoved = nt - p.TilesLeft
	}
	// The characters that the tiles that stay (or the map) show.
	usedChar := make([]bool, nc)
	use := func(v int) {
		if g := t.glyphOf(v); g < nc {
			usedChar[canon[g]] = true
		}
	}
	if t.TileSystem() {
		for _, i := range p.keepTiles {
			for k := i * w * h; k < (i+1)*w*h; k++ {
				use(int(t.parts[PartTiles][2*k]) | int(t.parts[PartTiles][2*k+1])<<8)
			}
		}
	} else {
		for i := 0; i+1 < len(m); i += 2 {
			use(int(m[i]) | int(m[i+1])<<8)
		}
	}
	if !anyTrue(usedChar) {
		usedChar[0] = true
	}
	newChar := make([]int, nc)
	for i := 0; i < nc; i++ {
		newChar[i] = -1
		if usedChar[i] {
			newChar[i] = len(p.keepChars)
			p.keepChars = append(p.keepChars, i)
		}
	}
	p.CharMap = make([]int, nc)
	for i := range p.CharMap {
		p.CharMap[i] = newChar[canon[i]]
	}
	p.CharsLeft = len(p.keepChars)
	p.CharsRemoved = nc - p.CharsLeft
	mw, mh := t.MapSize()
	p.BytesSaved = t.exportBytes(nc, nt, mw*mh) - t.exportBytes(p.CharsLeft, p.TilesLeft, mw*mh)
	p.CharLimit = t.CharLimit()
	p.Over = p.CharsLeft > p.CharLimit
	return p
}

func anyTrue(b []bool) bool {
	for _, v := range b {
		if v {
			return true
		}
	}
	return false
}

// Optimise removes the characters no tile shows, merges characters that look
// and mean the same, removes the tiles the map does not use and merges tiles
// that are the same (the same characters, and the same colour with the colour
// per tile, the same cell colours with the colour per cell, and the same
// tag), and renumbers the tiles and the map. What is drawn does not change. It
// is one undo step, and nothing happens when there is nothing to remove. The
// name of a tile that is merged goes with it.
func (t *TileMap) Optimise() (OptimiseReport, error) {
	p := t.plan()
	if p.Nothing() {
		return p.OptimiseReport, nil
	}
	ecm := t.Mode() == TileECM
	nc, nt := p.oldChars, p.oldTiles
	// newVal is the new value of a character reference of a tile or map cell;
	// one beyond the characters stays beyond them.
	newVal := func(v int) int {
		g := t.glyphOf(v)
		ng := p.CharMap[min(g, nc-1)]
		if g >= nc {
			ng = p.CharsLeft + g - nc
		}
		if ecm {
			return v&^63 | ng&63
		}
		return ng
	}
	parts := []Part{PartData, PartColour, PartTiles, PartMap, PartCellAttr, PartTileColour, PartTileTag, PartTileName}
	err := t.structural(parts, func() error {
		old := t.parts
		nd, na := make([]byte, 0, 8*p.CharsLeft), make([]byte, 0, p.CharsLeft)
		for _, i := range p.keepChars {
			nd = append(nd, old[PartData][8*i:8*i+8]...)
			na = append(na, old[PartColour][i])
		}
		t.parts[PartData], t.parts[PartColour] = nd, na
		m := old[PartMap]
		nm := make([]byte, len(m))
		if t.TileSystem() {
			w, h := t.TileSize()
			tiles := make([]byte, 0, 2*w*h*p.TilesLeft)
			var cell, col, tag, nn []byte
			names := t.names()
			for _, i := range p.keepTiles {
				for k := i * w * h; k < (i+1)*w*h; k++ {
					v := newVal(int(old[PartTiles][2*k]) | int(old[PartTiles][2*k+1])<<8)
					tiles = append(tiles, byte(v), byte(v>>8))
					if len(old[PartCellAttr]) > 0 {
						cell = append(cell, old[PartCellAttr][k])
					}
				}
				if len(old[PartTileColour]) > 0 {
					col = append(col, old[PartTileColour][i])
				}
				if len(old[PartTileTag]) > 0 {
					tag = append(tag, old[PartTileTag][i])
				}
				if len(old[PartTileName]) > 0 {
					if i < len(names) {
						nn = append(nn, names[i]...)
					}
					nn = append(nn, 0)
				}
			}
			t.parts[PartTiles], t.parts[PartCellAttr] = tiles, cell
			t.parts[PartTileColour], t.parts[PartTileTag], t.parts[PartTileName] = col, tag, nn
			for i := 0; i+1 < len(m); i += 2 {
				v := int(m[i]) | int(m[i+1])<<8
				if v < nt {
					v = p.TileMap[v]
				} else {
					v = p.TilesLeft + v - nt
				}
				nm[i], nm[i+1] = byte(v), byte(v>>8)
			}
		} else {
			for i := 0; i+1 < len(m); i += 2 {
				v := newVal(int(m[i]) | int(m[i+1])<<8)
				nm[i], nm[i+1] = byte(v), byte(v>>8)
			}
		}
		t.parts[PartMap] = nm
		t.parts[PartMeta][tmCharEx] = 0
		return nil
	})
	return p.OptimiseReport, err
}
