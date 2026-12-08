package gfx

import (
	"sort"
)

// Picture import for tile/map projects: a picture of colour indexes is cut
// into 8x8 characters, the characters that are the same are kept once, the
// characters are grouped into tiles of the project's size (the tiles that are
// the same are kept once) and the map names the tiles. The colours follow the
// colouring method of the project.

// maxImportPixels bounds the picture an import takes (the work grows with
// the number of cells).
const maxImportPixels = 1 << 20

// TileImportOptions are the choices of an import.
type TileImportOptions struct {
	// Multi makes the project multicolour (pairs of pixels are one pixel of
	// a character); else it becomes a hires project.
	Multi bool
	// Pal is the 16 C64 colours as RGB, to tell which colour of a character
	// is nearest to a pixel; nil means a grey ramp.
	Pal *[16][3]uint8
	// FixedBackground pins the background colour to Background; else it is
	// the colour most pixels have.
	FixedBackground bool
	Background      uint8
}

// TileImportReport says what an import made.
type TileImportReport struct {
	Chars, Tiles int // Tiles is 0 without a tile system
	MapW, MapH   int
	// CharLimit is the number of characters a screen can address; Over is
	// set when the import made more.
	CharLimit int
	Over      bool
}

type cellCount struct {
	key, n int
}

// importCell is one 8x8 cell of the picture with its colours counted, as
// single pixels (hires) and as pairs of pixels (multicolour).
type importCell struct {
	px    [64]uint8
	one   []cellCount // distinct pixel colours (key) with their counts
	pairs []cellCount // distinct pairs (left<<4|right) with their counts
}

type colourChoice struct {
	multi bool
	c     int // the colour of the character: 0-15 (0-7 when multicolour)
}

// value is the colour as the project stores it: multicolour is 8-15.
func (ch colourChoice) value() int {
	if ch.multi {
		return 8 + ch.c
	}
	return ch.c
}

type importer struct {
	dist     [16][16]int
	bg       int
	mc1, mc2 int
}

// ImportPicture replaces the characters, tiles and map of the project with
// the picture pix (w x h colour indexes 0-15; the picture need not be a
// multiple of 8 or of the tile size, the rest is background). A multicolour
// picture has each pixel doubled. The tile size, the colouring method and
// the file version stay; the mode becomes hires or multicolour as asked. It
// is one undo step, and an error changes nothing.
func (t *TileMap) ImportPicture(pix []uint8, w, h int, o TileImportOptions) (TileImportReport, error) {
	var rep TileImportReport
	if w < 1 || h < 1 || w*h > maxImportPixels || len(pix) != w*h {
		return rep, ErrRange
	}
	method := t.Method()
	if method == ColourPerChar && t.Version() <= 4 {
		return rep, constraint("gfx_rule_tm_method", "versions 1-4 colour per tile cell, not per character", "")
	}
	mode := TileHires
	if o.Multi {
		mode = TileMulti
	}
	tiles := t.TileSystem()
	tw, th := 1, 1
	if tiles {
		tw, th = t.TileSize()
	}
	cw, ch := (w+7)/8, (h+7)/8
	mw, mh := (cw+tw-1)/tw, (ch+th-1)/th
	gw, gh := mw*tw, mh*th
	if mw*mh > MaxMapCells {
		return rep, ErrRange
	}
	// Without tiles there is no colour per tile: the project colour is used.
	global := method == ColourGlobal || (method == ColourPerTile && !tiles)

	im := &importer{}
	im.setPalette(o.Pal)
	im.chooseColours(pix, o)

	cells := make([]importCell, gw*gh)
	for cy := 0; cy < gh; cy++ {
		for cx := 0; cx < gw; cx++ {
			c := &cells[cy*gw+cx]
			for y := 0; y < 8; y++ {
				for x := 0; x < 8; x++ {
					px, py := cx*8+x, cy*8+y
					v := uint8(im.bg)
					if px < w && py < h {
						v = pix[py*w+px] & 15
					}
					c.px[y*8+x] = v
				}
			}
			c.count(o.Multi)
		}
	}

	// The colour of every cell: one for the picture, one per tile, or its own.
	choice := make([]colourChoice, gw*gh)
	switch {
	case global:
		all := make([]int, len(cells))
		for i := range all {
			all[i] = i
		}
		c := im.best(cells, all, o.Multi, true)
		for i := range choice {
			choice[i] = c
		}
	case method == ColourPerTile:
		for my := 0; my < mh; my++ {
			for mx := 0; mx < mw; mx++ {
				idx := make([]int, 0, tw*th)
				for y := 0; y < th; y++ {
					for x := 0; x < tw; x++ {
						idx = append(idx, (my*th+y)*gw+mx*tw+x)
					}
				}
				c := im.best(cells, idx, o.Multi, false)
				for _, i := range idx {
					choice[i] = c
				}
			}
		}
	default:
		for i := range choice {
			choice[i] = im.best(cells, []int{i}, o.Multi, false)
		}
	}

	// The characters. With the colour per character the colour is part of
	// what makes two characters the same; else only a multicolour character
	// and a hires one with the same bytes are told apart.
	type charKey struct {
		g   [8]byte
		col uint8
	}
	var data, attrs []byte
	nChars := 0
	charOf := map[charKey]int{}
	cellChar := make([]int, len(cells))
	for i := range cells {
		g := im.glyph(&cells[i], choice[i])
		k := charKey{g: g}
		if method == ColourPerChar {
			k.col = uint8(choice[i].value())
		} else if choice[i].multi {
			k.col = 1
		}
		n, ok := charOf[k]
		if !ok {
			if nChars >= MaxTileChars {
				return rep, ErrRange
			}
			n = nChars
			nChars++
			charOf[k] = n
			data = append(data, g[:]...)
			a := byte(0)
			if method == ColourPerChar {
				a = byte(choice[i].value())
			}
			attrs = append(attrs, a)
		}
		cellChar[i] = n
	}

	// The tiles and the map.
	var tileCells, tileColour, mapCells []byte
	nTiles := 0
	if tiles {
		tileOf := map[string]int{}
		for my := 0; my < mh; my++ {
			for mx := 0; mx < mw; mx++ {
				key := make([]byte, 0, 2*tw*th+1)
				for y := 0; y < th; y++ {
					for x := 0; x < tw; x++ {
						c := cellChar[(my*th+y)*gw+mx*tw+x]
						key = append(key, byte(c), byte(c>>8))
					}
				}
				col := byte(0)
				if method == ColourPerTile {
					col = byte(choice[my*th*gw+mx*tw].value())
				}
				key = append(key, col)
				n, ok := tileOf[string(key)]
				if !ok {
					if nTiles >= MaxTiles {
						return rep, ErrRange
					}
					n = nTiles
					nTiles++
					tileOf[string(key)] = n
					tileCells = append(tileCells, key[:len(key)-1]...)
					tileColour = append(tileColour, col)
				}
				mapCells = append(mapCells, byte(n), byte(n>>8))
			}
		}
	} else {
		for _, c := range cellChar {
			mapCells = append(mapCells, byte(c), byte(c>>8))
		}
	}

	rep = TileImportReport{Chars: nChars, Tiles: nTiles, MapW: mw, MapH: mh, CharLimit: 256}
	if !tiles {
		rep.MapW, rep.MapH = gw, gh
	}
	rep.Over = rep.Chars > rep.CharLimit

	ps := []Part{PartData, PartColour, PartTiles, PartCellAttr, PartTileColour, PartTileTag, PartTileName, PartMap, PartRegs}
	err := t.structural(ps, func() error {
		m := t.parts[PartMeta]
		m[tmMode], m[tmCharEx] = byte(mode), 0
		regs := append([]byte(nil), t.parts[PartRegs]...)
		regs[TileBg1], regs[TileMC1], regs[TileMC2] = byte(im.bg), byte(im.mc1), byte(im.mc2)
		if global {
			regs[TileChar] = byte(choice[0].value())
		}
		t.parts[PartRegs] = regs
		t.parts[PartData] = data
		t.parts[PartColour] = attrs
		t.parts[PartTiles] = tileCells
		if tiles {
			if len(t.parts[PartCellAttr]) > 0 {
				t.parts[PartCellAttr] = make([]byte, nTiles*tw*th)
			}
			if method != ColourPerTile {
				for i := range tileColour {
					tileColour[i] = regs[TileChar]
				}
			}
			t.parts[PartTileColour] = tileColour
			t.parts[PartTileTag] = make([]byte, nTiles)
		}
		t.parts[PartTileName] = nil
		t.parts[PartMap] = mapCells
		t.mapW = rep.MapW
		return t.CheckVersion(t.Version())
	})
	if err != nil {
		return TileImportReport{}, err
	}
	return rep, nil
}

func (im *importer) setPalette(p *[16][3]uint8) {
	var pal [16][3]uint8
	if p != nil {
		pal = *p
	} else {
		for i := range pal {
			v := uint8(i * 17)
			pal[i] = [3]uint8{v, v, v}
		}
	}
	for a := range pal {
		for b := range pal {
			d := 0
			for k := 0; k < 3; k++ {
				v := int(pal[a][k]) - int(pal[b][k])
				d += v * v
			}
			im.dist[a][b] = d
		}
	}
}

// chooseColours picks the background (the colour most pixels have) and, for
// multicolour, the next two.
func (im *importer) chooseColours(pix []uint8, o TileImportOptions) {
	var n [16]int
	for _, c := range pix {
		n[c&15]++
	}
	var order []int
	for i := 0; i < 16; i++ {
		if !o.FixedBackground || i != int(o.Background&15) {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(a, b int) bool { return n[order[a]] > n[order[b]] })
	if o.FixedBackground {
		im.bg = int(o.Background & 15)
		im.mc1, im.mc2 = order[0], order[1]
	} else {
		im.bg, im.mc1, im.mc2 = order[0], order[1], order[2]
	}
	if !o.Multi {
		// Not used by hires characters: the usual defaults.
		im.mc1, im.mc2 = 2, 7
	}
}

func (c *importCell) count(multi bool) {
	var one [16]int
	for _, v := range c.px {
		one[v]++
	}
	for k, n := range one {
		if n > 0 {
			c.one = append(c.one, cellCount{k, n})
		}
	}
	if !multi {
		return
	}
	var pairs [256]int
	for y := 0; y < 8; y++ {
		for x := 0; x < 4; x++ {
			pairs[int(c.px[y*8+2*x])<<4|int(c.px[y*8+2*x+1])]++
		}
	}
	for k, n := range pairs {
		if n > 0 {
			c.pairs = append(c.pairs, cellCount{k, n})
		}
	}
}

// err is the distance of a cell from the pens its colour choice gives it.
func (im *importer) err(c *importCell, ch colourChoice) int {
	total := 0
	if ch.multi {
		pens := [4]int{im.bg, im.mc1, im.mc2, ch.c}
		for _, p := range c.pairs {
			l, r := p.key>>4, p.key&15
			best := -1
			for _, q := range pens {
				if d := im.dist[l][q] + im.dist[r][q]; best < 0 || d < best {
					best = d
				}
			}
			total += best * p.n
		}
		return total
	}
	for _, p := range c.one {
		total += min(im.dist[p.key][im.bg], im.dist[p.key][ch.c]) * p.n
	}
	return total
}

// best returns the colour for a group of cells with the least distance. In a
// multicolour project a group that may have a colour of its own can also be
// made hires (colour 0-7) when that fits it better; the colour of the whole
// picture is always multicolour.
func (im *importer) best(cells []importCell, idx []int, multi, whole bool) colourChoice {
	var best colourChoice
	bestErr := -1
	try := func(ch colourChoice) {
		e := 0
		for _, i := range idx {
			e += im.err(&cells[i], ch)
		}
		if bestErr < 0 || e < bestErr {
			best, bestErr = ch, e
		}
	}
	if !multi {
		for c := 0; c < 16; c++ {
			try(colourChoice{c: c})
		}
		return best
	}
	for c := 0; c < 8; c++ {
		try(colourChoice{multi: true, c: c})
	}
	if !whole {
		for c := 0; c < 8; c++ {
			try(colourChoice{c: c})
		}
	}
	return best
}

// glyph draws a cell with the pens of its colour choice.
func (im *importer) glyph(c *importCell, ch colourChoice) [8]byte {
	var g [8]byte
	if ch.multi {
		pens := [4]int{im.bg, im.mc1, im.mc2, ch.c}
		for y := 0; y < 8; y++ {
			var b byte
			for x := 0; x < 4; x++ {
				l, r := c.px[y*8+2*x], c.px[y*8+2*x+1]
				bestP, bestD := 0, -1
				for p, q := range pens {
					if d := im.dist[l][q] + im.dist[r][q]; bestD < 0 || d < bestD {
						bestP, bestD = p, d
					}
				}
				b |= byte(bestP) << (6 - 2*x)
			}
			g[y] = b
		}
		return g
	}
	for y := 0; y < 8; y++ {
		var b byte
		for x := 0; x < 8; x++ {
			v := c.px[y*8+x]
			if im.dist[v][ch.c] < im.dist[v][im.bg] {
				b |= 0x80 >> x
			}
		}
		g[y] = b
	}
	return g
}
