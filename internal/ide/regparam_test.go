package ide

import (
	"context"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/ide/idetest"
)

// regParamInfo has two oscar64-style functions whose first parameter has the
// zero-page cell $0D: f at $0900 gets it in A (the code never reads the cell),
// g at $0910 reads the cell.
func regParamInfo(t *testing.T) *debuginfo.Info {
	t.Helper()
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj"})
	for _, l := range []debuginfo.Line{
		{File: "/proj/main.c", Line: 5, Start: 0x900, End: 0x908},
		{File: "/proj/main.c", Line: 9, Start: 0x910, End: 0x916},
	} {
		if !b.AddLine(l) {
			t.Fatalf("line %+v dropped", l)
		}
	}
	in := b.Info()
	in.Functions = []debuginfo.Function{{Name: "f", Start: 0x900, End: 0x908}, {Name: "g", Start: 0x910, End: 0x916}}
	in.Locals = []debuginfo.Local{
		{Name: "n", Func: "f", Class: "param", Addr: 0x0D, HasAddr: true, Size: 1, CellUnsure: true},
		{Name: "m", Func: "g", Class: "param", Addr: 0x0D, HasAddr: true, Size: 1, CellUnsure: true},
	}
	return in
}

func fetchAt(t *testing.T, pc uint16, a uint8) Snapshot {
	t.Helper()
	fake := idetest.New()
	// f: CLC; ADC $08A0; STA $08A0; RTS      g: LDA $0D; STA $08A0; RTS
	copy(fake.Mem[0x900:], []byte{0x18, 0x6D, 0xA0, 0x08, 0x8D, 0xA0, 0x08, 0x60})
	copy(fake.Mem[0x910:], []byte{0xA5, 0x0D, 0x8D, 0xA0, 0x08, 0x60})
	fake.Mem[0x0D] = 0x2A
	d := newDebug(fake, &Breakpoints{}, regParamInfo(t), false, nil)
	d.start()
	defer d.Close()
	fake.SetRegs(debugger.Registers{A: a, PC: pc})
	fake.StopAt(pc, debugger.ReasonBreakpoint, "main.c", 5)
	waitCond(t, "stopped", func() bool { return d.Status().Stopped() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return d.Fetch(ctx, Request{Want: WantRegs | WantVars})
}

func TestRegisterParameterOfOscar64(t *testing.T) {
	// at the first instruction of f: the value of A
	snap := fetchAt(t, 0x900, 0x07)
	if len(snap.CVars) != 1 || snap.CVars[0].Name != "n" || snap.CVars[0].Reg != "A" || len(snap.CVars[0].Data) != 1 || snap.CVars[0].Data[0] != 7 || snap.CVars[0].Unavailable {
		t.Fatalf("at entry: %+v %v", snap.CVars, snap.Errs)
	}
	// inside f: the cell holds something else, so nothing is shown
	snap = fetchAt(t, 0x901, 0x07)
	if len(snap.CVars) != 1 || !snap.CVars[0].Unavailable || len(snap.CVars[0].Data) != 0 || snap.CVars[0].Reg != "" {
		t.Fatalf("in the body: %+v %v", snap.CVars, snap.Errs)
	}
	// g reads the cell: its value, at the entry and inside
	for _, pc := range []uint16{0x910, 0x912} {
		snap = fetchAt(t, pc, 0x07)
		if len(snap.CVars) != 1 || snap.CVars[0].Name != "m" || snap.CVars[0].Reg != "" || snap.CVars[0].Unavailable || len(snap.CVars[0].Data) != 1 || snap.CVars[0].Data[0] != 0x2A {
			t.Fatalf("g at %#x: %+v %v", pc, snap.CVars, snap.Errs)
		}
	}
}
