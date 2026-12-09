package convert

import (
	"context"
	"image"
	"math"

	"pagezero/internal/gfx"
)

// NUFLIResult is a converted NUFLI picture.
type NUFLIResult struct {
	// Model is the picture in the NUFLI Editor's layout; its Render is what
	// the C64 shows.
	Model *gfx.NUFLI
	// Unplaced counts the pixels the layers could not give the colour the
	// quantizer chose (only over the FLI bug cells, where the sprites share
	// their bits across more pixels than the quantizer models).
	Unplaced int
	// Error is the mean CIELAB distance (delta E 1976) between the source
	// and what the C64 shows.
	Error float64
	// Preview is the picture the C64 shows (320x200).
	Preview *image.NRGBA
}

// The layers of NUFLI, as the quantizer sees them (see gfx.NUFLI):
//
//   - the bitmap: a bit shows the ink of the pixel's screen byte;
//   - the screen byte of a column and of lines 2j, 2j+1: ink and paper;
//   - the underlay sprites 1-6, X- and Y-expanded, over columns 3-38: where
//     the bitmap bit is clear, a sprite bit (2x2 pixels, the line pairs
//     1-2, 3-4 and so on) shows the sprite's colour instead of the paper.
//     The sprite colours change at every line pair from a table;
//   - over the FLI bug cells (columns 0-2) the lines where y&6 is not 0 read
//     $FF as their screen byte, so they show white or the colours of the two
//     sprites over the cells; the quantizer gives these colours to the
//     whole picture.
const (
	nufBugCols = 3
	nufSprites = 6
)

func nufSlot(y int) int { return (y + 1) >> 1 }

// nufBug reports whether the line pair j has no screen byte in column col.
func nufBug(col, j int) bool { return col < nufBugCols && j%4 != 0 }

type nufPlan struct {
	pl  *plane
	scr [100][40]uint8
	spr [gfx.NUFLISlots][nufSprites]uint8
	bug [3]uint8 // colours X, Y, Z of the sprites over the bug cells
}

// sc is the colour the sprite layer shows at (x, y) where the bitmap and
// the paper do not, or -1 if there is no sprite.
func (p *nufPlan) sc(x, y int) int {
	col := x >> 3
	switch {
	case col >= 39:
		return -1
	case col < nufBugCols:
		return int(p.bug[0])
	}
	return int(p.spr[nufSlot(y)][(3+col)/6-1])
}

// ConvertNUFLI converts src to a NUFLI picture. The colours of the layers
// are chosen to give the lowest error: for each 8x2 cell the ink and paper,
// for each of the six underlay sprites and each pair of lines its colour
// (the two steps repeat once, each knowing the other's colours), then each
// sprite bit and each bitmap bit by the pixels' nearest colour, or, when
// dithering, by the dither among the colours each pixel can show. The picture
// is built in the NUFLI Editor's layout and measured as it renders.
func ConvertNUFLI(ctx context.Context, src image.Image, o Options) (*NUFLIResult, error) {
	pr, err := o.prepare(ctx, src)
	if err != nil {
		return nil, err
	}
	img, err := Scale(src, 320, 200, 320, o.Scale)
	if err != nil {
		return nil, err
	}
	pl := newPlane(img, pr.pi, true, o.Scale.Matte)
	k := fliCandidate
	if o.Exhaustive {
		k = 16
	}
	p := &nufPlan{pl: pl}
	p.chooseBug()
	for round := 0; round < 2; round++ {
		if err := p.chooseScreens(ctx, round > 0, k); err != nil {
			return nil, err
		}
		if err := p.chooseSprites(ctx); err != nil {
			return nil, err
		}
	}
	sets, err := p.pixelSets(ctx)
	if err != nil {
		return nil, err
	}
	codes, err := quantise(ctx, pl, 1, 1, sets, o.Dither, pr.str, pr.pi)
	if err != nil {
		return nil, err
	}
	plan := &gfx.NUFLIPlan{Screen: p.scr, Sprite: p.spr, Want: make([]uint8, len(codes))}
	plan.Bug = [4]uint8{p.bug[0], p.bug[1], p.bug[2], p.bug[0]}
	for i, c := range codes {
		plan.Want[i] = sets[i].c[c]
	}
	model, bad, err := gfx.NewNUFLIFromPlan(plan)
	if err != nil {
		return nil, err
	}
	res := &NUFLIResult{Model: model, Unplaced: bad}
	res.Preview, res.Error = nufRender(model.Render(), pl, pr.pi)
	return res, nil
}

// chooseBug picks the three colours the sprites over the bug cells show,
// greedily by the error over the pixels that have no screen byte.
func (p *nufPlan) chooseBug() {
	var px []int
	for y := 0; y < 200; y++ {
		if y&6 == 0 {
			continue
		}
		for x := 0; x < nufBugCols*8; x++ {
			px = append(px, y*320+x)
		}
	}
	best := make([]float32, len(px))
	for i, q := range px {
		best[i] = p.pl.d2[q*16+15] // white from the bitmap
	}
	for n := 0; n < 3; n++ {
		bc, bs := 0, float32(math.Inf(1))
		for c := 0; c < 16; c++ {
			var s float32
			for i, q := range px {
				s += min(best[i], p.pl.d2[q*16+c])
			}
			if s < bs {
				bc, bs = c, s
			}
		}
		p.bug[n] = uint8(bc)
		for i, q := range px {
			best[i] = min(best[i], p.pl.d2[q*16+bc])
		}
	}
}

// chooseScreens picks the ink and paper of every cell of every line pair:
// the two colours that serve its pixels best, together with the sprite colour
// where that is known.
func (p *nufPlan) chooseScreens(ctx context.Context, withSprites bool, k int) error {
	return parallelFor(ctx, rows, func(cy int) {
		var dl [16][32]float32
		for cx := 0; cx < cols; cx++ {
			for j := cy * 4; j < cy*4+4; j++ {
				if nufBug(cx, j) {
					p.scr[j][cx] = 0xFF
					continue
				}
				y0 := j * 2
				n := fliFill(&dl, p.pl, 320, 8, cx, y0, 2)
				m := fliInf
				if withSprites {
					for i := 0; i < n; i++ {
						if c := p.sc(cx*8+i%8, y0+i/8); c >= 0 {
							m[i] = dl[c][i]
						}
					}
				}
				a, b, _ := bestSlots(&dl, &m, n, k)
				p.scr[j][cx] = a<<4 | b
			}
		}
	})
}

// chooseSprites picks the colour of each underlay sprite in each slot: the
// one that lowers the error of the pixels most, given that each pixel can
// also show its ink or paper.
func (p *nufPlan) chooseSprites(ctx context.Context) error {
	return parallelFor(ctx, gfx.NUFLISlots, func(slot int) {
		y0, y1 := max(2*slot-1, 0), min(2*slot, 199)
		for s := 0; s < nufSprites; s++ {
			var cost [16]float32
			for y := y0; y <= y1; y++ {
				for x := (3 + 6*s) * 8; x < (9+6*s)*8; x++ {
					i := y*320 + x
					sb := p.scr[y>>1][x>>3]
					m := min(p.pl.d2[i*16+int(sb>>4)], p.pl.d2[i*16+int(sb&15)])
					for c := 0; c < 16; c++ {
						cost[c] += min(m, p.pl.d2[i*16+c])
					}
				}
			}
			bc := 0
			for c := 1; c < 16; c++ {
				if cost[c] < cost[bc] {
					bc = c
				}
			}
			p.spr[slot][s] = uint8(bc)
		}
	})
}

// pixelSets gives every pixel the two or four colours it can show. A sprite
// bit is shared by the pixels of a 2x2 block: it is chosen for the block by
// the least total error, and the other colour of each pixel follows.
func (p *nufPlan) pixelSets(ctx context.Context) ([]cellSet, error) {
	sets := make([]cellSet, 320*200)
	err := parallelFor(ctx, gfx.NUFLISlots, func(slot int) {
		y0, y1 := max(2*slot-1, 0), min(2*slot, 199)
		for x := 0; x < 320; x += 2 {
			col := x >> 3
			if col < nufBugCols {
				for dx := 0; dx < 2; dx++ {
					for y := y0; y <= y1; y++ {
						s := cellSet{n: 4, c: [4]uint8{15, p.bug[0], p.bug[1], p.bug[2]}}
						if sb := p.scr[y>>1][col]; y&6 == 0 {
							s.c = [4]uint8{sb >> 4, sb & 15, p.bug[0], p.bug[1]}
						}
						sets[y*320+x+dx] = s
					}
				}
				continue
			}
			sc := p.sc(x, y0)
			bit := false
			if sc >= 0 {
				var cost [2]float32
				for y := y0; y <= y1; y++ {
					for dx := 0; dx < 2; dx++ {
						i := y*320 + x + dx
						sb := p.scr[y>>1][col]
						ink := p.pl.d2[i*16+int(sb>>4)]
						cost[0] += min(ink, p.pl.d2[i*16+int(sb&15)])
						cost[1] += min(ink, p.pl.d2[i*16+sc])
					}
				}
				bit = cost[1] < cost[0]
			}
			for y := y0; y <= y1; y++ {
				sb := p.scr[y>>1][col]
				other := sb & 15
				if bit {
					other = uint8(sc)
				}
				for dx := 0; dx < 2; dx++ {
					sets[y*320+x+dx] = cellSet{n: 2, c: [4]uint8{sb >> 4, other}}
				}
			}
		}
	})
	return sets, err
}

// nufRender draws the colours and measures their mean CIELAB distance to the
// source plane.
func nufRender(colours []uint8, pl *plane, pi *palInfo) (*image.NRGBA, float64) {
	out := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	var sum float64
	for i, c := range colours {
		r := pi.rgb[c&15]
		o := i * 4
		out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = clamp8(r[0]), clamp8(r[1]), clamp8(r[2]), 0xFF
		sum += math.Sqrt(float64(dist2(pl.lab[i], pi.lab[c&15])))
	}
	return out, sum / float64(len(colours))
}
