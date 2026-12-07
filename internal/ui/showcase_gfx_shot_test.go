package ui

import (
	"image"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/ui/gfxed"
)

// showcaseShip is the player's ship, drawn as text for the sprite editor: one
// character per multicolour pixel, '.' background, 'a' multicolour 1, 'b' the
// sprite's own colour, 'c' multicolour 2.
var showcaseShip = []string{
	".....bb.....",
	".....bb.....",
	"....bbbb....",
	"....bbbb....",
	"....baab....",
	"...bbaabb...",
	"...bbaabb...",
	"..bbbbbbbb..",
	"..bbbbbbbb..",
	".bbbbbbbbbb.",
	".bbbbbbbbbb.",
	"bbcbbbbbbcbb",
	"bbcbbbbbbcbb",
	"bbcbbbbbbcbb",
	"bc.bbbbbb.cb",
	"cc.bbbbbb.cc",
	"c..bb..bb..c",
	"...bb..bb...",
	"...cc..cc...",
	"....a..a....",
	"....c..c....",
}

var showcaseSaucer = []string{
	"............", "............", "............", "............", "............",
	"....aaaa....",
	"...aaaaaa...",
	"..bbbbbbbb..",
	".bbbbbbbbbb.",
	"bcbcbcbcbcbc",
	".bbbbbbbbbb.",
	"..bb....bb..",
	"..b......b..",
}

var showcaseBullet = []string{
	"............", "............", "............",
	".....cc.....",
	".....ab.....", ".....ab.....", ".....ab.....", ".....ab.....", ".....ab.....",
	".....ab.....", ".....ab.....", ".....ab.....", ".....ab.....",
}

// showcaseBlast is a round explosion made from distances.
func showcaseBlast() []string {
	var rows []string
	for y := 0; y < 21; y++ {
		var b strings.Builder
		for x := 0; x < 12; x++ {
			dx, dy := float64(x)-5.5, (float64(y)-10)/1.5
			d := dx*dx + dy*dy
			switch {
			case d < 3:
				b.WriteByte('a')
			case d < 11:
				b.WriteByte('b')
			case d < 22 && (x+y)%2 == 0:
				b.WriteByte('c')
			default:
				b.WriteByte('.')
			}
		}
		rows = append(rows, b.String())
	}
	return rows
}

func showcaseSprites(t *testing.T) *gfx.SpriteSet {
	t.Helper()
	set := gfx.NewSpriteSet(4)
	if err := set.SetColours(0, 1, 8); err != nil {
		t.Fatal(err)
	}
	for i, art := range [][]string{showcaseShip, showcaseSaucer, showcaseBullet, showcaseBlast()} {
		sp := set.Sprite(i)
		if err := sp.SetMulti(true); err != nil {
			t.Fatal(err)
		}
		col := []uint8{14, 5, 7, 7}[i]
		if err := sp.SetColour(col); err != nil {
			t.Fatal(err)
		}
		for y, row := range art {
			for x, c := range row {
				v := map[rune]int{'.': 0, 'a': 1, 'b': 2, 'c': 3}[c]
				if err := sp.Set(x, y, v); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	return set
}

func showcaseAbs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// showcaseScene draws a night landscape on a 320x192 canvas of palette
// indexes (255 is the background) and turns it into a tile map: 2x2 tiles
// of hires characters, one colour per character.
func showcaseScene(t *testing.T) *gfx.TileMap {
	t.Helper()
	const w, h = 320, 192
	var cv [h][w]uint8
	for y := range cv {
		for x := range cv[y] {
			cv[y][x] = 255
		}
	}
	// Stars: a simple generator, so the sky is always the same.
	seed := uint32(7)
	next := func(n uint32) int { seed = seed*1664525 + 1013904223; return int((seed >> 8) % n) }
	for i := 0; i < 46; i++ {
		x, y := next(w), next(110)
		c := uint8(1)
		if i%3 == 0 {
			c = 7
		}
		cv[y][x] = c
		if i%5 == 0 && x > 0 && x < w-1 && y > 0 {
			cv[y][x-1], cv[y][x+1], cv[y-1][x], cv[y+1][x] = c, c, c, c
		}
	}
	// The moon: a crescent.
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := (x-252)*(x-252) + (y-34)*(y-34)
			b := (x-259)*(x-259) + (y-30)*(y-30)
			if a <= 17*17 && b > 15*15 {
				cv[y][x] = 7
			}
		}
	}
	// Mountains: triangles with snow on their tops.
	peaks := [][2]int{{30, 58}, {96, 40}, {170, 62}, {232, 48}, {300, 66}}
	for x := 0; x < w; x++ {
		for _, p := range peaks {
			top := p[1] + showcaseAbs(x-p[0])*7/10
			for y := top; y < 166; y++ {
				if y < 0 || y >= h {
					continue
				}
				c := uint8(11)
				if y < top+12 {
					c = 1
				} else if (x+y)%7 == 0 {
					c = 12
				}
				cv[y][x] = c
			}
		}
	}
	// Hills and ground.
	hill := func(x int) int { return 150 + int(7*math.Sin(float64(x)/23)+4*math.Sin(float64(x)/9)) }
	for x := 0; x < w; x++ {
		for y := hill(x); y < 184; y++ {
			cv[y][x] = 5
		}
		for y := 184; y < h; y++ {
			cv[y][x] = 9
		}
	}
	// Pines on the hills.
	for _, px := range []int{20, 52, 150, 205, 262, 292} {
		base := hill(px) + 4
		for k := 0; k < 22; k++ {
			half := k / 3
			for x := px - half; x <= px+half; x++ {
				cv[base-22+k][x] = 13
			}
		}
		for y := base; y < base+4; y++ {
			cv[y][px] = 9
		}
	}

	type glyphKey struct {
		g [8]byte
		c uint8
	}
	m, err := gfx.NewTileMap(gfx.TileHires, 2, 2, w/16, h/16)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetColours([5]uint8{0, 2, 7, 0, 1}); err != nil {
		t.Fatal(err)
	}
	if err := m.SetMethod(gfx.ColourPerChar); err != nil {
		t.Fatal(err)
	}
	chars := map[glyphKey]int{{}: 0}
	charAt := func(cx, cy int) int {
		var g [8]byte
		var votes [16]int
		for y := 0; y < 8; y++ {
			for x := 0; x < 8; x++ {
				if c := cv[cy*8+y][cx*8+x]; c != 255 {
					g[y] |= 0x80 >> x
					votes[c]++
				}
			}
		}
		best := 0
		for c, n := range votes {
			if n > votes[best] {
				best = c
			}
		}
		if g == ([8]byte{}) {
			return 0
		}
		k := glyphKey{g, uint8(best)}
		if i, ok := chars[k]; ok {
			return i
		}
		i, err := m.AddChar()
		if err != nil {
			t.Fatal(err)
		}
		if err := m.SetGlyph(i, g); err != nil {
			t.Fatal(err)
		}
		if err := m.SetCharAttr(i, byte(best)); err != nil {
			t.Fatal(err)
		}
		chars[k] = i
		return i
	}
	tiles := map[[4]int]int{{}: 0}
	for ty := 0; ty < h/16; ty++ {
		for tx := 0; tx < w/16; tx++ {
			k := [4]int{charAt(tx*2, ty*2), charAt(tx*2+1, ty*2), charAt(tx*2, ty*2+1), charAt(tx*2+1, ty*2+1)}
			i, ok := tiles[k]
			if !ok {
				var err error
				if i, err = m.AddTile(); err != nil {
					t.Fatal(err)
				}
				for j, ch := range k {
					if err := m.SetTileCell(i, j%2, j/2, ch); err != nil {
						t.Fatal(err)
					}
				}
				tiles[k] = i
			}
			if err := m.SetMapCell(tx, ty, i); err != nil {
				t.Fatal(err)
			}
		}
	}
	m.ClearHistory()
	t.Logf("scene: %d characters, %d tiles", m.Chars(), m.Tiles())
	return m
}

func TestShowcaseGraphics(t *testing.T) {
	dir := showcaseDir(t)
	root := showcaseProject(t, "starfighter", showcaseFiles())
	h := newHarness(t, filepath.Join(root, "src", "main.asm"), nil)
	h.size = image.Pt(1440, 900)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.s.setGuide(false, false)

	sprites, err := gfxed.NewEditor(h.s.tr, showcaseSprites(t))
	if err != nil {
		t.Fatal(err)
	}
	sprites.Name = "ship.spr"
	h.s.addGfx(sprites)
	for i := 0; i < 5; i++ {
		h.frame()
	}
	h.shot(t, dir, "sprites.png")

	sm := showcaseScene(t)
	scene, err := gfxed.NewEditor(h.s.tr, sm)
	if err != nil {
		t.Fatal(err)
	}
	// Select a tile of the mountains: all four characters are drawn.
	tile := 0
	for x := 0; x < 20 && tile == 0; x++ {
		c := sm.MapCell(x, 4)
		if sm.TileCell(c, 0, 0) != 0 && sm.TileCell(c, 1, 0) != 0 && sm.TileCell(c, 0, 1) != 0 && sm.TileCell(c, 1, 1) != 0 {
			tile = c
		}
	}
	scene.SelectTile(tile)
	scene.SetChar(sm.TileCell(tile, 0, 0))
	scene.Name = "scene.ctm"
	scene.SetMapZoom(2)
	scene.SetSheetZoom(1)
	h.s.addGfx(scene)
	h.size = image.Pt(1700, 900)
	for i := 0; i < 5; i++ {
		h.frame()
	}
	h.shot(t, dir, "tilemap.png")
}
