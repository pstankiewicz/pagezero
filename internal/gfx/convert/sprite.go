package convert

import (
	"context"
	"image"
	"math"
)

// Pixels with alpha below 128 are transparent in a sprite (the "00" bits).
// Transparent pixels are free: they take no part in the error. An opaque
// pixel may still end up transparent when its nearest colour is the
// background, which is why the background takes part in the search.

// ConvertHiresSprite converts src to a 24x21 hires sprite: one sprite colour
// plus transparency. The background (the colour the sprite is assumed to be
// shown over) is searched unless fixed.
func ConvertHiresSprite(ctx context.Context, src image.Image, o Options) (*SpriteResult, error) {
	return convertSprite(ctx, src, o, false)
}

// ConvertMulticolourSprite converts src to a 12x21 multicolour sprite with
// double-wide pixels: the sprite colour and two shared colours plus
// transparency.
func ConvertMulticolourSprite(ctx context.Context, src image.Image, o Options) (*SpriteResult, error) {
	return convertSprite(ctx, src, o, true)
}

func convertSprite(ctx context.Context, src image.Image, o Options, multi bool) (*SpriteResult, error) {
	pr, err := o.prepare(ctx, src)
	if err != nil {
		return nil, err
	}
	w := 24
	if multi {
		w = 12
	}
	img, err := Scale(src, w, 21, 24, o.Scale)
	if err != nil {
		return nil, err
	}
	pl := newPlane(img, pr.pi, false, o.Scale.Matte)

	// Opaque pixels only, as the distance columns the search needs.
	var op []int
	for i := 0; i < w*21; i++ {
		if !pl.skipped(i) {
			op = append(op, i)
		}
	}
	dl := make([][16]float32, len(op))
	for j, i := range op {
		copy(dl[j][:], pl.d2[i*16:i*16+16])
	}

	bgs := o.backgrounds()
	type found struct {
		c    [3]uint8 // hires: c[0] is the sprite colour
		cost float32
	}
	results := make([]found, len(bgs))
	if err := parallelFor(ctx, len(bgs), func(bi int) {
		if multi {
			results[bi].c, results[bi].cost = spriteTriple(dl, bgs[bi])
		} else {
			results[bi].c[0], results[bi].cost = spritePair(dl, bgs[bi])
		}
	}); err != nil {
		return nil, err
	}
	out := &SpriteResult{BackgroundErrors: noErrors()}
	best := 0
	for bi, bg := range bgs {
		if pl.n > 0 {
			out.BackgroundErrors[bg] = float64(results[bi].cost) / float64(pl.n)
		} else {
			out.BackgroundErrors[bg] = 0
		}
		if results[bi].cost < results[best].cost {
			best = bi
		}
	}
	bg := uint8(bgs[best])
	c3 := results[best].c

	// Code order: 0 transparent, then the colours as the bit pairs use them.
	var set cellSet
	sp := &out.Sprite
	sp.Background = bg
	sp.Multicolour = multi
	if multi {
		sp.MC1, sp.Colour, sp.MC2 = c3[0], c3[2], c3[1]
		set = cellSet{n: 4, c: [4]uint8{bg, sp.MC1, sp.Colour, sp.MC2}}
	} else {
		sp.Colour = c3[0]
		set = cellSet{n: 2, c: [4]uint8{bg, sp.Colour}}
	}
	codes, err := quantise(ctx, pl, w, 21, []cellSet{set}, o.Dither, pr.str, pr.pi)
	if err != nil {
		return nil, err
	}
	for r := 0; r < 21; r++ {
		for b := 0; b < 3; b++ {
			var v byte
			if multi {
				for k := 0; k < 4; k++ {
					v = v<<2 | codes[r*w+b*4+k]
				}
			} else {
				for k := 0; k < 8; k++ {
					v = v<<1 | codes[r*w+b*8+k]
				}
			}
			sp.Data[r*3+b] = v
		}
	}
	out.Preview, out.Error = renderSprite(sp, pr.pal, pl, 24/w)
	return out, nil
}

func spritePair(dl [][16]float32, bg int) (own uint8, cost float32) {
	cost = float32(math.Inf(1))
	for c := 0; c < 16; c++ {
		if c == bg {
			continue
		}
		var sum float32
		for j := range dl {
			sum += min(dl[j][bg], dl[j][c])
		}
		if sum < cost {
			own, cost = uint8(c), sum
		}
	}
	return
}

// spriteTriple tries all 455 triples of colours other than bg.
func spriteTriple(dl [][16]float32, bg int) (c3 [3]uint8, cost float32) {
	cost = float32(math.Inf(1))
	var others [15]int
	n := 0
	for c := 0; c < 16; c++ {
		if c != bg {
			others[n] = c
			n++
		}
	}
	m1 := make([]float32, len(dl))
	m2 := make([]float32, len(dl))
	for i := 0; i < n; i++ {
		for j := range dl {
			m1[j] = min(dl[j][bg], dl[j][others[i]])
		}
		for k := i + 1; k < n; k++ {
			for j := range dl {
				m2[j] = min(m1[j], dl[j][others[k]])
			}
			for l := k + 1; l < n; l++ {
				var sum float32
				for j := range dl {
					sum += min(m2[j], dl[j][others[l]])
				}
				if sum < cost {
					cost = sum
					c3 = [3]uint8{uint8(others[i]), uint8(others[k]), uint8(others[l])}
				}
			}
		}
	}
	return
}

func renderSprite(sp *Sprite, pal *Palette, pl *plane, xdiv int) (*image.NRGBA, float64) {
	s := newSnapshot()
	s.Palette = pal
	copy(s.RAM[0x3000:], sp.Data[:])
	s.RAM[0x0400+0x3F8] = 0xC0 // sprite 0 data at $3000, clear of the glyphs at $2000
	s.VIC[0x11] = 0x1B
	s.VIC[0x16] = 0x08
	s.VIC[0x18] = 0x18 // screen $0400
	s.VIC[0x21] = sp.Background
	s.VIC[0x15] = 1
	s.VIC[0x00], s.VIC[0x01] = 24, 50 // top left pixel of the display window
	s.VIC[0x27] = sp.Colour
	if sp.Multicolour {
		s.VIC[0x1C] = 1
		s.VIC[0x25], s.VIC[0x26] = sp.MC1, sp.MC2
	}
	return render(s, pal, 24, 21, pl, xdiv)
}
