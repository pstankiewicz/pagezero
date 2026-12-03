package convert

import (
	"context"
	"image"
	"image/color"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
)

// Dither is the dithering method.
type Dither int

const (
	// DitherNone picks the nearest allowed colour of the cell.
	DitherNone Dither = iota
	// DitherFloydSteinberg diffuses the error, serpentine scan.
	DitherFloydSteinberg
	// DitherBayer2, DitherBayer4 and DitherBayer8 are ordered dithers with
	// a 2x2, 4x4 or 8x8 Bayer matrix, aligned to the picture.
	DitherBayer2
	DitherBayer4
	DitherBayer8
)

// ParseDither maps "none", "floyd-steinberg", "bayer2", "bayer4" and
// "bayer8" to a Dither.
func ParseDither(name string) (Dither, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "none", "":
		return DitherNone, true
	case "floyd-steinberg", "fs":
		return DitherFloydSteinberg, true
	case "bayer2":
		return DitherBayer2, true
	case "bayer4":
		return DitherBayer4, true
	case "bayer8":
		return DitherBayer8, true
	}
	return 0, false
}

func (d Dither) String() string {
	switch d {
	case DitherNone:
		return "none"
	case DitherFloydSteinberg:
		return "floyd-steinberg"
	case DitherBayer2:
		return "bayer2"
	case DitherBayer4:
		return "bayer4"
	case DitherBayer8:
		return "bayer8"
	}
	return "invalid"
}

// bayerAmplitude is the full swing (in sRGB levels, at strength 1) the
// ordered dither adds to a pixel before it is matched.
const bayerAmplitude = 96

var bayer [3][]float32 // thresholds in (0,1) for 2x2, 4x4 and 8x8

func init() {
	m := []int{0, 2, 3, 1}
	n := 2
	for i := 0; i < 3; i++ {
		t := make([]float32, n*n)
		for k, v := range m {
			t[k] = (float32(v) + 0.5) / float32(n*n)
		}
		bayer[i] = t
		if i == 2 {
			break
		}
		// M(2n) = [[4M, 4M+2], [4M+3, 4M+1]]
		nn := n * 2
		next := make([]int, nn*nn)
		for y := 0; y < n; y++ {
			for x := 0; x < n; x++ {
				v := 4 * m[y*n+x]
				next[y*nn+x] = v
				next[y*nn+x+n] = v + 2
				next[(y+n)*nn+x] = v + 3
				next[(y+n)*nn+x+n] = v + 1
			}
		}
		m, n = next, nn
	}
}

// plane is a prepared source picture: the pixels, their Lab values and the
// squared distance of each pixel to each of the 16 palette colours.
type plane struct {
	w, h int
	rgb  []float32 // 3 per pixel
	lab  []lab
	d2   []float32 // 16 per pixel
	skip []bool    // transparent pixels (sprites); nil when there are none
	n    int       // number of pixels that count
}

// newPlane prepares img. With flatten the alpha is blended onto the matte
// (black when the matte is transparent); without it, pixels with alpha below
// 128 are marked as transparent and left out of the error.
func newPlane(img *image.NRGBA, pi *palInfo, flatten bool, matte color.NRGBA) *plane {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	p := &plane{w: w, h: h, rgb: make([]float32, w*h*3), lab: make([]lab, w*h), d2: make([]float32, w*h*16)}
	mr, mg, mb := float32(0), float32(0), float32(0)
	if matte.A != 0 {
		mr, mg, mb = float32(matte.R), float32(matte.G), float32(matte.B)
	}
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+w*4]
		for x := 0; x < w; x++ {
			i := y*w + x
			r, g, b, a := float32(row[x*4]), float32(row[x*4+1]), float32(row[x*4+2]), row[x*4+3]
			if flatten {
				if a != 255 {
					t := float32(a) / 255
					r, g, b = r*t+mr*(1-t), g*t+mg*(1-t), b*t+mb*(1-t)
				}
			} else if a < 128 {
				if p.skip == nil {
					p.skip = make([]bool, w*h)
				}
				p.skip[i] = true
			}
			p.rgb[i*3], p.rgb[i*3+1], p.rgb[i*3+2] = r, g, b
			l := labFromRGBf(r, g, b)
			p.lab[i] = l
			d := p.d2[i*16 : i*16+16 : i*16+16]
			for c := range d {
				d[c] = dist2(l, pi.lab[c])
			}
		}
	}
	p.n = w * h
	for _, s := range p.skip {
		if s {
			p.n--
		}
	}
	return p
}

func (p *plane) skipped(i int) bool { return p.skip != nil && p.skip[i] }

// cellSet is the colours a cell may use; the index in c is the bit code of
// the colour in the cell's data.
type cellSet struct {
	n uint8
	c [4]uint8
}

// quantise maps every pixel to the code of one of the colours of its cell
// (cells are cw x ch pixels, sets in raster order), applying the dither.
// Error diffusion only ever picks from the colours of the pixel's own cell,
// so the C64 constraint holds by construction. Transparent pixels get code 0
// and take no part in the diffusion.
func quantise(ctx context.Context, p *plane, cw, ch int, sets []cellSet, dm Dither, strength float32, pi *palInfo) ([]uint8, error) {
	codes := make([]uint8, p.w*p.h)
	cpr := p.w / cw
	setAt := func(x, y int) *cellSet { return &sets[(y/ch)*cpr+x/cw] }

	switch dm {
	case DitherNone:
		for y := 0; y < p.h; y++ {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			for x := 0; x < p.w; x++ {
				i := y*p.w + x
				if p.skipped(i) {
					continue
				}
				s := setAt(x, y)
				best, bd := 0, p.d2[i*16+int(s.c[0])]
				for k := 1; k < int(s.n); k++ {
					if d := p.d2[i*16+int(s.c[k])]; d < bd {
						best, bd = k, d
					}
				}
				codes[i] = uint8(best)
			}
		}
	case DitherBayer2, DitherBayer4, DitherBayer8:
		t := bayer[dm-DitherBayer2]
		n := 2 << (dm - DitherBayer2)
		amp := bayerAmplitude * strength
		for y := 0; y < p.h; y++ {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			for x := 0; x < p.w; x++ {
				i := y*p.w + x
				if p.skipped(i) {
					continue
				}
				off := (t[(y%n)*n+x%n] - 0.5) * amp
				l := labFromRGBf(p.rgb[i*3]+off, p.rgb[i*3+1]+off, p.rgb[i*3+2]+off)
				codes[i] = nearest(l, setAt(x, y), pi)
			}
		}
	case DitherFloydSteinberg:
		work := append([]float32(nil), p.rgb...)
		for y := 0; y < p.h; y++ {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			dir, x := 1, 0
			if y&1 == 1 {
				dir, x = -1, p.w-1
			}
			for n := 0; n < p.w; n, x = n+1, x+dir {
				i := y*p.w + x
				if p.skipped(i) {
					continue
				}
				r, g, b := clampF(work[i*3]), clampF(work[i*3+1]), clampF(work[i*3+2])
				s := setAt(x, y)
				k := nearest(labFromRGBf(r, g, b), s, pi)
				codes[i] = k
				pc := &pi.rgb[s.c[k]]
				er, eg, eb := (r-pc[0])*strength, (g-pc[1])*strength, (b-pc[2])*strength
				spread := func(dx, dy int, f float32) {
					xx, yy := x+dx, y+dy
					if xx < 0 || xx >= p.w || yy >= p.h {
						return
					}
					j := (yy*p.w + xx) * 3
					work[j] += er * f
					work[j+1] += eg * f
					work[j+2] += eb * f
				}
				spread(dir, 0, 7.0/16)
				spread(-dir, 1, 3.0/16)
				spread(0, 1, 5.0/16)
				spread(dir, 1, 1.0/16)
			}
		}
	}
	return codes, nil
}

func clampF(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

func nearest(l lab, s *cellSet, pi *palInfo) uint8 {
	best, bd := 0, dist2(l, pi.lab[s.c[0]])
	for k := 1; k < int(s.n); k++ {
		if d := dist2(l, pi.lab[s.c[k]]); d < bd {
			best, bd = k, d
		}
	}
	return uint8(best)
}

// parallelFor runs fn(0..n-1) on all CPUs. Each call must write only its own
// results, so the outcome does not depend on scheduling. It stops early when
// the context is cancelled.
func parallelFor(ctx context.Context, n int, fn func(i int)) error {
	workers := runtime.GOMAXPROCS(0)
	if workers > n {
		workers = n
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				fn(i)
			}
		}()
	}
	wg.Wait()
	return ctx.Err()
}
