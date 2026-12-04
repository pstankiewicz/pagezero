package ide

import (
	"context"
	"slices"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/ide/idetest"
)

func cInfo(t *testing.T) *debuginfo.Info {
	t.Helper()
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj"})
	for _, l := range []debuginfo.Line{
		{File: "/proj/main.c", Line: 5, Start: 0x810, End: 0x814},
		{File: "/proj/main.c", Line: 5, Start: 0x814, End: 0x818}, // the same line goes on: one start
		{File: "/proj/main.c", Line: 6, Start: 0x818, End: 0x820},
		{File: "/proj/main.c", Line: 5, Start: 0x830, End: 0x834}, // the same line again, apart
		{File: "/proj/start.s", Line: 1, Start: 0x800, End: 0x810},
	} {
		if !b.AddLine(l) {
			t.Fatalf("line %+v dropped", l)
		}
	}
	in := b.Info()
	in.Functions = []debuginfo.Function{{Name: "main", Start: 0x810, End: 0x840}}
	in.Variables = []debuginfo.Variable{{Name: "total", Addr: 0x2000, Size: 2}, {Name: "counter", Addr: 0x2002, Size: 1}}
	in.Locals = []debuginfo.Local{
		{Name: "n", Func: "main", Class: "static", Addr: 0x2010, HasAddr: true, Size: 1},
		{Name: "i", Func: "main", Class: "auto", Offset: -1, HasOffset: true, Size: 1},
	}
	return in
}

func TestNewLineTableTakesCLinesOnly(t *testing.T) {
	tab := NewLineTable(cInfo(t))
	if tab == nil {
		t.Fatal("no table")
	}
	if _, ok := tab.LineAt(0x805); ok {
		t.Fatal("an assembler line is in the table")
	}
	a, ok1 := tab.LineAt(0x812)
	b, ok2 := tab.LineAt(0x816)
	c, ok3 := tab.LineAt(0x81A)
	if !ok1 || !ok2 || !ok3 || a != b || a == c {
		t.Fatalf("%d %d %d", a, b, c)
	}
	// Adjacent ranges of one line are one start; the apart one is another.
	if got := tab.Checkpoints(debugger.StepOver, 0x812); !slices.Equal(got, []uint16{0x810, 0x818, 0x830}) {
		t.Fatalf("starts %x", got)
	}
	if f, ok := tab.FunctionAt(0x830); !ok || f.Start != 0x810 || f.End != 0x840 {
		t.Fatalf("%+v %v", f, ok)
	}
	if NewLineTable(nil) != nil {
		t.Fatal("a table from nothing")
	}
	b2 := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj"})
	b2.AddLine(debuginfo.Line{File: "/proj/a.asm", Line: 1, Start: 0x800, End: 0x802})
	if NewLineTable(b2.Info()) != nil {
		t.Fatal("a table for an assembler program")
	}
}

func TestStepCommandsPickLineSteppingOnALine(t *testing.T) {
	fake := idetest.New()
	fake.LineStep = true
	d := newDebug(fake, &Breakpoints{}, cInfo(t), false, nil)
	d.start()
	defer d.Close()
	fake.StopAt(0x810, debugger.ReasonBreakpoint, "main.c", 5)
	for _, c := range []struct {
		run  func()
		want string
	}{
		{d.StepOver, "StepLine over"}, {d.StepInto, "StepLine into"}, {d.StepOut, "StepLine out"},
	} {
		c.run()
		waitCond(t, c.want, func() bool { return hasCall(fake, c.want) })
	}
	if hasCall(fake, "StepOver") || hasCall(fake, "StepInto") || hasCall(fake, "StepOut") {
		t.Fatalf("instruction steps: %v", fake.Calls())
	}

	// Off a line (library code, an assembler file): by instruction.
	plain := idetest.New()
	pd := newDebug(plain, &Breakpoints{}, cInfo(t), false, nil)
	pd.start()
	defer pd.Close()
	plain.StopAt(0x805, debugger.ReasonStep, "start.s", 1)
	pd.StepOver()
	pd.StepInto()
	pd.StepOut()
	for _, want := range []string{"StepOver", "StepInto", "StepOut"} {
		waitCond(t, want, func() bool { return hasCall(plain, want) })
	}
	if hasCall(plain, "StepLine") {
		t.Fatalf("line steps: %v", plain.Calls())
	}
}

func TestFetchCVars(t *testing.T) {
	fake := idetest.New()
	fake.Mem[0x2000], fake.Mem[0x2001], fake.Mem[0x2002] = 0xFE, 0xFF, 7
	fake.Mem[0x2010] = 9
	d := newDebug(fake, &Breakpoints{}, cInfo(t), false, nil)
	d.start()
	defer d.Close()
	fake.StopAt(0x812, debugger.ReasonBreakpoint, "main.c", 5)
	waitCond(t, "stopped", func() bool { return d.Status().Stopped() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	snap := d.Fetch(ctx, Request{Want: WantVars})
	if len(snap.CVars) != 3 {
		t.Fatalf("%+v %v", snap.CVars, snap.Errs)
	}
	// The static local of the function PC is in, then the globals.
	if v := snap.CVars[0]; v.Name != "n" || !v.Local || v.Func != "main" || v.Data[0] != 9 {
		t.Fatalf("%+v", v)
	}
	if v := snap.CVars[1]; v.Name != "total" || v.Local || debugger.FormatValue(v.Data) != "65534 ($FFFE), signed -2" {
		t.Fatalf("%+v", v)
	}
	if v := snap.CVars[2]; v.Name != "counter" || debugger.FormatValue(v.Data) != "7 ($07)" {
		t.Fatalf("%+v", v)
	}
}
