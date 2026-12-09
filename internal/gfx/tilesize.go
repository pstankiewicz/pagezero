package gfx

import (
	"strconv"
)

// Changing the tile size of a project: the map is laid out as the grid of
// characters it shows, and the grid is cut into tiles of the new size. The
// tiles that come out the same are kept once; the tiles no map cell shows are
// dropped. A new tile takes the tag and the name of the old tile under its top
// left cell, and the colour of the old tiles it is made of (with the colour
// per tile they must all have the same colour, else the change is refused so
// that the map keeps its look).

// TileSizeReport says what a change of the tile size does.
type TileSizeReport struct {
	OldW, OldH       int // the old tile size
	W, H             int // the new tile size
	OldTiles, Tiles  int
	Dropped          int // old tiles that no map cell showed
	OldMapW, OldMapH int
	MapW, MapH       int
}

// tileRegroup is the tile part of a project in a new tile size.
type tileRegroup struct {
	rep      TileSizeReport
	tiles    []byte
	cellAttr []byte
	colour   []byte
	tag      []byte
	names    []byte
	mapCells []byte
}

// PlanTileSize says what changing the tile size to w x h would do, or why it
// cannot be done. It changes nothing.
func (t *TileMap) PlanTileSize(w, h int) (TileSizeReport, error) {
	g, err := t.regroup(w, h)
	if err != nil {
		return TileSizeReport{}, err
	}
	return g.rep, nil
}

// ChangeTileSize changes the tile size to w x h as one undo step. The map
// size must divide: the map is mapW*oldW characters wide and mapH*oldH high,
// and both must be multiples of the new size. An error changes nothing.
func (t *TileMap) ChangeTileSize(w, h int) (TileSizeReport, error) {
	g, err := t.regroup(w, h)
	if err != nil {
		return TileSizeReport{}, err
	}
	ps := []Part{PartTiles, PartCellAttr, PartTileColour, PartTileTag, PartTileName, PartMap}
	err = t.structural(ps, func() error {
		m := t.parts[PartMeta]
		m[tmTileW], m[tmTileH], m[tmCharEx] = byte(w), byte(h), 0
		t.parts[PartTiles] = g.tiles
		t.parts[PartCellAttr] = g.cellAttr
		t.parts[PartTileColour] = g.colour
		t.parts[PartTileTag] = g.tag
		t.parts[PartTileName] = g.names
		t.parts[PartMap] = g.mapCells
		t.mapW = g.rep.MapW
		return t.CheckVersion(t.Version())
	})
	if err != nil {
		return TileSizeReport{}, err
	}
	return g.rep, nil
}

func (t *TileMap) regroup(w, h int) (*tileRegroup, error) {
	if !t.TileSystem() || w < 1 || h < 1 || w > MaxTileSide || h > MaxTileSide {
		return nil, ErrRange
	}
	ow, oh := t.TileSize()
	if w == ow && h == oh {
		return nil, ErrRange
	}
	mw, mh := t.MapSize()
	gw, gh := mw*ow, mh*oh
	if gw%w != 0 || gh%h != 0 {
		return nil, constraint("gfx_rule_tm_size_div",
			"the map is "+strconv.Itoa(gw)+" x "+strconv.Itoa(gh)+" characters, which the new tile size does not divide",
			strconv.Itoa(gw)+" x "+strconv.Itoa(gh))
	}
	nmw, nmh := gw/w, gh/h
	if nmw*nmh > MaxMapCells {
		return nil, ErrRange
	}
	nt := t.Tiles()
	oldCells := ow * oh
	hasAttr := len(t.parts[PartCellAttr]) > 0
	perTile := t.Method() == ColourPerTile
	oldNames := t.names()

	// The tile that every cell of the grid comes from (the first tile for a
	// cell that names a tile that does not exist).
	src := func(gx, gy int) int {
		v := t.MapCell(gx/ow, gy/oh)
		if v < 0 || v >= nt {
			return 0
		}
		return v
	}
	cell := func(gx, gy int) (ch int, attr byte, tile int) {
		tile = src(gx, gy)
		o := tile*oldCells + (gy%oh)*ow + gx%ow
		ch = int(t.parts[PartTiles][2*o]) | int(t.parts[PartTiles][2*o+1])<<8
		if hasAttr {
			attr = t.parts[PartCellAttr][o]
		}
		return
	}

	used := make([]bool, nt)
	for y := 0; y < mh; y++ {
		for x := 0; x < mw; x++ {
			used[src(x*ow, y*oh)] = true
		}
	}
	dropped := 0
	for _, u := range used {
		if !u {
			dropped++
		}
	}

	g := &tileRegroup{}
	newCells := w * h
	tileOf := map[string]int{}
	hasNames := len(oldNames) > 0
	for ny := 0; ny < nmh; ny++ {
		for nx := 0; nx < nmw; nx++ {
			key := make([]byte, 0, 3*newCells+2)
			attrs := make([]byte, 0, newCells)
			_, _, first := cell(nx*w, ny*h)
			colour := byte(t.Colours()[TileChar])
			if perTile {
				colour = byte(t.TileColour(first))
			}
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					ch, a, tile := cell(nx*w+x, ny*h+y)
					if perTile && byte(t.TileColour(tile)) != colour {
						return nil, constraint("gfx_rule_tm_size_colour",
							"tiles of different colours would become one tile", "")
					}
					key = append(key, byte(ch), byte(ch>>8))
					attrs = append(attrs, a)
				}
			}
			key = append(key, attrs...)
			tag := t.TileTag(first)
			key = append(key, colour, tag)
			n, ok := tileOf[string(key)]
			if !ok {
				if len(tileOf) >= MaxTiles {
					return nil, ErrRange
				}
				n = len(tileOf)
				tileOf[string(key)] = n
				g.tiles = append(g.tiles, key[:2*newCells]...)
				if hasAttr {
					g.cellAttr = append(g.cellAttr, attrs...)
				}
				g.colour = append(g.colour, colour)
				g.tag = append(g.tag, tag)
				if hasNames {
					if first < len(oldNames) {
						g.names = append(g.names, oldNames[first]...)
					}
					g.names = append(g.names, 0)
				}
			}
			g.mapCells = append(g.mapCells, byte(n), byte(n>>8))
		}
	}
	g.rep = TileSizeReport{OldW: ow, OldH: oh, W: w, H: h, OldTiles: nt, Tiles: len(tileOf), Dropped: dropped,
		OldMapW: mw, OldMapH: mh, MapW: nmw, MapH: nmh}
	return g, nil
}
