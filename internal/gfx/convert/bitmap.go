package convert

import (
	"context"
	"image"

	"pagezero/internal/c64/screen"
)

const (
	cols = 40
	rows = 25
)

// ConvertHiresBitmap converts src to a 320x200 hires bitmap: two colours per
// 8x8 cell, the best pair chosen for each cell. Hires has no global
// background, so Options.Background is ignored.
func ConvertHiresBitmap(ctx context.Context, src image.Image, o Options) (*BitmapResult, error) {
	pr, err := o.prepare(ctx, src)
	if err != nil {
		return nil, err
	}
	img, err := Scale(src, 320, 200, 320, o.Scale)
	if err != nil {
		return nil, err
	}
	pl := newPlane(img, pr.pi, true, o.Scale.Matte)

	sets := make([]cellSet, cols*rows)
	err = parallelFor(ctx, rows, func(cy int) {
		var dl [16][64]float32
		for cx := 0; cx < cols; cx++ {
			for r := 0; r < 8; r++ {
				for k := 0; k < 8; k++ {
					p := (cy*8+r)*320 + cx*8 + k
					for c := 0; c < 16; c++ {
						dl[c][r*8+k] = pl.d2[p*16+c]
					}
				}
			}
			a, b, _ := bestPair(&dl)
			sets[cy*cols+cx] = cellSet{n: 2, c: [4]uint8{a, b}}
		}
	})
	if err != nil {
		return nil, err
	}
	codes, err := quantise(ctx, pl, 8, 8, sets, o.Dither, pr.str, pr.pi)
	if err != nil {
		return nil, err
	}
	res := &BitmapResult{BackgroundErrors: noErrors()}
	bm := &res.Bitmap
	for cy := 0; cy < rows; cy++ {
		for cx := 0; cx < cols; cx++ {
			s := sets[cy*cols+cx]
			cell := cy*cols + cx
			bm.Screen[cell] = s.c[1]<<4 | s.c[0]
			for r := 0; r < 8; r++ {
				var v byte
				for k := 0; k < 8; k++ {
					v = v<<1 | codes[(cy*8+r)*320+cx*8+k]
				}
				bm.Bitmap[cell*8+r] = v
			}
		}
	}
	res.Preview, res.Error = renderBitmap(bm, pr.pal, pl, 1)
	return res, nil
}

// bestPair finds the two colours (a for bit 0, b for bit 1) of a 64 pixel
// cell with the least squared error. A cell that one colour describes as
// well as two gets that colour twice.
func bestPair(dl *[16][64]float32) (a, b uint8, cost float32) {
	cost = inf32
	for x := 0; x < 16; x++ {
		for y := x; y < 16; y++ {
			var sum float32
			if x == y {
				for p := 0; p < 64; p++ {
					sum += dl[x][p]
				}
			} else {
				for p := 0; p < 64; p++ {
					d := dl[x][p]
					if e := dl[y][p]; e < d {
						d = e
					}
					sum += d
				}
			}
			if sum < cost {
				a, b, cost = uint8(x), uint8(y), sum
				if cost == 0 {
					return
				}
			}
		}
	}
	return
}

// ConvertMulticolourBitmap converts src to a 160x200 multicolour bitmap with
// double-wide pixels: a global background plus three colours per 4x8 cell.
// Unless the background is fixed, all 16 are tried and the one with the
// least total error is used.
func ConvertMulticolourBitmap(ctx context.Context, src image.Image, o Options) (*BitmapResult, error) {
	pr, err := o.prepare(ctx, src)
	if err != nil {
		return nil, err
	}
	img, err := Scale(src, 160, 200, 320, o.Scale)
	if err != nil {
		return nil, err
	}
	pl := newPlane(img, pr.pi, true, o.Scale.Matte)

	bgs := o.backgrounds()
	type bgResult struct {
		cols [cols * rows][3]uint8
		sse  [rows]float64
	}
	results := make([]bgResult, len(bgs))
	err = parallelFor(ctx, len(bgs)*rows, func(t int) {
		bi, cy := t/rows, t%rows
		bg := bgs[bi]
		res := &results[bi]
		var dl [16][32]float32
		for cx := 0; cx < cols; cx++ {
			for r := 0; r < 8; r++ {
				for k := 0; k < 4; k++ {
					p := (cy*8+r)*160 + cx*4 + k
					for c := 0; c < 16; c++ {
						dl[c][r*4+k] = pl.d2[p*16+c]
					}
				}
			}
			c3, cost := bestTriple(&dl, bg, o.Exhaustive)
			res.cols[cy*cols+cx] = c3
			res.sse[cy] += float64(cost)
		}
	})
	if err != nil {
		return nil, err
	}
	out := &BitmapResult{BackgroundErrors: noErrors()}
	best := -1
	for bi, bg := range bgs {
		var total float64
		for _, v := range results[bi].sse {
			total += v
		}
		out.BackgroundErrors[bg] = total / float64(pl.n)
		if best < 0 || out.BackgroundErrors[bg] < out.BackgroundErrors[bgs[best]] {
			best = bi
		}
	}
	bg := uint8(bgs[best])
	sets := make([]cellSet, cols*rows)
	for i, c3 := range results[best].cols {
		sets[i] = cellSet{n: 4, c: [4]uint8{bg, c3[0], c3[1], c3[2]}}
	}
	codes, err := quantise(ctx, pl, 4, 8, sets, o.Dither, pr.str, pr.pi)
	if err != nil {
		return nil, err
	}
	bm := &out.Bitmap
	bm.Multicolour = true
	bm.Background = bg
	for cy := 0; cy < rows; cy++ {
		for cx := 0; cx < cols; cx++ {
			cell := cy*cols + cx
			s := sets[cell]
			bm.Screen[cell] = s.c[1]<<4 | s.c[2]
			bm.Colour[cell] = s.c[3]
			for r := 0; r < 8; r++ {
				var v byte
				for k := 0; k < 4; k++ {
					v = v<<2 | codes[(cy*8+r)*160+cx*4+k]
				}
				bm.Bitmap[cell*8+r] = v
			}
		}
	}
	out.Preview, out.Error = renderBitmap(bm, pr.pal, pl, 2)
	return out, nil
}

// bestTriple chooses three colours (other than bg) for a 32 pixel multicolour
// cell, in ascending order. It ranks the colours by how much each alone
// lowers the error and tries every triple of the best 8 (of all 15 when
// exhaustive).
func bestTriple(dl *[16][32]float32, bg int, exhaustive bool) (c3 [3]uint8, cost float32) {
	base := &dl[bg]
	cs, n := rankCandidates(dl, bg, 32)
	k := 8
	if exhaustive {
		k = n
	}
	var m1 [15][32]float32 // min(base, colour i)
	for i := 0; i < k; i++ {
		for p := 0; p < 32; p++ {
			m1[i][p] = min(base[p], dl[cs[i].c][p])
		}
	}
	cost = inf32
	var m2 [32]float32
	for i := 0; i < k; i++ {
		for j := i + 1; j < k; j++ {
			dj := &dl[cs[j].c]
			for p := 0; p < 32; p++ {
				m2[p] = min(m1[i][p], dj[p])
			}
			for l := j + 1; l < k; l++ {
				dk := &dl[cs[l].c]
				var sum float32
				for p := 0; p < 32; p++ {
					sum += min(m2[p], dk[p])
				}
				if sum < cost {
					cost = sum
					c3 = [3]uint8{uint8(cs[i].c), uint8(cs[j].c), uint8(cs[l].c)}
				}
			}
		}
	}
	if c3[0] > c3[1] {
		c3[0], c3[1] = c3[1], c3[0]
	}
	if c3[1] > c3[2] {
		c3[1], c3[2] = c3[2], c3[1]
	}
	if c3[0] > c3[1] {
		c3[0], c3[1] = c3[1], c3[0]
	}
	return c3, cost
}

// renderBitmap draws a bitmap with the screen package, which also serves as
// an independent check of the byte layout.
func renderBitmap(bm *Bitmap, pal *Palette, pl *plane, xdiv int) (*image.NRGBA, float64) {
	s := newSnapshot()
	s.Palette = pal
	copy(s.RAM[0x2000:], bm.Bitmap[:])
	copy(s.RAM[0x0400:], bm.Screen[:])
	copy(s.ColorRAM, bm.Colour[:])
	s.VIC[0x11] = 0x3B // display on, bitmap, 25 rows, no scroll
	s.VIC[0x16] = 0x08 // 40 columns
	if bm.Multicolour {
		s.VIC[0x16] |= 0x10
	}
	s.VIC[0x18] = 0x18 // screen $0400, bitmap $2000
	s.VIC[0x21] = bm.Background
	return render(s, pal, screen.DisplayWidth, screen.DisplayHeight, pl, xdiv)
}

type candidate struct {
	c int
	// near is the error saved by the pixels that have this colour as their
	// nearest non-background colour; alone is the error the colour saves
	// by itself, whatever else is used.
	near, alone float32
}

// rankCandidates lists the colours other than bg, the most useful for the
// cell first. A colour that is the exact answer for even a single pixel
// ranks above a colour that merely resembles many, which keeps rare colours
// of a cell from being pruned.
func rankCandidates[A [32]float32 | [64]float32](dl *[16]A, bg, np int) (cs [15]candidate, n int) {
	for c := 0; c < 16; c++ {
		if c == bg {
			continue
		}
		var alone float32
		for p := 0; p < np; p++ {
			if d := dl[bg][p] - dl[c][p]; d > 0 {
				alone += d
			}
		}
		cs[n] = candidate{c: c, alone: alone}
		n++
	}
	for p := 0; p < np; p++ {
		best, bd := -1, float32(0)
		for i := 0; i < n; i++ {
			if d := dl[cs[i].c][p]; best < 0 || d < bd {
				best, bd = i, d
			}
		}
		if g := dl[bg][p] - bd; g > 0 {
			cs[best].near += g
		}
	}
	// Insertion sort: stable, and no allocation in the hot loop.
	for i := 1; i < n; i++ {
		for j := i; j > 0 && (cs[j].near > cs[j-1].near || cs[j].near == cs[j-1].near && cs[j].alone > cs[j-1].alone); j-- {
			cs[j], cs[j-1] = cs[j-1], cs[j]
		}
	}
	return
}
