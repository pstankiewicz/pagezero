package sid

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"pagezero/internal/machine"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// A probe of the NMI that a CIA 2 timer makes, run in the model and in a real
// VICE (x64sc) and compared byte for byte (see TestVICECrossNMI). Each variant
// starts timer A of CIA 2 as a one-shot with the force-load bit, enables its
// NMI after g NOPs, runs one instruction in flight, and lets the NMI routine
// record the return address that the NMI pushed (which instruction boundary
// took it), the low byte of a free-running timer of CIA 1 at the routine's
// first read, and how many NMIs came. The routine acknowledges by reading
// $DD0D. Only data invented for the test is in it.

// probeNMILen is the length of the NMI routine in bytes.
const probeNMILen = 34

const (
	probeCur   = 0xC0F0 // PCL, PCH, timer, count, (spare), t0
	probeTable = 0xC200 // 6 bytes per variant
	probeDone  = 0xC0FF
	probeNMI   = 0x0900
	probeScr   = 0xC0F6 // a scratch cell for the instructions in flight
)

type probeVariant struct {
	latch  byte
	gap    int
	flight string
	// tb: the interrupt comes from timer B, which counts the underflows of
	// timer A from 0 (latch 0), so it underflows with the first of them.
	tb bool
}

var probeFlights = map[string][]byte{
	"bit":     {0x2C, 0x0D, 0xDD},                   // BIT $DD0D, 4 cycles, reads the ICR
	"bit-dec": {0x2C, 0x0D, 0xDD, 0xCE, 0xF6, 0xC0}, // the sequence of a real tune
	"nop2":    {0xEA, 0xEA},                         // 2 + 2 cycles
	"inc":     {0xEE, 0xF6, 0xC0},                   // INC abs, 6 cycles
	"lda":     {0xAD, 0xF6, 0xC0},                   // LDA abs, 4 cycles
	"incx":    {0xFE, 0xF6, 0xC0},                   // INC abs,X, 7 cycles
	"zp":      {0xE6, 0xFA},                         // INC zp, 5 cycles
	"lda3":    {0xA5, 0xFA},                         // LDA zp, 3 cycles
	"nop+l3":  {0xEA, 0xA5, 0xFA},                   // NOP, LDA zp
	"dis":     {0xA9, 0x01, 0x8D, 0x0D, 0xDD},       // disable the timer A interrupt
	"nop+dis": {0xEA, 0xA9, 0x01, 0x8D, 0x0D, 0xDD},
	"rd":      {0xAD, 0x0D, 0xDD}, // read the ICR
	"nop+rd":  {0xEA, 0xAD, 0x0D, 0xDD},
	// A taken branch that stays in its page (3 cycles) and one that is not
	// taken (2 cycles). The flags are those of LDA #$81: N set, Z clear.
	"bne":     {0xD0, 0x00},
	"bne2":    {0xD0, 0x00, 0xD0, 0x00},
	"nop+bne": {0xEA, 0xD0, 0x00},
	"beq":     {0xF0, 0x00},
}

func probeAbs(op byte, a uint16) []byte { return []byte{op, byte(a), byte(a >> 8)} }

// probeProgram builds the PRG for the variants.
func probeProgram(vs []probeVariant, irq bool) (prg []byte, flights []uint16) {
	nmiAt := uint16(probeNMI)
	for pass := 0; pass < 2; pass++ {
		prg, flights = probeBuild(vs, nmiAt, irq)
		nmiAt = uint16(0x0801 + len(prg) - 2 - probeNMILen)
	}
	return prg, flights
}

// In IRQ mode the chip under test is CIA 1 (the interrupt is taken through
// $FFFE with the I flag clear) and the free-running timer is the one of CIA 2.
func probeBuild(vs []probeVariant, nmiAt uint16, irq bool) ([]byte, []uint16) {
	var flights []uint16
	tc, fc, vec := uint16(0xDD00), uint16(0xDC00), uint16(0xFFFA)
	if irq {
		tc, fc, vec = 0xDC00, 0xDD00, 0xFFFE
	}
	// The NMI routine.
	nmi := cat(
		[]byte{0x85, 0xFB},             // STA $FB
		probeAbs(0xAD, fc+4),           // LDA free timer
		probeAbs(0x8D, probeCur+2),     // STA timer
		[]byte{0x86, 0xFC},             // STX $FC
		[]byte{0xBA},                   // TSX
		probeAbs(0xBD, 0x0102),         // LDA $0102,X  (PCL)
		probeAbs(0x8D, probeCur),       //
		probeAbs(0xBD, 0x0103),         // LDA $0103,X  (PCH)
		probeAbs(0x8D, probeCur+1),     //
		probeAbs(0xEE, probeCur+3),     // INC count
		probeAbs(0xAD, tc+0x0D),        // acknowledge
		[]byte{0xA6, 0xFC, 0xA5, 0xFB}, // LDX $FC, LDA $FB
		rti(),
	)
	var code []byte
	code = cat(code,
		sei(),
		lda(0x35), staZP(0x01),
		lda(0x7F), sta(0xDC0D), sta(0xDD0D), ldaAbs(0xDC0D), ldaAbs(0xDD0D),
		lda(0x00), sta(0xD01A),
		lda(0x0B), sta(0xD011), // screen off: no badlines
		// The VIC-II keeps the badlines of the frame in which DEN was set
		// (decided at line $30), and the start in VICE lands on any line; so
		// wait for two whole frames (40 x 1280 cycles) before the first
		// measurement. Without this a probe sometimes read 43 cycles more in
		// VICE: the stall of one badline.
		[]byte{0xA0, 40}, ldx(0), []byte{0xCA, 0xD0, 0xFD, 0x88, 0xD0, 0xF8},
		lda(byte(nmiAt&0xFF)), sta(vec), lda(byte(nmiAt>>8)), sta(vec+1),
		lda(0xFF), sta(fc+4), sta(fc+5),
		lda(0x11), sta(fc+0x0E), // timer A of the other chip free running
		ldx(0),
		cli(),
	)
	for i, v := range vs {
		code = cat(code,
			lda(0), sta(probeCur), sta(probeCur+1), sta(probeCur+2), sta(probeCur+3), sta(probeCur+5),
			lda(0x7F), sta(tc+0x0D), ldaAbs(tc+0x0D),
			lda(v.latch), sta(tc+4), lda(0), sta(tc+5),
		)
		enable := byte(0x81)
		if v.tb {
			enable = 0x82
			code = cat(code,
				lda(0), sta(tc+0x0F), sta(tc+6), sta(tc+7), // B stopped, loaded with 0
				lda(0x41), sta(tc+0x0F), // B counts the underflows of A
			)
		}
		code = cat(code,
			ldx(0x19), ldaAbs(fc+4), sta(probeCur+5), lda(enable),
			stx(tc+0x0E),
		)
		for g := 0; g < v.gap; g++ {
			code = cat(code, nop())
		}
		code = cat(code, sta(tc+0x0D))
		flights = append(flights, uint16(0x0810+len(code)))
		fl := append([]byte(nil), probeFlights[v.flight]...)
		if irq {
			for k := range fl {
				if fl[k] == 0xDD { // only ever the high byte of a CIA 2 address
					fl[k] = 0xDC
				}
			}
		}
		code = cat(code, fl)
		for k := 0; k < 12; k++ {
			code = cat(code, nop())
		}
		code = cat(code, ldx(0), []byte{0xCA, 0xD0, 0xFD}) // a delay: 256 passes
		base := probeTable + uint16(6*i)
		for k := uint16(0); k < 6; k++ {
			code = cat(code, ldaAbs(probeCur+k), sta(base+k))
		}
		code = cat(code, ldx(0))
	}
	code = cat(code, lda(0x55), sta(probeDone))
	end := 0x0810 + len(code)
	code = cat(code, jmp(uint16(end)))
	code = cat(code, nmi)
	stub := []byte{0x01, 0x08, 0x0B, 0x08, 0x0A, 0x00, 0x9E, '2', '0', '6', '4', 0x00, 0x00, 0x00}
	for len(stub) < 0x0810-0x0801+2 {
		stub = append(stub, 0)
	}
	return append(stub, code...), flights
}

func probeVariants() []probeVariant {
	var vs []probeVariant
	for _, l := range []byte{0, 1, 2, 3, 4, 5, 6, 8, 12} {
		for g := 0; g < 5; g++ {
			for _, f := range []string{"bit", "bit-dec", "nop2", "inc", "lda", "incx", "zp", "lda3", "nop+l3", "dis", "nop+dis", "rd", "nop+rd", "bne", "bne2", "nop+bne", "beq"} {
				if only := os.Getenv("PZ_PROBE_ONLY"); only != "" && !strings.Contains(","+only+",", ","+f+",") {
					continue
				}
				vs = append(vs, probeVariant{l, g, f, false})
			}
		}
	}
	for _, l := range []byte{0, 1, 2, 3, 4, 5, 6} {
		for g := 0; g < 5; g++ {
			for _, f := range []string{"bit", "nop2", "inc", "lda", "lda3", "rd", "nop+rd", "bne"} {
				if only := os.Getenv("PZ_PROBE_ONLY"); only != "" && !strings.Contains(","+only+",", ","+f+",") {
					continue
				}
				vs = append(vs, probeVariant{l, g, f, true})
			}
		}
	}
	return vs
}

func modelProbe(t *testing.T, prg []byte, n int, pal bool) []byte {
	t.Helper()
	tm, clock, mains := machine.C64.PAL, uint64(palClockHz), uint64(50)
	if !pal {
		tm, clock, mains = machine.C64.NTSC, ntscClockHz, 60
	}
	m := newC64(tm.CyclesPerFrame(), tm.CyclesPerLine, clock, mains)
	copy(m.ram[0x0801:], prg[2:])
	m.cpu.PC = 0x0810
	m.cpu.Cycles = 12345
	for i := 0; i < 20_000_000 && m.ram[probeDone] != 0x55; i++ {
		m.sync()
		m.cpu.Step()
	}
	if m.ram[probeDone] != 0x55 {
		t.Fatal("the probe did not finish in the model")
	}
	return append([]byte(nil), m.ram[probeTable:int(probeTable)+6*n]...)
}

func viceProbe(t *testing.T, cfg vice.Config, prg []byte, n int) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "probe.prg")
	if err := os.WriteFile(path, prg, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	time.Sleep(4 * time.Second)
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		b, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: probeDone, End: probeDone})
		cancel()
		if err == nil && len(b) == 1 && b[0] == 0x55 {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			tb, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: probeTable, End: probeTable + uint16(6*n) - 1})
			if err != nil {
				t.Fatal(err)
			}
			return tb
		}
		time.Sleep(1500 * time.Millisecond)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if regs, err := s.Client().Registers(ctx, binmon.MemMain); err == nil {
		for _, r := range regs {
			t.Logf("register %d = %04x", r.ID, r.Value)
		}
	}
	if b, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0x0801, End: 0x0830}); err == nil {
		t.Logf("memory at $0801: % x", b)
	}
	if b, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: probeCur, End: probeCur + 7}); err == nil {
		t.Logf("cur: % x", b)
	}
	t.Fatal("the probe did not finish in VICE")
	return nil
}

// TestProbeModel prints what the model does with the probe.
func TestProbeModel(t *testing.T) {
	if os.Getenv("PZ_PROBE_DUMP") == "" {
		t.Skip("PZ_PROBE_DUMP is not set")
	}
	vs := probeVariants()
	prg, flights := probeProgram(vs, os.Getenv("PZ_PROBE_IRQ") != "")
	m := modelProbe(t, prg, len(vs), true)
	for i, pv := range vs {
		t.Logf("latch %2d gap %d %-8s: model %s", pv.latch, pv.gap, pv.flight, probeText(m[6*i:6*i+6], flights[i]))
	}
}

func TestVICECrossNMI(t *testing.T) { crossProbe(t, false) }

// TestVICECrossIRQ is the same probe for the IRQ of CIA 1.
func TestVICECrossIRQ(t *testing.T) { crossProbe(t, true) }

func crossProbe(t *testing.T, irq bool) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to compare with a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, _ = filepath.Abs(exe)
	all := probeVariants()
	if n, _ := strconv.Atoi(os.Getenv("PZ_PROBE_N")); n > 0 && n < len(all) {
		all = all[:n]
	}
	const batch = 150
	for _, pal := range []bool{true, false} {
		cfg := vice.Config{Exe: exe, SoundDevice: "dummy", WarpUntilStart: true, StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second}
		if !pal {
			cfg.Video = vice.NTSC
		}
		diff := 0
		for from := 0; from < len(all); from += batch {
			vs := all[from:min(from+batch, len(all))]
			prg, flights := probeProgram(vs, irq)
			m := modelProbe(t, prg, len(vs), pal)
			v := viceProbe(t, cfg, prg, len(vs))
			for i, pv := range vs {
				a, b := probeText(m[6*i:6*i+6], flights[i]), probeText(v[6*i:6*i+6], flights[i])
				if a != b {
					diff++
					if diff <= 60 {
						t.Errorf("irq=%v pal=%v tb=%v latch %d gap %d %s: model %s VICE %s", irq, pal, pv.tb, pv.latch, pv.gap, pv.flight, a, b)
					}
				}
				if os.Getenv("PZ_PROBE_DUMP") != "" {
					t.Logf("L%02d g%d %-8s model %-28s VICE %s", pv.latch, pv.gap, pv.flight, a, b)
				}
			}
		}
		t.Logf("irq=%v pal=%v: %d variants, %d differ", irq, pal, len(all), diff)
	}
}

// probeText turns a result row into "NMIs, the offset of the return address
// from the instruction in flight, the cycles from the start of the timer to
// the first read of the routine".
func probeText(r []byte, flight uint16) string {
	if r[3] == 0 {
		return "n=0"
	}
	ret := uint16(r[0]) | uint16(r[1])<<8
	elapsed := int(r[5]-r[2]) & 0xFF
	return fmt.Sprintf("n=%d ret=+%d cycles=%d", r[3], int(ret)-int(flight), elapsed)
}
