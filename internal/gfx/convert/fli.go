package convert

import (
	"context"
	"image"
	"math"
)

// FLIKind is the mode of FLI picture ConvertFLI makes.
type FLIKind int

const (
	// FLIHires is AFLI: 320x200 hires with two colours in every 8x1 line.
	FLIHires FLIKind = iota
	// FLIMulti is FLI: 160x200 multicolour with the background, the colour
	// RAM colour of the cell and two screen colours in every 4x1 line.
	FLIMulti
	// FLIInterlaced is IFLI: two FLI frames shown alternately, which the eye
	// blends; the colour RAM colour and the background are shared.
	FLIInterlaced
)

// FLIResult is a converted FLI picture: the colour of every pixel of every
// frame, which fits the mode by construction.
type FLIResult struct {
	Kind FLIKind
	// Frames hold one colour (0-15) per pixel: 320x200 for FLIHires, 160x200
	// for the multicolour kinds; two frames for FLIInterlaced.
	Frames [][]uint8
	// Background is the global background of the multicolour kinds.
	Background uint8
	// Error is the mean CIELAB distance (delta E 1976) between the source
	// and the picture as the eye sees it (frames blended for IFLI).
	Error float64
	// Preview is the 320x200 picture the eye sees.
	Preview *image.NRGBA
}

const (
	fliBugCols   = 3   // cells at the left whose colours the FLI bug spoils
	fliLastLine  = 196 // lines from here on share the screen of this line
	fliCandidate = 6   // colours tried for the two screen slots (all 16 when Exhaustive)
)

// fliGroup is a run of lines of a cell that share one screen byte.
type fliGroup struct{ first, n int }

// fliGroups are the lines of cell row cy grouped by the screen they read:
// one each, except lines 196-199, which share one.
func fliGroups(cy int) []fliGroup {
	var out []fliGroup
	for l := 0; l < 8; l++ {
		y := cy*8 + l
		if y > fliLastLine {
			out[len(out)-1].n++
			continue
		}
		out = append(out, fliGroup{l, 1})
	}
	return out
}

// bestSlots chooses the two screen colours of a group of n pixels whose
// cost with the colours already shown (m) is given: the pair (a single colour
// counts as a pair) with the least total cost, from the k colours that help
// most.
func bestSlots(dl *[16][32]float32, m *[32]float32, n, k int) (a, b uint8, cost float32) {
	var rank [16]struct {
		c   uint8
		sum float32
	}
	for c := 0; c < 16; c++ {
		var s float32
		for p := 0; p < n; p++ {
			s += min(m[p], dl[c][p])
		}
		i := c
		for i > 0 && rank[i-1].sum > s {
			rank[i] = rank[i-1]
			i--
		}
		rank[i].c, rank[i].sum = uint8(c), s
	}
	cost = inf32
	for i := 0; i < k; i++ {
		x := &dl[rank[i].c]
		for j := i; j < k; j++ {
			y := &dl[rank[j].c]
			var sum float32
			for p := 0; p < n; p++ {
				sum += min(m[p], x[p], y[p])
			}
			if sum < cost {
				cost, a, b = sum, rank[i].c, rank[j].c
			}
		}
	}
	return
}

// ConvertFLI converts src to an FLI picture, choosing the colours of every
// line within the mode's limits: for each 8x1 line (AFLI) the best two
// colours; for FLI and IFLI the colour RAM colour of each cell, together with
// the two screen colours of each of its lines, with the least error, trying
// every background unless one is fixed. IFLI chooses the second frame to
// make the blend of both frames match the source. Dithering works inside the
// colours of each line, as in the bitmap converters.
func ConvertFLI(ctx context.Context, src image.Image, kind FLIKind, o Options) (*FLIResult, error) {
	pr, err := o.prepare(ctx, src)
	if err != nil {
		return nil, err
	}
	pw, cw, xdiv := 320, 8, 1
	if kind != FLIHires {
		pw, cw, xdiv = 160, 4, 2
	}
	img, err := Scale(src, pw, 200, 320, o.Scale)
	if err != nil {
		return nil, err
	}
	pl := newPlane(img, pr.pi, true, o.Scale.Matte)
	cpr := pw / cw
	k := fliCandidate
	if o.Exhaustive {
		k = 16
	}

	res := &FLIResult{Kind: kind}
	var codes []uint8
	var sets []cellSet
	if kind == FLIHires {
		sets = make([]cellSet, cpr*200)
		err = parallelFor(ctx, rows, func(cy int) {
			var dl [16][32]float32
			for cx := 0; cx < cpr; cx++ {
				for _, g := range fliGroups(cy) {
					n := fliFill(&dl, pl, pw, cw, cx, cy*8+g.first, g.n)
					a, b, _ := bestSlots(&dl, &fliInf, n, 16)
					for l := 0; l < g.n; l++ {
						sets[(cy*8+g.first+l)*cpr+cx] = cellSet{n: 2, c: [4]uint8{a, b}}
					}
				}
			}
		})
	} else {
		sets, res.Background, err = fliMultiSets(ctx, pl, pw, cpr, o, k)
	}
	if err != nil {
		return nil, err
	}
	codes, err = quantise(ctx, pl, cw, 1, sets, o.Dither, pr.str, pr.pi)
	if err != nil {
		return nil, err
	}
	a := make([]uint8, len(codes))
	for i, c := range codes {
		a[i] = sets[(i/pw)*cpr+(i%pw)/cw].c[c]
	}
	res.Frames = [][]uint8{a}
	if kind == FLIInterlaced {
		b, setsB, err := fliCorrect(ctx, pl, pr.pi, a, sets, pw, cpr, k)
		if err != nil {
			return nil, err
		}
		// Without dithering the frames take turns to be chosen again for the
		// other as it now is, which finds pairs that blend to the tone (the
		// first frame alone is only the nearest colour).
		if o.Dither == DitherNone {
			for i := 0; i < 2; i++ {
				if a, sets, err = fliCorrect(ctx, pl, pr.pi, b, setsB, pw, cpr, k); err != nil {
					return nil, err
				}
				if b, setsB, err = fliCorrect(ctx, pl, pr.pi, a, sets, pw, cpr, k); err != nil {
					return nil, err
				}
			}
			res.Frames[0] = a
		}
		res.Frames = append(res.Frames, b)
	}
	res.Preview, res.Error = fliRender(res, pl, pr.pi, xdiv)
	return res, nil
}

// fliInf is a cost array that never lowers a cost: the base of a cell with no
// colours shown yet.
var fliInf = func() (a [32]float32) {
	for i := range a {
		a[i] = inf32
	}
	return
}()

// fliFill puts the squared distances of the pixels of a group (n lines from
// y, the cell cx) to the 16 colours in dl, and returns the number of pixels.
func fliFill(dl *[16][32]float32, pl *plane, pw, cw, cx, y, n int) int {
	p := 0
	for l := 0; l < n; l++ {
		for k := 0; k < cw; k++ {
			i := (y+l)*pw + cx*cw + k
			for c := 0; c < 16; c++ {
				dl[c][p] = pl.d2[i*16+c]
			}
			p++
		}
	}
	return p
}

// fliMultiSets chooses, for every 4x1 line of the picture, the colours it
// may use: the background, the colour RAM colour of its cell and two screen
// colours. The background is the one with the least total error unless it is
// fixed.
func fliMultiSets(ctx context.Context, pl *plane, pw, cpr int, o Options, k int) ([]cellSet, uint8, error) {
	bgs := o.backgrounds()
	type bgResult struct {
		c3   [cols * rows]uint8
		a, b [cols * rows * 8]uint8 // per cell and group
		sse  [rows]float64
	}
	results := make([]bgResult, len(bgs))
	err := parallelFor(ctx, len(bgs)*rows, func(t int) {
		bi, cy := t/rows, t%rows
		bg := bgs[bi]
		r := &results[bi]
		groups := fliGroups(cy)
		var dl [16][32]float32
		var m [32]float32
		for cx := 0; cx < cpr; cx++ {
			cell := cy*cols + cx
			best := inf32
			for c3 := 0; c3 < 16; c3++ {
				var total float32
				var ca, cb [8]uint8
				for gi, g := range groups {
					n := fliFill(&dl, pl, pw, 4, cx, cy*8+g.first, g.n)
					for p := 0; p < n; p++ {
						m[p] = min(dl[bg][p], dl[c3][p])
					}
					a, b, c := bestSlots(&dl, &m, n, k)
					ca[gi], cb[gi] = a, b
					total += c
					if total >= best {
						break
					}
				}
				if total < best {
					best = total
					r.c3[cell] = uint8(c3)
					copy(r.a[cell*8:], ca[:len(groups)])
					copy(r.b[cell*8:], cb[:len(groups)])
				}
			}
			r.sse[cy] += float64(best)
		}
	})
	if err != nil {
		return nil, 0, err
	}
	bestBg, bestSum := 0, math.Inf(1)
	for bi := range bgs {
		var s float64
		for _, v := range results[bi].sse {
			s += v
		}
		if s < bestSum {
			bestBg, bestSum = bi, s
		}
	}
	r := &results[bestBg]
	bg := uint8(bgs[bestBg])
	sets := make([]cellSet, cpr*200)
	for cy := 0; cy < rows; cy++ {
		for gi, g := range fliGroups(cy) {
			for cx := 0; cx < cpr; cx++ {
				cell := cy*cols + cx
				s := cellSet{n: 4, c: [4]uint8{bg, r.a[cell*8+gi], r.b[cell*8+gi], r.c3[cell]}}
				for l := 0; l < g.n; l++ {
					sets[(cy*8+g.first+l)*cpr+cx] = s
				}
			}
		}
	}
	return sets, bg, nil
}

// fliCorrect chooses a frame of an IFLI picture given the other frame (colours
// a) and its sets, which fix the background and the colour RAM colour: for each
// group the two screen colours, and for each pixel the colour, that bring the
// average of both frames closest to the source.
func fliCorrect(ctx context.Context, pl *plane, pi *palInfo, a []uint8, sets []cellSet, pw, cpr, k int) ([]uint8, []cellSet, error) {
	b := make([]uint8, len(a))
	out := make([]cellSet, len(sets))
	err := parallelFor(ctx, rows, func(cy int) {
		var dl [16][32]float32
		var m [32]float32
		for cx := 0; cx < cpr; cx++ {
			for _, g := range fliGroups(cy) {
				s := sets[(cy*8+g.first)*cpr+cx]
				n := 0
				for l := 0; l < g.n; l++ {
					for x := 0; x < 4; x++ {
						i := (cy*8+g.first+l)*pw + cx*4 + x
						ar := pi.rgb[a[i]]
						for c := 0; c < 16; c++ {
							cr := pi.rgb[c]
							dl[c][n] = dist2(pl.lab[i], labFromRGBf((ar[0]+cr[0])/2, (ar[1]+cr[1])/2, (ar[2]+cr[2])/2))
						}
						n++
					}
				}
				for p := 0; p < n; p++ {
					m[p] = min(dl[s.c[0]][p], dl[s.c[3]][p])
				}
				x, y, _ := bestSlots(&dl, &m, n, k)
				allowed := [4]uint8{s.c[0], x, y, s.c[3]}
				for l := 0; l < g.n; l++ {
					out[(cy*8+g.first+l)*cpr+cx] = cellSet{n: 4, c: allowed}
				}
				p := 0
				for l := 0; l < g.n; l++ {
					for xx := 0; xx < 4; xx++ {
						i := (cy*8+g.first+l)*pw + cx*4 + xx
						bc := allowed[0]
						for _, c := range allowed[1:] {
							if dl[c][p] < dl[bc][p] {
								bc = c
							}
						}
						b[i] = bc
						p++
					}
				}
			}
		}
	})
	return b, out, err
}

// fliRender draws the picture the eye sees (frames averaged) at 320x200 and
// measures its mean CIELAB distance to the source plane.
func fliRender(res *FLIResult, pl *plane, pi *palInfo, xdiv int) (*image.NRGBA, float64) {
	out := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	var sum float64
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			i := y*pl.w + x/xdiv
			r, g, b := pi.rgb[res.Frames[0][i]][0], pi.rgb[res.Frames[0][i]][1], pi.rgb[res.Frames[0][i]][2]
			if len(res.Frames) == 2 {
				c := pi.rgb[res.Frames[1][i]]
				r, g, b = (r+c[0])/2, (g+c[1])/2, (b+c[2])/2
			}
			o := out.PixOffset(x, y)
			out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = clamp8(r), clamp8(g), clamp8(b), 0xFF
			sum += math.Sqrt(float64(dist2(pl.lab[i], labFromRGBf(r, g, b))))
		}
	}
	return out, sum / (320 * 200)
}
