package scratchpad

import (
	"context"
	"strings"
	"testing"

	"pagezero/internal/asmtest"
	"pagezero/internal/m6502"
)

func run(t *testing.T, s *asmtest.Session, src string, syms map[string]int64) asmtest.Outcome {
	t.Helper()
	e, diags := Assemble(src, syms)
	if len(diags) != 0 {
		t.Fatalf("%q: %+v", src, diags)
	}
	return s.Run(context.Background(), e, CycleLimit, MaxChanges)
}

func TestRunAndCycles(t *testing.T) {
	s := asmtest.NewSession(nil)
	o := run(t, s, "lda #$01\nsta $d020", nil)
	if o.A != 1 || o.Stop != asmtest.StopEnd || o.Cycles != 6 {
		t.Fatalf("%+v", o)
	}
	if o.PC != Origin+5 {
		t.Fatalf("PC %04x", o.PC)
	}
	if len(o.Changes) != 1 || o.Changes[0] != (asmtest.Change{Addr: 0xD020, Old: 0, New: 1}) {
		t.Fatalf("changes %+v", o.Changes)
	}
}

func TestStateCarriesAndReset(t *testing.T) {
	s := asmtest.NewSession(nil)
	run(t, s, "ldx #5\nlda #$80\nsta $10", nil)
	o := run(t, s, "inx\ntxa\nclc\nadc $10", nil)
	if o.X != 6 || o.A != 0x86 || o.SP != 0xFF || o.P&m6502.FlagN == 0 {
		t.Fatalf("%+v", o)
	}
	s.Reset()
	o = run(t, s, "nop", nil)
	if o.X != 0 || o.A != 0 {
		t.Fatalf("after reset %+v", o)
	}
	o = run(t, s, "lda $10", nil)
	if o.A != 0 {
		t.Fatalf("memory survived the reset: %+v", o)
	}
}

func TestRTSAndBRKAndJSR(t *testing.T) {
	s := asmtest.NewSession(nil)
	o := run(t, s, "jsr sub\nrts\nsub: inx\nrts", nil)
	if o.Stop != asmtest.StopRTS || o.X != 1 || o.SP != 0xFF {
		t.Fatalf("%+v", o)
	}
	o = run(t, s, "iny\nbrk\niny", nil)
	if o.Stop != asmtest.StopBRK || o.Y != 1 {
		t.Fatalf("%+v", o)
	}
}

func TestInstructionLimit(t *testing.T) {
	s := asmtest.NewSession(nil)
	e, d := Assemble("loop: jmp loop", nil)
	if len(d) != 0 {
		t.Fatal(d)
	}
	o := s.Run(context.Background(), e, 1000, MaxChanges)
	if o.Stop != asmtest.StopLimit || o.Cycles < 1000 || o.Cycles > 1003 {
		t.Fatalf("%+v", o)
	}
}

func TestCancel(t *testing.T) {
	s := asmtest.NewSession(nil)
	e, _ := Assemble("loop: jmp loop", nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	o := s.Run(ctx, e, 1<<40, MaxChanges)
	if o.Stop != asmtest.StopCanceled {
		t.Fatalf("%+v", o)
	}
}

func TestChangesListAndCap(t *testing.T) {
	s := asmtest.NewSession(nil)
	o := run(t, s, "ldx #0\nloop: txa\nsta $0400,x\ninx\nbne loop", nil)
	if o.NChanges != 255 || len(o.Changes) != MaxChanges {
		t.Fatalf("n=%d listed=%d", o.NChanges, len(o.Changes))
	}
	if o.Changes[0].Addr != 0x401 || o.Changes[0].Old != 0 || o.Changes[0].New != 1 {
		t.Fatalf("%+v", o.Changes[0])
	}
	// the code's own bytes are not changes, a data entry's bytes are
	o = run(t, s, "*=$0800\n.byte 1,2,3", nil)
	if o.NChanges != 3 {
		t.Fatalf("%+v", o)
	}
}

func TestAssemblerErrors(t *testing.T) {
	_, d := Assemble("lda #1\nlda nosuch\n", nil)
	if len(d) != 1 || d[0].Line != 2 || d[0].Col != 5 || !strings.Contains(d[0].Message, "nosuch") {
		t.Fatalf("%+v", d)
	}
	_, d = Assemble(strings.Repeat("nop\n", MaxSource), nil)
	if len(d) != 1 || d[0].Kind != KindTooLong {
		t.Fatalf("%+v", d)
	}
}

func TestNumbersAndSymbols(t *testing.T) {
	s := asmtest.NewSession(nil)
	o := run(t, s, "lda #%101\nldx #0x1F\nldy #10", nil)
	if o.A != 5 || o.X != 0x1F || o.Y != 10 {
		t.Fatalf("%+v", o)
	}
	run(t, s, "sta sym ; 0x10 in a comment", map[string]int64{"sym": 0x10})
	if o := run(t, s, "lda $10", nil); o.A != 5 {
		t.Fatalf("%+v", o)
	}
	if got := Normalize("a 0x10 \"0x10\" ; 0x10\nx0x1 0x"); got != "a $010 \"0x10\" ; 0x10\nx0x1 0x" {
		t.Fatalf("%q", got)
	}
	m := Symbols([]string{"a", "b.c", "a", "d", "d", "9x"}, []uint16{1, 2, 3, 4, 4, 5})
	if len(m) != 1 || m["d"] != 4 {
		t.Fatalf("%v", m)
	}
}
