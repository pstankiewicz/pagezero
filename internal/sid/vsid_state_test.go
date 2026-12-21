package sid

import (
	"context"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"pagezero/internal/m6502"
	"pagezero/internal/vice/binmon"
)

// vsidStopAt runs a PSID file in vsid until the CPU first reaches pc and
// returns the 64 KiB of RAM there (the RAM bank, not what the CPU sees) and
// the CPU registers, read through the binary monitor on 127.0.0.1.
func vsidStopAt(t *testing.T, raw []byte, pc uint16) ([]byte, map[byte]uint16) {
	t.Helper()
	exe := vsidExe(t)
	dir := t.TempDir()
	tune := dir + "/probe.sid"
	if err := os.WriteFile(tune, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-console", "-sounddev", "dummy",
		"-binarymonitor", "-binarymonitoraddress", "ip4://"+addr,
		"-initbreak", "reset", tune)
	confine(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { killTree(cmd); _ = cmd.Wait() }()
	c, err := binmon.Dial(ctx, addr, binmon.DialOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	// vsid stops at the reset; a checkpoint at pc, then on.
	waitStop := func() uint16 {
		for {
			select {
			case m := <-c.Events():
				ev, err := binmon.DecodeEvent(m)
				if err != nil {
					t.Fatal(err)
				}
				if s, ok := ev.(binmon.Stopped); ok {
					return s.PC
				}
			case <-ctx.Done():
				t.Fatal("vsid did not stop")
			}
		}
	}
	_ = waitStop
	if r, err := c.Registers(ctx, binmon.MemMain); err == nil {
		t.Logf("vsid at the connection: %v", r)
	}
	if _, err := c.CheckpointSet(ctx, binmon.CheckpointSpec{Start: pc, End: pc, Op: binmon.OpExec, Stop: true, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := c.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	stopped := false
	for !stopped {
		select {
		case m := <-c.Events():
			ev, err := binmon.DecodeEvent(m)
			if err != nil {
				t.Fatal(err)
			}
			if s, ok := ev.(binmon.Stopped); ok {
				if s.PC != pc {
					t.Fatalf("vsid stopped at $%04X, not $%04X", s.PC, pc)
				}
				stopped = true
			}
		case <-ctx.Done():
			t.Fatal("vsid did not stop at the init address")
		}
	}
	banks, err := c.BanksAvailable(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ram := -1
	for _, b := range banks {
		if b.Name == "ram" {
			ram = int(b.ID)
		}
	}
	if ram < 0 {
		t.Fatalf("no RAM bank in %v", banks)
	}
	// In two halves: the answer's length is 16 bits.
	var mem []byte
	for _, half := range [][2]uint16{{0, 0x7FFF}, {0x8000, 0xFFFF}} {
		b, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: uint16(ram), Start: half[0], End: half[1]})
		if err != nil {
			t.Fatal(err)
		}
		mem = append(mem, b...)
	}
	rv, err := c.Registers(ctx, binmon.MemMain)
	if err != nil {
		t.Fatal(err)
	}
	regs := map[byte]uint16{}
	for _, r := range rv {
		regs[r.ID] = r.Value
	}
	return mem, regs
}

// TestVsidInitState compares the machine at the first instruction of init in
// vsid and in the engine, for the PSID files named in PZ_VSID_STATE (paths
// separated by commas): the RAM, byte by byte, and the registers. It is a
// tool for finding why a tune makes other writes than in vsid.
func TestVsidInitState(t *testing.T) {
	list := os.Getenv("PZ_VSID_STATE")
	if list == "" {
		t.Skip("set PZ_VSID_STATE to PSID files to compare with vsid")
	}
	roms, err := LoadROMs(viceExe(t))
	if err != nil {
		t.Skip(err)
	}
	for _, path := range strings.Split(list, ",") {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		tune, err := Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		name := path[strings.LastIndexAny(path, `/\`)+1:]
		t.Run(name, func(t *testing.T) {
			factory, _ := fakeFactory()
			e, err := NewEngine(tune, Config{NewChip: factory, ROMs: roms})
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			if err := e.Start(tune.StartSong); err != nil {
				t.Fatal(err)
			}
			var eram []byte
			var ecpu m6502.CPU
			// PZ_VSID_STOPAT (hex) compares at another address than init.
			at := tune.InitAddr
			if s := os.Getenv("PZ_VSID_STOPAT"); s != "" {
				v, err := strconv.ParseUint(s, 16, 16)
				if err != nil {
					t.Fatalf("PZ_VSID_STOPAT %q", s)
				}
				at = uint16(v)
			}
			// PZ_VSID_TRACE=n logs the first n instructions from there on.
			steps, _ := strconv.Atoi(os.Getenv("PZ_VSID_TRACE"))
			e.trace = func(c *m6502.CPU) {
				if eram == nil && c.PC == at {
					eram = append([]byte(nil), e.m.ram[:]...)
					ecpu = *c
				}
				if eram != nil && steps > 0 {
					steps--
					var b [3]byte
					for i := range b {
						b[i] = e.m.Read(c.PC + uint16(i))
					}
					in := m6502.Disassemble(b[:], c.PC, 1, nil)
					t.Logf("%6d $%04X %-14s A=%02X X=%02X Y=%02X P=%02X SP=%02X $01=%02X", c.Cycles, c.PC, in[0].Text, c.A, c.X, c.Y, c.P, c.SP, e.m.port)
				}
			}
			for i := 0; i < 50 && eram == nil; i++ {
				if _, err := e.RunFrame(); err != nil {
					t.Fatal(err)
				}
			}
			if eram == nil {
				t.Fatalf("the engine did not reach $%04X", at)
			}
			vram, vregs := vsidStopAt(t, raw, at)
			if dir := os.Getenv("PZ_VSID_STATE_OUT"); dir != "" {
				_ = os.WriteFile(dir+"/"+name+".engine.ram", eram, 0o600)
				_ = os.WriteFile(dir+"/"+name+".vsid.ram", vram, 0o600)
			}
			t.Logf("engine A=%02X X=%02X Y=%02X SP=%02X P=%02X; vsid regs %v", ecpu.A, ecpu.X, ecpu.Y, ecpu.SP, ecpu.P, vregs)
			n := 0
			for a := 0; a < 0x10000; {
				if eram[a] == vram[a] {
					a++
					continue
				}
				b := a
				for b < 0x10000 && eram[b] != vram[b] {
					b++
				}
				n += b - a
				end := min(b, a+16)
				t.Logf("$%04X-$%04X differ: engine % X, vsid % X", a, b-1, eram[a:end], vram[a:end])
				a = b
			}
			t.Logf("%d bytes differ", n)
		})
	}
}

// TestVsidRealTunesOnVsidRAM is TestVsidRealTunes (PZ_VSID_TUNES) with the
// engine's RAM made vsid's at the first instruction of init, but for the
// processor port, the stack page, the vectors at $0314-$0319 and the engine's
// driver: when the writes then agree, what differed was the start state, not
// the emulation. PZ_VSID_KEEP names ranges of the engine's own RAM to keep
// as well ("0400-07FF,E000-FFFF"), to find which part of the state matters.
func TestVsidRealTunesOnVsidRAM(t *testing.T) {
	list := os.Getenv("PZ_VSID_TUNES")
	if list == "" || os.Getenv("PZ_VSID_RAMCOPY") != "1" {
		t.Skip("set PZ_VSID_TUNES and PZ_VSID_RAMCOPY=1")
	}
	var keep [][2]int
	if s := os.Getenv("PZ_VSID_KEEP"); s != "" {
		for _, r := range strings.Split(s, ",") {
			a, b, ok := strings.Cut(r, "-")
			lo, err1 := strconv.ParseUint(a, 16, 16)
			hi, err2 := strconv.ParseUint(b, 16, 16)
			if !ok || err1 != nil || err2 != nil || hi < lo {
				t.Fatalf("PZ_VSID_KEEP %q", s)
			}
			keep = append(keep, [2]int{int(lo), int(hi)})
		}
	}
	roms, err := LoadROMs(viceExe(t))
	if err != nil {
		t.Skip(err)
	}
	const frames = 150
	for _, path := range strings.Split(list, ",") {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		tune, err := Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if tune.Format != FormatPSID || tune.SIDCount() != 1 {
			continue
		}
		name := path[strings.LastIndexAny(path, `/\`)+1:]
		t.Run(name, func(t *testing.T) {
			vram, _ := vsidStopAt(t, raw, tune.InitAddr)
			factory, chips := realFakeFactory()
			e, err := NewEngine(tune, Config{NewChip: factory, ROMs: roms})
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			if err := e.Start(tune.StartSong); err != nil {
				t.Fatal(err)
			}
			boot := len((*chips)[0].writes)
			page := int(e.idle) &^ 0xFF
			done := false
			e.trace = func(c *m6502.CPU) {
				if done || c.PC != tune.InitAddr {
					return
				}
				done = true
				for a := 2; a < 0x10000; a++ {
					own := a >= 0x0100 && a < 0x0200 || a >= 0x0314 && a < 0x031A || a >= page && a < page+0x80
					for _, k := range keep {
						own = own || a >= k[0] && a <= k[1]
					}
					if !own {
						e.m.ram[a] = vram[a]
					}
				}
			}
			for i := 0; i < frames; i++ {
				if _, err := e.RunFrame(); err != nil {
					t.Fatal(err)
				}
			}
			var eng []traceWrite
			for _, w := range (*chips)[0].writes[boot:] {
				if w.Reg <= 0x1C {
					eng = append(eng, traceWrite{reg: w.Reg, val: w.Val, cycle: w.Cycle})
				}
			}
			var got []traceWrite
			for _, w := range vsidWrites(t, raw, frames*int(e.m.frameCyc)) {
				if w.reg <= 0x1C {
					got = append(got, w)
				}
			}
			if len(got) > 0 && got[0].reg == 0x18 && got[0].val == 0x0F {
				got = got[1:]
			}
			t.Logf("engine %d writes, vsid %d", len(eng), len(got))
			if d := diffTraces(eng, got); d != "" {
				t.Error(d)
			}
		})
	}
}
