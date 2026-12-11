package main

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func near(a, b pt) bool { return math.Abs(a.X-b.X) < 1e-6 && math.Abs(a.Y-b.Y) < 1e-6 }

func TestParsePathCommands(t *testing.T) {
	segs, err := parsePath("M2 3h4v5l-1-1H1V0zm1 1 2 2c1 1 2 2 3 3s1 1 2 2q1 0 1 1t1 1")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	var ends []pt
	for _, s := range segs {
		got = append(got, string(s.op))
		if len(s.pts) > 0 {
			ends = append(ends, s.pts[len(s.pts)-1])
		}
	}
	if strings.Join(got, "") != "MLLLLLZMLCCQQ" {
		t.Fatalf("ops %s", strings.Join(got, ""))
	}
	want := []pt{{2, 3}, {6, 3}, {6, 8}, {5, 7}, {1, 7}, {1, 0}, {3, 4}, {5, 6}, {8, 9}, {10, 11}, {11, 12}, {12, 13}}
	for i, w := range want {
		if !near(ends[i], w) {
			t.Errorf("end %d = %v, want %v", i, ends[i], w)
		}
	}
	// S reflects the last control point: (8,9) - (7,8) gives (9,10).
	if c := segs[10].pts[0]; !near(c, pt{9, 10}) {
		t.Errorf("reflected control %v", c)
	}
}

func TestNumbersWithoutSeparators(t *testing.T) {
	v, err := numbers("1.5.5-2e1 3")
	if err != nil || len(v) != 4 || v[0] != 1.5 || v[1] != 0.5 || v[2] != -20 || v[3] != 3 {
		t.Fatalf("%v %v", v, err)
	}
	// Arc flags glued to the next number.
	segs, err := parsePath("M0 0a1 1 0 011 1")
	if err != nil || len(segs) < 2 || !near(segs[len(segs)-1].pts[2], pt{1, 1}) {
		t.Fatalf("%v %v", segs, err)
	}
}

// A half circle from (0,0) to (2,0) with radius 1 passes through (1,-1) or
// (1,1) depending on the sweep flag, and every cubic's points are on the
// circle at its ends.
func TestArc(t *testing.T) {
	for _, c := range []struct {
		sweep bool
		mid   float64
	}{{true, -1}, {false, 1}} {
		segs := arc(pt{0, 0}, pt{2, 0}, 1, 1, 0, false, c.sweep)
		if len(segs) != 2 {
			t.Fatalf("%d segments", len(segs))
		}
		if m := segs[0].pts[2]; !near(m, pt{1, c.mid}) {
			t.Errorf("sweep %v: middle %v", c.sweep, m)
		}
		if e := segs[1].pts[2]; !near(e, pt{2, 0}) {
			t.Errorf("end %v", e)
		}
	}
	// A radius too small is scaled up (SVG spec): still ends at p1.
	segs := arc(pt{0, 0}, pt{10, 0}, 1, 1, 0, false, true)
	if e := segs[len(segs)-1].pts[2]; !near(e, pt{10, 0}) {
		t.Errorf("end %v", e)
	}
}

func TestShapes(t *testing.T) {
	src := `<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="10"/><rect x="2" y="3" width="20" height="14" rx="2"/>` +
		`<line x1="8" x2="16" y1="21" y2="21"/><polyline points="1 2 3 4 5 6"/><path d="M1 1h2" fill="currentColor"/></svg>`
	sh, err := parseSVG(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(sh) != 5 || !sh[4].fill || sh[0].fill {
		t.Fatalf("%d shapes", len(sh))
	}
	if _, err := parseSVG(strings.NewReader(`<svg viewBox="0 0 16 16"></svg>`)); err == nil {
		t.Fatal("another view box accepted")
	}
	if _, err := parseSVG(strings.NewReader(`<svg viewBox="0 0 24 24"><text>x</text></svg>`)); err == nil {
		t.Fatal("unknown element accepted")
	}
}

func TestParseList(t *testing.T) {
	l, err := parseList(strings.NewReader("# c\nplay\n\nx # close\n"))
	if err != nil || strings.Join(l, ",") != "play,x" {
		t.Fatalf("%v %v", l, err)
	}
	for _, bad := range []string{"Play\n", "a/b\n", "x\nx\n", "# none\n"} {
		if _, err := parseList(strings.NewReader(bad)); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// TestRoundTrip regenerates the Go file from the vendored SVG files and
// checks that it is the one in the tree, and that every icon's points stay
// near the 24x24 box.
func TestRoundTrip(t *testing.T) {
	root := filepath.Join("..", "..")
	names, err := readList("icons.txt")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "lucide.go")
	if err := run("", "icons.txt", filepath.Join(root, "third_party", "lucide", "icons"), out); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(out)
	have, err := os.ReadFile(filepath.Join(root, "internal", "ui", "icons", "lucide.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, have) {
		t.Fatal("internal/ui/icons/lucide.go is stale: run go run ./tools/lucide")
	}
	for _, n := range names {
		f, err := os.Open(filepath.Join(root, "third_party", "lucide", "icons", n+".svg"))
		if err != nil {
			t.Fatal(err)
		}
		sh, err := parseSVG(f)
		f.Close()
		if err != nil {
			t.Fatalf("%s: %v", n, err)
		}
		if len(sh) == 0 {
			t.Errorf("%s: no shapes", n)
		}
		for _, s := range sh {
			for _, sg := range s.segs {
				for _, p := range sg.pts {
					if p.X < -1 || p.Y < -1 || p.X > 25 || p.Y > 25 {
						t.Errorf("%s: point %v outside the box", n, p)
					}
				}
			}
		}
	}
}
