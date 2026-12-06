package sid

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// vsidExe is VICE's vsid next to x64sc (viceExe).
func vsidExe(t *testing.T) string {
	t.Helper()
	name := "vsid"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	exe := filepath.Join(filepath.Dir(viceExe(t)), name)
	if _, err := os.Stat(exe); err != nil {
		t.Skipf("no vsid next to x64sc: %v", err)
	}
	return exe
}

// vsidWrites plays a PSID file in vsid for the given cycles and returns its
// SID writes, from the dump sound device (a line per write: the cycles since
// the previous one, the register, the value). The first write's cycle is
// its distance from vsid's start.
func vsidWrites(t *testing.T, raw []byte, cycles int) []traceWrite {
	t.Helper()
	exe := vsidExe(t)
	dir := t.TempDir()
	tune, dump := filepath.Join(dir, "probe.sid"), filepath.Join(dir, "sid.dump")
	if err := os.WriteFile(tune, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	// The dump device, not dummy: it records the writes. vsid ends with
	// an error status at the cycle limit.
	cmd := exec.CommandContext(ctx, exe, "-console", "-sounddev", "dump", "-soundarg", dump,
		"-limitcycles", strconv.Itoa(cycles), tune)
	_ = cmd.Run()
	if ctx.Err() != nil {
		t.Fatal("vsid did not stop at the cycle limit")
	}
	f, err := os.Open(dump)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []traceWrite
	var clk uint64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) != 3 || len(out) >= 1<<20 {
			t.Fatalf("vsid dump line %d: %q", len(out)+1, sc.Text())
		}
		d, err1 := strconv.ParseUint(fields[0], 10, 32)
		reg, err2 := strconv.ParseUint(fields[1], 10, 5)
		val, err3 := strconv.ParseUint(fields[2], 10, 8)
		if err1 != nil || err2 != nil || err3 != nil {
			t.Fatalf("vsid dump line %d: %q", len(out)+1, sc.Text())
		}
		clk += d
		out = append(out, traceWrite{reg: byte(reg), val: byte(val), cycle: clk})
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestVsidPSIDVIC plays a PSID tune in vsid and in the engine. Init stores
// what it reads of the VIC, the port and CIA 1 in SID registers, then runs a
// loop of 13 cycles that stores $D012 for about 1.4 frames: the screen is on
// as the driver of vsid (and of libsidplayfp) leaves it, $D011 = $1B, so
// badlines stall the loop by 40 to 43 cycles. The two need not start at the
// same raster position, so the stalls are compared by the raster line read
// after them, which has to be a badline in both.
func TestVsidPSIDVIC(t *testing.T) {
	for _, ntsc := range []bool{false, true} {
		name := "PAL"
		if ntsc {
			name = "NTSC"
		}
		t.Run(name, func(t *testing.T) {
			var code []byte
			reads := []uint16{0xD011, 0xD016, 0xD018, 0xD020, 0xD021, 0xD01A, 0x0001, 0xDC0E, 0xD015}
			for i, a := range reads {
				code = cat(code, ldaAbs(a), sta(0xD400+uint16(i)))
			}
			code = cat(code, []byte{0xA0, 0x08}, ldx(0)) // LDY #8 LDX #0
			loop := len(code)
			code = cat(code, ldaAbs(0xD012), sta(0xD40A))
			code = append(code, 0xCA, 0xD0, byte(loop-(len(code)+3))) // DEX BNE loop
			code = append(code, 0x88, 0xD0, byte(loop-(len(code)+3))) // DEY BNE loop
			code = cat(code, lda(0x0F), sta(0xD418), rts())
			raw := psidProbeImage(code, rts(), ntsc)

			got := vsidWrites(t, raw, 200000)
			_, eng, err := engineTraceErr(t, raw, 1, 3, nil)
			if err != nil {
				t.Fatal(err)
			}
			first := func(w []traceWrite, reg byte) (byte, bool) {
				for _, x := range w {
					if x.reg == reg {
						return x.val, true
					}
				}
				return 0, false
			}
			for i, a := range reads {
				v, ok1 := first(got, byte(i))
				e, ok2 := first(eng, byte(i))
				switch {
				case !ok1 || !ok2:
					t.Fatalf("$%04X: no store (vsid %v, engine %v)", a, ok1, ok2)
				case a == 0xDC0E && v != e:
					// The engine's CIA 1 timer runs for a VBI tune; vsid's
					// driver leaves it stopped.
					t.Logf("$DC0E: vsid $%02X, engine $%02X (known difference)", v, e)
				case v != e:
					t.Errorf("$%04X: vsid $%02X, engine $%02X", a, v, e)
				}
			}
			if v, _ := first(eng, 0); v != 0x1B {
				t.Errorf("$D011 is $%02X in init, want $1B", v)
			}
			stalls := func(w []traceWrite) map[byte]bool {
				lines := map[byte]bool{}
				var prev uint64
				n := 0
				for _, x := range w {
					if x.reg != 0x0A {
						continue
					}
					if n > 0 {
						if d := int64(x.cycle) - int64(prev) - 13; d >= 40 && d <= 43 {
							lines[x.val] = true
						} else if d != 0 && d != 4 { // 4: the outer loop
							t.Errorf("a stall of %d cycles before line %d", d, x.val)
						}
					}
					prev = x.cycle
					n++
				}
				if n != 2048 {
					t.Errorf("%d loop stores, want 2048", n)
				}
				return lines
			}
			sv, se := stalls(got), stalls(eng)
			if len(sv) < 20 {
				t.Fatalf("only %d badlines in vsid", len(sv))
			}
			for l := range sv {
				if l&7 != 3 || l < 0x30 || l > 0xF7 {
					t.Errorf("vsid: a stall before line %d, not a badline", l)
				}
				if !se[l] {
					t.Errorf("line %d: a badline in vsid, not in the engine", l)
				}
			}
			for l := range se {
				if !sv[l] {
					t.Errorf("line %d: a badline in the engine, not in vsid", l)
				}
			}
		})
	}
}
