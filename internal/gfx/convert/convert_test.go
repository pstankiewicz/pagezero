package convert

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"
	"testing"

	"pagezero/internal/c64/screen"
)

var bg = context.Background()

// decodeBitmap renders a Bitmap by hand, independent of the screen package.
func decodeBitmap(bm *Bitmap, pal *Palette) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	for cell := 0; cell < 1000; cell++ {
		cx, cy := cell%40, cell/40
		for r := 0; r < 8; r++ {
			v := bm.Bitmap[cell*8+r]
			if bm.Multicolour {
				c := [4]byte{bm.Background, bm.Screen[cell] >> 4, bm.Screen[cell] & 15, bm.Colour[cell] & 15}
				for k := 0; k < 4; k++ {
					col := pal[c[v>>(6-2*k)&3]&15]
					img.SetNRGBA(cx*8+k*2, cy*8+r, col)
					img.SetNRGBA(cx*8+k*2+1, cy*8+r, col)
				}
			} else {
				for k := 0; k < 8; k++ {
					c := bm.Screen[cell] & 15
					if v>>(7-k)&1 == 1 {
						c = bm.Screen[cell] >> 4
					}
					img.SetNRGBA(cx*8+k, cy*8+r, pal[c])
				}
			}
		}
	}
	return img
}

func TestHiresCheckerboardLossless(t *testing.T) {
	pal := &screen.Pepto
	rng := newRand(1)
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	for cy := 0; cy < 25; cy++ {
		for cx := 0; cx < 40; cx++ {
			a := int(rng.UintN(16))
			b := (a + 1 + int(rng.UintN(15))) % 16
			for y := 0; y < 8; y++ {
				for x := 0; x < 8; x++ {
					c := a
					if (x+y)&1 == 1 {
						c = b
					}
					img.SetNRGBA(cx*8+x, cy*8+y, pal[c])
				}
			}
		}
	}
	for _, d := range []Dither{DitherNone, DitherFloydSteinberg} {
		res, err := ConvertHiresBitmap(bg, img, Options{Dither: d})
		if err != nil {
			t.Fatal(err)
		}
		if res.Error > 1e-3 {
			t.Errorf("dither %v: error %v, want 0", d, res.Error)
		}
		if !samePix(res.Preview, img) {
			t.Errorf("dither %v: preview differs from the source", d)
		}
		if !samePix(decodeBitmap(&res.Bitmap, pal), img) {
			t.Errorf("dither %v: byte layout does not decode to the source", d)
		}
	}
}

// mcPicture builds a picture in which every cell uses bgc and three other
// colours, each at least once.
func mcPicture(pal *Palette, bgc int, seed uint64) *image.NRGBA {
	rng := newRand(seed)
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	for cy := 0; cy < 25; cy++ {
		for cx := 0; cx < 40; cx++ {
			cols := []int{bgc}
			for len(cols) < 4 {
				c := int(rng.UintN(16))
				dup := false
				for _, e := range cols {
					dup = dup || e == c
				}
				if !dup {
					cols = append(cols, c)
				}
			}
			for r := 0; r < 8; r++ {
				for k := 0; k < 4; k++ {
					code := int(rng.UintN(4))
					if r == 0 {
						code = k
					}
					c := pal[cols[code]]
					img.SetNRGBA(cx*8+k*2, cy*8+r, c)
					img.SetNRGBA(cx*8+k*2+1, cy*8+r, c)
				}
			}
		}
	}
	return img
}

func TestMulticolourLosslessAndBackgroundSearch(t *testing.T) {
	for _, pal := range allPalettes {
		for _, want := range []int{0, 6, 13} {
			img := mcPicture(pal, want, uint64(want)+5)
			res, err := ConvertMulticolourBitmap(bg, img, Options{Palette: pal, Exhaustive: true})
			if err != nil {
				t.Fatal(err)
			}
			if int(res.Bitmap.Background) != want {
				t.Errorf("background %d, want %d (errors %v)", res.Bitmap.Background, want, res.BackgroundErrors)
			}
			if res.Error > 1e-3 || res.BackgroundErrors[want] > 1e-3 {
				t.Errorf("error %v / %v, want 0", res.Error, res.BackgroundErrors[want])
			}
			for b, e := range res.BackgroundErrors {
				if b != want && e < 1 {
					t.Errorf("background %d also scores %v", b, e)
				}
			}
			if !samePix(res.Preview, img) || !samePix(decodeBitmap(&res.Bitmap, pal), img) {
				t.Error("converted picture differs from the source")
			}
		}
	}
}

func TestMulticolourPrunedSearchStillClose(t *testing.T) {
	img := mcPicture(&screen.Pepto, 9, 42)
	res, err := ConvertMulticolourBitmap(bg, img, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Bitmap.Background != 9 || res.Error > 0.5 {
		t.Errorf("background %d error %v", res.Bitmap.Background, res.Error)
	}
}

func TestFixedBackground(t *testing.T) {
	img := noiseImage(320, 200, 3)
	res, err := ConvertMulticolourBitmap(bg, img, Options{FixedBackground: true, Background: 11})
	if err != nil {
		t.Fatal(err)
	}
	if res.Bitmap.Background != 11 {
		t.Errorf("background %d, want 11", res.Bitmap.Background)
	}
	for i, e := range res.BackgroundErrors {
		if i != 11 && !math.IsInf(e, 1) {
			t.Errorf("background %d was searched", i)
		}
	}
}

func TestSearchBeatsAnyFixedBackground(t *testing.T) {
	img := noiseImage(320, 200, 9)
	auto, err := ConvertMulticolourBitmap(bg, img, Options{})
	if err != nil {
		t.Fatal(err)
	}
	least := math.Inf(1)
	for _, e := range auto.BackgroundErrors {
		least = math.Min(least, e)
	}
	if auto.BackgroundErrors[auto.Bitmap.Background] != least {
		t.Error("the chosen background is not the one with the least error")
	}
}

func TestDeterministic(t *testing.T) {
	img := noiseImage(200, 130, 4)
	for _, d := range []Dither{DitherNone, DitherFloydSteinberg, DitherBayer2, DitherBayer4, DitherBayer8} {
		o := Options{Dither: d, Scale: ScaleOptions{Fit: FitCover}}
		a, err := ConvertMulticolourBitmap(bg, img, o)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := ConvertMulticolourBitmap(bg, img, o)
		if a.Bitmap != b.Bitmap || !samePix(a.Preview, b.Preview) {
			t.Errorf("dither %v is not deterministic", d)
		}
		h1, _ := ConvertHiresBitmap(bg, img, o)
		h2, _ := ConvertHiresBitmap(bg, img, o)
		if h1.Bitmap != h2.Bitmap {
			t.Errorf("hires dither %v is not deterministic", d)
		}
	}
}

// A dithered picture should be closer to the source on average than the
// plain nearest-colour one when looked at from afar, and must differ from it.
func TestDitherChangesOutput(t *testing.T) {
	img := noiseImage(320, 200, 8)
	plain, _ := ConvertMulticolourBitmap(bg, img, Options{})
	fs, _ := ConvertMulticolourBitmap(bg, img, Options{Dither: DitherFloydSteinberg})
	bay, _ := ConvertMulticolourBitmap(bg, img, Options{Dither: DitherBayer4})
	if plain.Bitmap.Bitmap == fs.Bitmap.Bitmap || plain.Bitmap.Bitmap == bay.Bitmap.Bitmap {
		t.Error("dithering changed nothing")
	}
}

// Every pixel of a cell must come from the colours that cell can hold.
func TestConstraintsNeverViolated(t *testing.T) {
	for seed := uint64(0); seed < 6; seed++ {
		rng := newRand(seed)
		w, h := 40+int(rng.UintN(400)), 40+int(rng.UintN(300))
		var img *image.NRGBA
		if seed%2 == 0 {
			img = noiseImage(w, h, seed)
		} else {
			img = image.NewNRGBA(image.Rect(0, 0, w, h))
			for i := range img.Pix {
				img.Pix[i] = byte(rng.UintN(256))
			}
		}
		pal := allPalettes[seed%3]
		idx := paletteIndex(pal)
		for _, d := range []Dither{DitherNone, DitherFloydSteinberg, DitherBayer2, DitherBayer8} {
			o := Options{Palette: pal, Dither: d, Scale: ScaleOptions{Fit: Fit(seed % 3)}}

			hr, err := ConvertHiresBitmap(bg, img, o)
			if err != nil {
				t.Fatal(err)
			}
			for cell := 0; cell < 1000; cell++ {
				set := cellColourSet(t, hr.Preview, idx, cell%40*8, cell/40*8, 8, 8)
				for c := range set {
					if c != int(hr.Bitmap.Screen[cell]>>4) && c != int(hr.Bitmap.Screen[cell]&15) {
						t.Fatalf("hires cell %d shows colour %d outside its pair", cell, c)
					}
				}
			}

			mc, err := ConvertMulticolourBitmap(bg, img, o)
			if err != nil {
				t.Fatal(err)
			}
			for cell := 0; cell < 1000; cell++ {
				ok := map[int]bool{int(mc.Bitmap.Background): true, int(mc.Bitmap.Screen[cell] >> 4): true,
					int(mc.Bitmap.Screen[cell] & 15): true, int(mc.Bitmap.Colour[cell] & 15): true}
				for c := range cellColourSet(t, mc.Preview, idx, cell%40*8, cell/40*8, 8, 8) {
					if !ok[c] {
						t.Fatalf("multicolour cell %d shows colour %d", cell, c)
					}
				}
			}
			if !samePix(decodeBitmap(&mc.Bitmap, pal), mc.Preview) {
				t.Fatal("multicolour byte layout disagrees with the preview")
			}
			// Double-wide pixels.
			for y := 0; y < 200; y++ {
				for x := 0; x < 320; x += 2 {
					if mc.Preview.NRGBAAt(x, y) != mc.Preview.NRGBAAt(x+1, y) {
						t.Fatal("multicolour pixels are not double wide")
					}
				}
			}

			sp, err := ConvertMulticolourSprite(bg, img, o)
			if err != nil {
				t.Fatal(err)
			}
			ok := map[int]bool{int(sp.Sprite.Background): true, int(sp.Sprite.Colour): true, int(sp.Sprite.MC1): true, int(sp.Sprite.MC2): true}
			for c := range cellColourSet(t, sp.Preview, idx, 0, 0, 24, 21) {
				if !ok[c] {
					t.Fatalf("sprite shows colour %d", c)
				}
			}
			hs, err := ConvertHiresSprite(bg, img, o)
			if err != nil {
				t.Fatal(err)
			}
			ok = map[int]bool{int(hs.Sprite.Background): true, int(hs.Sprite.Colour): true}
			for c := range cellColourSet(t, hs.Preview, idx, 0, 0, 24, 21) {
				if !ok[c] {
					t.Fatalf("hires sprite shows colour %d", c)
				}
			}
		}
	}
}

func TestSprites(t *testing.T) {
	pal := &screen.Pepto
	// A hires sprite: red and transparent.
	img := image.NewNRGBA(image.Rect(0, 0, 24, 21))
	for y := 0; y < 21; y++ {
		for x := 0; x < 24; x++ {
			if (x/3+y/3)&1 == 0 {
				img.SetNRGBA(x, y, pal[2])
			}
		}
	}
	res, err := ConvertHiresSprite(bg, img, Options{Scale: ScaleOptions{Filter: FilterNearest}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Sprite.Colour != 2 || res.Error > 1e-3 {
		t.Errorf("colour %d error %v", res.Sprite.Colour, res.Error)
	}
	for y := 0; y < 21; y++ {
		for x := 0; x < 24; x++ {
			set := res.Sprite.Data[y*3+x/8]>>(7-x%8)&1 == 1
			if set != ((x/3+y/3)&1 == 0) {
				t.Fatalf("pixel %d,%d is %v", x, y, set)
			}
		}
	}

	// A multicolour sprite with three colours and holes, in 12x21 logical pixels.
	mc := image.NewNRGBA(image.Rect(0, 0, 12, 21))
	for y := 0; y < 21; y++ {
		for x := 0; x < 12; x++ {
			switch (x + y) % 4 {
			case 1:
				mc.SetNRGBA(x, y, pal[3])
			case 2:
				mc.SetNRGBA(x, y, pal[7])
			case 3:
				mc.SetNRGBA(x, y, pal[10])
			}
		}
	}
	r2, err := ConvertMulticolourSprite(bg, mc, Options{Scale: ScaleOptions{Filter: FilterNearest, Fit: FitStretch}})
	if err != nil {
		t.Fatal(err)
	}
	if r2.Error > 1e-3 {
		t.Errorf("multicolour sprite error %v", r2.Error)
	}
	got := map[byte]bool{r2.Sprite.MC1: true, r2.Sprite.MC2: true, r2.Sprite.Colour: true}
	if len(got) != 3 || !got[3] || !got[7] || !got[10] {
		t.Errorf("colours %v, want 3, 7, 10", got)
	}
}

func TestSpriteTransparencyAndPartialAlpha(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 24, 21))
	fill(img, 0, 0, 12, 21, color.NRGBA{255, 255, 255, 255})
	fill(img, 12, 0, 12, 21, color.NRGBA{255, 255, 255, 60}) // mostly transparent
	res, err := ConvertHiresSprite(bg, img, Options{FixedBackground: true, Background: 0})
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 21; y++ {
		if res.Sprite.Data[y*3] != 0xFF || res.Sprite.Data[y*3+2] != 0 {
			t.Fatalf("row %d: % x", y, res.Sprite.Data[y*3:y*3+3])
		}
	}
	if res.Sprite.Colour != 1 {
		t.Errorf("colour %d, want white", res.Sprite.Colour)
	}
}

func TestSpriteBackgroundSearch(t *testing.T) {
	// An image that is all one colour needs no sprite colour but the
	// background itself can stand for it: every background scores 0 except
	// that the search keeps the first. Two colours: the cheaper is the
	// sprite colour and the other the background.
	pal := &screen.Pepto
	img := image.NewNRGBA(image.Rect(0, 0, 24, 21))
	fill(img, 0, 0, 24, 21, pal[5])
	fill(img, 0, 0, 24, 4, pal[7])
	res, err := ConvertHiresSprite(bg, img, Options{Scale: ScaleOptions{Filter: FilterNearest}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error > 1e-3 {
		t.Errorf("error %v", res.Error)
	}
	a, b := res.Sprite.Background, res.Sprite.Colour
	if !(a == 5 && b == 7) && !(a == 7 && b == 5) {
		t.Errorf("background %d, colour %d", a, b)
	}
}

func TestCharsetsAndText(t *testing.T) {
	pal := &screen.Pepto
	cs := testCharset()
	rng := newRand(11)

	// Build a picture from known characters over background 6.
	truth := &Text{Background: 6}
	for i := range truth.Chars {
		truth.Chars[i] = byte(2 + rng.UintN(254))
		truth.Colours[i] = byte(rng.UintN(16))
		if truth.Colours[i] == 6 {
			truth.Colours[i] = 1
		}
	}
	chs, err := (&Options{Charset: cs}).charset()
	if err != nil {
		t.Fatal(err)
	}
	pl := newPlane(image.NewNRGBA(image.Rect(0, 0, 320, 200)), newPalInfo(pal), true, color.NRGBA{})
	img, _ := renderText(truth, pal, chs, pl, 1)

	res, err := ConvertText(bg, img, Options{Charset: cs})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text.Background != 6 || res.Error > 1e-3 || !samePix(res.Preview, img) {
		t.Errorf("background %d, error %v", res.Text.Background, res.Error)
	}
	if res.Text.Chars != truth.Chars || res.Text.Colours != truth.Colours {
		t.Error("characters or colours differ from the ones the picture was made of")
	}

	// Restricting the characters restricts the result.
	only := []byte{0, 1}
	r2, err := ConvertText(bg, img, Options{Charset: cs, Chars: only})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range r2.Text.Chars {
		if c > 1 {
			t.Fatalf("character %d is not allowed", c)
		}
	}
}

func TestMulticolourText(t *testing.T) {
	pal := &screen.Pepto
	cs := testCharset()
	rng := newRand(12)
	truth := &Text{Background: 6, MC1: 10, MC2: 13, Multicolour: true}
	for i := range truth.Chars {
		truth.Chars[i] = byte(2 + rng.UintN(254))
		truth.Colours[i] = 8 + byte(rng.UintN(8))
	}
	chs, _ := (&Options{Charset: cs}).charset()
	pl := newPlane(image.NewNRGBA(image.Rect(0, 0, 160, 200)), newPalInfo(pal), true, color.NRGBA{})
	img, _ := renderText(truth, pal, chs, pl, 2)

	// A picture made of multicolour cells comes back exactly when the
	// globals are known.
	res, err := ConvertMulticolourText(bg, img, Options{Charset: cs, FixedBackground: true, Background: 6, FixedMC: true, MC1: 10, MC2: 13})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text.Background != 6 || res.Text.MC1 != 10 || res.Text.MC2 != 13 {
		t.Errorf("globals %d %d %d", res.Text.Background, res.Text.MC1, res.Text.MC2)
	}
	if res.Error > 1e-3 {
		t.Errorf("error %v", res.Error)
	}
	// Every glyph-bit pair of the result has to be drawn in an allowed colour.
	idx := paletteIndex(pal)
	for cell := 0; cell < 1000; cell++ {
		col := int(res.Text.Colours[cell])
		ok := map[int]bool{6: true, col & 7: true}
		if col&8 != 0 {
			ok[10], ok[13] = true, true
		}
		for c := range cellColourSet(t, res.Preview, idx, cell%40*8, cell/40*8, 8, 8) {
			if !ok[c] {
				t.Fatalf("cell %d (colour %d) shows %d", cell, col, c)
			}
		}
	}
}

func TestPickGlobals(t *testing.T) {
	pal := &screen.Pepto
	img := image.NewNRGBA(image.Rect(0, 0, 160, 200))
	fill(img, 0, 0, 160, 100, pal[6])
	fill(img, 0, 100, 80, 100, pal[10])
	fill(img, 80, 100, 80, 70, pal[13])
	fill(img, 80, 170, 80, 30, pal[12])
	pl := newPlane(img, newPalInfo(pal), true, color.NRGBA{})
	g := pickGlobals(pl, &Options{})
	want := map[uint8]bool{6: true, 10: true, 13: true}
	if !want[g[0]] || !want[g[1]] || !want[g[2]] || g[0] == g[1] || g[1] == g[2] || g[0] == g[2] {
		t.Errorf("globals %v", g)
	}
	g = pickGlobals(pl, &Options{FixedBackground: true, Background: 2})
	if g[0] != 2 {
		t.Errorf("fixed background lost: %v", g)
	}
}

func TestCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	img := noiseImage(320, 200, 1)
	cs := testCharset()
	calls := map[string]func() error{
		"hires": func() error { _, err := ConvertHiresBitmap(ctx, img, Options{}); return err },
		"mc": func() error {
			_, err := ConvertMulticolourBitmap(ctx, img, Options{Dither: DitherFloydSteinberg})
			return err
		},
		"hspr":  func() error { _, err := ConvertHiresSprite(ctx, img, Options{}); return err },
		"mspr":  func() error { _, err := ConvertMulticolourSprite(ctx, img, Options{}); return err },
		"text":  func() error { _, err := ConvertText(ctx, img, Options{Charset: cs}); return err },
		"mctxt": func() error { _, err := ConvertMulticolourText(ctx, img, Options{Charset: cs}); return err },
	}
	for name, f := range calls {
		if err := f(); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestValidation(t *testing.T) {
	img := noiseImage(16, 16, 1)
	cases := map[string]Options{
		"dither":   {Dither: 99},
		"strength": {DitherStrength: -1},
		"strong":   {DitherStrength: 9},
		"bg":       {FixedBackground: true, Background: 16},
		"mc":       {FixedMC: true, MC1: 16},
		"fit":      {Scale: ScaleOptions{Fit: 7}},
		"crop":     {Scale: ScaleOptions{Crop: image.Rect(1000, 1000, 1100, 1100)}},
	}
	for name, o := range cases {
		if _, err := ConvertHiresBitmap(bg, img, o); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := ConvertHiresBitmap(bg, nil, Options{}); err == nil {
		t.Error("nil image accepted")
	}
	//lint:ignore SA1012 a nil context is the case under test
	if _, err := ConvertHiresBitmap(nil, img, Options{}); err == nil { //nolint:staticcheck
		t.Error("nil context accepted")
	}
	if _, err := ConvertText(bg, img, Options{Charset: make([]byte, 100)}); err == nil {
		t.Error("short charset accepted")
	}
	if _, err := ConvertText(bg, img, Options{}); err == nil {
		t.Error("missing charset accepted")
	}
	if _, err := ConvertText(bg, img, Options{Charset: testCharset(), Chars: []byte{}}); err == nil {
		t.Error("empty character list accepted")
	}
}

func TestPaletteByNameAndDither(t *testing.T) {
	for _, n := range []string{"Pepto", "COLODORE", " vice "} {
		if p, ok := PaletteByName(n); !ok || p == nil {
			t.Errorf("palette %q not found", n)
		}
	}
	if _, ok := PaletteByName("nope"); ok {
		t.Error("unknown palette found")
	}
	for _, d := range []Dither{DitherNone, DitherFloydSteinberg, DitherBayer2, DitherBayer4, DitherBayer8} {
		if got, ok := ParseDither(d.String()); !ok || got != d {
			t.Errorf("round trip of %v", d)
		}
	}
	if _, ok := ParseDither("x"); ok {
		t.Error("unknown dither parsed")
	}
}

func TestPalettesDiffer(t *testing.T) {
	img := noiseImage(320, 200, 2)
	a, _ := ConvertHiresBitmap(bg, img, Options{Palette: &screen.Pepto})
	b, _ := ConvertHiresBitmap(bg, img, Options{Palette: &screen.VICE})
	if samePix(a.Preview, b.Preview) {
		t.Error("palettes give the same picture")
	}
}

func TestLabMetric(t *testing.T) {
	// Black to white spans L 0..100.
	a, b := labFromRGB8(0, 0, 0), labFromRGB8(255, 255, 255)
	if a[0] > 0.01 || math.Abs(float64(b[0])-100) > 0.1 {
		t.Errorf("L of black %v white %v", a[0], b[0])
	}
	if d := dist2(labFromRGB8(10, 20, 30), labFromRGB8(10, 20, 30)); d != 0 {
		t.Errorf("distance to self %v", d)
	}
}
