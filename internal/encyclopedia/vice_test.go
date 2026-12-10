package encyclopedia_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/gametest"
	"pagezero/internal/settings"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// Opt-in smoke test against a real VICE (PAGEZERO_VICE_TESTS=1, x64sc on
// PATH; sound on the dummy device, the monitor on 127.0.0.1): steps of
// several entries run for a few seconds, then the test reads memory to see
// that each did its job.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/encyclopedia -run VICE -v
func TestStepsRunInVICE(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, _ = filepath.Abs(exe)
	c := catalogue(t)
	cases := []struct {
		id, step string
		addr     uint16
		want     []byte
	}{
		{"screen-clear", "02", 0x0400, []byte{0x51}},
		{"screen-clear", "03", 0x07e7, []byte{0x51}},
		{"multiply", "03", 0x00fd, []byte{0x20, 0x4e}},
		{"division", "02", 0x00fb, []byte{0xe6, 0x1b}},
		{"raster-irq", "02", 0xd01a, []byte{0xf1}}, // raster interrupt on (unused bits read 1)
		{"sprite-basics", "01", 0x07f8, []byte{13, 13}},
		{"charset", "02", 0x3000, []byte{0x3c, 0x42, 0xa5}},
		{"zero-page-smc", "03", 0x3000, []byte{0x3c, 0x66}},
		{"illegal-opcodes", "03", 0x00fb, []byte{5}},
		{"bitmap-plot", "01", 0x2f04, []byte{0xff}},                            // the axis, X 0-7
		{"bitmap-plot", "02", 0x303c, []byte{0xff}},                            // the axis, X 312-319
		{"sid-basics", "01", 0xd404, []byte{0x10}},                             // gate off (the monitor reads the last write)
		{"sid-basics", "02", 0x00fb, []byte{7}},                                // all seven notes played
		{"sid-basics", "03", 0x00fb, []byte{0xff}},                             // the sweep finished
		{"decrunch", "01", 0x0630, []byte{0x2a, 0x20, 0x20, 0x20, 0x05, 0x0e}}, // "*   en"
		{"decrunch", "02", 0x0630, []byte{0x2a, 0x20, 0x20, 0x20, 0x05, 0x0e}},
		{"decrunch", "02", 0x06a7, []byte{0x2a}}, // the last byte
	}
	for _, tc := range cases {
		t.Run(tc.id+"/"+tc.step, func(t *testing.T) {
			e := c.Get(tc.id)
			if e == nil {
				t.Fatalf("no entry %s", tc.id)
			}
			p := extractStep(t, e, tc.step)
			res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
				Settings: settings.Default(), Compilers: builtin.Compilers(),
			})
			if err != nil || !res.OK {
				t.Fatalf("build: %v %+v", err, res)
			}
			cfg := vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: t.TempDir()}
			s, err := vice.Launch(context.Background(), cfg, vice.Program{Path: res.Output})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Stop()
			time.Sleep(6 * time.Second)
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			got, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: tc.addr, End: tc.addr + uint16(len(tc.want)) - 1})
			if err != nil {
				t.Fatal(err)
			}
			for i := range tc.want {
				if i >= len(got) || got[i] != tc.want[i] {
					t.Fatalf("$%04X: % X, want % X", tc.addr, got, tc.want)
				}
			}
		})
	}
}

// The double interrupt is stable: at the label "stable" the raster line and
// cycle are the same in 20 frames, while the main program's instructions of
// 5, 2 and 3 cycles make the first interrupt start at a different cycle
// every frame.
func TestStableRasterInVICE(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	c := catalogue(t)
	for _, tc := range []struct{ id, step, label string }{
		{"stable-raster", "02", "stable"},
		{"raster-bars", "02", "stable"},
		{"raster-bars", "03", "stable"},
	} {
		t.Run(tc.id+"/"+tc.step, func(t *testing.T) {
			p := extractStep(t, c.Get(tc.id), tc.step)
			res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
				Settings: settings.Default(), Compilers: builtin.Compilers(),
			})
			if err != nil || !res.OK {
				t.Fatalf("build: %v", err)
			}
			l, ok := res.Debug.Lookup(tc.label)
			if !ok {
				t.Fatalf("no label %s", tc.label)
			}
			got := sample(t, exe, res.Output, uint16(l.Addr), 20)
			for _, g := range got {
				if g != got[0] {
					t.Fatalf("line:cycle at %s differ between frames: %v", tc.label, got)
				}
			}
			t.Logf("%s at line:cycle %s in 20 frames", tc.label, got[0])
		})
	}
}

// The multiplexer keeps the list order sorted by Y: each time the main
// loop starts a frame (after move and sort), order is a permutation of the
// 16 virtual sprites in Y order, and all eight hardware sprites are on.
func TestMultiplexerInVICE(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	c := catalogue(t)
	for _, step := range []string{"01", "02"} {
		t.Run(step, func(t *testing.T) {
			p := extractStep(t, c.Get("sprite-multiplexer"), step)
			res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
				Settings: settings.Default(), Compilers: builtin.Compilers(),
			})
			if err != nil || !res.OK {
				t.Fatalf("build: %v", err)
			}
			l, ok := res.Debug.Lookup("main")
			if !ok {
				t.Fatal("no label main")
			}
			stops(t, exe, res.Output, uint16(l.Addr), 10, func(ctx context.Context, c *binmon.Client) string {
				m, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0xc000, End: 0xc03f})
				if err != nil || len(m) < 64 {
					t.Fatalf("read: %v", err)
				}
				seen := map[byte]bool{}
				for k := 0; k < 16; k++ {
					v := m[0x30+k]
					if v > 15 || seen[v] {
						t.Fatalf("order % X is not a permutation", m[0x30:0x40])
					}
					seen[v] = true
					if k > 0 && m[v] < m[m[0x30+k-1]] {
						t.Fatalf("order % X is not sorted by Y % X", m[0x30:0x40], m[:16])
					}
				}
				on, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0xd015, End: 0xd015})
				if err != nil || len(on) != 1 || on[0] != 0xff {
					t.Fatalf("$d015 = % X, want FF", on)
				}
				return ""
			})
		})
	}
}

// The double-buffered scroller flips to a complete back buffer: each time
// flip is about to switch screens, the hidden screen holds rows 0-23 of
// the shown one, one character to the left, and the shown screen alternates.
func TestDoubleBufferInVICE(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	p := extractStep(t, catalogue(t).Get("smooth-scroll"), "02")
	res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
		Settings: settings.Default(), Compilers: builtin.Compilers(),
	})
	if err != nil || !res.OK {
		t.Fatalf("build: %v", err)
	}
	l, ok := res.Debug.Lookup("flip")
	if !ok {
		t.Fatal("no label flip")
	}
	fronts := stops(t, exe, res.Output, uint16(l.Addr), 4, func(ctx context.Context, c *binmon.Client) string {
		get := func(lo, hi uint16) []byte {
			m, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: lo, End: hi})
			if err != nil || len(m) != int(hi-lo)+1 {
				t.Fatalf("read $%04X: %v", lo, err)
			}
			return m
		}
		front := get(0xfb, 0xfb)[0]
		shown, back := get(0x0400, 0x07e7), get(0x0c00, 0x0fe7)
		if front == 1 {
			shown, back = back, shown
		}
		for r := 0; r < 24; r++ {
			for col := 0; col < 39; col++ {
				if back[r*40+col] != shown[r*40+col+1] {
					t.Fatalf("front %d: row %d column %d is $%02X, want $%02X", front, r, col, back[r*40+col], shown[r*40+col+1])
				}
			}
		}
		return fmt.Sprint(front)
	})
	for i := 1; i < len(fronts); i++ {
		if fronts[i] == fronts[i-1] {
			t.Fatalf("the shown screen did not alternate: %v", fronts)
		}
	}
}

// The KERNAL steps run from the disk image they build: at finish, step 01
// has loaded "message" to row 10 ($fb = 0) and got error 4 for the missing
// file ($fc); step 02 has saved row 10 and loaded it back to row 12.
func TestKernalFilesInVICE(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	c := catalogue(t)
	for _, step := range []string{"01", "02"} {
		t.Run(step, func(t *testing.T) {
			p := extractStep(t, c.Get("kernal-load-save"), step)
			res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
				Settings: settings.Default(), Compilers: builtin.Compilers(),
			})
			if err != nil || !res.OK {
				t.Fatalf("build: %v", err)
			}
			if filepath.Ext(res.Output) != ".d64" {
				t.Fatalf("output %s, want the disk image", res.Output)
			}
			l, ok := res.Debug.Lookup("finish")
			if !ok {
				t.Fatal("no label finish")
			}
			stops(t, exe, res.Output, uint16(l.Addr), 1, func(ctx context.Context, c *binmon.Client) string {
				st, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0xfb, End: 0xfc})
				if err != nil || len(st) != 2 {
					t.Fatalf("read: %v", err)
				}
				scr, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0x0400, End: 0x07e7})
				if err != nil || len(scr) != 1000 {
					t.Fatalf("read: %v", err)
				}
				row10, row12 := scr[400:440], scr[480:520]
				if st[0] != 0 {
					t.Fatalf("error %d", st[0])
				}
				switch step {
				case "01":
					if st[1] != 4 || row10[2] != 0x0c { // "l" of "loaded"
						t.Fatalf("$fc = %d, row 10 % X", st[1], row10)
					}
				case "02":
					if string(row10) != string(row12) || row10[3] != 0x13 { // "s" of "saved"
						t.Fatalf("row 10 % X, row 12 % X", row10, row12)
					}
				}
				return ""
			})
		})
	}
}

// The fast-loader steps load their 2,000-byte file from the disk image with
// true drive emulation and time it with the time-of-day clock: step 01 with
// the KERNAL, step 02 with its own drive code. Every byte arrives, the fast
// loader is faster, and each measured rate is within 15 % of its evolution
// row's bps=.
func TestFastLoaderTimingInVICE(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	e := catalogue(t).Get("fast-loader")
	rows := map[string]int{}
	for _, r := range e.Evolution {
		rows[r.Step] = r.Rate
	}
	tenths := map[string]int{}
	for _, step := range []string{"01", "02"} {
		p := extractStep(t, e, step)
		res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
			Settings: settings.Default(), Compilers: builtin.Compilers(),
		})
		if err != nil || !res.OK {
			t.Fatalf("step %s: build: %v", step, err)
		}
		if filepath.Ext(res.Output) != ".d64" {
			t.Fatalf("step %s: output %s, want the disk image", step, res.Output)
		}
		l, ok := res.Debug.Lookup("finish")
		if !ok {
			t.Fatalf("step %s: no label finish", step)
		}
		extra := []string{"-drive8truedrive", "-drive8type", "1541"}
		stopsWith(t, exe, res.Output, extra, uint16(l.Addr), 1, func(ctx context.Context, c *binmon.Client) string {
			st, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0xfb, End: 0xfd})
			if err != nil || len(st) != 3 {
				t.Fatalf("read: %v", err)
			}
			data, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0xc000, End: 0xc000 + 1999})
			if err != nil || len(data) != 2000 {
				t.Fatalf("read: %v", err)
			}
			if st[2] != 0 {
				t.Fatalf("step %s: error %d", step, st[2])
			}
			for i, b := range data {
				want := byte(0x55)
				if step == "02" {
					want = byte((i*7 + i>>8) & 0xff)
				}
				if b != want {
					t.Fatalf("step %s: byte %d is $%02X, want $%02X", step, i, b, want)
				}
			}
			if st[0] >= 30 || st[1] > 9 || st[0] == 0 && st[1] == 0 {
				t.Fatalf("step %s: load took %d.%d s", step, st[0], st[1])
			}
			tenths[step] = int(st[0])*10 + int(st[1])
			return ""
		})
		bps := 20000 / tenths[step]
		t.Logf("step %s: 2000 bytes in %d.%d s, %d bytes a second (the row says %d)", step, tenths[step]/10, tenths[step]%10, bps, rows[step])
		if d := bps - rows[step]; rows[step] == 0 || d*100 > 15*rows[step] || -d*100 > 15*rows[step] {
			t.Errorf("step %s: %d bytes a second, the evolution row says bps=%d", step, bps, rows[step])
		}
	}
	if tenths["02"] >= tenths["01"] {
		t.Errorf("the fast loader took %d tenths, the KERNAL %d", tenths["02"], tenths["01"])
	}
}

// The border is opened on time: at the label opened (the store that
// switches to 24 rows) the raster is on line 249 or 250 in 20 frames, after
// the 24-row compare at 247 and before the 25-row one at 251.
func TestOpenBorderInVICE(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	c := catalogue(t)
	for _, step := range []string{"01", "02"} {
		t.Run(step, func(t *testing.T) {
			p := extractStep(t, c.Get("open-border"), step)
			res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
				Settings: settings.Default(), Compilers: builtin.Compilers(),
			})
			if err != nil || !res.OK {
				t.Fatalf("build: %v", err)
			}
			l, ok := res.Debug.Lookup("opened")
			if !ok {
				t.Fatal("no label opened")
			}
			for _, g := range sample(t, exe, res.Output, uint16(l.Addr), 20) {
				if !strings.HasPrefix(g, "249:") && !strings.HasPrefix(g, "250:") {
					t.Fatalf("$d011 written at line:cycle %s", g)
				}
			}
		})
	}
}

// The side borders are open in the band (lines 252-291) and closed above
// it: the write to $d016 lands in the window on every line.
func TestSideBorderInVICE(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	p := extractStep(t, catalogue(t).Get("side-border"), "01")
	res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
		Settings: settings.Default(), Compilers: builtin.Compilers(),
	})
	if err != nil || !res.OK {
		t.Fatalf("build: %v", err)
	}
	got := sideBorders(t, exe, res.Output, []int{240, 255, 270, 285})
	want := []string{"14/14", "6/6", "6/6", "6/6"} // border light blue, background blue
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("left/right border colours on lines 240, 255, 270, 285: %v, want %v", got, want)
	}
}

// Joystick and keyboard. Step 01 runs under the game test driver, which
// writes the joystick state into CIA 1 every frame: right held for 20
// frames moves the ball 20 pixels. Step 02 cannot get a real key press
// through the monitor, so the test latches port B as an output with row 4
// low; every column then reads row 4 as pressed, and the grid must show it.
func TestCIAInputInVICE(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	c := catalogue(t)
	build1 := func(t *testing.T, step string) (string, uint16) {
		p := extractStep(t, c.Get("cia-input"), step)
		res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
			Settings: settings.Default(), Compilers: builtin.Compilers(),
		})
		if err != nil || !res.OK {
			t.Fatalf("build: %v", err)
		}
		l, ok := res.Debug.Lookup("frame")
		if !ok {
			t.Fatal("no label frame")
		}
		return res.Output, uint16(l.Addr)
	}
	t.Run("01", func(t *testing.T) {
		out, _ := build1(t, "01")
		prg, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		entry, err := gametest.Entry(prg)
		if err != nil {
			t.Fatal(err)
		}
		cfg := vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: t.TempDir()}
		s, err := vice.Launch(context.Background(), cfg, vice.Program{})
		if err != nil {
			t.Fatal(err)
		}
		defer s.Stop()
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		d, err := gametest.NewDriver(ctx, s.Client())
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close(ctx)
		if err := d.Boot(ctx, prg, entry); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 10; i++ { // the program starts
			if err := d.NextFrame(ctx); err != nil {
				t.Fatal(err)
			}
		}
		x0, err := d.Read(ctx, 0xfb, 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := d.SetJoy(ctx, 2, 0x08); err != nil { // right
			t.Fatal(err)
		}
		for i := 0; i < 20; i++ {
			if err := d.NextFrame(ctx); err != nil {
				t.Fatal(err)
			}
		}
		x1, err := d.Read(ctx, 0xfb, 1)
		if err != nil {
			t.Fatal(err)
		}
		if moved := int(x1[0]) - int(x0[0]); moved < 19 || moved > 21 {
			t.Fatalf("X went from %d to %d with right held for 20 frames", x0[0], x1[0])
		}
	})
	t.Run("02", func(t *testing.T) {
		prg, frame := build1(t, "02")
		var got []byte
		k := 0
		stops(t, exe, prg, frame, 3, func(ctx context.Context, c *binmon.Client) string {
			k++
			switch k {
			case 1: // port B latched low on row 4, then made an output
				if err := c.MemorySet(ctx, binmon.MemMain, 0, 0xdc01, []byte{0xef}, true); err != nil {
					t.Fatal(err)
				}
				if err := c.MemorySet(ctx, binmon.MemMain, 0, 0xdc03, []byte{0xff}, true); err != nil {
					t.Fatal(err)
				}
			case 3:
				m, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0x0400, End: 0x07e7})
				if err != nil || len(m) != 1000 {
					t.Fatalf("read: %v", err)
				}
				got = m
			}
			return ""
		})
		for col := 0; col < 8; col++ {
			for row := 0; row < 8; row++ {
				want := byte(0x2e)
				if row == 4 {
					want = 0x2a
				}
				if g := got[(row+4)*40+4+2*col]; g != want {
					t.Fatalf("column %d row %d shows $%02X, want $%02X", col, row, g, want)
				}
			}
		}
	})
}

// The splits come on their lines: the store to $d011 at the label switch
// is on line 146 (step 01), and on lines 0, 66 and 226 in turn (step 02).
func TestSplitScreenInVICE(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	c := catalogue(t)
	for _, tc := range []struct {
		step  string
		lines map[string]bool
	}{
		{"01", map[string]bool{"146": true}},
		{"02", map[string]bool{"0": true, "66": true, "226": true}},
	} {
		t.Run(tc.step, func(t *testing.T) {
			p := extractStep(t, c.Get("split-screen"), tc.step)
			res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
				Settings: settings.Default(), Compilers: builtin.Compilers(),
			})
			if err != nil || !res.OK {
				t.Fatalf("build: %v", err)
			}
			l, ok := res.Debug.Lookup("switch")
			if !ok {
				t.Fatal("no label switch")
			}
			seen := map[string]bool{}
			for _, g := range sample(t, exe, res.Output, uint16(l.Addr), 21) {
				line, _, _ := strings.Cut(g, ":")
				if !tc.lines[line] {
					t.Fatalf("$d011 written at line:cycle %s", g)
				}
				seen[line] = true
			}
			if len(seen) != len(tc.lines) {
				t.Fatalf("splits seen on lines %v, want %v", seen, tc.lines)
			}
		})
	}
}

// The multicolour pictures are drawn: at finish the byte of X 8-11, Y 40 is
// $05 (pairs 00 00 01 01) in both steps, and in step 02 the cell's screen
// byte gave white (1) the high nibble.
func TestMulticolorBitmapInVICE(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	c := catalogue(t)
	for _, step := range []string{"01", "02"} {
		t.Run(step, func(t *testing.T) {
			p := extractStep(t, c.Get("multicolor-bitmap"), step)
			res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
				Settings: settings.Default(), Compilers: builtin.Compilers(),
			})
			if err != nil || !res.OK {
				t.Fatalf("build: %v", err)
			}
			l, ok := res.Debug.Lookup("finish")
			if !ok {
				t.Fatal("no label finish")
			}
			stops(t, exe, res.Output, uint16(l.Addr), 1, func(ctx context.Context, c *binmon.Client) string {
				get := func(a uint16) byte {
					m, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: a, End: a})
					if err != nil || len(m) != 1 {
						t.Fatalf("read $%04X: %v", a, err)
					}
					return m[0]
				}
				if b := get(0x2650); b != 0x05 {
					t.Fatalf("$2650 = $%02X, want $05", b)
				}
				if step == "02" {
					if b := get(0x04ca); b != 0x10 {
						t.Fatalf("$04CA = $%02X, want $10", b)
					}
				}
				return ""
			})
		})
	}
}

// FLI gives each line its own colours and the bitmap still goes on line by
// line: on 8 lines in a row, the pixel in the middle of a cell (set in 7 of
// the 8 pattern lines) has 7 different colours and black once, and the
// left pixel (set in 2 of them) shows on exactly 2 lines.
func TestFLIInVICE(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	p := extractStep(t, catalogue(t).Get("fli"), "02")
	res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
		Settings: settings.Default(), Compilers: builtin.Compilers(),
	})
	if err != nil || !res.OK {
		t.Fatalf("build: %v", err)
	}
	px := grab(t, exe, res.Output)
	mid, left := map[byte]bool{}, 0
	black := 0
	for l := 100; l < 108; l++ {
		c := px(l, 10*8+4)
		if c == 0 {
			black++
		} else {
			mid[c] = true
		}
		if px(l, 10*8) != 0 {
			left++
		}
	}
	if len(mid) != 7 || black != 1 || left != 2 {
		t.Fatalf("lines 100-107: middle colours %v and %d black, left pixel on %d lines; want 7 colours, 1 black, 2", mid, black, left)
	}
}

// The players run from the interrupt: after a few seconds, at play, every
// voice has read past its first note and its control register holds its
// waveform (the monitor reads the last write).
func TestMusicPlayerInVICE(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	c := catalogue(t)
	for _, tc := range []struct {
		step  string
		pos   []uint16 // the position of each voice
		ctrl  []uint16 // its control register
		waves []byte
	}{
		{"01", []uint16{0xfb}, []uint16{0xd404}, []byte{0x20}},
		{"02", []uint16{0x02, 0x03, 0x04}, []uint16{0xd404, 0xd40b, 0xd412}, []byte{0x40, 0x20, 0x10}},
	} {
		t.Run(tc.step, func(t *testing.T) {
			p := extractStep(t, c.Get("music-player"), tc.step)
			res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
				Settings: settings.Default(), Compilers: builtin.Compilers(),
			})
			if err != nil || !res.OK {
				t.Fatalf("build: %v", err)
			}
			l, ok := res.Debug.Lookup("play")
			if !ok {
				t.Fatal("no label play")
			}
			stops(t, exe, res.Output, uint16(l.Addr), 1, func(ctx context.Context, c *binmon.Client) string {
				get := func(a uint16) byte {
					m, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: a, End: a})
					if err != nil || len(m) != 1 {
						t.Fatalf("read $%04X: %v", a, err)
					}
					return m[0]
				}
				for v := range tc.pos {
					if p := get(tc.pos[v]); p < 2 {
						t.Fatalf("voice %d at position %d", v+1, p)
					}
					if w := get(tc.ctrl[v]); w&^1 != tc.waves[v] {
						t.Fatalf("voice %d control $%02X, want $%02X with the gate on or off", v+1, w, tc.waves[v])
					}
				}
				return ""
			})
		})
	}
}

// The sine scrollers run: in step 01 the ball's Y is the table entry at its
// X; in step 02 the sprites have taken more letters than the first eight
// (some have wrapped) and sprite 0's Y is the entry at its X plus the phase.
func TestSineScrollerInVICE(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	c := catalogue(t)
	for _, step := range []string{"01", "02"} {
		t.Run(step, func(t *testing.T) {
			p := extractStep(t, c.Get("sine-scroller"), step)
			res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
				Settings: settings.Default(), Compilers: builtin.Compilers(),
			})
			if err != nil || !res.OK {
				t.Fatalf("build: %v", err)
			}
			fr, ok1 := res.Debug.Lookup("frame")
			sine, ok2 := res.Debug.Lookup("sine")
			if !ok1 || !ok2 {
				t.Fatal("no label frame or sine")
			}
			stops(t, exe, res.Output, uint16(fr.Addr), 1, func(ctx context.Context, c *binmon.Client) string {
				get := func(a uint16) byte {
					m, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: a, End: a})
					if err != nil || len(m) != 1 {
						t.Fatalf("read $%04X: %v", a, err)
					}
					return m[0]
				}
				x, y := get(0xd000), get(0xd001)
				idx := x
				if step == "02" {
					// place ran before phase grew by 2 for the next frame
					idx = x + get(0xfc) - 2
					if pos := get(0xfb); pos < 9 {
						t.Fatalf("message position %d: no sprite has wrapped", pos)
					}
				}
				if want := get(uint16(sine.Addr) + uint16(idx)); y != want {
					t.Fatalf("sprite 0 at X %d has Y %d, want %d", x, y, want)
				}
				return ""
			})
		})
	}
}

// grab runs prg in VICE for a few seconds and returns the colour (0-15) of
// a pixel by raster line and X inside the text area (negative or above 319
// for the side borders).
func grab(t *testing.T, exe, prg string) func(line, x int) byte {
	cfg := vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: t.TempDir()}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{Path: prg})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	time.Sleep(4 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	d, err := s.Client().DisplayGet(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	w, h := int(d.DebugWidth), int(d.DebugHeight)
	x0, y0 := int(d.InnerX), int(d.InnerY)-1 // the text area starts on line 51
	return func(line, x int) byte {
		px, py := x0+x, y0+line-51
		if py < 0 || py >= h || px < 0 || px >= w || len(d.Pixels) < w*h {
			t.Fatalf("line %d, x %d is outside the %dx%d picture", line, x, w, h)
		}
		return d.Pixels[py*w+px] & 15
	}
}

// sideBorders runs prg in VICE for a few seconds and returns, for each
// raster line, the colours of one pixel in the left and one in the right
// side border as "left/right" (palette indices 0-15).
func sideBorders(t *testing.T, exe, prg string, lines []int) []string {
	px := grab(t, exe, prg)
	var out []string
	for _, l := range lines {
		out = append(out, fmt.Sprintf("%d/%d", px(l, -16), px(l, 320+16)))
	}
	return out
}

// sample stops n times at addr and returns the raster line and cycle of
// each stop as "line:cycle".
func sample(t *testing.T, exe, prg string, addr uint16, n int) []string {
	var ids map[uint8]string
	return stops(t, exe, prg, addr, n, func(ctx context.Context, c *binmon.Client) string {
		if ids == nil {
			meta, _ := c.RegistersAvailable(ctx, binmon.MemMain)
			ids = map[uint8]string{}
			for _, m := range meta {
				ids[m.ID] = m.Name
			}
		}
		vals, _ := c.Registers(ctx, binmon.MemMain)
		lin, cyc := 0, 0
		for _, v := range vals {
			switch ids[v.ID] {
			case "LIN":
				lin = int(v.Value)
			case "CYC":
				cyc = int(v.Value)
			}
		}
		return fmt.Sprintf("%d:%d", lin, cyc)
	})
}

// stops runs prg in VICE, stops n times when it is about to execute addr
// and returns what fn reports at each stop.
func stops(t *testing.T, exe, prg string, addr uint16, n int, fn func(context.Context, *binmon.Client) string) []string {
	return stopsWith(t, exe, prg, nil, addr, n, fn)
}

// stopsWith is stops with extra VICE options.
func stopsWith(t *testing.T, exe, prg string, extra []string, addr uint16, n int, fn func(context.Context, *binmon.Client) string) []string {
	cfg := vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: t.TempDir(), ExtraArgs: extra}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{Path: prg})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	time.Sleep(4 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c := s.Client()
	if _, err := c.CheckpointSet(ctx, binmon.CheckpointSpec{Start: addr, End: addr, Op: binmon.OpExec, Stop: true, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	var out []string
	_ = c.Resume(ctx)
	for len(out) < n {
		select {
		case m := <-c.Events():
			ev, err := binmon.DecodeEvent(m)
			if err != nil {
				continue
			}
			if st, ok := ev.(binmon.Stopped); ok && st.PC == addr {
				out = append(out, fn(ctx, c))
				_ = c.Resume(ctx)
			}
		case <-ctx.Done():
			t.Fatal("timeout")
		}
	}
	return out
}
