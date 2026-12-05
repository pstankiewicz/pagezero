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
// offset, once the prologue has set the register up; a parameter once the
// stores that write the arguments into their slots (STA (zp),Y) are done.
func TestFetchCVarsFrameRegisterLocal(t *testing.T) {
	in := cInfo(t)
	in.Locals = []debuginfo.Local{
		{Name: "k", Func: "main", Class: "local", Offset: 4, HasOffset: true, FrameReg: 0x02, HasFrameReg: true, Size: 2},
		{Name: "pa", Func: "main", Class: "param", Offset: 6, HasOffset: true, FrameReg: 0x02, HasFrameReg: true, Size: 2},
		{Name: "lost", Func: "main", Class: "local", Offset: 1, HasOffset: true, Size: 1}, // no frame register: no row
	}
	// main at $0810: LDA #0; STA $02; LDA #$30; STA $03 (the frame register is
	// set up at $0818); STA ($06),Y; INY; STA ($06),Y (the two bytes of pa are
	// stored at $0819 and $081C; the second store ends at $081D); NOP; RTS
	code := []byte{0xA9, 0x00, 0x85, 0x02, 0xA9, 0x30, 0x85, 0x03, 0x91, 0x06, 0xC8, 0x91, 0x06, 0xEA, 0x60}
	run := func(pc uint16) []CVarRow {
		fake := idetest.New()
		copy(fake.Mem[0x810:], code)
		fake.Mem[0x02], fake.Mem[0x03] = 0x00, 0x30 // RS0 = $3000
		fake.Mem[0x3004], fake.Mem[0x3005] = 0x34, 0x12
		fake.Mem[0x3006], fake.Mem[0x3007] = 0x78, 0x56
		d := newDebug(fake, &Breakpoints{}, in, false, nil)
		d.start()
		defer d.Close()
		fake.StopAt(pc, debugger.ReasonBreakpoint, "main.c", 6)
		waitCond(t, "stopped", func() bool { return d.Status().Stopped() })
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return d.Fetch(ctx, Request{Want: WantVars}).CVars
	}
	// before the frame register is set up: nothing
	rows := run(0x814)
	if len(rows) < 2 || !rows[0].Unavailable || !rows[1].Unavailable {
		t.Errorf("before the frame is set up: %+v", rows)
	}
	// the register is set up, the argument is not stored yet: k only
	rows = run(0x81B)
	if len(rows) < 2 || rows[0].Name != "k" || rows[0].Unavailable || rows[0].Addr != 0x3004 || debugger.FormatValue(rows[0].Data) != "4660 ($1234)" || !rows[1].Unavailable || !rows[1].Gone {
		t.Errorf("between the stores: %+v", rows)
	}
	// both stores are done: k and pa
	rows = run(0x81D)
	if len(rows) < 2 || rows[1].Name != "pa" || rows[1].Unavailable || rows[1].Addr != 0x3006 || debugger.FormatValue(rows[1].Data) != "22136 ($5678)" {
		t.Errorf("after the stores: %+v", rows)
	}
}
