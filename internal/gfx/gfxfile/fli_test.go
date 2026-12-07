package gfxfile

import (
	"bytes"
	"math/rand"
	"testing"

	"pagezero/internal/c64/screen"
	"pagezero/internal/gfx"
)

func randomFLI(mode gfx.FLIMode, seed int64) *gfx.FLI {
	rng := rand.New(rand.NewSource(seed))
	f := gfx.NewFLI(mode)
	_ = f.SetBackground(uint8(rng.Intn(16)))
	_ = f.SetBorder(uint8(rng.Intn(16)))
	w, h := f.Size()
	for i := 0; i < 3000; i++ {
		f.SetFrame(rng.Intn(f.Frames()))
		_ = f.Set(rng.Intn(w), rng.Intn(h), rng.Intn(16))
	}
	if mode == gfx.NUFLI {
		_ = f.SetLineBackground(1, 30, 60, 5)
	}
	f.SetFrame(0)
	return f
}

func TestFLIFileLengths(t *testing.T) {
	for _, tc := range []struct {
		m   gfx.FLIMode
		len int
	}{{gfx.AFLI, 17409}, {gfx.FLIMulti, 17409}, {gfx.IFLI, 34816}, {gfx.NUFLI, 35216}} {
		b := WriteFLI(randomFLI(tc.m, 1), FLILoadAddr)
		if len(b) != tc.len {
			t.Errorf("%v: %d bytes, want %d", tc.m, len(b), tc.len)
		}
		if b[0] != 0x00 || b[1] != 0x3C {
			t.Errorf("%v: load address % x", tc.m, b[:2])
		}
	}
}

func TestFLIRoundTrip(t *testing.T) {
	for _, m := range []gfx.FLIMode{gfx.AFLI, gfx.FLIMulti, gfx.IFLI, gfx.NUFLI} {
		f := randomFLI(m, 2)
		b := WriteFLI(f, FLILoadAddr)
		g, load, err := ReadFLI(m, b)
		if err != nil || load != FLILoadAddr {
			t.Fatalf("%v: %v load %x", m, err, load)
		}
		for i := 0; i < f.Frames(); i++ {
			if !bytes.Equal(f.Render(i), g.Render(i)) {
				t.Errorf("%v: frame %d differs after a round trip", m, i)
			}
		}
		if g.Border() != f.Border() || g.Background() != f.Background() {
			t.Errorf("%v: registers", m)
		}
		if !bytes.Equal(WriteFLI(g, FLILoadAddr), b) {
			t.Errorf("%v: file is not stable", m)
		}
	}
}

func TestFLISpareBytesAreKept(t *testing.T) {
	b := WriteFLI(randomFLI(gfx.IFLI, 3), FLILoadAddr)
	// Mark the spare bytes: after the colour RAM, after each screen, in the tail.
	spares := []int{2 + 1000, 2 + 0x400 + 1000, 2 + 0x400 + 7*0x400 + 1010, 2 + 0x4340 + 50, 2 + FLIBlockLen + 0x400 + 1005}
	for i, o := range spares {
		b[o] = byte(0xA0 + i)
	}
	g, _, err := ReadFLI(gfx.IFLI, b)
	if err != nil {
		t.Fatal(err)
	}
	if out := WriteFLI(g, FLILoadAddr); !bytes.Equal(out, b) {
		for i := range b {
			if b[i] != out[i] {
				t.Fatalf("byte %d differs", i)
			}
		}
	}
}

func TestFLIReadRefusesBadSize(t *testing.T) {
	if _, _, err := ReadFLI(gfx.FLIMulti, make([]byte, 17408)); err == nil {
		t.Error("17408 bytes accepted")
	}
	if _, _, err := ReadFLI(gfx.IFLI, make([]byte, 17409)); err == nil {
		t.Error("an IFLI of one block accepted")
	}
	if _, err := ReadFLIBin(gfx.NUFLI, nil); err == nil {
		t.Error("empty file accepted")
	}
}

func TestFLILayout(t *testing.T) {
	f := gfx.NewFLI(gfx.FLIMulti)
	if err := f.Set(20, 9, 7); err != nil { // cell (5, 1), line 1 of the cell, screen 1
		t.Fatal(err)
	}
	b := WriteFLIBin(f)
	cell := 1*40 + 5
	if b[fliBitmapOff+cell*8+1] == 0 {
		t.Error("bitmap byte not at the layout offset")
	}
	if sb := b[fliScreenOff+1*0x400+cell]; sb == 0 && b[fliColourOff+cell] == 0 {
		t.Error("colour of the pixel is in neither screen 1 nor colour RAM")
	}
	if b[fliTailOff] != f.Border() || b[fliTailOff+1] != f.Background() {
		t.Error("registers")
	}
}

func TestFLIImage(t *testing.T) {
	f := gfx.NewFLI(gfx.IFLI)
	f.SetFrame(0)
	_ = f.Set(40, 10, 1) // white in frame 0
	f.SetFrame(1)
	_ = f.Set(40, 10, 0) // black in frame 1: the average is grey
	img := FLIImage(f, screen.Pepto)
	c := img.NRGBAAt(80, 10)
	w := screen.Pepto[1]
	if int(c.R) != int(w.R)/2 && int(c.R) != (int(w.R)+int(screen.Pepto[0].R))/2 {
		t.Errorf("not the average: %v", c)
	}
	if _, err := Image(f, PNGOptions{Scale: 2}); err != nil {
		t.Fatal(err)
	}
}
