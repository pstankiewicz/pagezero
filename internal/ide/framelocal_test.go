package ide

import (
	"context"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/ide/idetest"
)

// A local at an offset from a frame register in zero page (llvm-mos keeps its
// software stack pointer in $02/$03) is read at the register's value plus the
// offset.
func TestFetchCVarsFrameRegisterLocal(t *testing.T) {
	in := cInfo(t)
	in.Locals = []debuginfo.Local{
		{Name: "k", Func: "main", Class: "local", Offset: 4, HasOffset: true, FrameReg: 0x02, HasFrameReg: true, Size: 2},
		{Name: "lost", Func: "main", Class: "local", Offset: 1, HasOffset: true, Size: 1}, // no frame register: no row
	}
	fake := idetest.New()
	fake.Mem[0x02], fake.Mem[0x03] = 0x00, 0x30 // RS0 = $3000
	fake.Mem[0x3004], fake.Mem[0x3005] = 0x34, 0x12
	d := newDebug(fake, &Breakpoints{}, in, false, nil)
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
	if v := snap.CVars[0]; v.Name != "k" || !v.Local || v.Addr != 0x3004 || debugger.FormatValue(v.Data) != "4660 ($1234)" {
		t.Fatalf("%+v", v)
	}
}
