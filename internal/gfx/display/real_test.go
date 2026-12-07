package display

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/gfxfile"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// The displayer tests run the programs in a real VICE (x64sc, PAL) and
// compare what its screen shows with the picture the editor renders:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/gfx/display/ -run Real -v
//
// Sound is the dummy device and the binary monitor listens on 127.0.0.1
// (vice.Launch). The pictures are synthetic.

func realConfig(t *testing.T) vice.Config {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	return vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second}
}

// run is a program running in VICE.
type run struct {
	t   *testing.T
	s   *vice.Session
	ids map[string]uint8 // register ids by name
}

func startPRG(t *testing.T, cfg vice.Config, prg []byte) *run {
	t.Helper()
	path := filepath.Join(t.TempDir(), "display.prg")
	if err := os.WriteFile(path, prg, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })
	r := &run{t: t, s: s, ids: map[string]uint8{}}
	meta, err := s.Client().RegistersAvailable(r.ctx(), binmon.MemMain)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range meta {
		r.ids[m.Name] = m.ID
	}
	return r
}

func (r *run) ctx() context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	r.t.Cleanup(cancel)
	return ctx
}

// at stops the program n times when it is about to execute addr, and calls
// fn while it is stopped.
func (r *run) at(addr int, n int, fn func(i int)) {
	r.t.Helper()
	c := r.s.Client()
	cp, err := c.CheckpointSet(r.ctx(), binmon.CheckpointSpec{Start: uint16(addr), End: uint16(addr), Op: binmon.OpExec, Stop: true, Enabled: true})
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = c.CheckpointDelete(r.ctx(), cp.Number) }()
	// Every monitor command stops the CPU until it is resumed.
	if err := c.Resume(r.ctx()); err != nil {
		r.t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		r.waitStop(addr)
		fn(i)
		if err := c.Resume(r.ctx()); err != nil {
			r.t.Fatal(err)
		}
	}
}

func (r *run) waitStop(addr int) {
	r.t.Helper()
	deadline := time.After(90 * time.Second)
	for {
		select {
		case m := <-r.s.Client().Events():
			ev, err := binmon.DecodeEvent(m)
			if err != nil {
				r.t.Fatal(err)
			}
			if os.Getenv("PZ_DEBUG") != "" {
				fmt.Printf("event %T %+v\n", ev, ev)
			}
			if st, ok := ev.(binmon.Stopped); ok && int(st.PC) == addr {
				return
			}
		case <-deadline:
			r.t.Fatalf("the program never reached $%04X", addr)
		}
	}
}

// reg reads a register of the stopped CPU (LIN, CYC, ...).
func (r *run) reg(name string) int {
	r.t.Helper()
	vals, err := r.s.Client().Registers(r.ctx(), binmon.MemMain)
	if err != nil {
		r.t.Fatal(err)
	}
	id, ok := r.ids[name]
	if !ok {
		r.t.Fatalf("VICE has no register %s", name)
	}
	for _, v := range vals {
		if v.ID == id {
			return int(v.Value)
		}
	}
	r.t.Fatalf("register %s not sent", name)
	return 0
}

func (r *run) peek(addr int) byte {
	r.t.Helper()
	b, err := r.s.Client().MemoryGet(r.ctx(), binmon.MemoryRange{Space: binmon.MemMain, Start: uint16(addr), End: uint16(addr)})
	if err != nil {
		r.t.Fatal(err)
	}
	return b[0]
}

// screenshot is what VICE shows: the 8-bit VIC colour indexes of the frame
// and where the 320x200 picture area starts in it.
type screenshot struct {
	w, h   int
	px     []byte
	x0, y0 int // top left of the 320x200 area
}

// grab takes the screen. VICE 3.10 reports the 320x200 area one row lower
// than its buffer holds it: row InnerY-1 is raster line 51. TestRealFLI's
// "origin" case checks this on a plain bitmap.
func (r *run) grab() *screenshot {
	r.t.Helper()
	d, err := r.s.Client().DisplayGet(r.ctx(), true)
	if err != nil {
		r.t.Fatal(err)
	}
	if d.BitsPerPixel != 8 || d.InnerWidth != 320 || d.InnerHeight != 200 || d.InnerY < 1 {
		r.t.Fatalf("unexpected display: %dx%d inner %d,%d %dx%d at %d bit", d.DebugWidth, d.DebugHeight, d.InnerX, d.InnerY, d.InnerWidth, d.InnerHeight, d.BitsPerPixel)
	}
	return &screenshot{w: int(d.DebugWidth), h: int(d.DebugHeight), px: d.Pixels, x0: int(d.InnerX), y0: int(d.InnerY) - 1}
}

// at returns the colour at (x, y) of the 320x200 area.
func (s *screenshot) at(x, y int) int { return int(s.px[(s.y0+y)*s.w+s.x0+x]) & 15 }

// diff compares the 320x200 area with the expected colours and describes
// the first mismatching rows.
func (s *screenshot) diff(want []uint8) (int, string) {
	total, rows := 0, ""
	for y := 0; y < 200; y++ {
		n, first := 0, -1
		for x := 0; x < 320; x++ {
			if s.at(x, y) != int(want[y*320+x]) {
				n++
				if first < 0 {
					first = x
				}
			}
		}
		if n > 0 && len(rows) < 400 {
			rows += fmt.Sprintf(" row %d: %d px from x=%d (got %d want %d);", y, n, first, s.at(first, y), want[y*320+first])
		}
		total += n
	}
	return total, rows
}

// TestRealFLI shows synthetic pictures of every FLI mode with their
// displayers and checks that VICE shows exactly what Render returns.
func TestRealFLI(t *testing.T) {
	cfg := realConfig(t)
	t.Run("origin", func(t *testing.T) {
		// A plain hires bitmap without FLI, in the same bank, proves where
		// the picture sits in the screen grab.
		prg, loop, want := plainBitmapPRG(t)
		r := startPRG(t, cfg, prg)
		r.at(loop, 1, func(int) {})
		if err := r.s.Client().Resume(r.ctx()); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second) // a few whole frames
		if n, rows := r.grab().diff(want); n != 0 {
			t.Fatalf("plain bitmap: %d pixels differ:%s", n, rows)
		}
	})
	for _, tc := range fliCases() {
		t.Run(tc.name, func(t *testing.T) { checkFLIInVICE(t, cfg, tc.m) })
	}
}

// checkFLIInVICE runs the displayer of m and compares every frame with
// Render.
func checkFLIInVICE(t *testing.T, cfg vice.Config, m *gfx.FLI) {
	prg, labels, err := fliProgram(m, 0)
	if err != nil {
		t.Fatal(err)
	}
	r := startPRG(t, cfg, prg)
	seen := map[int]bool{}
	// Stopped at the interrupt, the screen holds the whole frame just
	// shown, and "frame" still says which one it was.
	r.at(labels["irq"], 6, func(i int) {
		if i < 2 {
			return // the first frames are not the picture yet
		}
		f := int(r.peek(2))
		if f >= m.Frames() {
			t.Fatalf("frame %d", f)
		}
		seen[f] = true
		if n, rows := r.grab().diff(m.Render(f)); n != 0 {
			t.Errorf("frame %d: %d pixels differ:%s", f, n, rows)
		}
	})
	if len(seen) != m.Frames() {
		t.Errorf("saw frames %v of %d", seen, m.Frames())
	}
}

// TestRealSamples shows the pictures of the editors' files in a folder the
// user names (PAGEZERO_GFX_SAMPLES; never in the repository) with their
// displayers and compares VICE's screen with Render.
func TestRealSamples(t *testing.T) {
	cfg := realConfig(t)
	dir := os.Getenv("PAGEZERO_GFX_SAMPLES")
	if dir == "" {
		t.Skip("set PAGEZERO_GFX_SAMPLES to a folder of sample pictures")
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil || len(b) > gfxfile.MaxInput {
			continue
		}
		name := e.Name()
		if e := strings.ToLower(filepath.Ext(name)); e == ".nuf" || e == ".nup" {
			t.Run(name, func(t *testing.T) {
				n, err := gfxfile.ReadNUFLI(b)
				if err != nil {
					t.Fatal(err)
				}
				prg, err := NUFLI(n)
				if err != nil {
					t.Fatal(err)
				}
				r := startPRG(t, cfg, prg)
				if err := r.s.Client().Resume(r.ctx()); err != nil {
					t.Fatal(err)
				}
				time.Sleep(4 * time.Second)
				if n2, rows := r.grab().diff(n.Render()); n2 != 0 {
					t.Errorf("%d pixels differ:%s", n2, rows)
				}
			})
			continue
		}
		format, ok := gfxfile.DetectFLI(name, b)
		if !ok {
			continue
		}
		t.Run(name, func(t *testing.T) {
			m, err := gfxfile.ReadFLIFile(b, format)
			if err != nil {
				t.Fatal(err)
			}
			checkFLIInVICE(t, cfg, m)
		})
	}
}

// TestRealFLITiming checks the cycles the line code runs in, on many frames:
// they must not move with the phase the interrupt came in. A checkpoint on
// an instruction the bad line stops reports the cycle the CPU tried to
// fetch it in; VICE's CYC counts from 0, so CYC 13 is cycle 14.
func TestRealFLITiming(t *testing.T) {
	cfg := realConfig(t)
	m := syntheticFLI(gfx.IFLI, true)
	prg, labels, err := fliProgram(m, 0)
	if err != nil {
		t.Fatal(err)
	}
	r := startPRG(t, cfg, prg)
	entry := map[int]bool{}
	r.at(labels["irq"], 12, func(int) { entry[r.reg("CYC")] = true })
	t.Logf("interrupt entry cycles (from 0): %v", entry)
	for c := range entry {
		if c+1 < fliIRQEntry || c+1 > fliIRQEntry+2 {
			t.Errorf("the interrupt started in cycle %d", c+1)
		}
	}
	if len(entry) < 2 {
		t.Errorf("the interrupt came in %d phase only: the jitter was not tried", len(entry))
	}
	for _, tc := range []struct {
		label    string
		lin, cyc int
	}{
		// ln1 is fetched in cycle 12-14 depending on the jitter and then
		// stopped until 55; ln2 shows that it ran from 55 on every frame.
		{"ln2", 52, 14}, // after the $D011 write in cycle 14 (CYC 13)
		{"ln100", 150, 14},
		{"ln196", 246, 14},
		{"done", 250, 3}, // after the last background write
	} {
		got := map[[2]int]bool{}
		r.at(labels[tc.label], 9, func(int) { got[[2]int{r.reg("LIN"), r.reg("CYC")}] = true })
		if len(got) != 1 || !got[[2]int{tc.lin, tc.cyc}] {
			t.Errorf("%s ran in (line, cycle from 0) %v, want %d/%d", tc.label, got, tc.lin, tc.cyc)
		}
	}
}
