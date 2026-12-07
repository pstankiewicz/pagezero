package gfxfile

import (
	"image"
	"image/color"
	"image/png"
	"io"

	"pagezero/internal/c64/screen"
	"pagezero/internal/gfx"
)

// PNGOptions control Image and WritePNG.
type PNGOptions struct {
	// Palette is the colour palette; the zero value means screen.Pepto.
	Palette *screen.Palette
	// Scale multiplies every pixel (1-8, default 1).
	Scale int
	// Charset gives the glyphs for a text screen (required there; the
	// package has no ROM data).
	Charset *gfx.Charset
}

func (o PNGOptions) pal() screen.Palette {
	if o.Palette != nil {
		return *o.Palette
	}
	return screen.Pepto
}

func (o PNGOptions) scale() int {
	if o.Scale < 1 {
		return 1
	}
	return min(o.Scale, 8)
}

// Image renders a model to an image: *gfx.FLI (320x200; the two frames of an
// interlaced picture averaged), *gfx.Bitmap (320x200; multicolour
// pixels doubled), *gfx.Charset (the 256 glyphs as a 16x16 sheet, 128x128),
// *gfx.SpriteSet (24x21 cells, 8 per row, transparent where the sprite is),
// *gfx.Sprite (one sprite, expand flags applied) and *gfx.TextScreen
// (320x200, needs opts.Charset).
func Image(model any, opts PNGOptions) (*image.NRGBA, error) {
	pal := opts.pal()
	switch m := model.(type) {
	case *gfx.Bitmap:
		w, h := m.Size()
		return scaleUp(draw(w*m.PixelW(), h, func(x, y int) int { return m.At(x/m.PixelW(), y) }, pal), opts.scale()), nil
	case *gfx.FLI:
		return scaleUp(FLIImage(m, pal), opts.scale()), nil
	case *gfx.NUFLI:
		r := m.Render()
		return scaleUp(draw(320, 200, func(x, y int) int { return int(r[y*320+x]) }, pal), opts.scale()), nil
	case *gfx.Charset:
		return scaleUp(charsetImage(m, pal), opts.scale()), nil
	case *gfx.Sprite:
		pix, w, h := m.RenderExpanded()
		return scaleUp(draw(w, h, func(x, y int) int { return int(pix[y*w+x]) }, pal), opts.scale()), nil
	case *gfx.SpriteSet:
		per := min(8, m.Len())
		rows := (m.Len() + per - 1) / per
		imgs := make([][]int8, m.Len())
		for i := range imgs {
			imgs[i] = m.Sprite(i).Render()
		}
		return scaleUp(draw(per*gfx.SpriteW, rows*gfx.SpriteH, func(x, y int) int {
			i := (y/gfx.SpriteH)*per + x/gfx.SpriteW
			if i >= len(imgs) {
				return -1
			}
			return int(imgs[i][(y%gfx.SpriteH)*gfx.SpriteW+x%gfx.SpriteW])
		}, pal), opts.scale()), nil
	case *gfx.TextScreen:
		if opts.Charset == nil {
			return nil, bad("PNG", "a text screen needs a charset to draw with")
		}
		return scaleUp(textImage(m, opts.Charset, pal), opts.scale()), nil
	}
	return nil, bad("PNG", "cannot export %T", model)
}

// WritePNG renders a model (see Image) and writes it as a PNG.
func WritePNG(w io.Writer, model any, opts PNGOptions) error {
	img, err := Image(model, opts)
	if err != nil {
		return err
	}
	return png.Encode(w, img)
}

// draw builds an image from a colour function (-1 transparent).
func draw(w, h int, at func(x, y int) int, pal screen.Palette) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if c := at(x, y); c >= 0 && c < 16 {
				img.SetNRGBA(x, y, pal[c])
			}
		}
	}
	return img
}

func scaleUp(img *image.NRGBA, s int) *image.NRGBA {
	if s == 1 {
		return img
	}
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx()*s, b.Dy()*s))
	for y := 0; y < out.Rect.Dy(); y++ {
		for x := 0; x < out.Rect.Dx(); x++ {
			out.SetNRGBA(x, y, img.NRGBAAt(x/s, y/s))
		}
	}
	return out
}

func charsetImage(cs *gfx.Charset, pal screen.Palette) *image.NRGBA {
	bg, fg, mc1, mc2 := cs.Colours()
	cols := [4]uint8{bg, mc1, mc2, fg}
	sheet := cs.Sheet()
	w, h := sheet.Size()
	pw := sheet.PixelW()
	return draw(w*pw, h, func(x, y int) int {
		v := sheet.At(x/pw, y)
		if cs.Multi() {
			return int(cols[v])
		}
		if v == 1 {
			return int(fg)
		}
		return int(bg)
	}, pal)
}

func textImage(s *gfx.TextScreen, cs *gfx.Charset, pal screen.Palette) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, gfx.Cols*8, gfx.Rows*8))
	for cy := 0; cy < gfx.Rows; cy++ {
		for cx := 0; cx < gfx.Cols; cx++ {
			cell, _ := s.Cell(cx, cy)
			g := cs.Glyph(int(cell.Code))
			mc := s.IsMulticolour(cx, cy)
			bg := s.Background(int(cell.Bg))
			for y := 0; y < 8; y++ {
				for x := 0; x < 8; x++ {
					var c uint8
					switch {
					case mc:
						v := g[y] >> (6 - 2*(x/2)) & 3
						c = [4]uint8{s.Background(0), s.Background(1), s.Background(2), cell.Colour & 7}[v]
					case g[y]>>(7-x)&1 == 1:
						c = cell.Colour
					default:
						c = bg
					}
					img.SetNRGBA(cx*8+x, cy*8+y, color.NRGBA(pal[c&15]))
				}
			}
		}
	}
	return img
}

// FLIImage renders an FLI picture at 320x200. The two frames of an
// interlaced picture are shown alternately at 50 Hz and the eye averages
// them, so the image is their mean in RGB.
func FLIImage(m *gfx.FLI, pal screen.Palette) *image.NRGBA {
	return FLIImageView(m, pal, gfx.ViewMachine)
}

// FLIImageView is FLIImage in a view: gfx.ViewEditor shows lines 197-199
// as the FLI editors preview them.
func FLIImageView(m *gfx.FLI, pal screen.Palette, view gfx.FLIView) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	frames := make([][]uint8, m.Frames())
	for i := range frames {
		frames[i] = m.RenderView(i, view)
	}
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			var r, g, b int
			for _, f := range frames {
				c := pal[f[y*320+x]&15]
				r, g, b = r+int(c.R), g+int(c.G), b+int(c.B)
			}
			n := len(frames)
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(r / n), G: uint8(g / n), B: uint8(b / n), A: 255})
		}
	}
	return img
}
