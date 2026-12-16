package vicii

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// The comparison with real VICE. A test starts x64sc with the dummy sound
// device, runs a probe program (probe_test.go) and reads its tables from RAM
// through the binary monitor; the same program runs on the model and the
// tables must agree. They are opt in: PAGEZERO_VICE_TESTS=1 and x64sc on PATH.

func viceExe(t testing.TB) string {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, _ = filepath.Abs(exe)
	return exe
}

// viceSession is a running VICE with a program loaded.
type viceSession struct {
	t   testing.TB
	s   *vice.Session
	ctx context.Context
}

func startVICE(t testing.TB, v Variant, prg []byte) *viceSession {
	t.Helper()
	exe := viceExe(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "probe.prg")
	if err := os.WriteFile(path, prg, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: dir}
	if v == NTSC {
		cfg.Video = vice.NTSC
	}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Stop() })
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	t.Cleanup(cancel)
	if err := s.Client().Autostart(ctx, path, true); err != nil {
		t.Fatal(err)
	}
	return &viceSession{t: t, s: s, ctx: ctx}
}

func (v *viceSession) mem(start, end uint16) []byte {
	v.t.Helper()
	b, err := v.s.Client().MemoryGet(v.ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: start, End: end})
	if err != nil {
		v.t.Fatal(err)
	}
	return b
}

// waitFlag waits until the byte at addr is 1.
func (v *viceSession) waitFlag(addr uint16, within time.Duration) {
	v.t.Helper()
	end := time.Now().Add(within)
	time.Sleep(3 * time.Second) // VICE boots and loads the program
	for time.Now().Before(end) {
		if v.mem(addr, addr)[0] == 1 {
			return
		}
		// A monitor command stops the emulation: let it run on.
		if err := v.s.Client().Resume(v.ctx); err != nil {
			v.t.Fatal(err)
		}
		time.Sleep(time.Second)
	}
	v.t.Fatalf("VICE did not set $%04X in %v", addr, within)
}

// probeVICE runs the probe program on real VICE and returns its tables.
func probeVICE(t testing.TB, v Variant, src string) probeResult {
	t.Helper()
	prg, _ := assemble(t, src)
	vs := startVICE(t, v, prg)
	vs.waitFlag(probeDone, 60*time.Second)
	res := vs.mem(probeRes, probeRes+8*probeSamples-1)
	var r probeResult
	for i := 0; i < 8; i++ {
		copy(r.Raw[i][:], res[i*probeSamples:])
	}
	return r
}

// compareProbe runs a probe on the model and on VICE and reports the
// differences of the timer differences.
func compareProbe(t *testing.T, v Variant, src string) (model, real probeResult) {
	return compareProbeAs(t, v, src, false)
}

// compareProbeAs compares the tables as they are (raw) or as timer differences.
func compareProbeAs(t *testing.T, v Variant, src string, raw bool) (model, real probeResult) {
	t.Helper()
	model = probeModel(t, v, src, 16)
	real = probeVICE(t, v, src)
	bad := 0
	for i := 0; i < 8; i++ {
		var dm, dr [probeSamples - 1]int
		if raw {
			for j := range dm {
				dm[j], dr[j] = int(model.Raw[i][j]), int(real.Raw[i][j])
			}
		} else {
			dm, dr = model.Diff(i), real.Diff(i)
		}
		if dm != dr {
			bad++
			t.Errorf("trial %d (body at %v in the model)\n model %v\n  VICE %v", i, model.At[i], dm, dr)
		}
	}
	if bad == 0 {
		t.Logf("%v: all 8 trials agree", v)
	}
	return
}

func TestVICEBadline(t *testing.T) {
	for _, v := range []Variant{PAL, NTSC} {
		t.Run(v.String(), func(t *testing.T) {
			setup := "        lda #$1c\n        sta $d011\n"
			compareProbe(t, v, probeSourcePre(49, stableDelay(v), stablePre(v), setup, repeat(sample, probeSamples)))
		})
	}
}

// stableDelay is the delay loop length that makes the interrupt chain of the
// probe jitter free (found with TestProbeStableScan).
func stableDelay(v Variant) int { return 8 }

// stablePre is the number of NOPs in front of that loop (NTSC needs one).
func stablePre(v Variant) int {
	if v == NTSC {
		return 1
	}
	return 0
}

// spriteSetup turns on the sprites of mask with their Y at line y.
func spriteSetup(mask byte, y int) string {
	s := "        lda #$18\n        sta $d011\n"
	for n := 0; n < 8; n++ {
		s += fmtLine("        lda #%d\n        sta $d0%02x\n", y, 1+2*n)
	}
	s += fmtLine("        lda #$%02x\n        sta $d015\n", mask)
	return s
}

func TestVICESprites(t *testing.T) {
	for _, v := range []Variant{PAL, NTSC} {
		for _, mask := range []byte{0xFF, 0x01, 0x04, 0x05, 0x18, 0x81, 0x24} {
			t.Run(fmtLine("%v/%02x", v, mask), func(t *testing.T) {
				compareProbe(t, v, probeSourcePre(49, stableDelay(v), stablePre(v), spriteSetup(mask, 52), repeat(sample, probeSamples)))
			})
		}
	}
}

// The raster register: when does $D012 change, and when is the raster
// interrupt flag set. A sampler reads the register every 11 cycles.
// noBadline sets YSCROLL to 0 so that line 51, where the probe's stable code
// runs, is no bad line.
const noBadline = "        lda #$18\n        sta $d011\n"

func TestVICERasterRegister(t *testing.T) {
	for _, v := range []Variant{PAL, NTSC} {
		t.Run(v.String(), func(t *testing.T) {
			body := repeat("        lda $d012\n        sta RES,y\n        iny\n", probeSamples)
			compareProbeAs(t, v, probeSourcePre(49, stableDelay(v), stablePre(v), noBadline, body), true)
		})
	}
}

func TestVICERasterFlag(t *testing.T) {
	for _, v := range []Variant{PAL, NTSC} {
		t.Run(v.String(), func(t *testing.T) {
			// The compare moves to line 53 before the sampling starts; the
			// interrupt is on but the handler runs with I set, so only the
			// flag shows.
			body := "        lda #$ff\n        sta $d019\n        lda #53\n        sta $d012\n" + repeat("        lda $d019\n        sta RES,y\n        iny\n", probeSamples)
			compareProbeAs(t, v, probeSourcePre(49, stableDelay(v), stablePre(v), noBadline, body), true)
		})
	}
}

// A bad line made in the middle of a line by a write of YSCROLL (the DMA delay
// of Bauer 3.14.6): the CPU is held from the next cycle on.
func TestVICEDMADelay(t *testing.T) {
	for _, v := range []Variant{PAL, NTSC} {
		t.Run(v.String(), func(t *testing.T) {
			setup := "        lda #$18\n        sta $d011\n"
			body := sample + "        ldx #6\ndly     dex\n        bne dly\n        lda #$1c\n        sta $d011\n" + repeat(sample, probeSamples) + "        lda #$18\n        sta $d011\n"
			compareProbe(t, v, probeSourcePre(49, stableDelay(v), stablePre(v), setup, body))
		})
	}
}
