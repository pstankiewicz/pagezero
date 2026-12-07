package display

import (
	"math/rand"
	"strings"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/vice"
)

// syntheticNUFLI is a random picture in the layout of gfx.NewNUFLI. busy is
// the chance (0-100) that a colour table entry changes its register, as a
// colour or as a command for the bug sprites' colours.
func syntheticNUFLI(t testing.TB, seed int64, busy int) *gfx.NUFLI {
	t.Helper()
	rng := rand.New(rand.NewSource(seed))
	img := gfx.NewNUFLI(1, 0, 2).Image()
	fill := func(addr, n int) {
		for i := 0; i < n; i++ {
			img[addr-gfx.NUFLILoad+i] = byte(rng.Intn(256))
		}
	}
	for j := 0; j < 8; j++ {
		fill(0x4000+j*0x400, 640)        // colours of lines 0-127
		fill(0x4000+j*0x400+0x280, 5*64) // sprites 1-5
	}
	for q := 0; q < 4; q++ {
		fill(0x2000+q*0x400+0x280, 360) // colours of lines 128-199
		fill(0x2000+q*0x400+0x100, 6*64)
	}
	fill(0x6000, 0x1400) // bitmap of lines 0-127
	fill(0x3400, 0xB40)  // bitmap of lines 128-199
	fill(0x7400, 0x600)  // sprites 6, 7 and 0, top
	fill(0x2000, 0x100)  // sprite 7, bottom
	fill(0x3200, 0x100)  // sprite 0, bottom
	cmds := []byte{0x50, 0x60, 0x70, 0xE0}
	for i, tab := range []int{0x2400, 0x2480, 0x2800, 0x2880, 0x2C00, 0x2C80} {
		cur := img[tab-gfx.NUFLILoad]
		for k := 1; k <= 100; k++ {
			v := cur
			if rng.Intn(100) < busy {
				if rng.Intn(4) == 0 {
					v = cmds[rng.Intn(len(cmds))] | byte(rng.Intn(16))
				} else {
					v = byte(rng.Intn(16))
					cur = v
				}
			}
			if i == 0 && k >= 64 && k < 72 {
				// As in the NUFLI Editor's files: these entries move the
				// sprites ($1x, no colour), which leaves the displayer the
				// time for its own sprite Y writes.
				v = 0x11 + byte(k-64)*2
			}
			img[tab-gfx.NUFLILoad+k] = v
		}
	}
	for _, a := range []int{0x3FF0, 0x3FF1, 0x3FF6, 0x3FF7} {
		img[a-gfx.NUFLILoad] = byte(rng.Intn(16))
	}
	n, err := gfx.NewNUFLIFrom(img)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func nufliCases(t testing.TB) []struct {
	name string
	n    *gfx.NUFLI
} {
	return []struct {
		name string
		n    *gfx.NUFLI
	}{
		{"new", gfx.NewNUFLI(14, 6, 3)},
		{"calm", syntheticNUFLI(t, 1, 20)},
		{"busy", syntheticNUFLI(t, 2, 100)},
		{"half", syntheticNUFLI(t, 4, 50)},
		{"busy2", syntheticNUFLI(t, 5, 100)},
		// Pictures painted with Paint and Write, which change sprite bits
		// and screen colours together.
		{"painted", paintedNUFLI(t, gfx.NewNUFLI(0, 11, 4), 6)},
		{"paintedbusy", paintedNUFLI(t, syntheticNUFLI(t, 2, 100), 7)},
	}
}

// paintedNUFLI paints random pixels and areas on n.
func paintedNUFLI(t testing.TB, n *gfx.NUFLI, seed int64) *gfx.NUFLI {
	rng := rand.New(rand.NewSource(seed))
	painted := 0
	for i := 0; i < 4000; i++ {
		x, y, v := rng.Intn(320), rng.Intn(200), rng.Intn(16)
		if i%2 == 0 {
			v = n.At(x^1, y^1) // a colour that is often there
		}
		if _, err := n.Paint(x, y, v); err == nil {
			painted++
		}
	}
	for i := 0; i < 40; i++ {
		w, h := 2+rng.Intn(16), 2+rng.Intn(16)
		x, y := rng.Intn(320-w), rng.Intn(200-h)
		vals := make([]int, w*h)
		v := n.At(rng.Intn(320), rng.Intn(200))
		for k := range vals {
			vals[k] = v
		}
		if n.Write(x, y, w, h, vals) == nil {
			painted++
		}
	}
	if painted < 2000 {
		t.Fatalf("only %d paints worked", painted)
	}
	return n
}

func TestNUFLIProgram(t *testing.T) {
	for _, tc := range nufliCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			prg, labels, err := nufliProgram(tc.n, 0)
			if err != nil {
				t.Fatal(err)
			}
			if load := int(prg[0]) | int(prg[1])<<8; load != Load {
				t.Fatalf("load address $%04X", load)
			}
			if end := Load + len(prg) - 2; end != gfx.NUFLILoad+gfx.NUFLIImageLen {
				t.Errorf("program ends at $%04X", end)
			}
			t.Logf("code $%04X-$%04X", SysAddr, labels["codeend"])
			img := tc.n.Image()
			got := prg[gfx.NUFLILoad-Load+2:]
			if string(got[:len(img)]) != string(img) {
				t.Error("the picture is not at $2000 as it is")
			}
		})
	}
}

func TestNUFLISource(t *testing.T) {
	src, _, err := nufliSource(syntheticNUFLI(t, 3, 60), 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(src, "crunch") || !strings.Contains(src, "ln199") {
		t.Error("labels missing")
	}
}

// TestRealNUFLI shows synthetic NUFLI pictures with their displayers in
// VICE and checks that every pixel is what Render returns. The picture
// starts in raster line 48, three lines above the usual window.
func TestRealNUFLI(t *testing.T) {
	cfg := realConfig(t)
	for _, tc := range nufliCases(t) {
		t.Run(tc.name, func(t *testing.T) { checkNUFLIInVICE(t, cfg, tc.n) })
	}
}

func checkNUFLIInVICE(t *testing.T, cfg vice.Config, n *gfx.NUFLI) {
	prg, labels, err := nufliProgram(n, 0)
	if err != nil {
		t.Fatal(err)
	}
	r := startPRG(t, cfg, prg)
	want := n.Render()
	r.at(labels["irq"], 5, func(i int) {
		if i < 2 {
			return // the first frames still have the border closed
		}
		s := r.grab()
		s.y0 -= fliFirstLine - nufTop
		if d, rows := s.diff(want); d != 0 {
			t.Errorf("frame %d: %d pixels differ:%s", i, d, rows)
		}
	})
}

// TestRealNUFLITiming checks that the code runs in the cycles the
// generator's model of the bus says, on frames entered in every phase of
// the idle loop. A checkpoint reports the cycle an opcode fetch is first
// tried in, before the VIC-II stops it; VICE's CYC counts from 0.
func TestRealNUFLITiming(t *testing.T) {
	cfg := realConfig(t)
	n := syntheticNUFLI(t, 2, 100)
	prg, labels, err := nufliProgram(n, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, times, err := nufliSource(n, 0)
	if err != nil {
		t.Fatal(err)
	}
	r := startPRG(t, cfg, prg)
	entry := map[int]bool{}
	r.at(labels["irq"], 12, func(int) { entry[r.reg("CYC")+1] = true })
	t.Logf("interrupt entry cycles: %v", entry)
	if len(entry) < 2 {
		t.Errorf("the interrupt came in %d phase only: the jitter was not tried", len(entry))
	}
	for _, name := range []string{"crunch", "border", "ln1", "fli2", "ln3", "ln127", "ln129", "fli198", "ln199", "done"} {
		want, ok := times[name]
		if !ok {
			t.Fatalf("no label %s", name)
		}
		got := map[[2]int]bool{}
		r.at(labels[name], 6, func(int) { got[[2]int{r.reg("LIN"), r.reg("CYC") + 1}] = true })
		if len(got) != 1 || !got[[2]int{want.line, want.cyc}] {
			t.Errorf("%s ran in (line, cycle) %v, want %d/%d", name, got, want.line, want.cyc)
		}
	}
}
