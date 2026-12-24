package c64emu

import (
	"math"
	"testing"

	"pagezero/internal/vicii"
)

// The NTSC machine: a 6567R8 (65 cycles on 263 lines at 1022727 Hz), TOD from
// 60 Hz mains.

func TestNTSCTimingTable(t *testing.T) {
	lv := &lineVideo{}
	m := newSynth(t, Config{Video: lv, Standard: vicii.NTSC})
	tm := m.Timing()
	if tm.Variant != vicii.NTSC || tm.Cycles != 65 || tm.Lines != 263 || tm.ClockHz != 1022727 {
		t.Fatalf("timing %+v", tm)
	}
	for i := 0; i < 3; i++ {
		m.RunFrame()
	}
	// The last instruction of a frame may end a few cycles after it.
	if d := lv.steps - 3*65*263; d < 0 || d > 7 || lv.maxLine != 262 || lv.maxX != 65 || lv.starts != 3 {
		t.Fatalf("%d steps, lines up to %d, cycles up to %d, %d frame starts", lv.steps, lv.maxLine, lv.maxX, lv.starts)
	}
	if m.Frame() != 3 {
		t.Fatalf("frame %d", m.Frame())
	}
	if hz := float64(tm.ClockHz) / float64(tm.CyclesPerFrame()); math.Abs(hz-59.826) > 0.001 {
		t.Fatalf("frame rate %.4f Hz", hz)
	}
	// The PAL machine is unchanged.
	pal := newSynth(t, Config{})
	if p := pal.Timing(); p.Cycles != CyclesPerLine || p.Lines != LinesPerFrame || p.ClockHz != ClockHz {
		t.Fatalf("PAL timing %+v", p)
	}
}

// rasterIRQLines runs a raster interrupt on line and returns the lines on
// which the IRQ sequence was entered during a few frames.
func rasterIRQLines(t *testing.T, std vicii.Variant, line int) []int {
	t.Helper()
	m := newSynth(t, Config{Standard: std})
	var got []int
	m.OnExec = func(pc uint16) bool {
		if pc == 0xE100 { // the synthetic KERNAL's IRQ handler
			l, _ := m.Position()
			got = append(got, l)
			m.Poke(0xD019, 0x01) // acknowledge
		}
		return false
	}
	ctrl := byte(0x1B)
	if line > 255 {
		ctrl |= 0x80
	}
	runCode(m, 4*int(m.Timing().CyclesPerFrame()),
		0xA9, ctrl, 0x8D, 0x11, 0xD0, // $D011 with bit 8 of the line
		0xA9, byte(line), 0x8D, 0x12, 0xD0, // $D012
		0xA9, 0x0F, 0x8D, 0x19, 0xD0, // drop the flags latched so far
		0xA9, 0x01, 0x8D, 0x1A, 0xD0, // raster IRQ on
		0xA9, 0x7F, 0x8D, 0x0D, 0xDC, // CIA 1 off
		0x58,             // CLI
		0x4C, 0x1A, 0x10, // $101A JMP *
	)
	return got
}

func TestNTSCRasterIRQLine(t *testing.T) {
	got := rasterIRQLines(t, vicii.NTSC, 262)
	if len(got) < 3 {
		t.Fatalf("raster IRQ on line 262: %v", got)
	}
	for _, l := range got {
		if l != 262 {
			t.Fatalf("IRQ entered on lines %v, want 262", got)
		}
	}
	// Line 300 exists on PAL only.
	if got := rasterIRQLines(t, vicii.NTSC, 300); len(got) != 0 {
		t.Fatalf("NTSC raster IRQ on line 300: %v", got)
	}
	if got := rasterIRQLines(t, vicii.PAL, 300); len(got) < 3 || got[0] != 300 {
		t.Fatalf("PAL raster IRQ on line 300: %v", got)
	}
}

func TestNTSCTODRunsAt60Hz(t *testing.T) {
	m := newSynth(t, Config{Standard: vicii.NTSC})
	m.Poke(0xDC0E, 0x00) // 60 Hz input
	m.Poke(0xDC0B, 0x00)
	m.Poke(0xDC08, 0x00)
	for i := 0; i < 60; i++ { // 60 frames: 1.0029 s
		m.RunFrame()
	}
	if m.todK != 60 {
		t.Fatalf("%d TOD pulses in 60 NTSC frames", m.todK)
	}
	m.Peek(0xDC08)
	sec, tenth := m.read(0xDC09), m.read(0xDC08)
	if sec != 0x01 || tenth != 0 {
		t.Fatalf("after 60 frames: %02X.%d", sec, tenth)
	}
}

// TestSetStandardAtReset: the VIC changes at the next Reset only, and the
// Video and Audio that follow the standard are told.
func TestSetStandardAtReset(t *testing.T) {
	fa := &stdAudio{}
	fv := &stdVideo{}
	m := newSynth(t, Config{Audio: fa, Video: fv})
	m.SetStandard(vicii.NTSC)
	if m.Timing().Variant != vicii.PAL || m.PendingStandard() != vicii.NTSC {
		t.Fatal("the standard changed before the reset")
	}
	m.RunFrame()
	if fv.steps != CyclesPerFrame {
		t.Fatalf("PAL frame of %d cycles", fv.steps)
	}
	m.Reset()
	if m.Timing().Variant != vicii.NTSC || fa.std.Variant != vicii.NTSC || fv.std.Variant != vicii.NTSC {
		t.Fatalf("after reset: machine %v, audio %v, video %v", m.Timing().Variant, fa.std.Variant, fv.std.Variant)
	}
	if fa.resets == 0 {
		t.Fatal("the SID was not reset")
	}
	c0 := m.Cycles()
	m.RunFrame()
	m.RunFrame()
	if d := m.Cycles() - c0; m.Frame() != 2 || d < 2*65*263-7 || d > 2*65*263+7 {
		t.Fatalf("NTSC frames of %d cycles, frame %d", d, m.Frame())
	}
	n := fa.calls
	m.Reset() // same standard: nobody is told
	if fa.calls != n {
		t.Fatal("told again without a change")
	}
	m.SetStandard(vicii.PAL)
	m.Reset()
	if m.Timing().Variant != vicii.PAL || fa.std.Variant != vicii.PAL {
		t.Fatal("back to PAL")
	}
}

type stdAudio struct {
	fakeAudio
	std   vicii.Timing
	calls int
}

func (a *stdAudio) SetStandard(t vicii.Timing) { a.std, a.calls = t, a.calls+1 }

type stdVideo struct {
	fakeVideo
	std vicii.Timing
}

func (v *stdVideo) SetStandard(t vicii.Timing) { v.std = t }

// rasterSplit is a program that runs on both standards: a raster interrupt
// on line 100 makes the border red, one on line 200 makes it blue again. The
// KERNAL is banked out and the IRQ vector at $FFFE points to the handler.
var rasterSplit = []byte{
	0x78,       // $1000 SEI
	0xA9, 0x2F, // LDA #$2F
	0x85, 0x00, // STA $00: the port's outputs
	0xA9, 0x35, // LDA #$35
	0x85, 0x01, // STA $01: RAM under the KERNAL
	0xA9, 0x30, 0x8D, 0xFE, 0xFF, // $FFFE = $1030
	0xA9, 0x10, 0x8D, 0xFF, 0xFF,
	0xA9, 0x7F, 0x8D, 0x0D, 0xDC, // CIA 1 off
	0xAD, 0x0D, 0xDC,
	0xA9, 0x1B, 0x8D, 0x11, 0xD0, // line bit 8 clear
	0xA9, 0x64, 0x8D, 0x12, 0xD0, // line 100
	0xA9, 0x01, 0x8D, 0x1A, 0xD0, // raster IRQ on
	0x58,             // CLI
	0x4C, 0x2B, 0x10, // $102B JMP *
	0xEA, 0xEA, // pad to $1030
	// $1030 the handler
	0xAD, 0x19, 0xD0, 0x8D, 0x19, 0xD0, // acknowledge
	0xAD, 0x12, 0xD0, // LDA $D012
	0xC9, 0x96, // CMP #150
	0xB0, 0x0B, // BCS +11
	0xA9, 0x02, 0x8D, 0x20, 0xD0, // red
	0xA9, 0xC8, 0x8D, 0x12, 0xD0, // next: line 200
	0x40,                         // RTI
	0xA9, 0x06, 0x8D, 0x20, 0xD0, // blue
	0xA9, 0x64, 0x8D, 0x12, 0xD0, // next: line 100
	0x40, // RTI
}

func TestRasterSplitBothStandards(t *testing.T) {
	for _, std := range []vicii.Variant{vicii.PAL, vicii.NTSC} {
		t.Run(std.String(), func(t *testing.T) {
			r := vicii.NewRenderer(std)
			m := newSynth(t, Config{Standard: std, Video: rendererVideo{r}})
			if rasterSplit[0x2B] != 0x4C || rasterSplit[0x30] != 0xAD {
				t.Fatal("the program's layout moved")
			}
			copy(m.ram[0x1000:], rasterSplit)
			regs := m.Registers()
			regs.PC = 0x1000
			m.SetRegisters(regs)
			for i := 0; i < 4; i++ {
				m.RunFrame()
			}
			w, h := r.Size()
			first := 15
			if std == vicii.NTSC {
				first = 31
				if h != vicii.NTSCHeight {
					t.Fatalf("NTSC frame height %d", h)
				}
			}
			fb := r.Frame()
			at := func(line int) byte { return fb[(line-first)*w] } // left border
			for line := first; line < first+h; line++ {
				want := byte(6)
				if line >= 101 && line <= 200 {
					want = 2
				}
				if line == 100 || line == 201 {
					continue // the colour changes within the line
				}
				if got := at(line); got != want {
					t.Fatalf("line %d: border %d, want %d", line, got, want)
				}
			}
		})
	}
}

// lineVideo records the extent of the frames it is shown.
type lineVideo struct {
	steps, starts int
	maxLine       uint16
	maxX          uint8
}

func (v *lineVideo) Step(c vicii.Cycle, _ *[0x40]byte, _ VideoBus) {
	v.steps++
	v.maxLine, v.maxX = max(v.maxLine, c.Line), max(v.maxX, c.X)
	if c.Line == 0 && c.X == 1 {
		v.starts++
	}
}
func (v *lineVideo) Collisions() (byte, byte) { return 0, 0 }

// rendererVideo adapts a vicii.Renderer to Video.
type rendererVideo struct{ r *vicii.Renderer }

func (v rendererVideo) Step(c vicii.Cycle, regs *[0x40]byte, bus VideoBus) { v.r.Step(c, regs, bus) }
func (v rendererVideo) Collisions() (byte, byte)                           { return v.r.Collisions() }

// TestRealKernalDetectsNTSC boots the real KERNAL: its PAL/NTSC check (a
// raster compare on line 311, which an NTSC VIC never reaches) leaves $02A6
// at 1 on PAL and 0 on NTSC, and the KERNAL's 60 Hz timer follows it.
func TestRealKernalDetectsNTSC(t *testing.T) {
	roms := realROMs(t)
	for _, c := range []struct {
		std   vicii.Variant
		flag  byte
		latch uint16
	}{{vicii.PAL, 1, 0x4025}, {vicii.NTSC, 0, 0x4295}} {
		m, err := New(Config{ROMs: roms, Standard: c.std})
		if err != nil {
			t.Fatal(err)
		}
		bootReady(t, m)
		if v := m.ram[0x02A6]; v != c.flag {
			t.Errorf("%v: $02A6 = %d, want %d", c.std, v, c.flag)
		}
		if m.cia1.latchA != c.latch {
			t.Errorf("%v: CIA 1 timer A latch $%04X, want $%04X", c.std, m.cia1.latchA, c.latch)
		}
		if c.std == vicii.NTSC {
			// The machine keeps running BASIC on the NTSC chip.
			m.Type("PRINT 6*7\n")
			runUntil(t, m, 200, "NTSC PRINT", func() bool { return screenHas(m, " 42") })
		}
	}
}
