package debugger

import (
	"testing"
	"time"

	"pagezero/internal/c64/basicvars"
	"pagezero/internal/vice/binmon"
)

// basicMem puts a stopped BASIC program into the fake: CURLIN = line, one
// float variable I = 15.
func basicMem(f *fakeVICE, line int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mem[0x39], f.mem[0x3A] = byte(line), byte(line>>8)
	f.mem[0x2D], f.mem[0x2E] = 0x00, 0x09 // VARTAB
	f.mem[0x2F], f.mem[0x30] = 0x07, 0x09 // ARYTAB
	f.mem[0x31], f.mem[0x32] = 0x07, 0x09 // STREND
	f.mem[0x0900], f.mem[0x0901] = 'I', 0
	v, _ := basicvars.EncodeMFLPT(15)
	copy(f.mem[0x0902:], v[:])
}

func waitEvent(t *testing.T, ch <-chan BasicRunEvent) BasicRunEvent {
	t.Helper()
	select {
	case ev := <-ch:
		return ev
	case <-time.After(5 * time.Second):
		t.Fatal("no event")
	}
	return BasicRunEvent{}
}

func TestBasicWatchError(t *testing.T) {
	f := newFake(t)
	c := f.client(t)
	ch := make(chan BasicRunEvent, 4)
	w, err := WatchBasic(ctxT(t, 5*time.Second), c, BasicWatchOptions{Notify: func(ev BasicRunEvent) { ch <- ev }})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	f.mu.Lock()
	ecp, ok1 := f.cps[w.errC]
	ncp, ok2 := f.cps[w.endC]
	f.mu.Unlock()
	if !ok1 || !ok2 || ecp.spec.Start != 0xA437 || ncp.spec.Start != 0xA84B || !ecp.spec.Stop || ecp.cond != "@cpu:$3a != $ff" || ncp.cond != ecp.cond {
		t.Fatalf("checkpoints %+v %+v", ecp, ncp)
	}
	exits := f.count(binmon.CmdExit)
	basicMem(f, 120)
	f.mu.Lock()
	f.regs[rX] = 18
	f.mu.Unlock()
	f.hit(0xA437, w.errC)
	ev := waitEvent(t, ch)
	if ev.Kind != BasicRunError || ev.Err != 18 || ev.Text != "?BAD SUBSCRIPT ERROR" || ev.Line != 120 {
		t.Fatalf("event %+v", ev)
	}
	if ev.Vars == nil || len(ev.Vars.Vars) != 1 || ev.Vars.Vars[0].Name != "I" || ev.Vars.Vars[0].Value.Float != 15 {
		t.Fatalf("vars %+v", ev.Vars)
	}
	deadline := time.Now().Add(5 * time.Second)
	for f.count(binmon.CmdExit) == exits {
		if time.Now().After(deadline) {
			t.Fatal("the program was not let go")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestBasicWatchEndAndBreak(t *testing.T) {
	f := newFake(t)
	c := f.client(t)
	ch := make(chan BasicRunEvent, 4)
	w, err := WatchBasic(ctxT(t, 5*time.Second), c, BasicWatchOptions{Notify: func(ev BasicRunEvent) { ch <- ev }})
	if err != nil {
		t.Fatal(err)
	}
	basicMem(f, 30)
	f.mu.Lock()
	f.regs[rFL] = 0x20 // carry clear: END
	f.mu.Unlock()
	f.hit(basicEndHook, w.endC)
	if ev := waitEvent(t, ch); ev.Kind != BasicRunEnd || ev.Line != 30 {
		t.Fatalf("END: %+v", ev)
	}
	f.mu.Lock()
	f.regs[rFL] = 0x21 // carry set: STOP
	f.mu.Unlock()
	f.hit(basicEndHook, w.endC)
	if ev := waitEvent(t, ch); ev.Kind != BasicRunBreak || ev.Text != "BREAK" {
		t.Fatalf("BREAK: %+v", ev)
	}
	// a stop that is not the watch's (a command, another checkpoint) is
	// no event
	f.hit(0x1000)
	select {
	case ev := <-ch:
		t.Fatalf("event %+v", ev)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestBasicWatchDialectAndHold(t *testing.T) {
	f := newFake(t)
	c := f.client(t)
	ch := make(chan BasicRunEvent, 4)
	w, err := WatchBasic(ctxT(t, 5*time.Second), c, BasicWatchOptions{Dialect: true, Hold: true, Notify: func(ev BasicRunEvent) { ch <- ev }})
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	n := len(f.cps)
	cp := f.cps[w.errC]
	f.mu.Unlock()
	if n != 1 || w.endC != 0 || cp.spec.Start != 0xE38B || cp.cond != "(@cpu:$3a != $ff) && (X < $80)" {
		t.Fatalf("%d checkpoints, %+v", n, cp)
	}
	exits := f.count(binmon.CmdExit)
	basicMem(f, 10)
	f.mu.Lock()
	f.regs[rX] = 13
	f.mu.Unlock()
	f.hit(0xE38B, w.errC)
	if ev := waitEvent(t, ch); ev.Err != 13 || ev.Text != "?OUT OF DATA ERROR" {
		t.Fatalf("%+v", ev)
	}
	time.Sleep(50 * time.Millisecond)
	if f.count(binmon.CmdExit) != exits {
		t.Fatal("Hold let the program go")
	}
}

func TestBasicWatchBadMemoryIsSafe(t *testing.T) {
	f := newFake(t)
	c := f.client(t)
	ch := make(chan BasicRunEvent, 1)
	w, err := WatchBasic(ctxT(t, 5*time.Second), c, BasicWatchOptions{Notify: func(ev BasicRunEvent) { ch <- ev }})
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	for i := range 0x100 {
		f.mem[i] = 0xFF // pointers out of order
	}
	f.mem[0x3A] = 0x00
	f.regs[rX] = 99
	f.mu.Unlock()
	f.hit(0xA437, w.errC)
	ev := waitEvent(t, ch)
	if ev.Vars != nil && len(ev.Vars.Vars) != 0 || ev.Text != "?ERROR 99" {
		t.Fatalf("%+v", ev)
	}
}
