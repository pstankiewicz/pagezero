package icons

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/op"
)

func TestTable(t *testing.T) {
	if len(All()) < 40 {
		t.Fatalf("%d icons", len(All()))
	}
	seen := map[string]bool{}
	for _, ic := range All() {
		n := ic.Name()
		if n == "" || seen[n] {
			t.Fatalf("icon %d: name %q", ic, n)
		}
		seen[n] = true
		if ByName(n) != ic {
			t.Errorf("ByName(%q)", n)
		}
		x0, y0, x1, y1, ok := Bounds(ic)
		if !ok || x1-x0 < 1 && y1-y0 < 1 {
			t.Errorf("%s: empty bounds", n)
		}
		if x0 < -1 || y0 < -1 || x1 > 25 || y1 > 25 {
			t.Errorf("%s: bounds %v %v %v %v", n, x0, y0, x1, y1)
		}
		// The op string and the coordinates agree.
		pts := 0
		for i := 0; i < len(table[ic].ops); i++ {
			pts += pointsOf(table[ic].ops[i])
		}
		if 2*pts != table[ic].n {
			t.Errorf("%s: %d points for %d coordinates", n, pts, table[ic].n)
		}
	}
	for _, need := range []string{"play", "pause", "square", "x", "check", "chevron-right", "search", "settings", "git-branch", "triangle-alert"} {
		if ByName(need) == None {
			t.Errorf("no %s", need)
		}
	}
	if None.Name() != "" || Icon(60000).Name() != "" {
		t.Fatal("bad icon has a name")
	}
}

func TestDraw(t *testing.T) {
	var ops op.Ops
	c := color.NRGBA{R: 0xff, A: 0xff}
	for _, ic := range All() {
		for _, sz := range []int{12, 16, 24, 48} {
			Draw(&ops, ic, image.Rect(3, 4, 3+sz, 4+sz), c)
		}
	}
	Draw(&ops, None, image.Rect(0, 0, 16, 16), c)
	Draw(&ops, X, image.Rectangle{}, c)
}

func BenchmarkDraw(b *testing.B) {
	var ops op.Ops
	c := color.NRGBA{A: 0xff}
	for i := 0; i < b.N; i++ {
		ops.Reset()
		Draw(&ops, Settings, image.Rect(0, 0, 16, 16), c)
	}
}
