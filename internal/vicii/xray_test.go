package vicii

import (
	"context"
	"errors"
	"testing"
)

func TestRecordAndOwners(t *testing.T) {
	prg, _ := assemble(t, `* = $c000
start sei
      lda #$08
      sta $d011
      lda #$01
      sta $d015
      lda #100
      sta $d001
loop  nop
      jmp loop
`)
	for _, v := range []Variant{PAL, NTSC} {
		var got []float64
		rec, err := Record(context.Background(), Job{PRG: prg, Variant: v, Start: 0xC000, Frame: 2, NoIRQ: true}, func(p float64) { got = append(got, p) })
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 3 || got[2] != 1 {
			t.Errorf("progress %v", got)
		}
		f := rec.Frame(0)
		if f == nil || f.Rec.Frame(1) != nil {
			t.Fatal("frame bounds")
		}
		st := f.Stats()
		if st.Cycles != f.Timing.CyclesPerFrame() {
			t.Errorf("%d cycles", st.Cycles)
		}
		// DEN is off and one sprite is on for 21 lines: 5 stolen cycles each.
		if st.ByOwner[OwnerSprite] != 21*5 || st.ByOwner[OwnerBadline] != 0 || st.ByOwner[OwnerNone] != 0 {
			t.Errorf("%v: owners %v", v, st.ByOwner)
		}
		sum := 0
		for _, n := range st.ByOwner {
			sum += n
		}
		if sum != st.Cycles {
			t.Errorf("owners add up to %d of %d", sum, st.Cycles)
		}
		if f.LineStolen(110) != 5 || f.LineStolen(99) != 0 {
			t.Errorf("line 110 %d, line 99 %d", f.LineStolen(110), f.LineStolen(99))
		}
		if f.Instr(110, 30) == nil || f.At(0, 0) != nil || f.At(f.Timing.Lines, 1) != nil || f.OwnerAt(-1, 1) != OwnerNone {
			t.Error("lookups")
		}
	}
}

func TestOwnersOfBadlines(t *testing.T) {
	prg, _ := assemble(t, nopLoopSrc)
	rec, err := Record(context.Background(), Job{PRG: prg, Variant: PAL, Start: 0xC000, Frame: 3, NoIRQ: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	f := rec.Frame(0)
	st := f.Stats()
	if st.ByOwner[OwnerBadline] != 25*43 || st.ByOwner[OwnerSprite] != 0 || st.Badlines != 25 {
		t.Errorf("owners %v, %d badlines", st.ByOwner, st.Badlines)
	}
	if f.OwnerAt(0x33, 12) != OwnerBadline || f.OwnerAt(0x33, 11) != OwnerCPU || f.OwnerAt(0x33, 55) != OwnerCPU {
		t.Error("the stall of line $33 does not span 12 to 54")
	}
}

func TestRecordErrors(t *testing.T) {
	if _, err := Record(context.Background(), Job{Frame: -1}, nil); !errors.Is(err, ErrFrame) {
		t.Errorf("frame -1: %v", err)
	}
	if _, err := Record(context.Background(), Job{PRG: []byte{1}}, nil); !errors.Is(err, ErrNotPRG) {
		t.Errorf("short program: %v", err)
	}
	prg, _ := assemble(t, nopLoopSrc)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Record(ctx, Job{PRG: prg, Start: 0xC000, Frame: 5}, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

func TestWritesAndIRQsInStats(t *testing.T) {
	prg, _ := assemble(t, `* = $c000
start sei
loop  lda #$18
      sta $d011
      sta $d020
      jmp loop
`)
	rec, err := Record(context.Background(), Job{PRG: prg, Variant: PAL, Start: 0xC000, Frame: 1, NoIRQ: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	f := rec.Frame(0)
	st := f.Stats()
	if st.Writes < 1000 {
		t.Errorf("%d writes", st.Writes)
	}
	var sawWrite bool
	for x := 1; x <= f.Timing.Cycles; x++ {
		if len(f.WritesAt(10, x)) > 0 {
			sawWrite = true
		}
	}
	if !sawWrite {
		t.Error("no write in line 10")
	}
}
