package disk

import (
	"errors"
	"fmt"
	"testing"
)

// chainOf lists the sectors of the chain of the file at index i.
func chainOf(t *testing.T, img []byte, i int) string {
	t.Helper()
	im, err := Open(img)
	if err != nil {
		t.Fatal(err)
	}
	ents, _ := im.Entries()
	var secs []int
	_ = im.walk(ents[i].Track, ents[i].Sector, func(_, s int) bool { secs = append(secs, s); return true })
	return fmt.Sprint(secs)
}

func TestWriterInterleave(t *testing.T) {
	cases := []struct {
		f            Format
		dflt, own    string
		diskI, fileI int
	}{
		// Track 17 (21 sectors): 0, +15 = 15, +15 wraps to 9 and skips to 8, ...
		{D64, "[0 15 8 1 16 9]", "[0 3 6 9 12 15]", 15, 3},
		{D71, "[0 15 8 1 16 9]", "[0 3 6 9 12 15]", 15, 3},
		{D81, "[0 5 10 15 20 25]", "[0 2 4 6 8 10]", 5, 2},
	}
	for _, c := range cases {
		data := make([]byte, 254*6)
		// Target value, then the value of the file beats the target's.
		for i, file := range []int{0, c.fileI} {
			w, err := New(Options{Name: "x", Format: c.f, Interleave: c.diskI})
			if err != nil {
				t.Fatal(err)
			}
			if err := w.AddInterleave("a", PRG, data, file); err != nil {
				t.Fatal(err)
			}
			img, err := w.Image()
			if err != nil {
				t.Fatal(err)
			}
			want := c.dflt
			if i == 1 {
				want = c.own
			}
			if got := chainOf(t, img, 0); got != want {
				t.Errorf("%v file interleave %d: chain %s, want %s", c.f, file, got, want)
			}
		}
	}
}

func TestWriterInterleaveZeroIsDefault(t *testing.T) {
	for _, f := range []Format{D64, D71, D81} {
		a, _ := New(Options{Name: "x", Format: f})
		b, _ := New(Options{Name: "x", Format: f, Interleave: 0})
		for _, w := range []*Writer{a, b} {
			_ = w.AddInterleave("a", PRG, make([]byte, 254*30), 0)
		}
		ia, _ := a.Image()
		ib, _ := b.Image()
		c, _ := New(Options{Name: "x", Format: f})
		_ = c.Add("a", PRG, make([]byte, 254*30))
		ic, _ := c.Image()
		if string(ia) != string(ic) || string(ib) != string(ic) {
			t.Errorf("%v: interleave 0 changes the image", f)
		}
	}
}

func TestWriterInterleaveRange(t *testing.T) {
	for _, c := range []struct {
		f  Format
		ok int
		no int
	}{{D64, 16, 17}, {D71, 16, 17}, {D81, 39, 40}} {
		if _, err := New(Options{Name: "x", Format: c.f, Interleave: c.ok}); err != nil {
			t.Errorf("%v %d: %v", c.f, c.ok, err)
		}
		for _, n := range []int{c.no, -1} {
			if _, err := New(Options{Name: "x", Format: c.f, Interleave: n}); !errors.Is(err, ErrBadInterleave) {
				t.Errorf("%v disk %d: %v", c.f, n, err)
			}
			w, _ := New(Options{Name: "x", Format: c.f})
			if err := w.AddInterleave("a", PRG, nil, n); !errors.Is(err, ErrBadInterleave) {
				t.Errorf("%v file %d: %v", c.f, n, err)
			}
		}
	}
}
