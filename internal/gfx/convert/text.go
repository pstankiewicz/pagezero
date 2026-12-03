package convert

import (
	"context"
	"errors"
	"image"
	"math/bits"
	"sort"

	"pagezero/internal/c64/screen"
)

// CharsetSize is the size of a character set: 256 characters of 8 bytes.
const CharsetSize = 2048

// Text conversion matches each 8x8 cell of the picture to the character and
// colour that show it best. Dithering does not apply (a character is not
// dithered), so Options.Dither is ignored by the text targets.

type charset struct {
	glyph [256][8]byte
	codes []byte // the characters that may be used
}

func (o *Options) charset() (*charset, error) {
	if len(o.Charset) != CharsetSize {
		return nil, errors.New("convert: the text targets need a character set of 2048 bytes")
	}
	cs := &charset{}
	for c := 0; c < 256; c++ {
		copy(cs.glyph[c][:], o.Charset[c*8:c*8+8])
	}
	if o.Chars == nil {
		cs.codes = make([]byte, 256)
		for i := range cs.codes {
			cs.codes[i] = byte(i)
		}
	} else {
		if len(o.Chars) == 0 {
			return nil, errors.New("convert: the list of allowed characters is empty")
		}
		cs.codes = append([]byte(nil), o.Chars...)
	}
	return cs, nil
}

// rowTable fills t with, for every byte value, the sum of delta over its set
// bits (bit 7 is the leftmost pixel).
func rowTable(t *[256]float32, delta *[8]float32) {
	t[0] = 0
	for b := 1; b < 256; b++ {
		t[b] = t[b&(b-1)] + delta[7-bits.TrailingZeros8(uint8(b))]
	}
}

// ConvertText converts src to a standard text screen: one background, and
// per cell a character and a colour of 0-15. Unless fixed, all 16
// backgrounds are tried.
func ConvertText(ctx context.Context, src image.Image, o Options) (*TextResult, error) {
	pr, err := o.prepare(ctx, src)
	if err != nil {
		return nil, err
	}
	cs, err := o.charset()
	if err != nil {
		return nil, err
	}
	img, err := Scale(src, 320, 200, 320, o.Scale)
	if err != nil {
		return nil, err
	}
	pl := newPlane(img, pr.pi, true, o.Scale.Matte)

	bgs := o.backgrounds()
	type bgResult struct {
		char, fg [cols * rows]uint8
		sse      [rows]float64
	}
	results := make([]bgResult, len(bgs))
	err = parallelFor(ctx, len(bgs)*rows, func(t int) {
		bi, cy := t/rows, t%rows
		bg := bgs[bi]
		res := &results[bi]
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
			ch, fg, cost := bestChar(&dl, bg, cs)
			res.char[cy*cols+cx], res.fg[cy*cols+cx] = ch, fg
			res.sse[cy] += float64(cost)
		}
	})
	if err != nil {
		return nil, err
	}
	out := &TextResult{BackgroundErrors: noErrors()}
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
	t := &out.Text
	t.Background = uint8(bgs[best])
	t.Chars = results[best].char
	t.Colours = results[best].fg
	out.Preview, out.Error = renderText(t, pr.pal, cs, pl, 1)
	return out, nil
}

// bestChar finds the character and colour with the least squared error for
// a cell of 64 pixels over background bg. Only the 6 colours that help most
// are tried as the foreground.
func bestChar(dl *[16][64]float32, bg int, cs *charset) (char, fg uint8, cost float32) {
	base := &dl[bg]
	var baseSum float32
	for _, v := range base {
		baseSum += v
	}
	cands, _ := rankCandidates(dl, bg, 64)
	cost = inf32
	var rc [8][256]float32
	for _, cd := range cands[:6] {
		var delta [8]float32
		for r := 0; r < 8; r++ {
			for k := 0; k < 8; k++ {
				delta[k] = dl[cd.c][r*8+k] - base[r*8+k]
			}
			rowTable(&rc[r], &delta)
		}
		for _, code := range cs.codes {
			g := &cs.glyph[code]
			sum := baseSum + rc[0][g[0]] + rc[1][g[1]] + rc[2][g[2]] + rc[3][g[3]] +
				rc[4][g[4]] + rc[5][g[5]] + rc[6][g[6]] + rc[7][g[7]]
			if sum < cost {
				char, fg, cost = code, uint8(cd.c), sum
			}
		}
	}
	return
}

// ConvertMulticolourText converts src to a multicolour text screen on a
// 160x200 grid: three global colours (background, MC1, MC2, chosen from the
// picture unless fixed), and per cell a character plus a colour 0-7 that is
// either the fourth colour of a multicolour cell or the foreground of a
// hires cell. A hires cell sees the picture at half the horizontal
// resolution.
func ConvertMulticolourText(ctx context.Context, src image.Image, o Options) (*TextResult, error) {
	pr, err := o.prepare(ctx, src)
	if err != nil {
		return nil, err
	}
	cs, err := o.charset()
	if err != nil {
		return nil, err
	}
	img, err := Scale(src, 160, 200, 320, o.Scale)
	if err != nil {
		return nil, err
	}
	pl := newPlane(img, pr.pi, true, o.Scale.Matte)
	g := pickGlobals(pl, &o)

	type cellResult struct{ char, colour uint8 }
	cells := make([]cellResult, cols*rows)
	err = parallelFor(ctx, rows, func(cy int) {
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
			ch, col := bestMCChar(&dl, g, cs)
			cells[cy*cols+cx] = cellResult{ch, col}
		}
	})
	if err != nil {
		return nil, err
	}
	out := &TextResult{BackgroundErrors: noErrors()}
	t := &out.Text
	t.Multicolour = true
	t.Background, t.MC1, t.MC2 = g[0], g[1], g[2]
	for i, c := range cells {
		t.Chars[i], t.Colours[i] = c.char, c.colour
	}
	out.Preview, out.Error = renderText(t, pr.pal, cs, pl, 2)
	return out, nil
}

// pickGlobals returns the background, MC1 and MC2 of multicolour text.
// Fixed colours are kept; the free ones are the combination of colours that
// lowers the error of the whole picture most (all 560 triples are tried).
// The colour most pixels end up with becomes the background.
func pickGlobals(pl *plane, o *Options) [3]uint8 {
	var g [3]uint8
	cur := make([]float32, pl.w*pl.h)
	for i := range cur {
		cur[i] = 1e30
	}
	use := func(c int) {
		for i := range cur {
			cur[i] = min(cur[i], pl.d2[i*16+c])
		}
	}
	free := 0
	if o.FixedBackground {
		g[0] = o.Background
		use(int(o.Background))
	} else {
		free++
	}
	if o.FixedMC {
		g[1], g[2] = o.MC1, o.MC2
		use(int(o.MC1))
		use(int(o.MC2))
	} else {
		free += 2
	}
	if free == 0 {
		return g
	}

	sum := func(base []float32, c int) float32 {
		var s float32
		for i := range base {
			s += min(base[i], pl.d2[i*16+c])
		}
		return s
	}
	var sel []int
	bestSum := inf32
	try := func(s float32, cs ...int) {
		if s < bestSum {
			bestSum, sel = s, append(sel[:0], cs...)
		}
	}
	m1 := make([]float32, len(cur))
	m2 := make([]float32, len(cur))
	for a := 0; a < 16; a++ {
		if free == 1 {
			try(sum(cur, a), a)
			continue
		}
		for i := range m1 {
			m1[i] = min(cur[i], pl.d2[i*16+a])
		}
		for b := a + 1; b < 16; b++ {
			if free == 2 {
				try(sum(m1, b), a, b)
				continue
			}
			for i := range m2 {
				m2[i] = min(m1[i], pl.d2[i*16+b])
			}
			for c := b + 1; c < 16; c++ {
				try(sum(m2, c), a, b, c)
			}
		}
	}

	// Count the pixels each colour of the final set wins.
	var count [16]int
	all := append([]int(nil), sel...)
	if o.FixedBackground {
		all = append(all, int(o.Background))
	}
	if o.FixedMC {
		all = append(all, int(o.MC1), int(o.MC2))
	}
	for i := 0; i < pl.w*pl.h; i++ {
		best := all[0]
		for _, c := range all[1:] {
			if pl.d2[i*16+c] < pl.d2[i*16+best] {
				best = c
			}
		}
		count[best]++
	}
	sort.SliceStable(sel, func(i, j int) bool { return count[sel[i]] > count[sel[j]] })
	next := 0
	if !o.FixedBackground {
		g[0] = uint8(sel[next])
		next++
	}
	if !o.FixedMC {
		g[1], g[2] = uint8(sel[next]), uint8(sel[next+1])
	}
	return g
}

// bestMCChar finds the character and colour RAM value (0-7 hires cell, 8-15
// multicolour cell) with the least squared error for a cell of 4x8 logical
// pixels. Costs are counted per display pixel, so the two kinds of cell
// compare fairly.
func bestMCChar(dl *[16][32]float32, g [3]uint8, cs *charset) (char, colour uint8) {
	var base float32
	for p := 0; p < 32; p++ {
		base += 2 * dl[g[0]][p]
	}
	cost := inf32
	var rcH, rcM [8][256]float32
	for f := 0; f < 8; f++ {
		var delta [8]float32
		for r := 0; r < 8; r++ {
			for j := 0; j < 8; j++ {
				p := r*4 + j/2
				delta[j] = dl[f][p] - dl[g[0]][p]
			}
			rowTable(&rcH[r], &delta)

			var hi, lo [16]float32
			pc := func(k, code int) float32 {
				switch code {
				case 0:
					return 2 * dl[g[0]][r*4+k]
				case 1:
					return 2 * dl[g[1]][r*4+k]
				case 2:
					return 2 * dl[g[2]][r*4+k]
				}
				return 2 * dl[f][r*4+k]
			}
			for a := 0; a < 4; a++ {
				for b := 0; b < 4; b++ {
					hi[a<<2|b] = pc(0, a) + pc(1, b)
					lo[a<<2|b] = pc(2, a) + pc(3, b)
				}
			}
			for b := 0; b < 256; b++ {
				rcM[r][b] = hi[b>>4] + lo[b&15]
			}
		}
		for _, code := range cs.codes {
			gl := &cs.glyph[code]
			sh := base + rcH[0][gl[0]] + rcH[1][gl[1]] + rcH[2][gl[2]] + rcH[3][gl[3]] +
				rcH[4][gl[4]] + rcH[5][gl[5]] + rcH[6][gl[6]] + rcH[7][gl[7]]
			if sh < cost {
				char, colour, cost = code, uint8(f), sh
			}
			sm := rcM[0][gl[0]] + rcM[1][gl[1]] + rcM[2][gl[2]] + rcM[3][gl[3]] +
				rcM[4][gl[4]] + rcM[5][gl[5]] + rcM[6][gl[6]] + rcM[7][gl[7]]
			if sm < cost {
				char, colour, cost = code, uint8(f)|8, sm
			}
		}
	}
	return
}

func renderText(t *Text, pal *Palette, cs *charset, pl *plane, xdiv int) (*image.NRGBA, float64) {
	s := newSnapshot()
	s.Palette = pal
	for c := 0; c < 256; c++ {
		copy(s.RAM[0x2000+c*8:], cs.glyph[c][:])
	}
	copy(s.RAM[0x0400:], t.Chars[:])
	copy(s.ColorRAM, t.Colours[:])
	s.VIC[0x11] = 0x1B
	s.VIC[0x16] = 0x08
	if t.Multicolour {
		s.VIC[0x16] |= 0x10
	}
	s.VIC[0x18] = 0x18 // screen $0400, characters $2000
	s.VIC[0x21], s.VIC[0x22], s.VIC[0x23] = t.Background, t.MC1, t.MC2
	return render(s, pal, screen.DisplayWidth, screen.DisplayHeight, pl, xdiv)
}
