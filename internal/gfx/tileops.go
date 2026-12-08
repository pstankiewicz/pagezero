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
