package encyclopedia_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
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

// sample stops n times at addr and returns the raster line and cycle of
// each stop as "line:cycle".
func sample(t *testing.T, exe, prg string, addr uint16, n int) []string {
	cfg := vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: t.TempDir()}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{Path: prg})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	time.Sleep(4 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c := s.Client()
	meta, _ := c.RegistersAvailable(ctx, binmon.MemMain)
	ids := map[uint8]string{}
	for _, m := range meta {
		ids[m.ID] = m.Name
	}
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
				out = append(out, fmt.Sprintf("%d:%d", lin, cyc))
				_ = c.Resume(ctx)
			}
		case <-ctx.Done():
			t.Fatal("timeout")
		}
	}
	return out
}
