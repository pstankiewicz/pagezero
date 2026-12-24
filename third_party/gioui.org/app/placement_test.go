// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"image"
	"testing"

	"gioui.org/unit"
)

// The Position option is kept apart from the reported configuration: a
// window that was not given one has no position, and a later option list
// keeps it (PageZero patch).
func TestPositionOption(t *testing.T) {
	var cnf Config
	cnf.apply(unit.Metric{PxPerDp: 2}, []Option{Size(800, 600)})
	if cnf.positioned {
		t.Fatal("positioned without the option")
	}
	cnf.apply(unit.Metric{PxPerDp: 2}, []Option{Position(-1920, -40), Maximized.Option()})
	if !cnf.positioned || cnf.position != image.Pt(-1920, -40) || cnf.Mode != Maximized || cnf.Size != image.Pt(1600, 1200) {
		t.Fatalf("got %+v", cnf)
	}
	var w Window
	if _, ok := w.Placement(); ok {
		t.Fatal("a window that does not exist has a placement")
	}
}
