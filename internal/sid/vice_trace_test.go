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

	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// A trace of the SID register writes of a tune in a real VICE, to compare with
// the writes of our engine one by one.
//
// VICE cannot play a .sid file from the command line in a way that gives the
// writes (autostart does not run the tune, the sound dump device records
// nothing), so the tune is loaded as our player does: the bytes of the tune and
// the driver that the engine builds (init, then the play routine from an
// interrupt) are put in the RAM of a booted x64sc through the binary monitor,
// the CPU is pointed at the driver, and a store checkpoint sits on each of the
// registers $D400-$D41C. Every hit stops the machine; the value is read back
// from the chip (VICE's peek returns what was written), then the machine runs
// on. The monitor's LIN and CYC registers do not follow the stops of the
// checkpoints (they show the same values for many hits), so there is no
// timing from VICE, only the order and the values. It is slow (two round
// trips to the monitor per write) and opt-in:
//
//	PAGEZERO_VICE_TESTS=1 PZ_TRACE_TUNE=file.sid [PZ_TRACE_SONG=n] [PZ_TRACE_FRAMES=n] \
//	  go test -run TestVICEWriteTrace ./internal/sid
//
// What is compared is the order and the values of the writes. The cycles
// differ: our machine starts at reset, VICE's at an arbitrary moment of the
// booted KERNAL, so the first frame, the phase of the CIA timers and the
// contents of the RAM that the tune did not set may differ.

// traceWrite is one write to a SID register.
type traceWrite struct {
	reg, val byte
	cycle    uint64 // the engine: CPU cycles since the start of the song (VICE: 0)
}

func (w traceWrite) String() string {
	if w.cycle == 0 {
		return fmt.Sprintf("$%02X=%02X", w.reg, w.val)
	}
	return fmt.Sprintf("$%02X=%02X (cycle %d)", w.reg, w.val, w.cycle)
}

// engineTrace plays frames frames of a song on the engine and returns the
// writes to the first SID.
func engineTrace(t *testing.T, raw []byte, song, frames int, roms *ROMs) (*Engine, []traceWrite) {
	e, out, err := engineTraceErr(t, raw, song, frames, roms)
	if err != nil {
		t.Fatal(err)
	}
	return e, out
}

// engineTraceErr is engineTrace for a tune that may stop with an error (a
// jam): the writes up to the error and the error are returned.
func engineTraceErr(t *testing.T, raw []byte, song, frames int, roms *ROMs) (*Engine, []traceWrite, error) {
	t.Helper()
	tune, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	factory, chips := fakeFactory()
	if os.Getenv("PZ_TRACE_REALCHIP") != "" {
		// OSC3 and ENV3 from the real chip, to compare with VICE's reSID
		// (the harness gives VICE the engine's chip model).
		factory, chips = realFakeFactory()
	}
	e, err := NewEngine(tune, Config{NewChip: factory, ROMs: roms})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	if song == 0 {
		song = tune.StartSong
	}
	if err := e.Start(song); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("PZ_TRACE_REALCHIP") != "" && e.m.hasROM {
		// A start on the ROMs (viceTraceSynced): the chip does not run
		// through the boot, VICE's does; the settle makes up for it.
		setSettle(t, int(e.base))
		if err := e.Start(song); err != nil {
			t.Fatal(err)
		}
	}
	// The writes of the boot (the KERNAL clears the chip) are not the tune's.
	boot := len((*chips)[0].writes)
	var runErr error
	for i := 0; i < frames && runErr == nil; i++ {
		_, runErr = e.RunFrame()
	}
	var out []traceWrite
	for _, w := range (*chips)[0].writes[boot:] {
		if w.Reg > 0x1C { // the registers $1D-$1F do nothing; VICE has no checkpoint there
			continue
		}
		out = append(out, traceWrite{reg: w.Reg, val: w.Val, cycle: w.Cycle})
	}
	return e, out, runErr
}

// underROM is code for the RAM under a ROM.
type underROM struct {
	addr uint16
	data []byte
}

// viceImage is what goes into the RAM of VICE.
type viceImage struct {
	load    uint16
	data    []byte
	page    uint16 // the driver, which the CPU starts at
	driver  []byte
	vec0314 uint16     // the driver's interrupt handler, for $0314 (0: no play routine)
	under   []underROM // the stub's code in the RAM under the KERNAL
	// prg, when set (PZ_TRACE_AUTOSTART=1, a tune with a load address), makes
	// VICE load it as a program and run it, the way a real machine starts an
	// RSID tune that is a BASIC program with a SYS line; nothing of the driver
	// is used then. The writes of the reset come first in the trace.
	prg []byte
}

// viceImageOf takes the image from a started engine. The driver is the one of
// the engine, and its interrupt handler is reached through the KERNAL's
// vector at $0314 in VICE as in the engine.
func viceImageOf(e *Engine) viceImage {
	t := e.tune
	page, err := e.freePage()
	if err != nil {
		panic(err)
	}
	img := viceImage{load: t.LoadAddr, data: t.Data, page: page}
	if os.Getenv("PZ_TRACE_AUTOSTART") != "" && t.Format == FormatRSID && (t.LoadAddr == 0x0801 || t.LoadAddr == 0x0800) {
		img.prg = append([]byte{byte(t.LoadAddr), byte(t.LoadAddr >> 8)}, t.Data...)
	}
	img.driver = append([]byte(nil), e.m.ram[img.page:img.page+0x80]...)
	if t.PlayAddr != 0 {
		// The driver's handler is a KERNAL IRQ routine ($0314, left by the
		// KERNAL's exit at $EA81). With the KERNAL banked out the engine's
		// RAM under it has the stub's entry and exit, which VICE gets too.
		img.vec0314 = uint16(e.m.ram[0x0314]) | uint16(e.m.ram[0x0315])<<8
		for _, r := range [][2]uint16{{kernalIRQEntry, 19}, {kernalIRQExit, 6}, {kernalBRKVec, 3}, {0xFFFA, 6}} {
			img.under = append(img.under, underROM{r[0], append([]byte(nil), e.m.ram[int(r[0]):int(r[0])+int(r[1])]...)})
		}
	}
	return img
}

func viceExe(t *testing.T) string {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Skip(err)
	}
	return exe
}

// viceTrace runs the image in VICE and returns up to max writes (or those of
// timeout of real time).
func viceTrace(t *testing.T, exe string, img viceImage, max int, timeout time.Duration, ntsc bool) []traceWrite {
	out, _ := viceTraceJam(t, exe, img, max, timeout, ntsc)
	return out
}

// basicEnd is the address after the last line of the BASIC text at the start of
// a program loaded at load (the two zero bytes of the last link), or $080D.
func basicEnd(load uint16, data []byte) uint16 {
	p := int(0x0801) - int(load) // the text starts at $0801 whatever the load address
	if p < 0 {
		return 0x080D
	}
	for i := 0; i < 64 && p+2 <= len(data); i++ {
		link := int(data[p]) | int(data[p+1])<<8
		if link == 0 {
			return load + uint16(p) + 2
		}
		next := link - int(load)
		if next <= p || next >= len(data) {
			break
		}
		p = next
	}
	return 0x080D
}

// alignStart drops the writes that VICE made before the tune's first one when a
// program was typed in and run (img.prg): some tunes make 29 more writes than
// the engine shows, the same number as the clear of the chip by the boot. It
// does so only when the lists start differently and the shifted one agrees
// with the engine's first writes.
func alignStart(eng, got []traceWrite) []traceWrite {
	const boot, n = 29, 6
	same := func(g []traceWrite) bool {
		if len(g) < n || len(eng) < n {
			return false
		}
		for i := 0; i < n; i++ {
			if g[i].reg != eng[i].reg || g[i].val != eng[i].val {
				return false
			}
		}
		return true
	}
	if !same(got) && len(got) > boot && same(got[boot:]) {
		return got[boot:]
	}
	return got
}

// viceTraceJam is viceTrace that also reports a jam of VICE's CPU: the address
// of the jam, or -1.
func viceTraceJam(t *testing.T, exe string, img viceImage, max int, timeout time.Duration, ntsc bool) ([]traceWrite, int) {
	t.Helper()
	cfg := vice.Config{
		Exe: exe, SoundDevice: "dummy", WarpUntilStart: true,
		ExtraArgs:    []string{"-warp", "-raminitrandomchance", "0"}, // the power-on RAM without bit flips
		StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second,
	}
	if ntsc {
		cfg.Video = vice.NTSC
	}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	time.Sleep(5 * time.Second) // the boot of the KERNAL
	c := s.Client()
	ctx, cancel := context.WithTimeout(context.Background(), timeout+30*time.Second)
	defer cancel()
	const ram = 1 // the bank of the RAM: also the RAM under the ROMs and the I/O
	defer func() {
		// PZ_TRACE_PEEK="addr:length,..." (hex address, decimal length) logs
		// the RAM of VICE when the trace ends.
		if os.Getenv("PZ_TRACE_PEEK") != "" {
			regs, err := c.Registers(ctx, binmon.MemMain)
			t.Logf("VICE registers (3 PC, 0 A, 1 X, 2 Y, 4 SP, 5 FL, 56 port): %v (%v)", regs, err)
			d, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: 3, Start: 0xD010, End: 0xD01A})
			t.Logf("VICE VIC regs from D010: % x (%v)", d, err)
			d, err = c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: 3, Start: 0xDC00, End: 0xDC0F})
			t.Logf("VICE CIA1: % x (%v)", d, err)
			d, err = c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: 3, Start: 0xDD00, End: 0xDD0F})
			t.Logf("VICE CIA2: % x (%v)", d, err)
		}
		for _, spec := range strings.Split(os.Getenv("PZ_TRACE_PEEK"), ",") {
			var a, n int
			if _, err := fmt.Sscanf(spec, "%x:%d", &a, &n); err != nil || n < 1 || a+n > 0x10000 {
				continue
			}
			b, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: ram, Start: uint16(a), End: uint16(a + n - 1)})
			t.Logf("VICE RAM %04X: % x (%v)", a, b, err)
		}
	}()
	set := func(addr uint16, b []byte) {
		t.Helper()
		if len(b) == 0 {
			return
		}
		if err := c.MemorySet(ctx, binmon.MemMain, ram, addr, b, false); err != nil {
			t.Fatalf("memory set %04X: %v", addr, err)
		}
	}
	if len(img.prg) == 0 {
		set(img.load, img.data)
		set(img.page, img.driver)
	}
	if img.vec0314 != 0 && len(img.prg) == 0 {
		for _, u := range img.under {
			set(u.addr, u.data)
		}
		set(0x0314, []byte{byte(img.vec0314), byte(img.vec0314 >> 8)})
	}
	// PZ_TRACE_POKE="addr=value,..." (hex) sets bytes of the RAM of VICE before
	// the start: to show that a difference comes from a byte the tune reads and
	// never wrote (the booted BASIC leaves values in the zero page that the
	// engine's stub KERNAL does not).
	pokeVICE(t, c, ctx)
	bySlot := sidCheckpoints(t, c, ctx)
	var regs []binmon.RegisterValue
	if len(img.prg) > 0 {
		// The program goes into the RAM and BASIC's pointers to its end
		// ($2D, $2F, $31) are set, then RUN is typed: what a load does.
		// (the end of the BASIC text, not of the file: a program that fills the
		// RAM up to $A000 or above is out of memory for BASIC otherwise)
		end := basicEnd(img.load, img.prg[2:])
		set(img.load, img.prg[2:])
		set(0x2D, []byte{byte(end), byte(end >> 8), byte(end), byte(end >> 8), byte(end), byte(end >> 8)})
		if err := c.KeyboardFeed(ctx, "RUN\r"); err != nil {
			t.Fatalf("keyboard: %v", err)
		}
		if err := c.Resume(ctx); err != nil {
			t.Logf("resume: %v", err)
		}
	} else {
		var err error
		regs, err = c.RegistersSet(ctx, binmon.MemMain, []binmon.RegisterValue{{ID: 3, Value: img.page}})
		if err != nil {
			t.Fatal(err)
		}
	}
	if os.Getenv("PZ_TRACE_DEBUG") != "" && len(img.prg) == 0 {
		b, _ := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: img.page, End: img.page + 15})
		t.Logf("registers after set %v; memory at the driver % x; driver % x", regs, b, img.driver[:16])
	}
	if len(img.prg) == 0 {
		if err := c.Resume(ctx); err != nil {
			t.Logf("resume: %v", err)
		}
	}
	return collectWrites(t, c, ctx, bySlot, max, timeout, nil)
}

// sidCheckpoints sets a store checkpoint on each register $D400-$D41C and
// returns the register of each checkpoint number. The events of the commands
// (the machine stopped and went on) are dropped; the CPU may run from the
// next command on.
func sidCheckpoints(t *testing.T, c *binmon.Client, ctx context.Context) map[uint32]byte {
	t.Helper()
	bySlot := map[uint32]byte{}
	for r := byte(0); r <= 0x1C; r++ {
		cp, err := c.CheckpointSet(ctx, binmon.CheckpointSpec{
			Start: 0xD400 + uint16(r), End: 0xD400 + uint16(r), Op: binmon.OpStore, Stop: true, Enabled: true,
		})
		if err != nil {
			t.Fatalf("checkpoint on $D4%02X: %v", r, err)
		}
		bySlot[cp.Number] = r
	}
	for drained := false; !drained; {
		select {
		case <-c.Events():
		case <-time.After(300 * time.Millisecond):
			drained = true
		}
	}
	return bySlot
}

// collectWrites follows the stops of the store checkpoints of a running VICE
// and returns up to max writes (or those of timeout of real time), and the
// address of a jam of VICE's CPU (-1: none). With clk, each write gets the
// cycle VICE stopped at.
func collectWrites(t *testing.T, c *binmon.Client, ctx context.Context, bySlot map[uint32]byte, max int, timeout time.Duration, clk func() uint64) ([]traceWrite, int) {
	t.Helper()
	var out []traceWrite
	var hit uint32
	var cur traceWrite
	var have bool
	deadline := time.After(timeout)
events:
	for len(out) < max {
		select {
		case m := <-c.Events():
			ev, err := binmon.DecodeEvent(m)
			if err != nil {
				t.Fatal(err)
			}
			switch e := ev.(type) {
			case binmon.CheckpointHit:
				if e.Checkpoint.Hit {
					hit = e.Checkpoint.Number
				}
			case binmon.RegistersEvent:
				if hit == 0 {
					continue // a stop that is not ours
				}
				reg, ok := bySlot[hit]
				if !ok || !ioVisibleAt(e.Registers) {
					// The checkpoint is on the CPU's address: a store with
					// the I/O banked out goes to the RAM and is no write
					// to the chip.
					hit = 0
					continue
				}
				cur = traceWrite{reg: reg}
				b, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0xD400 + uint16(reg), End: 0xD400 + uint16(reg)})
				if err != nil || len(b) != 1 {
					t.Fatalf("peek: %v", err)
				}
				cur.val = b[0]
				if clk != nil {
					cur.cycle = clk()
				}
				have = true
				if os.Getenv("PZ_TRACE_DEBUG") != "" && (len(out) < 12 || len(out) >= 44 && len(out) < 60) {
					t.Logf("hit %v: registers %v", cur, e.Registers)
				}
			case binmon.Jam:
				return out, int(e.PC)
			case binmon.Stopped:
				if hit != 0 && have {
					out = append(out, cur)
				}
				hit, have = 0, false
				if len(out) >= max && os.Getenv("PZ_TRACE_HOLD") != "" {
					return out, -1 // stopped at the last write, for a look at VICE
				}
				if err := c.Resume(ctx); err != nil {
					t.Fatalf("resume: %v", err)
				}
			}
		case <-deadline:
			break events
		case <-time.After(10 * time.Second):
			break events
		}
	}
	// The writes asked for are all there; a jam of VICE's CPU after them (the
	// engine's jam comes after its last write too) is still to come.
	for end := time.After(3 * time.Second); ; {
		select {
		case m := <-c.Events():
			if ev, err := binmon.DecodeEvent(m); err == nil {
				if j, ok := ev.(binmon.Jam); ok {
					return out, int(j.PC)
				}
			}
		case <-end:
			// VICE may not report the jam as an event: look at the opcode
			// the CPU stands at.
			regs, err := c.Registers(ctx, binmon.MemMain)
			if err != nil {
				t.Logf("registers at the end: %v", err)
				return out, -1
			}
			for _, r := range regs {
				if r.ID != 3 {
					continue
				}
				b, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: r.Value, End: r.Value})
				t.Logf("VICE ends at PC=%04X opcode % x (%v)", r.Value, b, err)
				if err == nil && len(b) == 1 && b[0]&0x0F == 0x02 && b[0] != 0x82 && b[0] != 0xC2 && b[0] != 0xE2 && b[0] != 0xA2 && (b[0] < 0x80 || b[0] == 0x92 || b[0] == 0xB2 || b[0] == 0xD2 || b[0] == 0xF2) {
					return out, int(r.Value)
				}
			}
			return out, -1
		}
	}
}

// diffTraces returns "" when the first n writes of a and b are the same
// (n is the shorter length), or a description of the first difference.
func diffTraces(a, b []traceWrite) string {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i].reg != b[i].reg || a[i].val != b[i].val {
			var sb strings.Builder
			fmt.Fprintf(&sb, "write %d differs\n", i)
			for j := i - 3; j < i+4; j++ {
				if j < 0 || j >= n {
					continue
				}
				mark := "  "
				if j == i {
					mark = "> "
				}
				fmt.Fprintf(&sb, "%s%5d engine %-30v VICE %v\n", mark, j, a[j], b[j])
			}
			return sb.String()
		}
	}
	return ""
}

// collapseLoops removes the repeats of a run of identical writes, or of two
// alternating writes, after its fourth write: a loop that writes the chip while
// it waits (for the jiffy clock of the KERNAL, say) goes round a number of times
// that depends on where in a tick of the timer the tune started, and VICE
// starts the tune at an arbitrary moment of the boot. The other writes keep
// their order and their values.
func collapseLoops(w []traceWrite) []traceWrite {
	var out []traceWrite
	var cycle []traceWrite
	pos := 0
	same := func(a, b traceWrite) bool { return a.reg == b.reg && a.val == b.val }
	for _, x := range w {
		if cycle != nil {
			if same(x, cycle[pos%len(cycle)]) {
				pos++
				continue
			}
			cycle = nil
		}
		out = append(out, x)
		if n := len(out); n >= 4 {
			switch {
			case same(out[n-1], out[n-2]) && same(out[n-1], out[n-3]) && same(out[n-1], out[n-4]):
				cycle, pos = []traceWrite{out[n-1]}, 0
			case same(out[n-1], out[n-3]) && same(out[n-2], out[n-4]):
				cycle, pos = []traceWrite{out[n-2], out[n-1]}, 0
			}
		}
	}
	return out
}

// An invented PSID tune that writes every few frames: a raster interrupt tune
// whose play routine steps through a sequence of registers and values, with
// a store through each addressing mode that tunes use. The writes of the
// engine and of VICE must be the same, in the same order.
func TestVICEWriteTraceInvented(t *testing.T) {
	exe := viceExe(t)
	const base = 0x1000
	// init: volume 15, X=0 in the counter; play: the counter indexes a table
	// of (register, value) pairs, stores through STA abs,X and STA (zp),Y and
	// STX/STY.
	table := base + 0x80
	var pairs []byte
	for i := 0; i < 24; i++ {
		pairs = append(pairs, byte(i%0x19), byte(0x11*i+3))
	}
	play := cat(
		[]byte{0xAE}, []byte{0x00, 0x03}, // LDX $0300
		[]byte{0xBD, byte(table), byte(table >> 8)}, // LDA table,X
		[]byte{0xA8}, // TAY
		[]byte{0xBD, byte(table + 1), byte((table + 1) >> 8)}, // LDA table+1,X
		[]byte{0x99, 0x00, 0xD4},                              // STA $D400,Y
		inc(0x0300), inc(0x0300),
		[]byte{0xAD, 0x00, 0x03, 0xC9, 48, 0x90, 0x05, 0xA9, 0, 0x8D, 0x00, 0x03}, // wrap
		rts(),
	)
	initCode := cat(lda(15), sta(0xD418), lda(0), sta(0x0300), rts())
	data := make([]byte, 0x80+len(pairs))
	copy(data, initCode)
	copy(data[0x20:], play)
	copy(data[0x80:], pairs)
	f := sidFile{magic: "PSID", load: base, init: base, play: base + 0x20, data: data}
	raw := f.bytes()
	e, eng := engineTrace(t, raw, 1, 40, nil)
	if len(eng) < 20 {
		t.Fatalf("the engine made %d writes", len(eng))
	}
	img := viceImageOf(e)
	got := viceTrace(t, exe, img, len(eng), 90*time.Second, false)
	if len(got) < 20 {
		t.Fatalf("VICE made %d writes", len(got))
	}
	if d := diffTraces(eng, got); d != "" {
		t.Error(d)
	}
}

// TestVICEWriteTrace compares a real tune (PZ_TRACE_TUNE) with VICE.
func TestVICEWriteTrace(t *testing.T) {
	exe := viceExe(t)
	path := os.Getenv("PZ_TRACE_TUNE")
	if path == "" {
		t.Skip("PZ_TRACE_TUNE is not set")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var roms *ROMs
	if tn, err := Parse(raw); err == nil && !tn.MUS {
		if roms, err = LoadROMs(exe); err != nil {
			t.Skip(err)
		}
	}
	song, frames := 0, 250
	if v, err := strconv.Atoi(os.Getenv("PZ_TRACE_SONG")); err == nil {
		song = v
	}
	if v, err := strconv.Atoi(os.Getenv("PZ_TRACE_FRAMES")); err == nil && v > 0 {
		frames = v
	}
	e, eng := engineTrace(t, raw, song, frames, roms)
	t.Logf("engine: %d writes in %d frames", len(eng), frames)
	if len(eng) == 0 {
		t.Skip("the engine makes no writes: nothing to compare")
	}
	img := viceImageOf(e)
	got := viceTrace(t, exe, img, len(eng), 5*time.Minute, e.timing.Name == "NTSC")
	t.Logf("VICE: %d writes", len(got))
	if d := diffTraces(eng, got); d != "" {
		t.Error(d)
	} else if len(got) < len(eng) {
		t.Errorf("VICE made %d writes, the engine %d", len(got), len(eng))
	}
}

// TestVICEJam plays a tune (PZ_TRACE_TUNE) that stops the engine with a jam,
// in VICE, and says what VICE does: it jams too (a bug of the tune) or runs
// the same writes on (a bug of the engine). PZ_TRACE_FRAMES (default 600) is
// the limit of the engine; the tune may have none.
func TestVICEJam(t *testing.T) {
	exe := viceExe(t)
	path := os.Getenv("PZ_TRACE_TUNE")
	if path == "" {
		t.Skip("PZ_TRACE_TUNE is not set")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var roms *ROMs
	if tn, err := Parse(raw); err == nil && !tn.MUS {
		if roms, err = LoadROMs(exe); err != nil {
			t.Skip(err)
		}
	}
	song, frames := 0, 600
	if v, err := strconv.Atoi(os.Getenv("PZ_TRACE_SONG")); err == nil {
		song = v
	}
	if v, err := strconv.Atoi(os.Getenv("PZ_TRACE_FRAMES")); err == nil && v > 0 {
		frames = v
	}
	e, eng, runErr := engineTraceErr(t, raw, song, frames, roms)
	t.Logf("engine: %d writes, then %v", len(eng), runErr)
	for _, spec := range strings.Split(os.Getenv("PZ_TRACE_PEEK"), ",") {
		var a, n int
		if _, err := fmt.Sscanf(spec, "%x:%d", &a, &n); err == nil && n >= 1 && a+n <= 0x10000 {
			t.Logf("engine RAM %04X: % x", a, e.m.ram[a:a+n])
		}
	}
	if os.Getenv("PZ_TRACE_PEEK") != "" {
		x := &e.m.cia[0]
		t.Logf("engine CIA1: ta=%d tb=%d latchA=%d latchB=%d cra=%02X crb=%02X mask=%02X data=%02X", x.ta, x.tb, x.latchA, x.latchB, x.cra, x.crb, x.mask, x.data)
		x = &e.m.cia[1]
		t.Logf("engine CIA2: ta=%d tb=%d latchA=%d latchB=%d cra=%02X crb=%02X mask=%02X data=%02X", x.ta, x.tb, x.latchA, x.latchB, x.cra, x.crb, x.mask, x.data)
	}
	var got []traceWrite
	var jam int
	cycles := false
	if os.Getenv("PZ_TRACE_UNSYNCED") == "" && (e.m.hasROM || !e.tune.MUS) {
		// The deterministic start (vice_sync_test.go): VICE starts the tune at
		// the engine's cycle, on the same machine.
		cycles = os.Getenv("PZ_TRACE_CYCLES") != ""
		var b *viceBox
		var start uint64
		max := len(eng) + envInt("PZ_TRACE_EXTRA", 1000)
		if n := envInt("PZ_TRACE_MAX", 0); n > 0 {
			// PZ_TRACE_MAX=n PZ_TRACE_HOLD=1: VICE stops at its n-th write;
			// PZ_TRACE_RAMDIFF=1 then compares its RAM with the engine's at
			// the same cycle.
			max = n
		}
		if e.m.hasROM {
			b, start, got, jam = viceTraceSynced(t, exe, e, max,
				time.Duration(envInt("PZ_TRACE_SECONDS", 60))*time.Second, cycles)
		} else {
			b, start, got, jam = viceTracePSIDSynced(t, exe, e, max,
				time.Duration(envInt("PZ_TRACE_SECONDS", 60))*time.Second, cycles)
		}
		if cycles {
			eng = engineAbs(eng, start)
		}
		if os.Getenv("PZ_TRACE_RAMDIFF") != "" && (len(got) > 0 || os.Getenv("PZ_TRACE_AT") != "") {
			clk := b.clock()
			if !e.m.hasROM {
				clk -= start // the PSID start: the engine's cycle c is VICE's start+c
			}
			ramDiff(t, b, e, clk)
		}
		if n := envInt("PZ_TRACE_CHIS", 0); n > 0 {
			t.Logf("VICE at %d, CPU history:\n%s", b.clock(), b.history(n))
		}
		for _, spec := range splitList(os.Getenv("PZ_TRACE_PEEK")) {
			var a, n int
			if _, err := fmt.Sscanf(spec, "%x:%d", &a, &n); err == nil && n >= 1 && a+n <= 0x10000 {
				d, err := b.c.MemoryGet(b.ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: 1, Start: uint16(a), End: uint16(a + n - 1)})
				t.Logf("VICE RAM %04X: % x (%v)", a, d, err)
			}
		}
	} else {
		img := viceImageOf(e)
		got, jam = viceTraceJam(t, exe, img, len(eng)+1000, 60*time.Second, e.timing.Name == "NTSC")
		if len(img.prg) > 0 {
			got = alignStart(eng, got)
		}
	}
	t.Logf("VICE: %d writes, jam at %d (-1: none)", len(got), jam)
	if cycles && len(eng) > 0 && len(got) > 0 {
		off := int64(got[0].cycle) - int64(eng[0].cycle)
		if i := diffCycles(eng, got, off); i >= 0 {
			t.Logf("the cycles agree (VICE %+d) up to write %d: engine %v, VICE %v", off, i, eng[i], got[i])
		} else {
			t.Logf("the cycles of all %d writes agree (VICE %+d)", min(len(eng), len(got)), off)
		}
	}
	// Only the writes both have are compared: 0 means nothing was compared.
	t.Logf("compared %d writes", min(len(eng), len(got)))
	if os.Getenv("PZ_TRACE_LIST") != "" { // PZ_TRACE_LIST=first,count
		var from, n int
		fmt.Sscanf(os.Getenv("PZ_TRACE_LIST"), "%d,%d", &from, &n)
		for i := from; i < from+n; i++ {
			var x, y traceWrite
			if i < len(eng) {
				x = eng[i]
			}
			if i < len(got) {
				y = got[i]
			}
			t.Logf("%5d engine %-30v VICE %v", i, x, y)
		}
	}
	if d := diffTraces(eng, got); d != "" {
		// PZ_TRACE_LOOSE=1: a difference in the number of rounds of a wait
		// loop is not one (see collapseLoops).
		if os.Getenv("PZ_TRACE_LOOSE") != "" {
			if l := diffTraces(collapseLoops(eng), collapseLoops(got)); l == "" {
				t.Logf("differs only in the number of rounds of a wait loop:\n%s", d)
				return
			} else {
				t.Logf("differs when the wait loops are counted once, too:\n%s", l)
			}
		}
		t.Error(d)
	}
}

func TestCollapseLoops(t *testing.T) {
	w := func(pairs ...byte) (out []traceWrite) {
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, traceWrite{reg: pairs[i], val: pairs[i+1]})
		}
		return
	}
	// Runs of one write and of two alternating writes count once; the rest of
	// the writes stay.
	a := w(9, 9, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 3, 3, 1, 1, 2, 2, 1, 1, 2, 2, 1, 1, 2, 2, 1, 1, 2, 2, 4, 4)
	want := w(9, 9, 1, 1, 1, 1, 1, 1, 1, 1, 3, 3, 1, 1, 2, 2, 1, 1, 2, 2, 4, 4)
	if got := collapseLoops(a); diffTraces(got, want) != "" || len(got) != len(want) {
		t.Errorf("a: %v", got)
	}
	// A different value is still a difference.
	c := w(9, 9, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 3, 4)
	d := w(9, 9, 1, 1, 1, 1, 1, 1, 3, 3)
	if diffTraces(collapseLoops(c), collapseLoops(d)) == "" {
		t.Error("a changed value was not found")
	}
}

func splitList(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

func replaceOnce(s, old, new string) string { return strings.Replace(s, old, new, 1) }

// ioVisibleAt says whether the I/O area is banked in for the registers of a
// stop of VICE ($00 is register 55, $01 register 56). Without them it says
// yes.
func ioVisibleAt(regs []binmon.RegisterValue) bool {
	ddr, port, have := byte(0), byte(0), 0
	for _, r := range regs {
		switch r.ID {
		case 55:
			ddr, have = byte(r.Value), have+1
		case 56:
			port, have = byte(r.Value), have+1
		}
	}
	if have < 2 {
		return true
	}
	b := (port&ddr | ^ddr) & 7
	return b&3 != 0 && b&4 != 0
}
