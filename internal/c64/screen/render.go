package screen

import (
	"image"
	"sync"
)

// Renderer holds the scratch buffers of a render, so a debugger that redraws
// at every stop allocates nothing after the first frame. It is not safe for
// concurrent use.
type Renderer struct {
	pic     [Width * Height]byte               // palette indices
	content [DisplayWidth * DisplayHeight]byte // the unscrolled display window
	fg      [DisplayWidth * DisplayHeight]byte // 1 where the unscrolled content is foreground
	fgs     [DisplayWidth * DisplayHeight]byte // fg after fine scroll
	taken   [Width * Height]byte               // pixels a sprite has claimed
}

var pool = sync.Pool{New: func() any { return new(Renderer) }}

// Render draws the Width x Height picture of s in a new image.
func Render(s *Snapshot) *image.NRGBA {
	r := pool.Get().(*Renderer)
	defer pool.Put(r)
	return r.Render(nil, s)
}

// Render draws s into dst and returns it. A nil dst, or one that is not
// exactly Width x Height at the origin, is replaced by a new image.
func (r *Renderer) Render(dst *image.NRGBA, s *Snapshot) *image.NRGBA {
	if dst == nil || dst.Rect != image.Rect(0, 0, Width, Height) || len(dst.Pix) < Width*Height*4 {
		dst = image.NewNRGBA(image.Rect(0, 0, Width, Height))
	}
	pic, _ := r.Indexed(s)
	pal := s.Palette
	if pal == nil {
		pal = &Pepto
	}
	var lut [16][4]byte
	for i, c := range pal {
		lut[i] = [4]byte{c.R, c.G, c.B, c.A}
	}
	pix := dst.Pix[:Width*Height*4]
	for i, v := range pic {
		o := i * 4
		c := &lut[v&15]
		pix[o], pix[o+1], pix[o+2], pix[o+3] = c[0], c[1], c[2], c[3]
	}
	return dst
}

// Indexed draws s as palette indices (0-15, Width x Height) and also returns
// the foreground mask of the display window (DisplayWidth x DisplayHeight, 1
// where a set pixel, or a multicolour pair 10 or 11, is drawn). Both slices
// belong to the Renderer and are valid until its next render.
func (r *Renderer) Indexed(s *Snapshot) (pic, fg []byte) {
	border := s.reg(0xD020) & 15
	for i := range r.pic {
		r.pic[i] = border
	}
	r.fgs = [len(r.fgs)]byte{}
	r.taken = [len(r.taken)]byte{}
	d011, d016 := s.reg(0xD011), s.reg(0xD016)
	if d011&0x10 != 0 {
		r.display(s, d011, d016)
	}
	r.sprites(s)
	return r.pic[:], r.fgs[:]
}

// display draws the display window: the content with the fine scroll applied,
// clipped by the 24-row and 38-column borders.
func (r *Renderer) display(s *Snapshot, d011, d016 byte) {
	mode := ModeOf(d011, d016)
	bg0 := s.reg(0xD021) & 15
	top, bottom := 0, DisplayHeight
	if d011&8 == 0 {
		top, bottom = 4, 196
	}
	left, right := 0, DisplayWidth
	if d016&8 == 0 {
		left, right = 7, 311
	}
	if mode == Invalid {
		// The whole window is black; the rows and columns the borders
		// do not cover show black, never the background colour.
		for y := top; y < bottom; y++ {
			at := (DisplayTop+y)*Width + DisplayLeft
			for x := left; x < right; x++ {
				r.pic[at+x] = 0
			}
		}
		return
	}
	r.draw(s, mode)
	xs, ys := int(d016&7), int(d011&7)-3
	for y := 0; y < DisplayHeight; y++ {
		sy := y - ys
		if sy >= 0 && sy < DisplayHeight {
			copy(r.fgs[y*DisplayWidth+xs:y*DisplayWidth+DisplayWidth], r.fg[sy*DisplayWidth:sy*DisplayWidth+DisplayWidth-xs])
		}
		if y < top || y >= bottom {
			continue
		}
		at := (DisplayTop+y)*Width + DisplayLeft
		line := r.pic[at : at+DisplayWidth]
		for x := left; x < right; x++ {
			line[x] = bg0
		}
		if sy < 0 || sy >= DisplayHeight {
			continue
		}
		src := r.content[sy*DisplayWidth : sy*DisplayWidth+DisplayWidth-xs]
		from := left
		if from < xs {
			from = xs
		}
		for x := from; x < right; x++ {
			line[x] = src[x-xs]
		}
	}
}

// draw renders the 40x25 cells of the current mode into r.content and r.fg.
func (r *Renderer) draw(s *Snapshot, mode Mode) {
	d018 := s.reg(0xD018)
	bank := s.Bank()
	screenOff := int(d018>>4) * 0x400
	glyphOff := int(d018&0x0E) * 0x400
	if mode == HiresBitmap || mode == MulticolourBitmap {
		glyphOff = int(d018&0x08) * 0x400
	}
	var bg [4]byte
	for i := range bg {
		bg[i] = s.reg(0xD021+i) & 15
	}
	multiBits := mode == MulticolourBitmap
	for cell := 0; cell < Columns*25; cell++ {
		cx, cy := cell%Columns, cell/Columns
		code := s.vicByte(bank, screenOff+cell)
		var col byte
		if cell < len(s.ColorRAM) {
			col = s.ColorRAM[cell] & 15
		}
		var c [4]byte
		multi := multiBits
		glyph := 0 // offset of the 8 data bytes
		switch mode {
		case StandardText:
			c[0], c[1] = bg[0], col
			glyph = glyphOff + int(code)*8
		case ExtendedText:
			c[0], c[1] = bg[code>>6], col
			glyph = glyphOff + int(code&63)*8
		case MulticolourText:
			glyph = glyphOff + int(code)*8
			if col&8 != 0 {
				multi = true
				c = [4]byte{bg[0], bg[1], bg[2], col & 7}
			} else {
				c[0], c[1] = bg[0], col&7
			}
		case HiresBitmap:
			c[0], c[1] = code&15, code>>4
			glyph = glyphOff + cell*8
		case MulticolourBitmap:
			c = [4]byte{bg[0], code >> 4, code & 15, col}
			glyph = glyphOff + cell*8
		}
		for row := 0; row < 8; row++ {
			data := s.vicByte(bank, glyph+row)
			at := (cy*8+row)*DisplayWidth + cx*8
			out := r.content[at : at+8 : at+8]
			fg := r.fg[at : at+8 : at+8]
			if multi {
				for p := 0; p < 4; p++ {
					v := data >> (6 - 2*uint(p)) & 3
					out[2*p], out[2*p+1] = c[v], c[v]
					fg[2*p], fg[2*p+1] = v>>1, v>>1
				}
			} else {
				for i := 0; i < 8; i++ {
					b := data >> (7 - uint(i)) & 1
					out[i], fg[i] = c[b], b
				}
			}
		}
	}
}

// sprites draws the enabled sprites over the picture, border included (the
// border does not cover sprites), sprite 0 in front. A sprite pixel claims
// its place even when it is hidden behind the foreground, so a higher sprite
// never shows through it.
func (r *Renderer) sprites(s *Snapshot) {
	mc0, mc1 := s.reg(0xD025)&15, s.reg(0xD026)&15
	bank := s.Bank()
	for _, sp := range Sprites(s) {
		if !sp.Enabled {
			continue
		}
		wx, wy := 1, 1
		if sp.ExpandX {
			wx = 2
		}
		if sp.ExpandY {
			wy = 2
		}
		colors := [4]byte{0, sp.Color, sp.Color, sp.Color}
		if sp.Multicolor {
			colors = [4]byte{0, mc0, sp.Color, mc1}
		}
		x0 := DisplayLeft + sp.X - 24
		y0 := DisplayTop + sp.Y - 50
		base := sp.Address & 0x3FFF
		var px [24]byte
		for row := 0; row < 21; row++ {
			for b := 0; b < 3; b++ {
				data := s.vicByte(bank, base+row*3+b)
				if sp.Multicolor {
					for p := 0; p < 4; p++ {
						v := data >> (6 - 2*uint(p)) & 3
						px[b*8+2*p], px[b*8+2*p+1] = v, v
					}
				} else {
					for i := 0; i < 8; i++ {
						px[b*8+i] = data >> (7 - uint(i)) & 1
					}
				}
			}
			for dy := 0; dy < wy; dy++ {
				y := y0 + row*wy + dy
				if y < 0 || y >= Height {
					continue
				}
				for i, v := range px {
					if v == 0 {
						continue
					}
					for dx := 0; dx < wx; dx++ {
						x := x0 + i*wx + dx
						if x < 0 || x >= Width {
							continue
						}
						at := y*Width + x
						if r.taken[at] != 0 {
							continue
						}
						r.taken[at] = 1
						if sp.Behind {
							fx, fy := x-DisplayLeft, y-DisplayTop
							if fx >= 0 && fx < DisplayWidth && fy >= 0 && fy < DisplayHeight && r.fgs[fy*DisplayWidth+fx] != 0 {
								continue
							}
						}
						r.pic[at] = colors[v]
					}
				}
			}
		}
	}
}
