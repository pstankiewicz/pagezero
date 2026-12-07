package debugger

import (
	"testing"
	"time"

	"pagezero/internal/heat"
)

// TestRealHeatMap counts the accesses of a small loop from a real VICE's CPU
// history: the loop writes $D020 and the stack (JSR pushes, RTS pulls) and
// executes the addresses of its code.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/debugger/ -run RealHeatMap -v
func TestRealHeatMap(t *testing.T) {
	e := startReal(t, Options{})
	ctx := e.ctx()
	e.must(e.dbg.Autostart(ctx, e.prg, AutostartOptions{StartAddr: addrStart, HasStartAddr: true}))
	// Wait until the program runs its loop, then let it go.
	bp, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrSub})
	e.must(err)
	e.stop(addrSub, ReasonBreakpoint)
	e.must(e.dbg.RemovePoint(ctx, bp.ID))
	e.must(e.dbg.Continue(ctx))
	if _, err := e.dbg.PrepareHistory(ctx, MinHistory); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	var hc HistoryCapture
	for i := 0; i < 20; i++ {
		if hc, err = e.dbg.CaptureHistory(ctx, 4096); err == nil {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	e.must(err)
	mem := make([]byte, 0, 0x10000)
	for _, base := range []uint16{0, 0x8000} {
		mv, err := e.dbg.ReadMemory(ctx, BankCPU, base, 0x8000)
		e.must(err)
		mem = append(mem, mv.Data...)
	}
	items := make([]heat.Item, len(hc.Entries))
	for i, en := range hc.Entries {
		c := hc.CPU[i]
		items[i] = heat.Item{PC: en.PC, Clock: en.Clock, A: c.A, X: c.X, Y: c.Y, SP: c.SP, P: c.P}
	}
	var m heat.Map
	if n := m.Ingest(items, mem); n < 1000 {
		t.Fatalf("counted only %d instructions", n)
	}
	// The loop: 080F jsr, 0812 stx $d020, 0815 jmp, 081A inx, 081B rts.
	if c := m.At(0xD020); c.Write == 0 || c.Exec != 0 {
		t.Errorf("$D020: %+v", c)
	}
	if c := m.At(addrAfter); c.Exec == 0 || c.Write != 0 {
		t.Errorf("$0812: %+v", c)
	}
	if c := m.At(addrSub); c.Exec == 0 {
		t.Errorf("$081A: %+v", c)
	}
	// The JSR writes its return address to the stack page, the RTS reads it.
	stackW, stackR := uint32(0), uint32(0)
	for a := uint16(0x0100); a < 0x0200; a++ {
		stackW += m.At(a).Write
		stackR += m.At(a).Read
	}
	if stackW == 0 || stackR == 0 {
		t.Errorf("stack writes %d reads %d", stackW, stackR)
	}
	// The counts agree with the loop: one write of $D020 per JSR, two stack
	// writes per JSR.
	if w := m.At(0xD020).Write; stackW < w || stackW > 3*w {
		t.Errorf("stack writes %d for %d writes of $D020", stackW, w)
	}
}
