package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op/clip"

	"pagezero/internal/tools"
)

// gfxModeName is the translated name of a picture mode.
func (s *state) gfxModeName(m tools.GfxMode) string {
	switch m {
	case tools.GfxChars:
		return s.tr.T("hexgfx_chars")
	case tools.GfxCharsMC:
		return s.tr.T("hexgfx_chars_mc")
	case tools.GfxSprites:
		return s.tr.T("hexgfx_sprites")
	case tools.GfxSpritesMC:
		return s.tr.T("hexgfx_sprites_mc")
	case tools.GfxBitmap:
		return s.tr.T("hexgfx_bitmap")
	case tools.GfxBitmapMC:
		return s.tr.T("hexgfx_bitmap_mc")
	}
	return ""
}

// drawGfxPane shows the bytes from the first visible row on as a picture in
// the area r: characters, sprites or a bitmap, hi-res or multicolour (F2
// cycles through them). It is the "memory as graphics" view of the spec, for
// any file.
func (s *state) drawGfxPane(gtx layout.Context, t *binTab, r image.Rectangle) {
	if r.Dx() < gtx.Dp(60) || r.Dy() < gtx.Dp(40) {
		return
	}
	fill(gtx, r, tok().Raised)
	data := t.doc.Bytes()
	base := min(t.top*16, len(data))
	data = data[base:]
	mc := t.gfx == tools.GfxCharsMC || t.gfx == tools.GfxSpritesMC || t.gfx == tools.GfxBitmapMC
	cols := []int{0, 1}
	if mc {
		cols = []int{0, 14, 1, 8}
	}
	pal := s.palette()
	pad := gtx.Dp(6)
	cl := clip.Rect(r).Push(gtx.Ops)
	defer cl.Pop()
	var tw, th, sc int
	switch t.gfx {
	case tools.GfxChars, tools.GfxCharsMC:
		tw, th, sc = 8, 8, 2
	case tools.GfxSprites, tools.GfxSpritesMC:
		tw, th, sc = 24, 21, 2
	default:
		tw, th, sc = 320, 200, 1
	}
	sc = max(sc*gtx.Dp(1), 1)
	cellW, cellH := tw*sc+pad, th*sc+pad
	perRow := max((r.Dx()-pad)/cellW, 1)
	rows := max((r.Dy()-pad)/cellH, 1)
	for i, tile := range tools.GfxTiles(t.gfx, data, perRow*rows) {
		x0 := r.Min.X + pad + (i%perRow)*cellW
		y0 := r.Min.Y + pad + (i/perRow)*cellH
		fill(gtx, image.Rect(x0, y0, x0+tile.W*sc, y0+tile.H*sc), paletteColour(pal, cols[0]))
		for y := 0; y < tile.H; y++ {
			for x := 0; x < tile.W; {
				v := tile.Px[y*tile.W+x]
				if v == 0 {
					x++
					continue
				}
				e := x + 1
				for e < tile.W && tile.Px[y*tile.W+e] == v {
					e++
				}
				fill(gtx, image.Rect(x0+x*sc, y0+y*sc, x0+e*sc, y0+(y+1)*sc), paletteColour(pal, cols[min(int(v), len(cols)-1)]))
				x = e
			}
		}
	}
}
