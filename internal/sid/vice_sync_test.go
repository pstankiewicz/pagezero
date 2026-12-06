package sid

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/m6502"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// The deterministic start of VICE.
//
// x64sc started with -raminitrandomchance 0 has the power-on RAM of the model
// (powerOnRAM) without its random bit flips, and after a hard reset it boots
// the KERNAL exactly as the model does: the first pass of the wait for a key
// at $E5CD comes at the same cycle in both (2141788 on PAL), with the same
// registers, raster position and CIA counters (TestVICEBootAgrees). So a tune
// that the engine starts on the booted ROMs can be started in VICE at the very
// cycle the engine starts it: the harness resets VICE, stops it at the
// instruction and cycle where the engine's boot ended (an execution checkpoint
// on the address with a raster condition, checked with the stopwatch, which
// VICE zeroes at the reset), and copies in what the engine's Start changed:
// the RAM it wrote (the tune, the driver, BASIC's pointers and the keyboard
// buffer), the KERNAL vector it patched and the registers. From there both
// machines are in the same state, and the cycle of each SID write in VICE
// (the stopwatch at the stop of the store checkpoint) can be compared with
// the engine's.

// viceBox is a VICE started for a deterministic comparison: no random bit
// flips in the power-on RAM, the text monitor on (for the stopwatch and the
// CPU history), and helpers to stop the CPU at an address.
type viceBox struct {
	t   *testing.T
	s   *vice.Session
	c   *binmon.Client
	tm  *debugger.TextMonitor
	ctx context.Context
}

func launchBox(t *testing.T, exe string, ntsc bool, extra ...string) *viceBox {
	t.Helper()
	cfg := vice.Config{
		Exe: exe, SoundDevice: "dummy", WarpUntilStart: true, TextMonitor: true,
		ExtraArgs:    append([]string{"-warp", "-raminitrandomchance", "0"}, extra...),
		StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second,
	}
	if ntsc {
		cfg.Video = vice.NTSC
	}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Stop() })
	tm, err := debugger.NewTextMonitor(s.TextAddr())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tm.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	t.Cleanup(cancel)
	return &viceBox{t: t, s: s, c: s.Client(), tm: tm, ctx: ctx}
}

// drain drops the events that are there.
func (b *viceBox) drain() {
	for {
		select {
		case <-b.c.Events():
		case <-time.After(300 * time.Millisecond):
			return
		}
	}
}

// waitAt waits for a stop of the CPU at pc and returns the registers there.
func (b *viceBox) waitAt(pc uint16, timeout time.Duration) (map[byte]uint16, bool) {
	b.t.Helper()
	end := time.After(timeout)
	for {
		select {
		case m := <-b.c.Events():
			ev, err := binmon.DecodeEvent(m)
			if err != nil {
				b.t.Fatal(err)
			}
			if e, ok := ev.(binmon.Stopped); ok && e.PC == pc {
				return b.regs(), true
			}
		case <-end:
			return nil, false
		}
	}
}

func (b *viceBox) regs() map[byte]uint16 {
	b.t.Helper()
	rs, err := b.c.Registers(b.ctx, binmon.MemMain)
	if err != nil {
		b.t.Fatal(err)
	}
	out := map[byte]uint16{}
	for _, r := range rs {
		out[byte(r.ID)] = r.Value
	}
	return out
}

func (b *viceBox) exec(addr uint16) uint32 {
	b.t.Helper()
	cp, err := b.c.CheckpointSet(b.ctx, binmon.CheckpointSpec{Start: addr, End: addr, Op: binmon.OpExec, Stop: true, Enabled: true})
	if err != nil {
		b.t.Fatal(err)
	}
	return cp.Number
}

// clock reads the stopwatch: the cycles since the last reset.
func (b *viceBox) clock() uint64 {
	b.t.Helper()
	r, err := b.tm.ReadClock(b.ctx)
	if err != nil {
		b.t.Fatal(err)
	}
	return r.Before
}

// history returns the last n instructions VICE ran (chis).
func (b *viceBox) history(n int) string {
	b.t.Helper()
	h, err := b.tm.ReadHistory(b.ctx, n)
	if err != nil {
		b.t.Fatal(err)
	}
	return string(h.Text)
}

// reset resets VICE (a power cycle: the RAM gets its pattern again) and
// stops it in the reset routine.
func (b *viceBox) reset() {
	b.t.Helper()
	b.drain()
	cp := b.exec(0xFCE5) // after LDX #$FF, SEI of the reset routine
	b.drain()
	if err := b.c.Reset(b.ctx, binmon.ResetHard); err != nil {
		b.t.Fatal(err)
	}
	r, ok := b.waitAt(0xFCE5, 30*time.Second)
	if !ok {
		b.t.Fatal("VICE did not reach the reset routine")
	}
	if os.Getenv("PZ_TRACE_DEBUG") != "" {
		b.t.Logf("reset: clock %d registers %v", b.clock(), r)
	}
	if err := b.c.CheckpointDelete(b.ctx, cp); err != nil {
		b.t.Fatal(err)
	}
}

// cycleLine gives the raster line and cycle VICE's monitor shows when it
// stops before an instruction that begins after the given cycle of the model
// (frame 0 starts at cycle 0 in both; VICE numbers the cycles of a line from
// 1).
func cycleLine(cycle, frame, line uint64) (uint64, uint64) {
	c := (cycle + frame - 1) % frame
	return c / line, c%line + 1
}

// runTo lets VICE run from a reset to the instruction at pc that begins after
// the given cycle, and stops it there.
func (b *viceBox) runTo(pc uint16, cycle, frame, line uint64) {
	b.t.Helper()
	cp := b.exec(pc)
	ln, cy := cycleLine(cycle, frame, line)
	if err := b.c.ConditionSet(b.ctx, cp, fmt.Sprintf("(RL == $%X) && (CY == $%X)", ln, cy)); err != nil {
		b.t.Fatal(err)
	}
	for i := 0; ; i++ {
		if err := b.c.Resume(b.ctx); err != nil {
			b.t.Fatal(err)
		}
		if _, ok := b.waitAt(pc, 60*time.Second); !ok {
			b.t.Fatalf("VICE did not reach $%04X at cycle %d", pc, cycle)
		}
		clk := b.clock()
		if clk == cycle {
			break
		}
		if clk > cycle || i > 400 {
			b.t.Fatalf("VICE passed $%04X at cycle %d, not at %d", pc, clk, cycle)
		}
	}
	if err := b.c.CheckpointDelete(b.ctx, cp); err != nil {
		b.t.Fatal(err)
	}
}

// startPoint is where the engine's boot ends and the tune begins: the cycle,
// the machine as the boot left it, and as Start left it (the tune, the driver
// and the registers in place).
type startPoint struct {
	cycle uint64
	pc    uint16
	sp    byte
	ram   [0x10000]byte
	// After Start:
	startRAM    [0x10000]byte
	startKernal [0x2000]byte
	startPC     uint16
	startSP     byte
	// The instruction boundary before the start: VICE stops there and
	// steps one instruction (an execution checkpoint at the start itself is
	// not hit when the CPU takes an interrupt there).
	prevPC     uint16
	prevCycle  uint64
	a, x, y, p byte // the other registers at the start
}

// engineStart boots a second engine for the tune and stops where the first
// one began the song, then starts the song on a third. The tune must start on
// the ROMs.
func engineStart(t *testing.T, e *Engine) startPoint {
	t.Helper()
	if !e.m.hasROM {
		t.Fatal("the deterministic start needs a tune that starts on the ROMs")
	}
	mk := func() *Engine {
		factory, _ := fakeFactory()
		e2, err := NewEngine(e.tune, Config{NewChip: factory, ROMs: e.cfg.ROMs, Video: e.cfg.Video})
		if err != nil {
			t.Fatal(err)
		}
		return e2
	}
	e2 := mk()
	defer e2.Close()
	e2.m.cpu.Cycles = 0
	e2.m.reset()
	var prevPC uint16
	var prevCycle uint64
	e2.trace = func(c *m6502.CPU) { prevPC, prevCycle = c.PC, c.Cycles }
	if _, err := e2.bootROMs(e.tune.BASIC); err != nil {
		t.Fatal(err)
	}
	m := e2.m
	sp := startPoint{cycle: m.cpu.Cycles, pc: m.cpu.PC, sp: m.cpu.SP, ram: m.ram, prevPC: prevPC, prevCycle: prevCycle,
		a: m.cpu.A, x: m.cpu.X, y: m.cpu.Y, p: byte(m.cpu.P)}
	e3 := mk()
	defer e3.Close()
	if err := e3.Start(e.song); err != nil {
		t.Fatal(err)
	}
	if e3.m.cpu.Cycles != sp.cycle {
		t.Fatalf("the engine starts at cycle %d, its boot ends at %d", e3.m.cpu.Cycles, sp.cycle)
	}
	sp.startRAM, sp.startKernal, sp.startPC, sp.startSP = e3.m.ram, e3.m.kernal, e3.m.cpu.PC, e3.m.cpu.SP
	return sp
}

// setDiff writes the bytes of want that differ from have into a bank of
// VICE, in runs (a run goes on over one equal byte).
func (b *viceBox) setDiff(bank uint16, base int, have, want []byte) int {
	b.t.Helper()
	n := 0
	for i := 0; i < len(want); {
		if have[i] == want[i] {
			i++
			continue
		}
		j := i + 1
		for j < len(want) && (have[j] != want[j] || j+1 < len(want) && have[j+1] != want[j+1]) {
			j++
		}
		if err := b.c.MemorySet(b.ctx, binmon.MemMain, bank, uint16(base+i), want[i:j], false); err != nil {
			b.t.Fatalf("memory set %04X: %v", base+i, err)
		}
		n += j - i
		i = j
	}
	return n
}

// startLike makes VICE, stopped at the engine's start point, the machine the
// engine's Start made: the RAM it changed, the KERNAL vector it patched and
// the registers.
func (b *viceBox) startLike(e *Engine, sp startPoint) {
	b.t.Helper()
	const ram, rom = 1, 2
	have, want := sp.ram, sp.startRAM
	want[0], want[1] = have[0], have[1] // the port, not RAM
	// The RAM of VICE at this point must be the engine's, byte for byte.
	// (in two halves: the length of an answer of 64 KiB does not fit its field)
	vr, err := b.c.MemoryGet(b.ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: ram, Start: 0, End: 0x7FFF})
	if err != nil {
		b.t.Fatal(err)
	}
	hi, err := b.c.MemoryGet(b.ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: ram, Start: 0x8000, End: 0xFFFF})
	if err != nil {
		b.t.Fatal(err)
	}
	vr = append(vr, hi...)
	var bad []string
	for a := 2; a < len(vr); a++ {
		if vr[a] != have[a] {
			bad = append(bad, fmt.Sprintf("$%04X VICE %02X engine %02X", a, vr[a], have[a]))
		}
	}
	if len(bad) > 0 {
		// Known: $0287, the colour under the cursor that the KERNAL's blink
		// reads from the colour RAM, whose high nibble is open bus in VICE
		// (the VIC's last fetch) and $F in the model. VICE gets the engine's
		// bytes, so that the machines are the same.
		b.t.Logf("the RAM differs at the start in %d bytes (VICE takes the engine's): %v", len(bad), bad[:min(len(bad), 16)])
		if len(bad) > 8 {
			b.t.Fatal("too many differences: the start is not the engine's")
		}
	}
	var vram [0x10000]byte
	copy(vram[:], vr)
	vram[0], vram[1] = want[0], want[1]
	n := b.setDiff(ram, 0, vram[:], want[:])
	var stock [0x2000]byte
	copy(stock[:], e.cfg.ROMs.Kernal)
	k := b.setDiff(rom, 0xE000, stock[:], sp.startKernal[:])
	regs := []binmon.RegisterValue{{ID: 3, Value: sp.startPC}}
	if sp.startSP != sp.sp {
		regs = append(regs, binmon.RegisterValue{ID: 4, Value: uint16(sp.startSP)})
	}
	if _, err := b.c.RegistersSet(b.ctx, binmon.MemMain, regs); err != nil {
		b.t.Fatal(err)
	}
	b.t.Logf("VICE synced at cycle %d (PC $%04X): %d bytes of RAM and %d of the KERNAL set, PC $%04X SP $%02X",
		sp.cycle, sp.pc, n, k, sp.startPC, sp.startSP)
}

// viceTraceSynced starts the engine's tune in VICE at the engine's start point
// and returns the cycle of the start, up to max writes, with VICE's cycles when
// cycles is set, and the address of a jam of VICE's CPU (-1: none). The box stays usable (stopped)
// for a look at VICE afterwards.
func viceTraceSynced(t *testing.T, exe string, e *Engine, max int, timeout time.Duration, cycles bool) (*viceBox, uint64, []traceWrite, int) {
	t.Helper()
	sp := engineStart(t, e)
	b := launchBox(t, exe, e.timing.Name == "NTSC")
	b.reset()
	b.runTo(sp.prevPC, sp.prevCycle, e.m.frameCyc, e.m.cyclesLine)
	b.drain()
	if err := b.c.Advance(b.ctx, false, 1); err != nil {
		t.Fatal(err)
	}
	b.drain()
	r := b.regs()
	if clk := b.clock(); clk != sp.cycle || r[3] != sp.pc {
		t.Fatalf("VICE stepped from $%04X (cycle %d) to $%04X at cycle %d; the engine starts at $%04X, cycle %d",
			sp.prevPC, sp.prevCycle, r[3], clk, sp.pc, sp.cycle)
	}
	// The registers too (B and the unused bit are not flags of the chip).
	const real = 0xCF
	if byte(r[5])&real != sp.p&real || byte(r[0]) != sp.a || byte(r[1]) != sp.x || byte(r[2]) != sp.y || byte(r[4]) != sp.sp {
		t.Fatalf("the registers differ at the start: VICE A %02X X %02X Y %02X SP %02X P %02X, engine A %02X X %02X Y %02X SP %02X P %02X",
			r[0], r[1], r[2], r[4], r[5], sp.a, sp.x, sp.y, sp.sp, sp.p)
	}
	b.startLike(e, sp)
	pokeVICE(t, b.c, b.ctx)
	if at := uint64(envInt("PZ_TRACE_AT", 0)); at > 0 {
		// PZ_TRACE_AT=cycle: no trace; VICE runs to the instruction the
		// engine begins at or after that cycle and stops there (for
		// PZ_TRACE_RAMDIFF and PZ_TRACE_CHIS).
		pc, cycle := engineAt(t, e, at)
		b.runTo(pc, cycle, e.m.frameCyc, e.m.cyclesLine)
		// PZ_TRACE_STEPS=n: then n single steps, each compared with the
		// engine's next instruction boundary.
		if n := envInt("PZ_TRACE_STEPS", 0); n > 0 {
			stepCompare(t, b, e, cycle, n)
		}
		return b, sp.cycle, nil, -1
	}
	bySlot := sidCheckpoints(t, b.c, b.ctx)
	if err := b.c.Resume(b.ctx); err != nil {
		t.Fatal(err)
	}
	var clk func() uint64
	if cycles {
		clk = b.clock
	}
	out, jam := collectWrites(t, b.c, b.ctx, bySlot, max, timeout, clk)
	return b, sp.cycle, out, jam
}

// engineAbs gives the engine's writes their cycle since the reset (the
// engine counts from the start of the song).
func engineAbs(w []traceWrite, start uint64) []traceWrite {
	out := append([]traceWrite(nil), w...)
	for i := range out {
		out[i].cycle += start
	}
	return out
}

// diffCycles returns the first write whose cycle differs (the engine's is the
// cycle of the store, VICE's the stopwatch at the stop after the instruction;
// off is the distance of the two that agrees with the start), or -1. When the
// CPU takes an interrupt right after the store, VICE stops after the 7 cycles
// of the interrupt sequence (its history shows the store at the engine's
// cycle), so off+7 agrees too.
func diffCycles(eng, got []traceWrite, off int64) int {
	n := min(len(eng), len(got))
	for i := 0; i < n; i++ {
		if d := int64(got[i].cycle) - int64(eng[i].cycle); d != off && d != off+7 {
			return i
		}
	}
	return -1
}

// TestVICEBootAgrees boots the ROMs in VICE and in the model from a power on
// and compares them at the first pass of the KERNAL's wait for a key: the
// cycle, the registers, the raster position and the counters of the CIAs.
func TestVICEBootAgrees(t *testing.T) {
	exe := viceExe(t)
	roms, err := LoadROMs(exe)
	if err != nil {
		t.Skip(err)
	}
	for _, ntsc := range []bool{false, true} {
		tn := &Tune{Format: FormatRSID, LoadAddr: 0x1000, InitAddr: 0x1000, Songs: 1, StartSong: 1, Data: []byte{0x60}}
		if ntsc {
			tn.Clock = ClockOnlyNTSC
		}
		factory, _ := fakeFactory()
		e, err := NewEngine(tn, Config{NewChip: factory, ROMs: roms})
		if err != nil {
			t.Fatal(err)
		}
		m := e.m
		m.cpu.Reset()
		m.cpu.Cycles = resetCycles
		for i := 0; i < 3_000_000 && m.cpu.PC != 0xE5CD; i++ {
			m.sync()
			m.cpu.Step()
		}
		m.sync()
		c := m.cpu.Cycles
		ln, cy := cycleLine(c, m.frameCyc, m.cyclesLine)
		// VICE's monitor shows a counter as it was a cycle before the stop.
		want := fmt.Sprintf("cycle %d line %d cycle %d A=%02X X=%02X Y=%02X SP=%02X CIA1 A %04X CIA2 A %04X",
			c, ln, cy, m.cpu.A, m.cpu.X, m.cpu.Y, m.cpu.SP, m.cia[0].old[0].ta, m.cia[1].old[0].ta)
		low := append([]byte(nil), m.ram[:0x800]...)
		e.Close()

		b := launchBox(t, exe, ntsc)
		b.reset()
		cp := b.exec(0xE5CD)
		if err := b.c.Resume(b.ctx); err != nil {
			t.Fatal(err)
		}
		r, ok := b.waitAt(0xE5CD, 60*time.Second)
		if !ok {
			t.Fatal("VICE did not reach $E5CD")
		}
		b.c.CheckpointDelete(b.ctx, cp)
		io, err := b.c.MemoryGet(b.ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: 3, Start: 0xDC00, End: 0xDD0F})
		if err != nil {
			t.Fatal(err)
		}
		got := fmt.Sprintf("cycle %d line %d cycle %d A=%02X X=%02X Y=%02X SP=%02X CIA1 A %04X CIA2 A %04X",
			b.clock(), r[53], r[54], r[0], r[1], r[2], r[4], uint16(io[4])|uint16(io[5])<<8, uint16(io[0x104])|uint16(io[0x105])<<8)
		t.Logf("ntsc=%v model %s", ntsc, want)
		t.Logf("ntsc=%v VICE  %s", ntsc, got)
		if got != want {
			t.Errorf("the boots differ")
		}
		// The RAM the KERNAL and BASIC use, and the screen: $0287, the colour
		// under the cursor, comes from a colour RAM read (colorbus.go).
		vr, err := b.c.MemoryGet(b.ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: 1, Start: 0, End: 0x7FF})
		if err != nil {
			t.Fatal(err)
		}
		for a := 2; a < len(low) && a < len(vr); a++ {
			if low[a] != vr[a] {
				t.Errorf("ntsc=%v RAM $%04X: model %02X, VICE %02X", ntsc, a, low[a], vr[a])
			}
		}
		b.s.Stop()
	}
}

// pokeVICE applies PZ_TRACE_POKE="addr=value,..." (hex) to the RAM of VICE.
func pokeVICE(t *testing.T, c *binmon.Client, ctx context.Context) {
	t.Helper()
	for _, spec := range splitList(os.Getenv("PZ_TRACE_POKE")) {
		var a, v int
		if _, err := fmt.Sscanf(replaceOnce(spec, "=", " "), "%x %x", &a, &v); err == nil && a >= 0 && a < 0x10000 && v >= 0 && v < 0x100 {
			if err := c.MemorySet(ctx, binmon.MemMain, 1, uint16(a), []byte{byte(v)}, false); err != nil {
				t.Fatalf("memory set %04X: %v", a, err)
			}
		}
	}
}

func envInt(name string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(name)); err == nil {
		return v
	}
	return def
}

// ramDiff starts the tune again on a fresh engine, runs it to the instruction
// boundary at or after cycle and logs where its RAM, CPU and CIAs differ from
// VICE's (stopped at that cycle).
func ramDiff(t *testing.T, b *viceBox, e *Engine, cycle uint64) {
	t.Helper()
	factory, _ := fakeFactory()
	e2, err := NewEngine(e.tune, Config{NewChip: factory, ROMs: e.cfg.ROMs, Video: e.cfg.Video})
	if err != nil {
		t.Fatal(err)
	}
	defer e2.Close()
	if err := e2.Start(e.song); err != nil {
		t.Fatal(err)
	}
	m := e2.m
	hist := make([]string, envInt("PZ_TRACE_CHIS", 0))
	k := 0
	for m.cpu.Cycles < cycle && !m.cpu.Jammed {
		m.sync()
		if len(hist) > 0 {
			c := m.cpu
			op := ""
			if c.NMIPending() {
				op = " (NMI)"
			} else if c.IRQ && c.P&m6502.FlagI == 0 {
				op = " (IRQ?)"
			}
			hist[k%len(hist)] = fmt.Sprintf("%04X  A:%02X X:%02X Y:%02X SP:%02X P:%02X  %d%s", c.PC, c.A, c.X, c.Y, c.SP, byte(c.P), c.Cycles, op)
			k++
		}
		m.cpu.Step()
	}
	m.sync()
	if len(hist) > 0 {
		var sb []byte
		for i := 0; i < len(hist); i++ {
			if h := hist[(k+i)%len(hist)]; h != "" {
				sb = append(sb, h+"\n"...)
			}
		}
		t.Logf("engine history (PC and registers before each step, cycle):\n%s", sb)
	}
	lo, err := b.c.MemoryGet(b.ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: 1, Start: 0, End: 0x7FFF})
	if err != nil {
		t.Fatal(err)
	}
	hi, err := b.c.MemoryGet(b.ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: 1, Start: 0x8000, End: 0xFFFF})
	if err != nil {
		t.Fatal(err)
	}
	vr := append(lo, hi...)
	n := 0
	for a := 2; a < len(vr); a++ {
		if vr[a] != m.ram[a] && (a < 0x0100 || a > 0x01FF || a > 0x0100+int(m.cpu.SP)) {
			if n < 64 {
				t.Logf("RAM $%04X: VICE %02X engine %02X", a, vr[a], m.ram[a])
			}
			n++
		}
	}
	r := b.regs()
	t.Logf("%d bytes differ (the free stack not counted); engine at cycle %d PC $%04X A %02X X %02X Y %02X SP %02X P %02X; VICE PC $%04X A %02X X %02X Y %02X SP %02X P %02X",
		n, m.cpu.Cycles, m.cpu.PC, m.cpu.A, m.cpu.X, m.cpu.Y, m.cpu.SP, byte(m.cpu.P), r[3], r[0], r[1], r[2], r[4], r[5])
	io, err := b.c.MemoryGet(b.ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: 3, Start: 0xDC00, End: 0xDD0F})
	if err == nil {
		t.Logf("VICE CIA1 % x", io[:16])
		t.Logf("VICE CIA2 % x", io[0x100:0x110])
	}
	for i := range m.cia {
		x := &m.cia[i]
		t.Logf("engine CIA%d: ta %04X (a cycle ago %04X) tb %04X (%04X) latches %04X %04X cra %02X crb %02X mask %02X data %02X",
			i+1, x.ta, x.old[0].ta, x.tb, x.old[0].tb, x.latchA, x.latchB, x.cra, x.crb, x.mask, x.data)
	}
}

// stepCompare steps VICE (stopped at the engine's boundary at cycle) n
// instructions and the engine with it, and logs the first place where the
// address, the cycle or a register differs.
func stepCompare(t *testing.T, b *viceBox, e *Engine, cycle uint64, n int) {
	t.Helper()
	factory, _ := fakeFactory()
	e2, err := NewEngine(e.tune, Config{NewChip: factory, ROMs: e.cfg.ROMs, Video: e.cfg.Video})
	if err != nil {
		t.Fatal(err)
	}
	defer e2.Close()
	if err := e2.Start(e.song); err != nil {
		t.Fatal(err)
	}
	m := e2.m
	for m.cpu.Cycles < cycle {
		m.sync()
		m.cpu.Step()
	}
	for i := 0; i < n; i++ {
		b.drain()
		if err := b.c.Advance(b.ctx, false, 1); err != nil {
			t.Fatal(err)
		}
		b.drain()
		m.sync()
		m.cpu.Step()
		m.sync()
		r := b.regs()
		clk := b.clock()
		c := m.cpu
		got := fmt.Sprintf("PC %04X A %02X X %02X Y %02X SP %02X P %02X cycle %d", r[3], r[0], r[1], r[2], r[4], byte(r[5])&0xCF, clk)
		want := fmt.Sprintf("PC %04X A %02X X %02X Y %02X SP %02X P %02X cycle %d", c.PC, c.A, c.X, c.Y, c.SP, byte(c.P)&0xCF, c.Cycles)
		if got != want {
			t.Logf("step %d differs:\n  VICE   %s\n  engine %s\n%s", i, got, want, b.history(12))
			return
		}
	}
	t.Logf("%d steps agree", n)
}

// engineAt runs the song on a fresh engine to the first instruction boundary
// at or after cycle and returns the address and the cycle there.
func engineAt(t *testing.T, e *Engine, cycle uint64) (uint16, uint64) {
	t.Helper()
	factory, _ := fakeFactory()
	e2, err := NewEngine(e.tune, Config{NewChip: factory, ROMs: e.cfg.ROMs, Video: e.cfg.Video})
	if err != nil {
		t.Fatal(err)
	}
	defer e2.Close()
	if err := e2.Start(e.song); err != nil {
		t.Fatal(err)
	}
	m := e2.m
	for m.cpu.Cycles < cycle && !m.cpu.Jammed {
		m.sync()
		m.cpu.Step()
	}
	return m.cpu.PC, m.cpu.Cycles
}

// TestSkipAgreesWithStepping plays a tune (PZ_TRACE_TUNE, PZ_TRACE_FRAMES,
// default 300) with RunFrame, which skips the idle loops, and by running every
// instruction, and reports the first instruction (other than a pass of the
// idle loop) that differs in address or cycle. The ROMs come from VICE.
func TestSkipAgreesWithStepping(t *testing.T) {
	exe := viceExe(t)
	raw, err := os.ReadFile(os.Getenv("PZ_TRACE_TUNE"))
	if err != nil {
		t.Skip("PZ_TRACE_TUNE is not set")
	}
	roms, err := LoadROMs(exe)
	if err != nil {
		t.Skip(err)
	}
	tune, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	type at struct {
		pc    uint16
		cycle uint64
	}
	var runs [2][]at
	var idle uint16
	for i := range runs {
		factory, _ := fakeFactory()
		e, err := NewEngine(tune, Config{NewChip: factory, ROMs: roms})
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Start(tune.StartSong); err != nil {
			t.Fatal(err)
		}
		idle = e.idle
		e.trace = func(c *m6502.CPU) {
			if c.PC != idle {
				runs[i] = append(runs[i], at{c.PC, c.Cycles})
			}
		}
		end := e.m.cpu.Cycles + uint64(envInt("PZ_TRACE_FRAMES", 300))*e.m.frameCyc
		for e.m.cpu.Cycles < end && !e.m.cpu.Jammed {
			if i == 0 {
				if _, err := e.RunFrame(); err != nil {
					break
				}
				continue
			}
			e.m.sync()
			e.trace(e.m.cpu)
			e.m.cpu.Step()
		}
		e.Close()
	}
	n := min(len(runs[0]), len(runs[1]))
	for i := 0; i < n; i++ {
		if runs[0][i] != runs[1][i] {
			lo := max(0, i-6)
			t.Errorf("instruction %d differs (idle loop at $%04X)\nRunFrame: %x\nstepping: %x", i, idle, runs[0][lo:min(n, i+3)], runs[1][lo:min(n, i+3)])
			return
		}
	}
	t.Logf("%d instructions agree", n)
}
