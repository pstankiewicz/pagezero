package ide

import (
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/debugger"
	"pagezero/internal/ide/idetest"
)

func TestFrameRasterAndInterruptCommands(t *testing.T) {
	fake := idetest.New()
	d := newDebug(fake, &Breakpoints{}, cInfo(t), false, nil)
	d.start()
	defer d.Close()
	fake.StopAt(0x810, debugger.ReasonBreakpoint, "main.c", 5)
	d.StepFrame()
	waitCond(t, "StepFrame", func() bool { return hasCall(fake, "StepFrame") })
	fake.StopAt(0x810, debugger.ReasonStep, "main.c", 5)
	d.RunToRaster(0x80)
	waitCond(t, "RunToRaster", func() bool { return hasCall(fake, "RunToRaster 128") })
	fake.StopAt(0x810, debugger.ReasonStep, "main.c", 5)
	d.ToggleStopOn(InterruptIRQ)
	waitCond(t, "irq on", func() bool { return hasCall(fake, "StopOnInterrupts brk=false irq=true nmi=false") })
	waitCond(t, "status", func() bool { return d.Status().Stops.IRQ })
	d.ToggleStopOn(InterruptBRK)
	waitCond(t, "brk on", func() bool { return hasCall(fake, "StopOnInterrupts brk=true irq=true nmi=false") })
	d.ToggleStopOn(InterruptIRQ)
	waitCond(t, "irq off", func() bool { return hasCall(fake, "StopOnInterrupts brk=true irq=false nmi=false") })
	waitCond(t, "status off", func() bool { st := d.Status().Stops; return st.BRK && !st.IRQ && !st.NMI })

	// A refused setting is not remembered.
	fake.Fail = debugger.ErrNotStopped
	d.ToggleStopOn(InterruptNMI)
	waitCond(t, "refused", func() bool { return hasCall(fake, "StopOnInterrupts brk=true irq=false nmi=true") })
	if d.Status().Stops.NMI {
		t.Fatal("NMI remembered after an error")
	}
}

func TestStepFrameKey(t *testing.T) {
	got, ok := Match(key.Event{Name: key.NameF7, State: key.Press})
	if !ok || got != CmdStepFrame {
		t.Fatalf("F7 = %q, %v", got, ok)
	}
}
