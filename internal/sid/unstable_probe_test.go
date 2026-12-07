package sid

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"pagezero/internal/machine"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// The unstable opcodes (ANE $8B, LXA $AB, SHA $93/$9F, TAS $9B, SHY $9C,
// SHX $9E, LAS $BB) depend on analogue effects of the chip. x64sc has one
// answer for each, and a tune that uses them (42 of HVSC 85 do) must get the
// same. This probe runs a long list of cases on the model and on VICE and
// compares the results byte for byte.
//
//	PAGEZERO_VICE_TESTS=1 go test -run TestVICEUnstable ./internal/sid
const (
	unstCode    = 0x0900
	unstResults = 0xC000
	unstSand    = 0x8000 // the area the stores go to, cleared first
	unstSandEnd = 0xC000
	unstDone    = 0x03FF
)

type unstBuilder struct {
	code []byte
	res  uint16 // the next result byte
	desc []string
}

func (b *unstBuilder) emit(x ...byte) { b.code = append(b.code, x...) }
func (b *unstBuilder) abs(op byte, a uint16) {
	b.emit(op, byte(a), byte(a>>8))
}

// result stores A, X and the flags (P) of the instruction just run.
func (b *unstBuilder) result(what string) {
	b.abs(0x8D, b.res)   // STA
	b.abs(0x8E, b.res+1) // STX
	b.emit(0x08, 0x68)   // PHP PLA
	b.abs(0x8D, b.res+2) // STA
	b.res += 3
	b.desc = append(b.desc, what)
}

// row stores A, the flags and the stack pointer of the instruction just run
// and restores the stack pointer.
func (b *unstBuilder) row(what string) {
	b.abs(0x8D, b.res)       // STA
	b.emit(0x08, 0x68)       // PHP PLA
	b.abs(0x8D, b.res+1)     // STA
	b.emit(0xBA)             // TSX
	b.abs(0x8E, b.res+2)     // STX
	b.emit(0xA2, 0xFF, 0x9A) // LDX #$FF TXS
	b.res += 3
	b.desc = append(b.desc, what)
}

func unstProgram() *unstBuilder {
	b := &unstBuilder{res: unstResults}
	b.emit(0x78, 0xD8)       // SEI CLD
	b.emit(0xA2, 0xFF, 0x9A) // LDX #$FF TXS
	b.emit(0xA9, 0x34, 0x85, 0x01)
	// Fill the sandbox with a pattern that depends on the low byte (LAS reads it).
	b.emit(0xA9, 0x00, 0x85, 0xFA, 0xA9, 0x80, 0x85, 0xFB, 0xA0, 0x00)
	loop := len(b.code)
	b.emit(0x98, 0x49, 0xA5, 0x91, 0xFA, 0xC8) // TYA EOR #$A5 STA ($FA),Y INY
	b.emit(0xD0, byte(int8(loop-(len(b.code)+2))))
	b.emit(0xE6, 0xFB, 0xA6, 0xFB, 0xE0, 0xC0) // INC $FB LDX $FB CPX #$C0
	b.emit(0xD0, byte(int8(loop-(len(b.code)+2))))
	set := []byte{0x00, 0xFF, 0x55, 0xAA, 0x0F, 0xF0, 0x81, 0x7E}
	// ANE #imm
	short := []byte{0x00, 0xFF, 0x55, 0xAA, 0x0F, 0x81}
	for _, a := range short {
		for _, x := range short {
			for _, m := range short {
				b.emit(0x18, 0xA9, a, 0xA2, x, 0x8B, m)
				b.result(fmt.Sprintf("ANE A=%02X X=%02X #%02X", a, x, m))
			}
		}
	}
	// LXA #imm
	for _, a := range set {
		for _, x := range []byte{0x00, 0xFF} {
			for _, m := range set {
				b.emit(0x18, 0xA9, a, 0xA2, x, 0xAB, m)
				b.result(fmt.Sprintf("LXA A=%02X X=%02X #%02X", a, x, m))
			}
		}
	}
	// The stores and LAS, with and without a page crossing. Every case has its
	// own low byte so that the stores do not meet.
	regs := []byte{0xFF, 0x81, 0xB1, 0x9F}
	lo := byte(0x04)
	for _, op := range []struct {
		name string
		code byte
		kind string // "absY", "zpY", "absX" (SHY)
	}{
		{"SHA abs,Y", 0x9F, "absY"},
		{"SHA (zp),Y", 0x93, "zpY"},
		{"SHX abs,Y", 0x9E, "absY"},
		{"SHY abs,X", 0x9C, "absX"},
		{"TAS abs,Y", 0x9B, "absY"},
		{"LAS abs,Y", 0xBB, "absY"},
	} {
		for _, hi := range []byte{0xB0, 0x95} {
			for _, a := range regs {
				for _, x := range regs {
					for _, cross := range []bool{false, true} {
						lo += 3
						idx := byte(0x01)
						if cross {
							idx = byte(0x100 - int(lo) + 0x08) // lo + idx = $108
						}
						base := uint16(hi)<<8 | uint16(lo)
						switch op.kind {
						case "absY":
							b.emit(0xA9, a, 0xA2, x, 0xA0, idx)
							b.abs(op.code, base)
						case "zpY":
							b.emit(0xA9, byte(base), 0x85, 0xFA, 0xA9, hi, 0x85, 0xFB)
							b.emit(0xA9, a, 0xA2, x, 0xA0, idx)
							b.emit(op.code, 0xFA)
						case "absX":
							b.emit(0xA9, a, 0xA0, x, 0xA2, idx)
							b.abs(op.code, base)
						}
						b.row(fmt.Sprintf("%s hi=%02X A=%02X X=%02X cross=%v", op.name, hi, a, x, cross))
					}
				}
			}
		}
	}
	b.emit(0xA9, 0x55)
	b.abs(0x8D, unstDone)
	end := unstCode + uint16(len(b.code))
	b.abs(0x4C, end) // JMP *
	return b
}

func unstModel(t *testing.T, b *unstBuilder) []byte {
	t.Helper()
	tm := machine.C64.PAL
	m := newC64(tm.CyclesPerFrame(), tm.CyclesPerLine, uint64(palClockHz), 50)
	copy(m.ram[unstCode:], b.code)
	m.cpu.PC = unstCode
	m.cpu.Cycles = 12345
	for i := 0; i < 50_000_000 && m.ram[unstDone] != 0x55; i++ {
		m.sync()
		m.cpu.Step()
	}
	if m.ram[unstDone] != 0x55 {
		t.Fatalf("the probe did not finish in the model (PC=%04X jammed=%v)", m.cpu.PC, m.cpu.Jammed)
	}
	return append([]byte(nil), m.ram[:]...)
}

func unstVICE(t *testing.T, exe string, b *unstBuilder) []byte {
	t.Helper()
	cfg := vice.Config{Exe: exe, SoundDevice: "dummy", WarpUntilStart: true, ExtraArgs: []string{"-warp"},
		StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	time.Sleep(5 * time.Second)
	c := s.Client()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	const ram = 1
	if err := c.MemorySet(ctx, binmon.MemMain, ram, unstDone, []byte{0}, false); err != nil {
		t.Fatal(err)
	}
	if err := c.MemorySet(ctx, binmon.MemMain, ram, unstCode, b.code, false); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RegistersSet(ctx, binmon.MemMain, []binmon.RegisterValue{{ID: 3, Value: unstCode}}); err != nil {
		t.Fatal(err)
	}
	if err := c.Resume(ctx); err != nil {
		t.Logf("resume: %v", err)
	}
	for i := 0; i < 120; i++ {
		time.Sleep(500 * time.Millisecond)
		d, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: ram, Start: unstDone, End: unstDone})
		if err == nil && len(d) == 1 && d[0] == 0x55 {
			img := make([]byte, 0, 0x10000)
			for a := 0; a < 0x10000; a += 0x1000 {
				part, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: ram, Start: uint16(a), End: uint16(a + 0xFFF)})
				if err != nil {
					t.Fatal(err)
				}
				img = append(img, part...)
			}
			return img
		}
	}
	t.Fatal("the probe did not finish in VICE")
	return nil
}

func TestVICEUnstable(t *testing.T) {
	exe := viceExe(t)
	b := unstProgram()
	model := unstModel(t, b)
	vc := unstVICE(t, exe, b)
	var diffs []string
	n := 0
	for a := unstResults; a < int(b.res); a++ {
		if model[a] != vc[a] {
			n++
			if len(diffs) < 40 {
				diffs = append(diffs, fmt.Sprintf("result $%04X: model %02X VICE %02X", a, model[a], vc[a]))
			}
		}
	}
	for a := unstSand; a < unstSandEnd; a++ {
		if model[a] != vc[a] {
			n++
			if len(diffs) < 80 {
				diffs = append(diffs, fmt.Sprintf("sandbox $%04X: model %02X VICE %02X", a, model[a], vc[a]))
			}
		}
	}
	if n > 0 {
		t.Errorf("%d bytes differ (%d bytes of code)\n%s", n, len(b.code), strings.Join(diffs, "\n"))
	}
}
