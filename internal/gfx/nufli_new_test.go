package gfx

import "testing"

// A new picture shows paper everywhere, and each of its three colours can
// be painted at any pixel of the main area; over the FLI bug cells ink and
// under can be painted too, through the sprites.
func TestNewNUFLI(t *testing.T) {
	const ink, paper, under = 1, 6, 14
	n := NewNUFLI(ink, paper, under)
	for i, c := range n.Render() {
		if c != paper {
			t.Fatalf("pixel (%d,%d) is %d, not paper", i%320, i/320, c)
		}
	}
	for _, y := range []int{0, 1, 2, 7, 127, 128, 167, 168, 198, 199} {
		for _, x := range []int{0, 23, 24, 100, 311, 312, 319} {
			for _, v := range []int{ink, under, paper} {
				if v == under {
					if x >= 312 {
						continue // no sprite under the last cell
					}
					if x < 24 && y&6 != 0 {
						// Ink is the hires sprite here: under needs it
						// cleared and the multicolour sprite set, two
						// sprite edits, which Set does not try.
						continue
					}
					// A sprite bit covers two pixels: the other one must
					// be ink, which the bitmap keeps.
					if err := n.Set(x^1, y, ink); err != nil {
						t.Fatal(err)
					}
				}
				if err := n.Set(x, y, v); err != nil {
					t.Errorf("(%d,%d)=%d: %v", x, y, v, err)
				} else if got := n.At(x, y); got != v {
					t.Errorf("(%d,%d) is %d after setting %d", x, y, got, v)
				}
			}
		}
	}
	c := n.SpriteColours(100)
	if c[0] != ink || c[1] != under || c[6] != under || c[7] != paper || c[8] != under || c[9] != ink {
		t.Errorf("sprite colours %v", c)
	}
	if NUFLIScreen(0) != 0x5C00 || NUFLIScreen(127) != 0x4000 || NUFLIScreen(128) != 0x2000 || NUFLIScreen(168) != 0x2400 {
		t.Error("screen addresses")
	}
}
