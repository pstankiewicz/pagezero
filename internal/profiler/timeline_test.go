package profiler

import (
	"errors"
	"testing"

	"pagezero/internal/machine"
)

const (
	opDEX = 0xCA // 2 cycles
	opBNE = 0xD0 // 3 cycles
	opNOP = 0xEA
)

// synth makes the history of a program like the real test's: the main loop
// (DEX at $0841, BNE at $0842, 5 cycles per round) runs all the time, and a
// raster interrupt on irqLine runs the handler at $0845 (a loop of DEX at
// $084C and BNE at $084D, then JMP at $084F) for about irqCycles cycles after
// an entry of 7 cycles. It returns the entries from clock from up to (not
// including) the instruction that starts at or after to.
func synth(tm machine.Timing, from, to uint64, irqLine, irqCycles int) []Entry {
	f := uint64(tm.CyclesPerLine * tm.Lines)
	var out []Entry
	clock := from
	// The first raster interrupt at or after from.
	next := from/f*f + uint64(irqLine*tm.CyclesPerLine) + 1
	if next < from {
		next += f
	}
	inMain := true
	var irqEnd uint64
	phase, irqPhase := 0, 0
	for clock < to {
		if inMain && clock >= next {
			next += f
			inMain = false
			clock += 7 // the interrupt entry
			irqEnd = clock + uint64(irqCycles)
			irqPhase = 0
		}
		if !inMain {
			switch {
			case clock >= irqEnd:
				out = append(out, Entry{PC: 0x084F, Clock: clock, Opcode: 0x4C}) // JMP
				clock += 3 + 6                                                   // and the RTI
				inMain = true
			case irqPhase == 0:
				out = append(out, Entry{PC: 0x084C, Clock: clock, Opcode: opDEX})
				clock += 2
				irqPhase = 1
			default:
				out = append(out, Entry{PC: 0x084D, Clock: clock, Opcode: opBNE})
				clock += 3
				irqPhase = 0
			}
			continue
		}
		if phase == 0 {
			out = append(out, Entry{PC: 0x0841, Clock: clock, Opcode: opDEX})
			clock += 2
			phase = 1
		} else {
			out = append(out, Entry{PC: 0x0842, Clock: clock, Opcode: opBNE})
			clock += 3
			phase = 0
		}
	}
	return out
}

func TestTimelineIRQSpan(t *testing.T) {
	tm := machine.C64.PAL
	f := uint64(tm.CyclesPerLine * tm.Lines)
	// Two and a half frames, starting in the middle of one.
	from := 40*f + 20*uint64(tm.CyclesPerLine)
	entries := synth(tm, from, from+f*5/2, 100, 1260) // about 20 lines
	last := entries[len(entries)-1]
	stopClock := last.Clock + uint64(2)
	if last.Opcode == opBNE {
		stopClock = last.Clock + 3
	}
	stop := Stop{Line: int(stopClock % f / uint64(tm.CyclesPerLine)), Cycle: int(stopClock % f % uint64(tm.CyclesPerLine)), HasRaster: true}

	tl := NewTimeline(tm)
	n, err := tl.Add(entries, stop, NewInfoSource(testInfo(t), nil))
	if err != nil {
		t.Fatal(err)
	}
	if n < 2 || !tl.Calibrated || tl.Phase != 0 {
		t.Fatalf("frames %d calibrated %v phase %d", n, tl.Calibrated, tl.Phase)
	}
	complete := 0
	for _, fr := range tl.Frames {
		if fr.Complete {
			complete++
		}
	}
	if complete != 1 && complete != 2 {
		t.Fatalf("%d complete frames of %d", complete, len(tl.Frames))
	}
	irq := -1
	for i, r := range tl.Routines {
		if r.Name == "irq" {
			irq = i
		}
	}
	if irq < 0 {
		t.Fatalf("routines %+v", tl.Routines)
	}
	// The merged view: irq owns lines 100 to about 120, logic or main the rest.
	var span *Span
	for _, s := range tl.Spans(Merged) {
		if s.Routine == irq {
			s := s
			span = &s
		}
	}
	if span == nil {
		t.Fatalf("no span of irq in %+v", tl.Spans(Merged))
	}
	if span.First != 100 && span.First != 101 || span.Last < 118 || span.Last > 121 {
		t.Fatalf("irq lines %d-%d", span.First, span.Last)
	}
	var st RoutineStat
	for _, s := range tl.Stats(Merged) {
		if s.Index == irq {
			st = s
		}
	}
	// About 1260 + 3 + 6 cycles per frame, within a line.
	if st.Cycles < 1200 || st.Cycles > 1330 || st.Lines < 19 || st.Lines > 21.2 {
		t.Fatalf("irq stat %+v", st)
	}
	if sh := tl.LineShares(Merged, 110); len(sh) != 1 || sh[0].Routine != irq || sh[0].Cycles != 63 {
		t.Fatalf("shares of line 110: %+v", sh)
	}
	// Every cycle of a complete frame is accounted for.
	for _, fr := range tl.Frames {
		if !fr.Complete {
			continue
		}
		var sum int
		for _, l := range fr.Lines {
			for _, s := range l {
				sum += s.Cycles
			}
		}
		if sum != 19656 {
			t.Fatalf("frame covers %d cycles", sum)
		}
	}
}

func TestTimelinePhaseFromRegisters(t *testing.T) {
	tm := machine.C64.PAL
	f := uint64(tm.CyclesPerLine * tm.Lines)
	// A machine whose counter is 500 cycles ahead of the beam.
	const shift = 500
	from := 10*f + shift + 5*63
	entries := synth(tm, from, from+f*2, 100, 1260)
	_ = entries
	// Rebuild with the interrupt following the shifted beam: the synthetic
	// generator puts it by the counter, so shift the clocks back instead.
	base := synth(tm, from-shift, from-shift+f*2, 100, 1260)
	for i := range base {
		base[i].Clock += shift
	}
	last := base[len(base)-1]
	stopClock := last.Clock + 3
	beam := stopClock - shift
	stop := Stop{Line: int(beam % f / 63), Cycle: int(beam % f % 63), HasRaster: true}
	tl := NewTimeline(tm)
	if _, err := tl.Add(base, stop, NewInfoSource(testInfo(t), nil)); err != nil {
		t.Fatal(err)
	}
	if tl.Calibrated || tl.Phase < shift-3 || tl.Phase > shift+3 {
		t.Fatalf("calibrated %v phase %d", tl.Calibrated, tl.Phase)
	}
	for _, s := range tl.Spans(Merged) {
		if tl.Routines[s.Routine].Name == "irq" && (s.First < 99 || s.First > 102) {
			t.Fatalf("irq starts at line %d", s.First)
		}
	}
}

func TestTimelineNTSCAndRejects(t *testing.T) {
	tm := machine.C64.NTSC
	f := uint64(tm.CyclesPerLine * tm.Lines)
	if f != 17095 {
		t.Fatalf("NTSC frame is %d cycles", f)
	}
	from := 3 * f
	entries := synth(tm, from, from+f*2, 50, 650)
	tl := NewTimeline(tm)
	if _, err := tl.Add(entries, Stop{}, NewInfoSource(testInfo(t), nil)); err != nil {
		t.Fatal(err)
	}
	var got *Span
	for _, s := range tl.Spans(Merged) {
		if tl.Routines[s.Routine].Name == "irq" {
			s := s
			got = &s
		}
	}
	if got == nil || got.First < 50 || got.First > 51 || got.Last < 59 || got.Last > 61 {
		t.Fatalf("NTSC irq span %+v", got)
	}
	if _, err := tl.Add(entries[:1], Stop{}, NewInfoSource(nil, nil)); !errors.Is(err, ErrNoHistory) {
		t.Fatalf("%v", err)
	}
	back := append([]Entry{}, entries[:10]...)
	back[5].Clock = 1
	if _, err := tl.Add(back, Stop{}, NewInfoSource(nil, nil)); err == nil {
		t.Fatal("a history that goes backwards was accepted")
	}
	if _, err := NewTimeline(machine.Timing{}).Add(entries, Stop{}, NewInfoSource(nil, nil)); err == nil {
		t.Fatal("no timing was accepted")
	}
}

func TestTimelinePlayerAndOutside(t *testing.T) {
	tm := machine.C64.PAL
	f := uint64(tm.CyclesPerLine * tm.Lines)
	from := 7 * f
	entries := synth(tm, from, from+f*2, 100, 630)
	src := NewInfoSource(testInfo(t), []AddrRange{{0x0845, 0x0852}})
	tl := NewTimeline(tm)
	if _, err := tl.Add(entries, Stop{}, src); err != nil {
		t.Fatal(err)
	}
	cycles, lines, ok := tl.PlayerTime(Merged)
	if !ok || lines < 9 || lines > 11 || cycles < 600 {
		t.Fatalf("player time %v cycles %v lines %v", ok, cycles, lines)
	}
	// An address the build does not know is grouped by where it lies.
	e2 := []Entry{{PC: 0xFF48, Clock: 1000, Opcode: opNOP}, {PC: 0xFF49, Clock: 1002, Opcode: opNOP}, {PC: 0xFF4A, Clock: 1004, Opcode: opNOP}}
	tl2 := NewTimeline(tm)
	if _, err := tl2.Add(e2, Stop{}, NewInfoSource(nil, nil)); err != nil {
		t.Fatal(err)
	}
	if len(tl2.Routines) != 1 || tl2.Routines[0].Name != "KERNAL" || tl2.Routines[0].Project {
		t.Fatalf("%+v", tl2.Routines)
	}
}

func TestSamplerOverlap(t *testing.T) {
	tm := machine.C64.PAL
	all := synth(tm, 1000, 1000+19656, 100, 630)
	s := NewSampler()
	// Three windows that overlap by a few instructions, and one that does not.
	s.Add(all[:400])
	s.Add(all[390:800])
	s.Add(all[1000:1200])
	p := s.Profile()
	if !p.Sampled || p.Windows != 3 {
		t.Fatalf("%+v", p)
	}
	// The first two windows add up to all[0..799) with no instruction twice:
	// their time is the span from the first to the 800th instruction's start.
	var want uint64 = all[799].Clock - all[0].Clock
	want += all[1199].Clock - all[1000].Clock
	if p.Total != want {
		t.Fatalf("total %d, want %d", p.Total, want)
	}
	var sum uint64
	for _, in := range p.Instrs {
		sum += in.Cycles
	}
	if sum != p.Total {
		t.Fatalf("instructions add up to %d, total %d", sum, p.Total)
	}
	a := Analyze(p, NewInfoSource(testInfo(t), nil))
	if len(a.Hot) < 1 || a.Hot[0].Name != "logic" {
		t.Fatalf("hot %+v", a.Hot)
	}
	s.Add(nil)
	if s.Windows() != 3 {
		t.Fatal("an empty window counted")
	}
}
