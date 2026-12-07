package gfxfile

import (
	"bytes"
	"errors"
	"math/rand"
	"testing"

	"pagezero/internal/c64/screen"
	"pagezero/internal/gfx"
)

func randomFLI(format FLIFormat, seed int64) *gfx.FLI {
	rng := rand.New(rand.NewSource(seed))
	mode := format.Mode()
	f := gfx.NewFLI(mode)
	if fliLayouts[format].lineBg {
		f = gfx.NewFLILineBg(mode)
		for y := 0; y < 200; y += 10 {
			_ = f.SetLineBackground(y, y+9, uint8(rng.Intn(16)))
		}
	}
	w, h := f.Size()
	for i := 0; i < 3000; i++ {
		f.SetFrame(rng.Intn(f.Frames()))
		_ = f.Set(rng.Intn(w), rng.Intn(h), rng.Intn(16))
	}
	f.SetFrame(0)
	return f
}

func allFLIFormats() []FLIFormat {
	var out []FLIFormat
	for f := FLIFormat(0); f < numFLIFormats; f++ {
		out = append(out, f)
	}
	return out
}

func samePicture(t *testing.T, name string, a, b *gfx.FLI) {
	t.Helper()
	for fr := 0; fr < a.Frames(); fr++ {
		if !bytes.Equal(a.Render(fr), b.Render(fr)) {
			t.Errorf("%s: frame %d renders differently", name, fr)
		}
	}
	for _, p := range []gfx.Part{gfx.PartData, gfx.PartScreen, gfx.PartColour} {
		if !bytes.Equal(a.Bytes(p), b.Bytes(p)) {
			t.Errorf("%s: %v differs", name, p)
		}
	}
}

func TestFLIFormatsRoundTrip(t *testing.T) {
	for _, format := range allFLIFormats() {
		m := randomFLI(format, int64(format)+1)
		b, err := WriteFLIFile(m, format)
		if err != nil {
			t.Fatalf("%v: %v", format, err)
		}
		l := fliLayouts[format]
		if len(b) != l.size[0] || int(b[0])|int(b[1])<<8 != int(l.load) {
			t.Errorf("%v: %d bytes, load $%02x%02x", format, len(b), b[1], b[0])
		}
		if got, ok := DetectFLI("pic"+format.Ext(), b); !ok || got != format {
			t.Errorf("%v: detected as %v %v", format, got, ok)
		}
		r, err := ReadFLIFile(b, format)
		if err != nil {
			t.Fatalf("%v: read: %v", format, err)
		}
		samePicture(t, format.String(), m, r)
		b2, err := WriteFLIFile(r, format)
		if err != nil || !bytes.Equal(b, b2) {
			t.Errorf("%v: write-read-write differs (%v)", format, err)
		}
	}
}

// Bytes the model does not hold (spare bytes, signatures) survive an edit.
func TestFLISpareBytesAreKept(t *testing.T) {
	for _, format := range allFLIFormats() {
		b, err := WriteFLIFile(randomFLI(format, 9), format)
		if err != nil {
			t.Fatal(err)
		}
		spare := fliLayouts[format].screens[0] + 1000 + 5 // in the gap after screen 0
		b[spare] = 0xA5
		m, err := ReadFLIFile(b, format)
		if err != nil {
			t.Fatal(err)
		}
		w, _ := m.Size()
		_ = m.Set(w-1, 100, 5)
		out, err := WriteFLIFile(m, format)
		if err != nil {
			t.Fatal(err)
		}
		if out[spare] != 0xA5 {
			t.Errorf("%v: spare byte lost", format)
		}
	}
}

func TestFLIGunpaintLayout(t *testing.T) {
	m := gfx.NewFLILineBg(gfx.IFLI)
	_ = m.SetLineBackground(0, 0, 3)
	_ = m.SetLineBackground(180, 180, 4)
	b, err := WriteFLIFile(m, Gunpaint)
	if err != nil {
		t.Fatal(err)
	}
	if b[0x3F51] != 3 || b[0x47EA+3] != 4 || string(b[0x3EA:0x3EA+16]) != "GUNPAINT (JZ)   " {
		t.Error("Gunpaint layout")
	}
	r, err := ReadFLIFile(b, Gunpaint)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SetLineBackground(199, 199, 7); err != nil || r.LineBackground(196) != 7 || r.LineBackground(195) != 0 {
		t.Errorf("lines 196-199 are one byte in Gunpaint: %v %d", err, r.LineBackground(196))
	}
}

func TestFLIFormatLimits(t *testing.T) {
	m := gfx.NewFLI(gfx.FLIMulti)
	_ = m.SetBackground(6)
	if _, err := WriteFLIFile(m, FLIDesigner); err == nil {
		t.Error("FLI Designer took a blue background")
	}
	if _, err := WriteFLIFile(m, FLIGraph); err != nil {
		t.Errorf("FLI Graph: %v", err)
	}
	if _, err := WriteFLIFile(m, AFLIEditor); err == nil {
		t.Error("an FLI written as AFLI")
	}
	var fe *FormatError
	for _, format := range allFLIFormats() {
		for _, n := range []int{0, 2, 17408, 33601} {
			if format == FLIGraph && n == 17408 {
				continue // a short FLI Graph file is a packed one
			}
			if _, err := ReadFLIFile(make([]byte, n), format); !errors.As(err, &fe) {
				t.Errorf("%v: %d bytes: %v", format, n, err)
			}
		}
	}
	if _, ok := DetectFLI("x.prg", make([]byte, 1234)); ok {
		t.Error("detected a random file")
	}
	if f, ok := DetectFLI(`C:\pics\X.FLI`, make([]byte, 17474)); !ok || f != FLIGraph {
		t.Error("17474-byte .fli is FLI Graph")
	}
	if f, ok := DetectFLI(`C:\pics\X.FLI`, make([]byte, 17409)); !ok || f != FLIDesigner {
		t.Error("17409-byte .fli is FLI Designer")
	}
}

// FLI Designer files of 17409 bytes are told apart by the load address;
// Hires FLI Designer files by their length.
func TestFLIDesigner2AndHiresFLIDetection(t *testing.T) {
	file := func(n int, load uint16) []byte {
		b := make([]byte, n)
		b[0], b[1] = byte(load), byte(load>>8)
		return b
	}
	for _, tc := range []struct {
		name string
		b    []byte
		want FLIFormat
	}{
		{"x.fli", file(17409, 0x3C00), FLIDesigner},
		{"x.fli", file(17409, 0x3FF0), FLIDesigner2},
		{"x.prg", file(17409, 0x3FF0), FLIDesigner2},
		{"x.fli", file(17409, 0x1234), FLIDesigner},
		{"x.fli", file(17474, 0x3FF0), FLIGraph},
		{"x.fd2", file(17218, 0x3C00), FLIDesignerShort},
		{`C:\pics\X.HFC`, file(16386, 0x4000), HiresFLI},
		{"x.hfd", file(16386, 0x4000), HiresFLI},
		{"x", file(16386, 0x4000), HiresFLI},
		{"x.afl", file(16385, 0x4000), AFLIEditor},
	} {
		if got, ok := DetectFLI(tc.name, tc.b); !ok || got != tc.want {
			t.Errorf("%s, %d bytes from $%02X%02X: %v %v, want %v", tc.name, len(tc.b), tc.b[1], tc.b[0], got, ok, tc.want)
		}
	}
}

func TestHiresFLILayout(t *testing.T) {
	m := gfx.NewFLI(gfx.AFLI)
	if err := m.Set(24, 0, 1); err != nil {
		t.Fatal(err)
	}
	if err := m.Set(24, 1, 2); err != nil {
		t.Fatal(err)
	}
	b, err := WriteFLIFile(m, HiresFLI)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 16386 || b[0] != 0 || b[1] != 0x40 {
		t.Fatalf("%d bytes from $%02X%02X", len(b), b[1], b[0])
	}
	// Screen s holds the colours of line s, at $6000+s*$400.
	for s := 0; s < 2; s++ {
		v := b[0x2002+s*0x400+3]
		if v>>4 != byte(s+1) && v&15 != byte(s+1) {
			t.Errorf("line %d colours $%02X not in screen %d", s, v, s)
		}
	}
	// The sprite that covers the FLI bug, as the editor saves it.
	for s := 0; s < 8; s++ {
		for k := 0; k < 8; k++ {
			if b[0x2002+s*0x400+0x3F8+k] != 0x7F {
				t.Fatalf("screen %d sprite pointer %d", s, k)
			}
		}
	}
	for k := 0; k < 64; k++ {
		if b[0x1FC2+k] != 0xFF {
			t.Fatal("sprite data at $5FC0")
		}
	}
	// An AFLI-editor file of the same picture holds the same data.
	a, err := WriteFLIFile(m, AFLIEditor)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a[0x2002:0x2002+8000], b[2:2+8000]) {
		t.Error("the bitmaps differ")
	}
	for s := 0; s < 8; s++ {
		if !bytes.Equal(a[2+s*0x400:2+s*0x400+1000], b[0x2002+s*0x400:0x2002+s*0x400+1000]) {
			t.Errorf("screen %d differs", s)
		}
	}
}

// funpaintPack packs an unpacked Funpaint image the way the reader expects.
func funpaintPack(img []byte, esc byte) []byte {
	out := append([]byte(nil), img[:funpaintHeader]...)
	out[16], out[17] = 1, esc
	for i := funpaintHeader; i < len(img); {
		n := 1
		for i+n < len(img) && img[i+n] == img[i] && n < 255 {
			n++
		}
		if n > 3 || img[i] == esc {
			out = append(out, esc, byte(n), img[i])
		} else {
			n = 1
			out = append(out, img[i])
		}
		i += n
	}
	return out
}

func TestFunpaintPacked(t *testing.T) {
	m := randomFLI(Funpaint, 3)
	img, err := WriteFLIFile(m, Funpaint)
	if err != nil {
		t.Fatal(err)
	}
	packed := funpaintPack(img, 0xFE)
	if len(packed) >= len(img) {
		t.Fatalf("packing did not help: %d", len(packed))
	}
	r, err := ReadFLIFile(packed, Funpaint)
	if err != nil {
		t.Fatal(err)
	}
	samePicture(t, "packed", m, r)
	out, err := WriteFLIFile(r, Funpaint)
	if err != nil || !bytes.Equal(out, packed) {
		t.Error("an unchanged packed file is not written back as it was")
	}
	w, _ := r.Size()
	_ = r.Set(w-1, 0, (r.At(w-1, 0)+1)%16)
	_ = r.Set(w-1, 0, int(r.LineBackground(0))) // the background always fits
	out, _ = WriteFLIFile(r, Funpaint)
	if len(out) != funpaintLen || out[16] != 0 {
		t.Error("a changed packed file is written unpacked")
	}
	// Hostile packed data: short, trailing, overflowing.
	short := packed[:len(packed)-1]
	trailing := append(append([]byte(nil), packed...), 0)
	over := append(append([]byte(nil), packed[:funpaintHeader]...), bytes.Repeat([]byte{0xFE, 255, 1}, 200)...)
	for _, b := range [][]byte{short, trailing, over} {
		if _, err := ReadFLIFile(b, Funpaint); err == nil {
			t.Error("bad packed data accepted")
		}
	}
}

func TestFLIImage(t *testing.T) {
	f := gfx.NewFLI(gfx.IFLI)
	f.SetFrame(0)
	_ = f.Set(40, 10, 1) // white in frame 0
	f.SetFrame(1)
	_ = f.Set(40, 10, 0) // black in frame 1 (shown one pixel to the right)
	img := FLIImage(f, screen.Pepto)
	c := img.NRGBAAt(80, 10)
	w := screen.Pepto[1]
	if int(c.R) != (int(w.R)+int(screen.Pepto[0].R))/2 {
		t.Errorf("not the average: %v", c)
	}
	if _, err := Image(f, PNGOptions{Scale: 2}); err != nil {
		t.Fatal(err)
	}
}
