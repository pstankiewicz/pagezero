package debugger

// The profiler and the raster timeline against a real VICE (opt-in, see
// real_test.go):
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/debugger/ -run RealProfile -v
//
// The program is assembled by zpasm. It switches the display off (no badlines,
// so the VIC steals no cycles and the counts are exact), runs a main loop that
// calls "logic" (a busy loop) and a raster interrupt on line 100 whose handler
// "irq" busy-waits for 1010 cycles. What the tests check: the hottest
// routine, the cycles of the handler per call, and the lines the handler
// occupies on the raster timeline, on PAL and on NTSC.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debuginfo"
	"pagezero/internal/machine"
	"pagezero/internal/profiler"
	"pagezero/internal/zpasm"
)

const profSrc = `*=$0801
!byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
*=$080d
start:
  sei
  lda #$7f
  sta $dc0d
  sta $dd0d
  lda $dc0d
  lda $dd0d
  lda #$0b
  sta $d011
  lda #$01
  sta $d01a
  lda #100
  sta $d012
  lda #<irq
  sta $0314
  lda #>irq
  sta $0315
  cli
main:
  jsr logic
  jmp main
logic:
  ldx #$ff
.loop
  dex
  bne .loop
  rts
irq:
  lda #$ff
  sta $d019
  ldx #200
.wait
  dex
  bne .wait
  jmp $ea81
`

// irqCycles is what the handler's own instructions take: 2 + 4 + 2, the loop
// 200 * 5 - 1, and the 3 of the jump.
const irqCycles = 8 + 999 + 3

type profProgram struct {
	prg    string
	info   *debuginfo.Info
	irqRow int // the line of "bne .wait"
	logRow int // the line of "bne .loop"
}

func buildProfProgram(t *testing.T) profProgram { return buildProfProgramFrom(t, profSrc, profSrc) }

// buildProfProgramFrom assembles prgSrc into the PRG and takes the debug
// information from infoSrc (the same program without the code that the build
// is not to know, a tune loaded as binary data).
func buildProfProgramFrom(t *testing.T, prgSrc, infoSrc string) profProgram {
	t.Helper()
	res := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "main.asm", Files: zpasm.MapSource{"main.asm": prgSrc}})
	if !res.OK() {
		t.Fatalf("assembling: %v", res.Diagnostics)
	}
	if infoSrc != prgSrc {
		res2 := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "main.asm", Files: zpasm.MapSource{"main.asm": infoSrc}})
		if !res2.OK() {
			t.Fatalf("assembling: %v", res2.Diagnostics)
		}
		dir := t.TempDir()
		prg := filepath.Join(dir, "prof.prg")
		if err := os.WriteFile(prg, res.PRG(), 0o600); err != nil {
			t.Fatal(err)
		}
		b := debuginfo.NewBuilder(debuginfo.Resolver{Root: dir})
		b.ParseZPAsmDebug(res2.DebugFile())
		for _, l := range res2.Labels {
			if l.Addr && !l.Local {
				b.AddSymbol(debuginfo.Symbol{Name: l.Name, Addr: uint16(l.Value)})
			}
		}
		return profProgram{prg: prg, info: b.Info()}
	}
	dir := t.TempDir()
	prg := filepath.Join(dir, "prof.prg")
	if err := os.WriteFile(prg, res.PRG(), 0o600); err != nil {
		t.Fatal(err)
	}
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: dir})
	b.ParseZPAsmDebug(res.DebugFile())
	for _, l := range res.Labels {
		if l.Addr && !l.Local {
			b.AddSymbol(debuginfo.Symbol{Name: l.Name, Addr: uint16(l.Value)})
		}
	}
	p := profProgram{prg: prg, info: b.Info()}
	for i, l := range strings.Split(profSrc, "\n") {
		switch strings.TrimSpace(l) {
		case "bne .wait":
			p.irqRow = i + 1
		case "bne .loop":
			p.logRow = i + 1
		}
	}
	if p.irqRow == 0 || p.logRow == 0 {
		t.Fatal("source lines not found")
	}
	return p
}

func startProfReal(t *testing.T, extra ...string) (*realEnv, *TextMonitor, profProgram) {
	t.Helper()
	return startProfRealFrom(t, buildProfProgram(t), extra...)
}

func startProfRealFrom(t *testing.T, p profProgram, extra ...string) (*realEnv, *TextMonitor, profProgram) {
	t.Helper()
	addr := freeAddr(t)
	tm, err := NewTextMonitor(addr)
	if err != nil {
		t.Fatal(err)
	}
	args := append([]string{"-remotemonitor", "-remotemonitoraddress", "ip4://" + addr}, extra...)
	e := startReal(t, Options{Clock: tm, History: tm, Text: tm}, args...)
	e.prg = p.prg
	ctx := e.ctx()
	e.must(e.dbg.Autostart(ctx, e.prg, AutostartOptions{StartAddr: 0x080D, HasStartAddr: true}))
	// The machine boots and loads the program from the virtual drive; wait
	// until the program has installed its interrupt handler.
	irq, ok := p.info.Lookup("irq")
	if !ok {
		t.Fatal("no label irq")
	}
	deadline := time.Now().Add(60 * time.Second)
	for {
		v, err := e.dbg.ReadMemory(ctx, BankCPU, 0x0314, 2)
		if err == nil && uint16(v.Data[0])|uint16(v.Data[1])<<8 == irq.Addr {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the program did not start: %v", err)
		}
		time.Sleep(300 * time.Millisecond)
	}
	return e, tm, p
}

func TestRealProfileHottestFunction(t *testing.T) {
	e, _, p := startProfReal(t)
	ctx := e.ctx()
	e.must(e.dbg.ProfileStart(ctx))
	time.Sleep(3 * time.Second)
	// A reading in between does not stop the profiler.
	if _, err := e.dbg.ProfileCollect(ctx, false); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	prof, err := e.dbg.ProfileCollect(ctx, true)
	e.must(err)
	if e.dbg.State() != Running {
		t.Fatalf("state %v", e.dbg.State())
	}
	a := profiler.Analyze(prof, profiler.NewInfoSource(p.info, nil))
	for i, h := range a.Hot {
		if i < 5 {
			t.Logf("hot[%d] %s $%04X %d cycles %.2f%% calls %d project=%v", i, h.Name, h.Addr, h.Cycles, h.Percent, h.Calls, h.Project)
		}
	}
	if len(a.Hot) < 2 || a.Hot[0].Name != "logic" || a.Hot[1].Name != "irq" {
		t.Fatalf("hottest: %s", topNames(a.Hot, 4))
	}
	// About 4 seconds of the CPU: close to 3.9M cycles (PAL 985248 Hz).
	if a.Total < 3_500_000 || a.Total > 4_400_000 {
		t.Fatalf("total %d cycles", a.Total)
	}
	irq := a.Hot[1]
	if irq.Calls < 150 {
		t.Fatalf("irq ran %d times in 4 s: %+v", irq.Calls, irq)
	}
	// Every call takes exactly irqCycles; the reading may cut the last one.
	if d := int64(irq.Cycles) - int64(irqCycles)*int64(irq.Calls); d < -irqCycles || d > irqCycles {
		t.Fatalf("irq took %d cycles in %d calls (want %d each)", irq.Cycles, irq.Calls, irqCycles)
	}
	// 1010 of 19656 cycles per frame.
	if share := float64(irq.Cycles) / float64(a.Total); share < 0.045 || share > 0.060 {
		t.Fatalf("irq share %.3f", share)
	}
	if a.Hot[0].Percent < 80 {
		t.Fatalf("logic %.1f%%", a.Hot[0].Percent)
	}
	// The heat map: the busy loop of the main routine is the hottest line.
	if a.CyclesAt("main.asm", p.logRow) != a.MaxLine {
		t.Fatalf("hottest line is not line %d: %v", p.logRow, a.Heat["main.asm"])
	}
	if a.CyclesAt("main.asm", p.irqRow) == 0 {
		t.Fatal("no cycles on the handler's loop")
	}
}

func TestRealProfileSampledFallback(t *testing.T) {
	e, _, p := startProfReal(t)
	ctx := e.ctx()
	if _, err := e.dbg.PrepareHistory(ctx, MinHistory); err != nil {
		t.Fatal(err)
	}
	s := profiler.NewSampler()
	for i := 0; i < 8; i++ {
		time.Sleep(250 * time.Millisecond)
		hc, err := e.dbg.CaptureHistory(ctx, 4096)
		e.must(err)
		s.Add(hc.Entries)
	}
	a := profiler.Analyze(s.Profile(), profiler.NewInfoSource(p.info, nil))
	if !a.Sampled || a.Windows != 8 || len(a.Hot) < 2 || a.Hot[0].Name != "logic" {
		t.Fatalf("hottest: %s", topNames(a.Hot, 4))
	}
	t.Logf("sampled %d cycles in %d windows; top %s %.1f%%", a.Total, a.Windows, a.Hot[0].Name, a.Hot[0].Percent)
}

// timelineCheck records the timeline and checks the span of the handler.
func timelineCheck(t *testing.T, e *realEnv, p profProgram, timing machine.Timing, calibratedWanted bool) {
	t.Helper()
	ctx := e.ctx()
	if _, err := e.dbg.PrepareHistory(ctx, MinHistory); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond) // the history refills
	src := profiler.NewInfoSource(p.info, nil)
	tl := profiler.NewTimeline(timing)
	for i := 0; i < 4; i++ {
		hc, err := e.dbg.CaptureHistory(ctx, MinHistory)
		e.must(err)
		n, err := tl.Add(hc.Entries, hc.Stop, src)
		e.must(err)
		t.Logf("capture %d: %d entries, %d frames, stop line %d cycle %d", i, len(hc.Entries), n, hc.Stop.Line, hc.Stop.Cycle)
		time.Sleep(100 * time.Millisecond)
	}
	t.Logf("calibrated %v phase %d", tl.Calibrated, tl.Phase)
	if calibratedWanted && !tl.Calibrated {
		t.Errorf("the cycle counter does not match the beam: phase %d", tl.Phase)
	}
	complete := 0
	for _, f := range tl.Frames {
		if f.Complete {
			complete++
		}
	}
	if complete < 2 {
		t.Fatalf("%d complete frames of %d", complete, len(tl.Frames))
	}
	idx := -1
	for i, r := range tl.Routines {
		if r.Name == "irq" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatalf("routines %+v", tl.Routines)
	}
	for _, s := range tl.Stats(profiler.Merged) {
		t.Logf("%-8s %7.1f cycles %5.2f lines  lines %d-%d", s.Name, s.Cycles, s.Lines, s.First, s.Last)
	}
	var span *profiler.Span
	for _, s := range tl.Spans(profiler.Merged) {
		if s.Routine == idx {
			s := s
			span = &s
			t.Logf("irq span: lines %d-%d, %d cycles", s.First, s.Last, s.Cycles)
		}
	}
	if span == nil {
		t.Fatal("the handler is not on the timeline")
	}
	// The interrupt is raised at the start of line 100; the KERNAL's entry code
	// takes about 40 cycles before the handler, which then runs 1010 cycles:
	// lines 100.7 to 116.8 (PAL, 63 cycles per line; NTSC has 65).
	cpl := float64(timing.CyclesPerLine)
	startLine := 100 + 46/cpl
	endLine := startLine + irqCycles/cpl
	if float64(span.First) < startLine-1.5 || float64(span.First) > startLine+1.5 || float64(span.Last) < endLine-1.5 || float64(span.Last) > endLine+1.5 {
		t.Fatalf("the handler spans lines %d-%d, expected about %.1f-%.1f", span.First, span.Last, startLine, endLine)
	}
	for _, s := range tl.Stats(profiler.Merged) {
		if s.Index == idx && (s.Cycles < irqCycles-2 || s.Cycles > irqCycles+2) {
			t.Fatalf("handler takes %.1f cycles per frame, want %d", s.Cycles, irqCycles)
		}
	}
}

func TestRealProfileRasterTimelinePAL(t *testing.T) {
	e, _, p := startProfReal(t)
	timelineCheck(t, e, p, machine.C64.PAL, true)
}

func TestRealProfileRasterTimelineNTSC(t *testing.T) {
	e, _, p := startProfReal(t, "-model", "ntsc")
	timelineCheck(t, e, p, machine.C64.NTSC, true)
}

var _ = context.Background

func topNames(h []profiler.Hot, n int) string {
	var b strings.Builder
	for i := 0; i < len(h) && i < n; i++ {
		fmt.Fprintf(&b, "%s(%d) ", h[i].Name, h[i].Cycles)
	}
	return b.String()
}
