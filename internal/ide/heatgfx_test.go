package ide

import (
	"context"
	"testing"
	"time"

	"pagezero/internal/c64/memgfx"
	"pagezero/internal/debugger"
	"pagezero/internal/heat"
	"pagezero/internal/ide/idetest"
	"pagezero/internal/profiler"
)

func TestFetchHeatAndGfx(t *testing.T) {
	fake := idetest.New()
	copy(fake.Mem[0x0810:], []byte{0x8D, 0x20, 0xD0, 0xEA}) // STA $D020
	fake.Mem[0x2000] = 0x80
	fake.Capture = debugger.HistoryCapture{
		Entries: []profiler.Entry{{PC: 0x0810, Clock: 10, Opcode: 0x8D}, {PC: 0x0810, Clock: 20, Opcode: 0x8D}},
		CPU:     []debugger.CPUState{{SP: 0xFF}, {SP: 0xFF}},
	}
	d := newDebug(fake, &Breakpoints{}, nil, false, nil)
	d.start()
	defer d.Close()
	fake.StopAt(0x0810, debugger.ReasonBreakpoint, "", 0)
	waitCond(t, "stopped", func() bool { return d.Status().Stopped() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	snap := d.Fetch(ctx, Request{
		Want: WantHeat | WantMemGfx,
		Heat: HeatRequest{Mode: heat.ModeAll},
		Gfx:  GfxRequest{Addr: 0x2000, Opts: memgfx.Options{Mode: memgfx.Chars, Cols: 1, Rows: 1, FG: 1}},
	})
	if snap.Heat == nil || snap.HeatTotal != 2 || d.HeatAt(0xD020).Write != 2 || d.HeatAt(0x0810).Exec != 2 {
		t.Fatalf("heat: total %d, counts %+v, errs %v", snap.HeatTotal, d.HeatAt(0xD020), snap.Errs)
	}
	if snap.Gfx == nil || snap.Gfx.Bounds().Dx() != 8 || snap.Gfx.NRGBAAt(0, 0) == snap.Gfx.NRGBAAt(1, 0) {
		t.Errorf("gfx: %v", snap.Gfx)
	}
	// The same stop is not sampled twice.
	d.Fetch(ctx, Request{Want: WantHeat})
	if n := fake.Count("CaptureHistory"); n != 1 {
		t.Errorf("%d samples for one stop", n)
	}
	d.HeatReset()
	if d.HeatAt(0xD020).Write != 0 {
		t.Error("reset")
	}
	// A history that is still empty is reported, not shown as nothing.
	fake.CaptureErr = debugger.ErrHistoryEmpty
	fake.StopAt(0x0811, debugger.ReasonStep, "", 0)
	waitCond(t, "next stop", func() bool { s := d.Status(); return s.Stopped() && s.Stop.PC == 0x0811 })
	snap = d.Fetch(ctx, Request{Want: WantHeat})
	if snap.Errs[WantHeat] == "" {
		t.Error("an empty history is not reported")
	}
}
