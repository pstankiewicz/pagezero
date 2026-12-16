package vicii

import (
	"fmt"
	"strings"
	"testing"
)

// The probe program: a double raster interrupt makes the CPU start the body at
// the same cycle of a line whatever it was doing when the first interrupt came
// (the stable raster technique); the body samples CIA 1's free-running timer
// (a count of CPU cycles, stalls included) into a table. It runs eight
// trials, each with its own padding in front of the body (so the samples fall
// on other cycles) and its own length of the interrupt's tail (so the main
// loop is interrupted at other cycles: the jitter the stabilisation must
// remove). The same program runs on the model and on real VICE
// (vice_test.go), and the tables must agree.
const (
	probeRes     = 0xC200 // 8 trials of probeSamples bytes
	probeSamples = 32
	probeDone    = 0xC3FF // set to 1 when the trials are over
)

// probeSource returns the program. setup runs once before the interrupts are on
// (it may use A and X), body runs in every trial at the stable cycle and must
// use Y as the index of its table (see the sample macro in the text), stable is
// where the interrupt chain has been made jitter free. delay is the length of
// the stabilising delay loop.
func probeSource(line, delay int, setup, body string) string {
	return probeSourcePre(line, delay, 0, setup, body)
}

// probeSourcePre has pre extra NOPs in front of the delay loop.
func probeSourcePre(line, delay, pre int, setup, body string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "LINE = %d\nDELAY = %d\nPRE = %d\nRES = $%04X\nDONE = $%04X\n", line, delay, pre, probeRes, probeDone)
	b.WriteString(`
trial = $fb
tmp = $fc
ptr = $fd
* = $c000
start   sei
        lda #$35
        sta $01
        lda #$7f
        sta $dc0d
        sta $dd0d
        lda $dc0d
        lda $dd0d
        lda #0
        sta trial
        sta DONE
`)
	b.WriteString(setup)
	b.WriteString(`
        lda #<irq1
        sta $fffe
        lda #>irq1
        sta $ffff
        lda #LINE
        sta $d012
        lda $d011
        and #$7f
        sta $d011
        lda #$01
        sta $d01a
        lda #$ff
        sta $d019
        lda #$ff
        sta $dc04
        sta $dc05
        lda #$01
        sta $dc0e
        cli
main    nop
        jmp main

irq1    lda #<irq2
        sta $fffe
        lda #>irq2
        sta $ffff
        inc $d012
        lda #$ff
        sta $d019
        tsx
        cli
        !fill 32, $ea
irq2    txs
        !fill PRE, $ea
        ldx #DELAY
dl      dex
        bne dl
        bit $ea
        lda $d012
        cmp $d012
        beq next
next
stable  lda trial
        and #7
        asl
        asl
        asl
        asl
        asl
        tay
        lda trial
        sta tmp
        sec
        lda #<bodystart
        sbc tmp
        sta ptr
        lda #>bodystart
        sbc #0
        sta ptr+1
        jmp (ptr)
        !fill 16, $ea
bodystart
`)
	b.WriteString(body)
	b.WriteString(`
epilogue
        inc trial
        lda trial
        cmp #8
        bcc more
        lda #1
        sta DONE
        lda #0
        sta $d01a
        lda #$ff
        sta $d019
stop    jmp stop
more    lda trial
        and #7
        tax
        sec
        lda #<tail
        sbc tdel,x
        sta ptr
        lda #>tail
        sbc #0
        sta ptr+1
        jmp (ptr)
        bit $ea
        bit $ea
        !fill 6, $ea
tail    lda #<irq1
        sta $fffe
        lda #>irq1
        sta $ffff
        lda #LINE
        sta $d012
        lda #$ff
        sta $d019
        rti
tdel    !byte 10,8,6,5,4,3,2,1
`)
	return b.String()
}

// sampleMacro is one sample of the timer: 11 cycles.
const sample = "        lda $dc04\n        sta RES,y\n        iny\n"

func repeat(s string, n int) string { return strings.Repeat(s, n) }

// probeTables returns the tables of the eight trials, the timer differences
// between neighbouring samples (mod 256), and the cycle (line, x) of the first
// instruction of the body in each trial.
func probeTables(t testing.TB, v Variant, line, delay int, setup, body string, frames int) (tables [8][probeSamples - 1]int, at [8][2]int) {
	t.Helper()
	m, lab := run(t, v, probeSource(line, delay, setup, body), 0, frames)
	for i := 0; i < 8; i++ {
		for j := 0; j < probeSamples-1; j++ {
			a, b := m.RAM[probeRes+i*probeSamples+j], m.RAM[probeRes+i*probeSamples+j+1]
			tables[i][j] = int(a-b) & 0xFF // the timer counts down
		}
	}
	n := 0
	for i := range m.rec.Instrs {
		in := &m.rec.Instrs[i]
		if in.PC == uint16(lab["bodystart"]) && n < 8 {
			c := m.rec.Cycles[in.Start-m.rec.FirstCycle]
			at[n] = [2]int{int(c.VIC.Line), int(c.VIC.X)}
			n++
		}
	}
	if m.RAM[probeDone] != 1 {
		t.Fatalf("the probe did not finish in %d frames", frames)
	}
	return
}

// irq1Entries returns the cycles (x) at which the first interrupt of a frame
// was taken, as a set.
func irq1Entries(m *Machine, line int) map[int]bool {
	set := map[int]bool{}
	for i := range m.rec.Instrs {
		in := &m.rec.Instrs[i]
		if !in.Interrupt {
			continue
		}
		c := m.rec.Cycles[in.Start-m.rec.FirstCycle]
		if int(c.VIC.Line) == line {
			set[int(c.VIC.X)] = true
		}
	}
	return set
}

func TestProbeStableScan(t *testing.T) {
	for _, v := range []Variant{PAL, NTSC} {
		for pre := 0; pre <= 4; pre++ {
			for delay := 3; delay <= 30; delay++ {
				m, lab := run(t, v, probeSourcePre(49, delay, pre, "", repeat(sample, 8)), 0, 12)
				seen := map[string]bool{}
				var pos string
				for i := range m.rec.Instrs {
					in := &m.rec.Instrs[i]
					if in.PC == uint16(lab["stable"]) {
						c := m.rec.Cycles[in.Start-m.rec.FirstCycle]
						pos = fmt.Sprintf("%d:%d", c.VIC.Line, c.VIC.X)
						seen[pos] = true
					}
				}
				if len(seen) == 1 {
					t.Logf("%v pre %d delay %d: stable at %s; first interrupt at %v", v, pre, delay, pos, irq1Entries(m, 49))
				}
			}
		}
	}
}
