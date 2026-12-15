package convert

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

func encodePNG(t testing.TB, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// pngWithSize is a PNG whose header claims w x h but which has no pixel data.
func pngWithSize(w, h uint32) []byte {
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	chunk := func(kind string, data []byte) {
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(len(data)))
		b.Write(n[:])
		b.WriteString(kind)
		b.Write(data)
		crc := crc32.NewIEEE()
		crc.Write([]byte(kind))
		crc.Write(data)
		binary.BigEndian.PutUint32(n[:], crc.Sum32())
		b.Write(n[:])
	}
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = 8, 2
	chunk("IHDR", ihdr)
	chunk("IEND", nil)
	return b.Bytes()
}

func TestDecodeFormats(t *testing.T) {
	src := noiseImage(40, 30, 1)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, nil); err != nil {
		t.Fatal(err)
	}
	jpg := append([]byte(nil), buf.Bytes()...)
	buf.Reset()
	if err := gif.Encode(&buf, src, nil); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"png": encodePNG(t, src), "jpeg": jpg, "gif": buf.Bytes()} {
		img, format, err := DecodeBytes(data, DefaultLimits)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if format != name || img.Bounds().Dx() != 40 || img.Bounds().Dy() != 30 {
			t.Errorf("%s: format %q size %v", name, format, img.Bounds())
		}
	}
	img, _, err := Decode(bytes.NewReader(encodePNG(t, src)), DefaultLimits)
	if err != nil || img == nil {
		t.Errorf("Decode: %v", err)
	}
}

func TestDecodeLimits(t *testing.T) {
	small := Limits{MaxBytes: 1 << 20, MaxWidth: 100, MaxHeight: 100, MaxPixels: 5000}
	cases := map[string][]byte{
		"too wide":      encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 101, 1))),
		"too tall":      encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 1, 101))),
		"too many px":   encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 90, 90))),
		"huge claim":    pngWithSize(1<<31-1, 1<<31-1),
		"huge claim 2":  pngWithSize(60000, 60000),
		"zero":          pngWithSize(0, 5),
		"garbage":       []byte("not an image at all"),
		"empty":         nil,
		"truncated png": encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 50, 50)))[:40],
	}
	for name, data := range cases {
		if _, _, err := DecodeBytes(data, small); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// A claimed size inside the default limits but over the pixel budget.
	if _, _, err := DecodeBytes(pngWithSize(4096, 4097), DefaultLimits); err == nil {
		t.Error("4096x4097 accepted")
	}
	// The file size limit.
	data := encodePNG(t, noiseImage(64, 64, 2))
	if _, _, err := Decode(bytes.NewReader(data), Limits{MaxBytes: int64(len(data) - 1), MaxWidth: 100, MaxHeight: 100, MaxPixels: 10000}); err == nil {
		t.Error("oversized file accepted")
	}
	if _, _, err := Decode(bytes.NewReader(data), Limits{}); err == nil {
		t.Error("zero limits accepted")
	}
	if _, _, err := Decode(nil, DefaultLimits); err == nil {
		t.Error("nil reader accepted")
	}
}

func FuzzDecode(f *testing.F) {
	src := noiseImage(8, 8, 1)
	f.Add(encodePNG(f, src))
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, src, nil)
	f.Add(append([]byte(nil), buf.Bytes()...))
	buf.Reset()
	_ = gif.Encode(&buf, src, nil)
	f.Add(append([]byte(nil), buf.Bytes()...))
	f.Add(pngWithSize(1<<31-1, 1<<31-1))
	f.Add([]byte{})
	lim := Limits{MaxBytes: 1 << 20, MaxWidth: 256, MaxHeight: 256, MaxPixels: 1 << 14}
	f.Fuzz(func(t *testing.T, data []byte) {
		img, _, err := DecodeBytes(data, lim)
		if err != nil {
			return
		}
		b := img.Bounds()
		if b.Dx() > lim.MaxWidth || b.Dy() > lim.MaxHeight || b.Dx() <= 0 || b.Dy() <= 0 {
			t.Fatalf("size %v escaped the limits", b)
		}
		// Whatever decoded must convert.
		if _, err := ConvertMulticolourSprite(bg, img, Options{}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestScale(t *testing.T) {
	red := color.NRGBA{200, 10, 10, 255}
	img := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	fill(img, 0, 0, 100, 100, red)
	matte := color.NRGBA{1, 2, 3, 255}

	// A square in 320x200 (hires): 200 columns wide, centred.
	out, err := Scale(img, 320, 200, 320, ScaleOptions{Matte: matte})
	if err != nil {
		t.Fatal(err)
	}
	if out.NRGBAAt(59, 100) != matte || out.NRGBAAt(60, 100) != red || out.NRGBAAt(259, 100) != red || out.NRGBAAt(260, 100) != matte {
		t.Error("contain placement is wrong")
	}
	// The same square on the multicolour grid: 100 logical columns wide, so
	// it is still a square on the screen.
	out, _ = Scale(img, 160, 200, 320, ScaleOptions{Matte: matte})
	if out.NRGBAAt(29, 100) != matte || out.NRGBAAt(30, 100) != red || out.NRGBAAt(129, 100) != red || out.NRGBAAt(130, 100) != matte {
		t.Error("multicolour aspect is wrong")
	}
	// Cover crops the top and bottom.
	out, _ = Scale(img, 320, 200, 320, ScaleOptions{Fit: FitCover, Matte: matte})
	for _, p := range []image.Point{{0, 0}, {319, 0}, {0, 199}, {319, 199}} {
		if out.NRGBAAt(p.X, p.Y) != red {
			t.Errorf("cover leaves %v empty", p)
		}
	}
	// Stretch fills as well.
	out, _ = Scale(img, 24, 21, 24, ScaleOptions{Fit: FitStretch})
	if out.NRGBAAt(0, 0) != red || out.NRGBAAt(23, 20) != red {
		t.Error("stretch leaves gaps")
	}
}

func TestScaleFilters(t *testing.T) {
	// 2x1 black/white squeezed to 1x1: box gives grey, nearest a side.
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(1, 0, color.NRGBA{255, 255, 255, 255})
	img.SetNRGBA(0, 0, color.NRGBA{0, 0, 0, 255})
	box, _ := Scale(img, 1, 1, 1, ScaleOptions{Fit: FitStretch})
	if c := box.NRGBAAt(0, 0); c.R < 126 || c.R > 129 {
		t.Errorf("box average %v", c)
	}
	near, _ := Scale(img, 1, 1, 1, ScaleOptions{Fit: FitStretch, Filter: FilterNearest})
	if c := near.NRGBAAt(0, 0); c.R != 0 && c.R != 255 {
		t.Errorf("nearest %v", c)
	}
	// Identity.
	big := noiseImage(32, 20, 5)
	same, _ := Scale(big, 32, 20, 32, ScaleOptions{})
	if !samePix(same, big) {
		t.Error("scaling to the same size changes the picture")
	}
	// Alpha weighting: a transparent neighbour must not darken the colour.
	a := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	a.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	one, _ := Scale(a, 1, 1, 1, ScaleOptions{Fit: FitStretch})
	if c := one.NRGBAAt(0, 0); c.R != 255 || c.A < 126 || c.A > 129 {
		t.Errorf("alpha average %v", c)
	}
	// Crop.
	img2 := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	fill(img2, 5, 0, 5, 10, color.NRGBA{9, 9, 9, 255})
	c, err := Scale(img2, 4, 4, 4, ScaleOptions{Crop: image.Rect(5, 0, 10, 10), Fit: FitStretch})
	if err != nil || c.NRGBAAt(0, 0).R != 9 || c.NRGBAAt(3, 3).R != 9 {
		t.Errorf("crop: %v", err)
	}
}

func TestScaleRejects(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for _, c := range [][3]int{{0, 1, 1}, {1, 0, 1}, {1, 1, 0}, {5000, 1, 1}, {-1, 1, 1}} {
		if _, err := Scale(img, c[0], c[1], c[2], ScaleOptions{}); err == nil {
			t.Errorf("size %v accepted", c)
		}
	}
	if _, err := Scale(nil, 1, 1, 1, ScaleOptions{}); err == nil {
		t.Error("nil accepted")
	}
	if _, err := Scale(image.NewNRGBA(image.Rect(0, 0, 0, 0)), 1, 1, 1, ScaleOptions{}); err == nil {
		t.Error("empty image accepted")
	}
	if _, err := Scale(img, 1, 1, 1, ScaleOptions{Filter: 5}); err == nil {
		t.Error("bad filter accepted")
	}
}

// Non-NRGBA sources and sources that do not start at the origin work.
func TestScaleOtherImageTypes(t *testing.T) {
	g := image.NewGray(image.Rect(10, 10, 20, 20))
	for i := range g.Pix {
		g.Pix[i] = 128
	}
	out, err := Scale(g, 5, 5, 5, ScaleOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if c := out.NRGBAAt(2, 2); c.R != 128 || c.A != 255 {
		t.Errorf("gray source gives %v", c)
	}
	n := image.NewNRGBA(image.Rect(5, 5, 9, 9))
	fill(n, 5, 5, 4, 4, color.NRGBA{7, 7, 7, 255})
	out, err = Scale(n, 4, 4, 4, ScaleOptions{})
	if err != nil || out.NRGBAAt(0, 0).R != 7 {
		t.Errorf("offset source: %v", err)
	}
}

func TestDecodeSentinelErrors(t *testing.T) {
	if _, _, err := DecodeBytes([]byte("not a picture"), DefaultLimits); !errors.Is(err, ErrFormat) {
		t.Fatalf("garbage: %v", err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 40, 40))); err != nil {
		t.Fatal(err)
	}
	small := Limits{MaxBytes: 1 << 20, MaxWidth: 16, MaxHeight: 16, MaxPixels: 256}
	if _, _, err := DecodeBytes(buf.Bytes(), small); !errors.Is(err, ErrTooBig) {
		t.Fatalf("size: %v", err)
	}
	tiny := Limits{MaxBytes: 10, MaxWidth: 16, MaxHeight: 16, MaxPixels: 256}
	if _, _, err := DecodeBytes(buf.Bytes(), tiny); !errors.Is(err, ErrTooBig) {
		t.Fatalf("bytes: %v", err)
	}
}
