package gfxed

import (
	"testing"

	"pagezero/internal/theme"
)

// The scroll mark of the tile/map bars reads on the surfaces it sits on in
// every theme (B31-P2).
func TestBarsScrollMarkContrast(t *testing.T) {
	defer theme.Use(nil)
	for _, th := range theme.All() {
		theme.Use(th)
		c := barsMarkColour()
		if r := theme.Contrast(c, th.Base); r < 3 {
			t.Errorf("%s: mark on Base %.2f", th.ID, r)
		}
		if r := theme.Contrast(c, th.Chrome); r < 3 {
			t.Errorf("%s: mark on Chrome %.2f", th.ID, r)
		}
	}
}
