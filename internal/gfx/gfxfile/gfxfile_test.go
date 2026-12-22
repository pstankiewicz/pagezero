package gfxfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"image/png"
	"testing"

	"pagezero/internal/c64/screen"
	"pagezero/internal/gfx"
)

// seed makes deterministic pseudo-random bytes.
func seed(n int, k uint32) []byte {
	b := make([]byte, n)
	for i := range b {
		k = k*1664525 + 1013904223
		b[i] = byte(k >> 24)
	}
	return b
}

func sampleCharset() *gfx.Charset {
	cs, _ := gfx.NewCharsetFrom(seed(2048, 1), true)
	return cs
}

func sampleMC() *gfx.Bitmap {
	m, _ := gfx.NewBitmapFrom(true, seed(8000, 2), seed(1000, 3), nibbles(seed(1000, 4)), 7, 9)
	return m
}

func sampleHires() *gfx.Bitmap {
	m, _ := gfx.NewBitmapFrom(false, seed(8000, 5), seed(1000, 6), nil, 3, 0)
	return m
}

func nibbles(b []byte) []byte {
	for i := range b {
		b[i] &= 15
	}
	return b
}

func sampleSprites() *gfx.SpriteSet {
	s, _ := gfx.NewSpriteSetFrom(seed(64*5, 7))
	for i := 0; i < s.Len(); i++ {
		s.Sprite(i).SetColour(uint8(i + 1))
	}
	s.Sprite(0).SetMulti(true)
	s.Sprite(2).SetMulti(true)
	s.Sprite(3).SetOverlay(true)
	s.SetColours(5, 6, 7)
	s.AddAnimation(gfx.Animation{Frames: []int{1, 2, 3}, PingPong: true, Speed: 4, Name: "anim 1"})
	s.AddAnimation(gfx.Animation{Frames: []int{0}, Speed: 1, Name: "anim 2"})
	return s
}

func same(t *testing.T, name string, a, b []byte) {
	t.Helper()
	if !bytes.Equal(a, b) {
		t.Fatalf("%s: round trip changed the bytes", name)
	}
}

func TestRoundTrips(t *testing.T) {
	cs := sampleCharset()
	b := WriteCharsetBin(cs)
	cs2, err := ReadCharsetBin(b, true)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "charset", b, WriteCharsetBin(cs2))
	b = Write64C(cs, 0x2000)
	cs3, load, err := Read64C(b, true)
	if err != nil || load != 0x2000 {
		t.Fatal(err, load)
	}
	same(t, "64c", b, Write64C(cs3, load))

	ts := gfx.NewTextScreen(gfx.TextStandard)
	ts.SetCell(3, 4, gfx.Cell{Code: 81, Colour: 2})
	ts.SetBorder(5)
	b = WriteScreenBin(ts, true)
	ts2, err := ReadScreenBin(b, gfx.TextStandard)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "screen", b, WriteScreenBin(ts2, true))
	if c, _ := ts2.Cell(3, 4); c.Code != 81 || c.Colour != 2 {
		t.Fatal("cell")
	}
	if _, err := ReadScreenBin(b[:1500], gfx.TextStandard); err == nil {
		t.Fatal("length")
	}

	sp := sampleSprites()
	b = WriteSpritesBin(sp)
	sp2, err := ReadSpritesBin(b)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "sprites", b, WriteSpritesBin(sp2))
	short := bytes.Repeat([]byte{1}, 63*3)
	if s3, err := ReadSpritesBin(short); err != nil || s3.Len() != 3 {
		t.Fatal("63-byte blocks", err)
	}

	// A length that fits both layouts is read as 64-byte blocks.
	if IsSprites63(4032) {
		t.Error("4032 bytes are read as 63-byte blocks")
	}
	if s4, err := ReadSpritesBin(make([]byte, 4032)); err != nil || s4.Len() != 63 {
		t.Errorf("4032 bytes: %v", err)
	}

	for _, multi := range []bool{false, true} {
		m := sampleHires()
		if multi {
			m = sampleMC()
		}
		b = WriteBitmapBin(m)
		m2, err := ReadBitmapBin(b, multi)
		if err != nil {
			t.Fatal(err)
		}
		same(t, "bitmap bin", b, WriteBitmapBin(m2))
	}
}

func TestBitmapFormats(t *testing.T) {
	mc := sampleMC()
	kb, err := WriteKoala(mc, KoalaLoadAddr)
	if err != nil || len(kb) != 10003 || kb[0] != 0 || kb[1] != 0x60 || kb[10002] != 9 {
		t.Fatal(len(kb), err)
	}
	k2, load, err := ReadKoala(kb)
	if err != nil || load != 0x6000 {
		t.Fatal(err)
	}
	kb2, _ := WriteKoala(k2, load)
	same(t, "koala", kb, kb2)

	ob, err := WriteOCP(mc, OCPLoadAddr)
	if err != nil || len(ob) != 10018 {
		t.Fatal(len(ob), err)
	}
	if ob[2+9000] != 7 || ob[2+9001] != 9 {
		t.Fatal("border/background bytes")
	}
	o2, _, err := ReadOCP(ob)
	if err != nil {
		t.Fatal(err)
	}
	ob2, _ := WriteOCP(o2, OCPLoadAddr)
	same(t, "ocp", ob, ob2)

	h := sampleHires()
	ab, err := WriteArtStudio(h, ArtLoadAddr)
	if err != nil || len(ab) != 9009 {
		t.Fatal(len(ab), err)
	}
	a2, _, err := ReadArtStudio(ab)
	if err != nil {
		t.Fatal(err)
	}
	ab2, _ := WriteArtStudio(a2, ArtLoadAddr)
	same(t, "art", ab, ab2)
	if _, _, err := ReadArtStudio(ab[:ArtShortLen]); err != nil {
		t.Fatal("short Art Studio", err)
	}
	if _, err := WriteKoala(h, 0x6000); err == nil {
		t.Fatal("koala needs multicolour")
	}
	for _, bad := range [][]byte{nil, kb[:100], append(kb, 0)} {
		if _, _, err := ReadKoala(bad); err == nil {
			t.Fatal("bad Koala length accepted")
		}
	}
	var fe *FormatError
	if _, _, err := ReadOCP(kb); !errors.As(err, &fe) {
		t.Fatal("OCP reader accepted a Koala")
	}
}

func TestPetmate(t *testing.T) {
	ts := gfx.NewTextScreen(gfx.TextStandard)
	ts.SetCell(0, 0, gfx.Cell{Code: 1, Colour: 5})
	ts.SetCell(39, 24, gfx.Cell{Code: 255, Colour: 15})
	ts.SetBorder(2)
	ts.SetBackground(0, 11)
	b, err := WritePetmate([]PetmateScreen{PetmateFromText(ts, "title", "upper")})
	if err != nil {
		t.Fatal(err)
	}
	var v struct{ Version int }
	json.Unmarshal(b, &v)
	if v.Version != 2 {
		t.Fatal("version")
	}
	scr, err := ReadPetmate(b)
	if err != nil || len(scr) != 1 || scr[0].Name != "title" || scr[0].Border != 2 || scr[0].Background != 11 {
		t.Fatal(scr, err)
	}
	b2, _ := WritePetmate(scr)
	same(t, "petmate", b, b2)
	back, err := scr[0].ToTextScreen()
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := back.Cell(39, 24); c.Code != 255 || c.Colour != 15 {
		t.Fatal("last cell")
	}
	// tolerant: no width/height, extra fields, fractions
	tol := `{"version":1,"x":[1],"framebufs":[{"name":"a","extra":true,"framebuf":[[{"code":1.0,"color":2,"z":0}],[{"code":3,"color":4}]]}]}`
	s2, err := ReadPetmate([]byte(tol))
	if err != nil || s2[0].Width != 1 || s2[0].Height != 2 || s2[0].Chars[1] != 3 {
		t.Fatal(s2, err)
	}
	for _, bad := range []string{``, `[]`, `{"framebufs":[]}`, `{"framebufs":[{"framebuf":[[{"code":256,"color":1}]]}]}`,
		`{"framebufs":[{"framebuf":[[{"code":1,"color":16}]]}]}`, `{"framebufs":[{"framebuf":[[{"code":1}],[]]}]}`,
		`{"framebufs":[{"width":9,"framebuf":[[{"code":1}]]}]}`} {
		if _, err := ReadPetmate([]byte(bad)); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	if _, err := scr[0].ToTextScreen(); err != nil {
		t.Fatal(err)
	}
	if _, err := s2[0].ToTextScreen(); err == nil {
		t.Fatal("not 40x25")
	}
}

func TestSPD(t *testing.T) {
	s := sampleSprites()
	b, err := WriteSPD(s)
	if err != nil {
		t.Fatal(err)
	}
	if string(b[:3]) != "SPD" || b[3] != 1 || b[4] != 4 || b[5] != 1 || len(b) != 9+5*64+8 {
		t.Fatalf("header % x len %d", b[:9], len(b))
	}
	if b[9+63]&0x80 == 0 || b[9+63]&15 != 1 || b[9+2*64+63]&0x10 == 0 {
		t.Fatal("flags")
	}
	s2, err := ReadSPD(b)
	if err != nil {
		t.Fatal(err)
	}
	if !s2.Sprite(3).IsOverlay() || !s2.Sprite(0).Multi() || s2.Sprite(1).Multi() {
		t.Fatal("flags read")
	}
	if a := s2.Animations(); len(a) != 2 || !a[0].PingPong || a[0].Speed != 4 || len(a[0].Frames) != 3 {
		t.Fatalf("%+v", a)
	}
	b2, err := WriteSPD(s2)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "spd", b, b2)

	// no animations: one invalid entry
	plain := gfx.NewSpriteSet(2)
	pb, _ := WriteSPD(plain)
	p2, err := ReadSPD(pb)
	if err != nil || len(p2.Animations()) != 0 {
		t.Fatal(err)
	}
	// headerless old file
	old := append([]byte{6, 2, 7}, make([]byte, 64*2)...)
	if o, err := ReadSPD(old); err != nil || o.Len() != 2 {
		t.Fatal(err)
	}
	// not a run of sprites
	s.AddAnimation(gfx.Animation{Frames: []int{0, 2}, Speed: 1})
	if _, err := WriteSPD(s); err == nil {
		t.Fatal("non-consecutive frames")
	}
	for _, bad := range [][]byte{nil, b[:10], b[:len(b)-1], append(append([]byte{}, b...), 0),
		append([]byte{'S', 'P', 'D', 2}, b[4:]...)} {
		if _, err := ReadSPD(bad); err == nil {
			t.Fatal("bad SPD accepted")
		}
	}
}

func TestPNG(t *testing.T) {
	var buf bytes.Buffer
	m := gfx.NewBitmap(true)
	m.SetBackground(6)
	m.Set(0, 0, 1)
	if err := WritePNG(&buf, m, PNGOptions{}); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(&buf)
	if err != nil || img.Bounds().Dx() != 320 || img.Bounds().Dy() != 200 {
		t.Fatal(err)
	}
	r, g, bb, _ := img.At(1, 0).RGBA() // multicolour pixel is two wide
	if r>>8 != 0xFF || g>>8 != 0xFF || bb>>8 != 0xFF {
		t.Fatal("white pixel")
	}
	r, g, bb, _ = img.At(2, 0).RGBA()
	want := screen.Pepto[6]
	if uint8(r>>8) != want.R || uint8(g>>8) != want.G || uint8(bb>>8) != want.B {
		t.Fatal("background")
	}
	if _, err := Image(gfx.NewTextScreen(gfx.TextStandard), PNGOptions{}); err == nil {
		t.Fatal("text screen needs a charset")
	}
	cs := sampleCharset()
	for _, model := range []any{cs, sampleSprites(), sampleSprites().Sprite(0), sampleHires(),
		gfx.NewTextScreen(gfx.TextMulticolour)} {
		opts := PNGOptions{Scale: 2, Charset: cs, Palette: &screen.Colodore}
		if _, err := Image(model, opts); err != nil {
			t.Fatalf("%T: %v", model, err)
		}
	}
	if _, err := Image(42, PNGOptions{}); err == nil {
		t.Fatal("unknown model")
	}
}

// Fuzz targets: every reader must survive any input and, when it accepts
// one, its writer must produce something the reader accepts again.

func FuzzReadCharset(f *testing.F) {
	f.Add(WriteCharsetBin(sampleCharset()))
	f.Add(Write64C(sampleCharset(), 0x2000))
	f.Fuzz(func(t *testing.T, b []byte) {
		if c, err := ReadCharsetBin(b, false); err == nil {
			if _, err := ReadCharsetBin(WriteCharsetBin(c), false); err != nil {
				t.Fatal(err)
			}
		}
		if c, l, err := Read64C(b, true); err == nil {
			if _, _, err := Read64C(Write64C(c, l), true); err != nil {
				t.Fatal(err)
			}
		}
	})
}

func FuzzReadScreenAndSprites(f *testing.F) {
	f.Add(make([]byte, 1000))
	f.Add(make([]byte, 2000))
	f.Add(WriteSpritesBin(sampleSprites()))
	f.Fuzz(func(t *testing.T, b []byte) {
		if s, err := ReadScreenBin(b, gfx.TextECM); err == nil {
			if _, err := ReadScreenBin(WriteScreenBin(s, true), gfx.TextECM); err != nil {
				t.Fatal(err)
			}
		}
		if s, err := ReadSpritesBin(b); err == nil {
			if _, err := ReadSpritesBin(WriteSpritesBin(s)); err != nil {
				t.Fatal(err)
			}
		}
	})
}

func FuzzReadBitmapBin(f *testing.F) {
	f.Add(WriteBitmapBin(sampleMC()))
	f.Add(WriteBitmapBin(sampleHires()))
	f.Fuzz(func(t *testing.T, b []byte) {
		for _, multi := range []bool{false, true} {
			if m, err := ReadBitmapBin(b, multi); err == nil {
				if _, err := ReadBitmapBin(WriteBitmapBin(m), multi); err != nil {
					t.Fatal(err)
				}
			}
		}
	})
}

func FuzzReadKoalaArtOCP(f *testing.F) {
	k, _ := WriteKoala(sampleMC(), KoalaLoadAddr)
	o, _ := WriteOCP(sampleMC(), OCPLoadAddr)
	a, _ := WriteArtStudio(sampleHires(), ArtLoadAddr)
	f.Add(k)
	f.Add(o)
	f.Add(a)
	f.Fuzz(func(t *testing.T, b []byte) {
		if m, l, err := ReadKoala(b); err == nil {
			if out, err := WriteKoala(m, l); err != nil || !bytes.Equal(out, b) {
				t.Fatalf("open+save changed the file: %v", err)
			}
		}
		if m, l, err := ReadOCP(b); err == nil {
			if out, err := WriteOCP(m, l); err != nil || !bytes.Equal(out, b) {
				t.Fatalf("open+save changed the file: %v", err)
			}
		}
		if m, l, err := ReadArtStudio(b); err == nil {
			if out, err := WriteArtStudio(m, l); err != nil || !bytes.Equal(out, b) {
				t.Fatalf("open+save changed the file: %v", err)
			}
		}
	})
}

func FuzzReadPetmate(f *testing.F) {
	ts := gfx.NewTextScreen(gfx.TextStandard)
	pm, _ := WritePetmate([]PetmateScreen{PetmateFromText(ts, "x", "upper")})
	f.Add(pm)
	f.Add([]byte(`{"framebufs":[{"framebuf":[[{"code":1,"color":2}]]}]}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		if s, err := ReadPetmate(b); err == nil {
			if _, err := WritePetmate(s); err != nil {
				t.Fatal(err)
			}
		}
	})
}

func FuzzReadSPD(f *testing.F) {
	b, _ := WriteSPD(sampleSprites())
	f.Add(b)
	f.Add(append([]byte{1, 2, 3}, make([]byte, 64)...))
	f.Fuzz(func(t *testing.T, b []byte) {
		if s, err := ReadSPD(b); err == nil {
			if out, err := WriteSPD(s); err != nil || !bytes.Equal(out, b) {
				t.Fatalf("open+save changed the file: %v", err)
			}
		}
	})
}
