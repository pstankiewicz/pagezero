package gfx

// CharAt returns the character and the colour (0-15) of the character cell
// (cx, cy) of the whole map, counted in characters; ok is false outside the
// map. A map of tiles is expanded: cell (cx, cy) is in map cell
// (cx/tw, cy/th) and in the tile at (cx%tw, cy%th).
func (t *TileMap) CharAt(cx, cy int) (ch, col int, ok bool) {
	tw, th := 1, 1
	if t.TileSystem() {
		tw, th = t.TileSize()
	}
	if cx < 0 || cy < 0 {
		return 0, 0, false
	}
	v := t.MapCell(cx/tw, cy/th)
	if v < 0 {
		return 0, 0, false
	}
	if !t.TileSystem() {
		return v, t.cellColour(-1, 0, v), true
	}
	ix, iy := cx%tw, cy%th
	ch = t.TileCell(v, ix, iy)
	if ch < 0 {
		return 0, 0, false
	}
	return ch, t.cellColour(v, iy*tw+ix, ch), true
}

// CharSize is the size of the map in characters.
func (t *TileMap) CharSize() (w, h int) {
	w, h = t.MapSize()
	if t.TileSystem() {
		tw, th := t.TileSize()
		w, h = w*tw, h*th
	}
	return
}

// ScreenAt returns the 1000 screen bytes and the 1000 colour nibbles of the
// 40x25 characters of the map from character cell (cx, cy). Cells outside
// the map are character 0 in colour 0. It fails when a character is not
// among the first 256 (a text screen cannot show it).
func (t *TileMap) ScreenAt(cx, cy int) (screen, colour []byte, err error) {
	screen, colour = make([]byte, Cells), make([]byte, Cells)
	for y := 0; y < Rows; y++ {
		for x := 0; x < Cols; x++ {
			ch, col, ok := t.CharAt(cx+x, cy+y)
			if !ok {
				continue
			}
			if ch > 255 {
				return nil, nil, ErrRange
			}
			screen[y*Cols+x], colour[y*Cols+x] = byte(ch), byte(col&15)
		}
	}
	return screen, colour, nil
}
