package sid

import (
	"os"
	"testing"

	"pagezero/internal/machine"
)

// A probe of the high nibble of colour RAM reads. In x64sc the four bits the
// colour RAM does not have come from the data bus, which holds what the VIC
// fetched in the first half of the cycle. The program samples $D800 every 8
// cycles (LDA $D800, STA table) in several VIC set-ups; the start in VICE and
// in the model is the first $E5CD of the boot, so both run it from the same
// cycle (TestVICEColorRAM).

const (
	colorProbeTable   = 0x9000 // the samples, then at +colorProbeClock the CIA 1 timer at each
	colorProbeClock   = 0x0800
	colorProbeDone    = 0xCFFF
	colorProbeSamples = 256
	colorProbeCode    = 0xC800
)

type colorSetup struct {
	name  string
	line  byte   // raster line to start at
	setup []byte // code run before the wait
}

func colorSetups() []colorSetup {
	spritesOn := cat(lda(0xFF), sta(0xD015))
	for n := uint16(0); n < 8; n++ {
		spritesOn = cat(spritesOn, lda(0x40+byte(8*n)), sta(0xD001+2*n), lda(0x30+byte(n)), sta(0x07F8+n))
	}
	return []colorSetup{
		{"text", 0x2C, nil},
		{"text-late", 0xF0, nil},
		{"off", 0x2C, cat(lda(0x0B), sta(0xD011))},
		{"bitmap", 0x2C, cat(lda(0x3B), sta(0xD011), lda(0x18), sta(0xD018))},
		{"ecm", 0x2C, cat(lda(0x5B), sta(0xD011), lda(0x15), sta(0xD018))},
		{"bank1", 0x2C, cat(lda(0x1B), sta(0xD011), lda(0x96), sta(0xDD00))},
		{"sprites", 0x38, cat(lda(0x1B), sta(0xD011), spritesOn)},
	}
}

// colorProbeProgram is a PRG at colorProbeCode, out of the VIC's banks 0
// and 1. It first fills $0800-$7FFF with the low nibble of each address in
// the high nibble, so that a sample tells which address the VIC read (a
// sprite pointer at $07F8+n shows as 8+n, a refresh at $3Fxx as the low
// nibble of its counter). Each sample is 23 cycles apart, which goes round
// all the 63 cycles of a line; the low byte of the CIA 1 timer A is kept with
// each, to show that VICE and the model read in the same cycle.
func colorProbeProgram() []byte {
	code := cat(sei(),
		lda(0x08), staZP(0xFC), []byte{0xA0, 0x00, 0x84, 0xFB}, // ($FB) = $0800, Y = 0
		[]byte{0x98, 0x0A, 0x0A, 0x0A, 0x0A, 0x91, 0xFB, 0xC8, 0xD0, 0xF6}, // TYA ASL*4 STA ($FB),Y INY BNE
		[]byte{0xE6, 0xFC, 0xA5, 0xFC, 0xC9, 0x80, 0xD0, 0xEE},             // INC $FC LDA $FC CMP #$80 BNE
	)
	for i, s := range colorSetups() {
		code = cat(code, s.setup)
		// Two frames so that a new DEN or mode is in effect for a whole frame.
		for k := 0; k < 2; k++ {
			code = cat(code,
				ldaAbs(0xD011), []byte{0x10, 0xFB}, // wait for line 256+
				ldaAbs(0xD011), []byte{0x30, 0xFB}, // wait for line 0-255
			)
		}
		code = cat(code, ldaAbs(0xD012), []byte{0xC9, s.line, 0xD0, 0xF9}, ldx(0))
		tab := colorProbeTable + uint16(i*colorProbeSamples)
		clk := tab + colorProbeClock
		// LDA $D800, STA tab,X, LDA $DC04, STA clk,X, INX, BNE: 23 cycles.
		code = cat(code, ldaAbs(0xD800), []byte{0x9D, byte(tab), byte(tab >> 8)},
			ldaAbs(0xDC04), []byte{0x9D, byte(clk), byte(clk >> 8), 0xE8, 0xEA, 0xD0, 0xF0})
	}
	code = cat(code, lda(0x97), sta(0xDD00), lda(0x55), sta(colorProbeDone), jmp(0))
	n := len(code)
	code[n-2], code[n-1] = byte(colorProbeCode+n-3), byte((colorProbeCode+n-3)>>8)
	return append([]byte{byte(colorProbeCode & 0xFF), colorProbeCode >> 8}, code...)
}

// modelColorProbe boots the model with the ROMs to the first $E5CD, as
// viceRunProgram does in VICE, and runs the probe from there. It also
// returns the cycle of each sample's read.
func modelColorProbe(t *testing.T, roms *ROMs, prg []byte, ntsc bool) ([]byte, []uint64) {
	t.Helper()
	tm, clock, mains := machine.C64.PAL, uint64(palClockHz), uint64(50)
	if ntsc {
		tm, clock, mains = machine.C64.NTSC, ntscClockHz, 60
	}
	m := newC64(tm.CyclesPerFrame(), tm.CyclesPerLine, clock, mains)
	copy(m.basic[:], roms.Basic)
	copy(m.kernal[:], roms.Kernal)
	m.setChargen(roms.Chargen)
	m.hasROM = true
	m.reset()
	m.cpu.Reset()
	m.cpu.Cycles = resetCycles
	for i := 0; m.cpu.PC != 0xE5CD; i++ {
		if i > 3_000_000 {
			t.Fatal("the model did not boot")
		}
		m.sync()
		m.cpu.Step()
	}
	copy(m.ram[colorProbeCode:], prg[2:])
	m.cpu.PC = colorProbeCode
	var at []uint64
	for i := 0; i < 2_000_000 && m.ram[colorProbeDone] != 0x55; i++ {
		m.sync()
		pc := m.cpu.PC
		m.cpu.Step()
		if pc >= colorProbeCode && m.ram[pc] == 0xAD && m.ram[pc+1] == 0x00 && m.ram[pc+2] == 0xD8 {
			at = append(at, m.cpu.Cycles)
		}
	}
	if m.ram[colorProbeDone] != 0x55 {
		t.Fatal("the probe did not finish in the model")
	}
	n := colorProbeClock + len(colorSetups())*colorProbeSamples
	return append([]byte(nil), m.ram[colorProbeTable:colorProbeTable+n]...), at
}

func TestVICEColorRAM(t *testing.T) {
	exe := viceExe(t)
	roms, err := LoadROMs(exe)
	if err != nil {
		t.Skip(err)
	}
	if len(roms.Chargen) == 0 {
		t.Skip("no character ROM in this VICE")
	}
	prg := colorProbeProgram()
	n := colorProbeClock + len(colorSetups())*colorProbeSamples
	for _, ntsc := range []bool{false, true} {
		t.Run(map[bool]string{false: "PAL", true: "NTSC"}[ntsc], func(t *testing.T) { colorProbeOne(t, exe, roms, prg, n, ntsc) })
	}
}

func colorProbeOne(t *testing.T, exe string, roms *ROMs, prg []byte, n int, ntsc bool) {
	{
		lineLen, frame := uint64(63), uint64(312*63)
		if ntsc {
			lineLen, frame = 65, 263*65
		}
		got := viceRunProgram(t, exe, ntsc, prg, colorProbeCode, colorProbeDone, colorProbeTable, n)
		model, at := modelColorProbe(t, roms, prg, ntsc)
		bad := 0
		for i, s := range colorSetups() {
			for k := 0; k < colorProbeSamples; k++ {
				j := i*colorProbeSamples + k
				c := at[j]
				line, cyc := (c-1)%frame/lineLen, (c-1)%lineLen+1
				same := got[j] == model[j] && got[colorProbeClock+j] == model[colorProbeClock+j]
				if !same {
					bad++
					if bad <= 40 {
						t.Errorf("ntsc=%v %s sample %d (line %d cycle %d): VICE %02X, model %02X (timer VICE %02X, model %02X)",
							ntsc, s.name, k, line, cyc, got[j], model[j], got[colorProbeClock+j], model[colorProbeClock+j])
					}
				}
				if os.Getenv("PZ_COLOR_DUMP") == s.name {
					t.Logf("ntsc=%v %s %3d line %3d cycle %2d VICE %02X model %02X timer %02X %02X",
						ntsc, s.name, k, line, cyc, got[j], model[j], got[colorProbeClock+j], model[colorProbeClock+j])
				}
			}
		}
		t.Logf("ntsc=%v: %d of %d samples differ", ntsc, bad, len(colorSetups())*colorProbeSamples)
	}
}
