package gfx

import (
	"bytes"
	"errors"
	"math/rand"
	"testing"
)

// syntheticNUFLI is a random NUFLI image with valid sprite pointers.
func syntheticNUFLI(seed int64) []byte {
	rng := rand.New(rand.NewSource(seed))
	img := make([]byte, NUFLIImageLen)
	rng.Read(img)
	for k := 0; k < 8; k++ {
		for s := 0; s < 8; s++ {
			if k < 4 {
				img[k*0x400+0x3f8+s] = byte(128 + k*8 + s) // bank 0 screens: pointer >= 128
			}
			img[0x2000+k*0x400+0x3f8+s] = byte(40 + k*8 + s) // bank 1 screens
		}
	}
	return img
}

func TestNUFLIDecode(t *testing.T) {
	img := syntheticNUFLI(1)
	n, err := NewNUFLIFrom(img)
	if err != nil {
		t.Fatal(err)
	}
	r := n.Render()
	for i := 0; i < 64000; i += 97 {
		if int(r[i]) != n.At(i%320, i/320) {
			t.Fatalf("Render and At differ at %d", i)
		}
	}
	if !bytes.Equal(n.Image(), img) {
		t.Error("image changed")
	}
	// The FLI bug cells show $FF where the screen is not read: a set bit
	// is colour 15.
	for y := 0; y < 200; y++ {
		if y&6 == 0 {
			continue
		}
		rd, _ := n.reads(0, y)
		if rd.vm != -1 {
			t.Fatalf("line %d reads the screen in the bug", y)
		}
	}
	bad := append([]byte(nil), img...)
	bad[0x3f8] = 0 // bank 0: pointer 0 lies before the picture
	if _, err := NewNUFLIFrom(bad); !errors.Is(err, ErrNUFLI) {
		t.Errorf("bad pointer: %v", err)
	}
	if _, err := NewNUFLIFrom(img[:100]); err == nil {
		t.Error("short image accepted")
	}
}

// Accepted edits change exactly the pixel; refused ones change nothing;
// colours and pointers are never written.
func TestNUFLIEdits(t *testing.T) {
	img := syntheticNUFLI(2)
	n, err := NewNUFLIFrom(img)
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewSource(3))
	ok, refused := 0, 0
	for i := 0; i < 300; i++ {
		x, y, v := rng.Intn(320), rng.Intn(200), rng.Intn(16)
		before := n.Render()
		err := n.Set(x, y, v)
		after := n.Render()
		if err != nil {
			refused++
			if !bytes.Equal(before, after) {
				t.Fatalf("refused edit changed the picture")
			}
			continue
		}
		ok++
		for p := range after {
			want := before[p]
			if p == y*320+x {
				want = uint8(v)
			}
			if after[p] != want {
				t.Fatalf("set (%d,%d)=%d changed pixel %d", x, y, v, p)
			}
		}
	}
	if ok == 0 || refused == 0 {
		t.Errorf("accepted %d, refused %d", ok, refused)
	}
	cur := n.Image()
	for off := range n.fixed {
		if cur[off-2] != img[off-2] {
			t.Fatalf("colour or pointer byte %#x changed", off)
		}
	}
	for n.Undo() {
	}
	if !bytes.Equal(n.Image(), img) {
		t.Error("undo did not restore the image")
	}
	// A pixel can always take the colour of its bitmap bit flipped, unless
	// that equals the current one.
	if err := n.Write(100, 50, 2, 1, []int{n.At(100, 50), n.At(101, 50)}); err != nil {
		t.Error(err)
	}
}
