package ide

import (
	"context"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/ide/idetest"
)

// Variables from DWARF location lists: registers, imaginary registers in zero
// page and constants, by the address of the stop.
func TestFetchCVarsLocationLists(t *testing.T) {
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj"})
	for _, l := range []debuginfo.Line{
		{File: "/proj/main.c", Line: 5, Start: 0x900, End: 0x910},
		{File: "/proj/main.c", Line: 6, Start: 0x910, End: 0x920},
	} {
		b.AddLine(l)
	}
	in := b.Info()
	in.Functions = []debuginfo.Function{{Name: "leaf", Start: 0x900, End: 0x920}}
	loc := func(rs ...debuginfo.LocRange) *debuginfo.Location { return &debuginfo.Location{Ranges: rs} }
	in.Locals = []debuginfo.Local{
		{Name: "w", Func: "leaf", Class: "param", Size: 2, Loc: loc(
			debuginfo.LocRange{Lo: 0x900, Hi: 0x910, Pieces: []debuginfo.LocPiece{{Kind: debuginfo.PieceCPU, Reg: 0, Size: 1}, {Kind: debuginfo.PieceZP, Addr: 5, Size: 1}}},
			debuginfo.LocRange{Lo: 0x910, Hi: 0x918, Pieces: []debuginfo.LocPiece{{Kind: debuginfo.PieceConst, Const: 0x1234, Size: 2}}})},
		{Name: "half", Func: "leaf", Class: "param", Size: 2, Loc: loc(
			debuginfo.LocRange{Lo: 0x900, Hi: 0x920, Pieces: []debuginfo.LocPiece{{Kind: debuginfo.PieceCPU, Reg: 1, Size: 1}}})},
	}
	run := func(code []byte, pc uint16) []CVarRow {
		fake := idetest.New()
		copy(fake.Mem[0x900:], code)
		fake.Mem[5] = 0x77
		d := newDebug(fake, &Breakpoints{}, in, false, nil)
		d.start()
		defer d.Close()
		fake.SetRegs(debugger.Registers{A: 0x11, X: 0x22, PC: pc})
		fake.StopAt(pc, debugger.ReasonBreakpoint, "main.c", 5)
		waitCond(t, "stopped", func() bool { return d.Status().Stopped() })
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return d.Fetch(ctx, Request{Want: WantRegs | WantVars}).CVars
	}
	leaf := []byte{0xEA, 0xEA, 0xEA, 0xEA, 0xEA, 0xEA, 0xEA, 0xEA, 0xEA, 0xEA, 0xEA, 0xEA, 0xEA, 0xEA, 0xEA, 0xEA, 0xEA, 0xEA, 0xEA, 0x60}
	rows := run(leaf, 0x904)
	if len(rows) != 2 || string(rows[0].Data) != "\x11\x77" || rows[0].Reg != "A,reg" || !rows[1].Unavailable || !rows[1].Gone {
		t.Errorf("first range: %+v", rows)
	}
	rows = run(leaf, 0x912)
	if len(rows) != 2 || string(rows[0].Data) != "\x34\x12" || rows[0].Reg != "const" {
		t.Errorf("constant range: %+v", rows)
	}
	rows = run(leaf, 0x91A) // no range covers it
	if len(rows) != 2 || !rows[0].Unavailable || !rows[0].Gone || len(rows[0].Data) != 0 {
		t.Errorf("no range: %+v", rows)
	}
	// a function that calls: its register values are right at the first instruction only
	calls := append([]byte{0xEA, 0xEA, 0xEA, 0xEA, 0x20, 0x00, 0x08}, leaf[7:]...)
	if rows = run(calls, 0x904); !rows[0].Unavailable {
		t.Errorf("after a call: %+v", rows)
	}
	if rows = run(calls, 0x900); rows[0].Unavailable || string(rows[0].Data) != "\x11\x77" {
		t.Errorf("at the entry: %+v", rows)
	}
}
