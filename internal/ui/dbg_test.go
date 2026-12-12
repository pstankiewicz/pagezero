package ui

import (
	"image"
	"testing"
	"gioui.org/io/pointer"
)

func TestDbgBar(t *testing.T) {
	r := newDockRig(t, image.Pt(1400, 900))
	x := r.s.mainOrg.X+300
	for y := 560; y < 660; y += 2 {
		r.mouse(pointer.Move, x, y)
		r.mouse(pointer.Press, x, y)
		if r.s.dbg.bar.active {
			t.Logf("hit at %d", y)
			break
		}
		r.mouse(pointer.Release, x, y)
	}
}
