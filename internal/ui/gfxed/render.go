package gfxed

import (
	"image"
	"image/color"

	"gioui.org/op/paint"

	"pagezero/internal/gfx"
)

// imgCache holds the pictures drawn from the model, rebuilt when the
// editor's revision changes.
type imgCache struct {
	rev     int
	valid   bool
	canvas  paint.ImageOp
	canvasW int
	canvasH int
	sheet   paint.ImageOp
	thumbs  map[int]paint.ImageOp
}

func (c *imgCache) reset(rev int) {
	c.rev = rev
	c.valid = false
	c.thumbs = nil
}

func newOp(img *image.NRGBA) paint.ImageOp {
	op := paint.NewImageOp(img)
	op.Filter = paint.FilterNearest
	return op
}

// unit is the size of one logical pixel of the canvas in hires pixels: a
// multicolour pixel is two wide, a text cell is a whole character.
func (e *Editor) unit() (uw, uh int) {
	if e.Kind == KindScreen {
		return 8, 8
	}
	return e.canvas().PixelW(), 1
}

// canvasPixels is the size of the canvas picture in hires pixels.
func (e *Editor) canvasPixels() (w, h int) {
	cw, ch := e.canvas().Size()
	uw, uh := e.unit()
	return cw * uw, ch * uh
}

// pens returns the display colour of each pen value of a charset or sprite.
func (e *Editor) pens(sprite bool) [4]color.NRGBA {
	var p [4]color.NRGBA
	if sprite {
		bg, mc1, mc2 := e.ss.Colours()
		sp := e.ss.Sprite(e.curSprite)
		col := sp.Colour()
		p[0] = e.rgb(int(bg))
		if sp.Multi() {
			p[1], p[2], p[3] = e.rgb(int(mc1)), e.rgb(int(col)), e.rgb(int(mc2))
		} else {
			p[1] = e.rgb(int(col))
		}
		return p
	}
	bg, fg, mc1, mc2 := e.cs.Colours()
	p[0] = e.rgb(int(bg))
	if e.cs.Multi() {
		p[1], p[2], p[3] = e.rgb(int(mc1)), e.rgb(int(mc2)), e.rgb(int(fg))
	} else {
		p[1] = e.rgb(int(fg))
	}
	return p
}

// drawGlyph paints 8 bytes at (ox, oy); multicolour glyphs paint pixel pairs.
func drawGlyph(img *image.NRGBA, ox, oy int, g []byte, multi bool, pen [4]color.NRGBA) {
	for y := 0; y < 8; y++ {
		var b byte
		if y < len(g) {
			b = g[y]
		}
		if multi {
			for x := 0; x < 4; x++ {
				c := pen[b>>(6-2*x)&3]
				img.SetNRGBA(ox+2*x, oy+y, c)
				img.SetNRGBA(ox+2*x+1, oy+y, c)
			}
			continue
		}
		for x := 0; x < 8; x++ {
			img.SetNRGBA(ox+x, oy+y, pen[b>>(7-x)&1])
		}
	}
}

func (e *Editor) fontData() []byte {
	if e.fontIdx < len(e.fonts) && len(e.fonts[e.fontIdx].Data) >= gfx.CharsetBytes {
		return e.fonts[e.fontIdx].Data
	}
	return nil
}

// renderSheet draws the 256 characters as a 16x16 sheet of 8x8 glyphs.
func (e *Editor) renderSheet() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	var data []byte
	var multi bool
	var pen [4]color.NRGBA
	switch e.Kind {
	case KindCharset:
		data, multi, pen = e.cs.Bytes(gfx.PartData), e.cs.Multi(), e.pens(false)
	default:
		data = e.fontData()
		pen[0] = e.rgb(int(e.ts.Background(0)))
		pen[1] = e.rgb(e.ink)
	}
	for c := 0; c < 256; c++ {
		var g []byte
		if len(data) >= (c+1)*8 {
			g = data[c*8 : c*8+8]
		}
		drawGlyph(img, (c%16)*8, (c/16)*8, g, multi, pen)
	}
	return img
}

// renderCanvas draws the canvas picture at one pixel per hires pixel.
func (e *Editor) renderCanvas() *image.NRGBA {
	w, h := e.canvasPixels()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	switch e.Kind {
	case KindCharset:
		pen := e.pens(false)
		drawGlyph(img, 0, 0, e.cs.Bytes(gfx.PartData)[e.curChar*8:e.curChar*8+8], e.cs.Multi(), pen)
	case KindSprites:
		e.renderSprite(img, e.curSprite)
	case KindBitmap:
		cw, ch := e.bm.Size()
		pw := e.bm.PixelW()
		for y := 0; y < ch; y++ {
			for x := 0; x < cw; x++ {
				c := e.rgb(e.bm.At(x, y))
				for k := 0; k < pw; k++ {
					img.SetNRGBA(x*pw+k, y, c)
				}
			}
		}
	case KindScreen:
		e.renderScreen(img)
	case KindTiles:
		e.renderTileChar(img)
	case KindFLI:
		e.renderFLI(img)
	case KindNUFLI:
		e.renderColourGrid(img)
	}
	return img
}

// renderSprite draws sprite i (24x21, overlay on top) into img.
func (e *Editor) renderSprite(img *image.NRGBA, i int) {
	bg, _, _ := e.ss.Colours()
	back := e.rgb(int(bg))
	pix := e.ss.Sprite(i).Render()
	for y := 0; y < gfx.SpriteH; y++ {
		for x := 0; x < gfx.SpriteW; x++ {
			c := back
			if v := pix[y*gfx.SpriteW+x]; v >= 0 {
				c = e.rgb(int(v))
			}
			img.SetNRGBA(x, y, c)
		}
	}
}

func (e *Editor) renderScreen(img *image.NRGBA) {
	font := e.fontData()
	mode := e.ts.Mode()
	for y := 0; y < gfx.Rows; y++ {
		for x := 0; x < gfx.Cols; x++ {
			cell, _ := e.ts.Cell(x, y)
			var pen [4]color.NRGBA
			multi := false
			switch {
			case mode == gfx.TextECM:
				pen[0] = e.rgb(int(e.ts.Background(int(cell.Bg))))
				pen[1] = e.rgb(int(cell.Colour))
			case e.ts.IsMulticolour(x, y):
				multi = true
				pen[0] = e.rgb(int(e.ts.Background(0)))
				pen[1] = e.rgb(int(e.ts.Background(1)))
				pen[2] = e.rgb(int(e.ts.Background(2)))
				pen[3] = e.rgb(int(e.ts.EffectiveColour(x, y)))
			default:
				pen[0] = e.rgb(int(e.ts.Background(0)))
				pen[1] = e.rgb(int(e.ts.EffectiveColour(x, y)))
			}
			var g []byte
			if font != nil {
				g = font[int(cell.Code)*8 : int(cell.Code)*8+8]
			}
			drawGlyph(img, x*8, y*8, g, multi, pen)
		}
	}
}

// ensureCache rebuilds the pictures when the model changed.
func (e *Editor) ensureCache() {
	if e.cache.valid && e.cache.rev == e.rev {
		return
	}
	e.cache.reset(e.rev)
	e.cache.valid = true
	img := e.renderCanvas()
	e.cache.canvas = newOp(img)
	e.cache.canvasW, e.cache.canvasH = img.Bounds().Dx(), img.Bounds().Dy()
	if e.Kind == KindCharset || e.Kind == KindScreen {
		e.cache.sheet = newOp(e.renderSheet())
	}
}

// thumb returns the picture of sprite i (24x21).
func (e *Editor) thumb(i int) paint.ImageOp {
	if e.cache.thumbs == nil {
		e.cache.thumbs = map[int]paint.ImageOp{}
	}
	if op, ok := e.cache.thumbs[i]; ok {
		return op
	}
	img := image.NewNRGBA(image.Rect(0, 0, gfx.SpriteW, gfx.SpriteH))
	e.renderSprite(img, i)
	op := newOp(img)
	e.cache.thumbs[i] = op
	return op
}

// expandedThumb is sprite i with its expand flags applied (up to 48x42).
func (e *Editor) expandedPreview(i int) paint.ImageOp {
	sp := e.ss.Sprite(i)
	pix, w, h := sp.RenderExpanded()
	bg, _, _ := e.ss.Colours()
	back := e.rgb(int(bg))
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := back
			if v := pix[y*w+x]; v >= 0 {
				c = e.rgb(int(v))
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return newOp(img)
}
