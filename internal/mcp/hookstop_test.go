package mcp

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
)

func TestIsHookStop(t *testing.T) {
	hooks := []uint16{hookGetin, hookInput}
	for _, c := range []struct {
		st   *debugger.Stop
		want bool
	}{
		{nil, false},
		{&debugger.Stop{PC: hookGetin, Reason: debugger.ReasonBreakpoint}, true},
		{&debugger.Stop{PC: hookInput, Reason: debugger.ReasonBreakpoint}, true},
		{&debugger.Stop{PC: hookGetin, Reason: debugger.ReasonPause}, false}, // the agent's pause landed there
		{&debugger.Stop{PC: 0x0900, Reason: debugger.ReasonBreakpoint}, false},
	} {
		if got := isHookStop(c.st, hooks); got != c.want {
			t.Errorf("%+v: %v", c.st, got)
		}
	}
}

// Audit 73, R73-B2: Debug.Continue goes out on a goroutine of its own, so
// answer_keys returned while the session still showed the stop at its hook,
// and the next call (pause) reported the program stopped there. The tool now
// returns only once the program runs.
func TestAnswerKeysReturnsRunning(t *testing.T) {
	old := answerSettle
	answerSettle = 2 * time.Second
	defer func() { answerSettle = old }()
	for i := 0; i < 10; i++ {
		r := liveRig(t)
		ctx := context.Background()
		fin := make(chan struct{})
		go func() {
			defer close(fin)
			for r.dbg.Count("Continue") < 1 {
				time.Sleep(time.Millisecond)
			}
			_ = r.dbg.WriteMemory(ctx, debugger.BankRAM, 0xC6, []byte{0})
			r.dbg.StopAt(hookGetin, debugger.ReasonBreakpoint, "", 0)
			waitKeyFed(r)
			fakeGetKey(r)
			r.dbg.StopAt(hookGetin, debugger.ReasonBreakpoint, "", 0) // waits for the next key
		}()
		r.dbg.StopAt(0x0900, debugger.ReasonRunTo, "", 0)
		out := r.ok("answer_keys", map[string]any{"keys": []string{"{return}"}, "max_answers": 1, "timeout_seconds": 5})
		<-fin
		if out["reason"] != "max_answers" || out["answers"].(float64) != 1 {
			t.Fatalf("run %d: %v", i, out)
		}
		if st := r.srv.controller().Debug().Status(); st.Stopped() {
			t.Fatalf("run %d: the program was left stopped at $%04X (%v)", i, st.Stop.PC, st.Stop.Reason)
		}
	}
}

// A stop at a hook that is not the one the tool saw first (it came after the
// first Continue) is let go too; a stop elsewhere stays.
func TestReleaseHookStops(t *testing.T) {
	r := liveRig(t)
	d := r.srv.controller().Debug()
	waitState := func(stopped bool) {
		t.Helper()
		for end := time.Now().Add(2 * time.Second); d.Status().Stopped() != stopped; {
			if time.Now().After(end) {
				t.Fatalf("stopped is not %v", stopped)
			}
			time.Sleep(time.Millisecond)
		}
	}
	r.dbg.StopAt(hookStop, debugger.ReasonBreakpoint, "", 0)
	waitState(true)
	r.srv.releaseHookStops(context.Background(), d, hookStop)
	if d.Status().Stopped() {
		t.Fatal("left stopped at the hook")
	}
	// a pause that lands on the hook address is the agent's
	r.dbg.StopAt(hookStop, debugger.ReasonPause, "", 0)
	waitState(true)
	n := r.dbg.Count("Continue")
	r.srv.releaseHookStops(context.Background(), d, hookStop)
	if !d.Status().Stopped() || r.dbg.Count("Continue") != n {
		t.Fatal("a pause was let go")
	}
}

func TestKernalBufBusy(t *testing.T) {
	for pc, want := range map[uint16]bool{
		0xE5B3: false, 0xE5B4: true, 0xE5B9: true, 0xE5C0: true, 0xE5C4: true, 0xE5C6: false, 0xE5C9: false,
		0xF13E: false, 0xF142: false, 0xF144: true, 0xF146: true, 0xF147: true, 0xF14A: false,
		0xE5CD: false, 0xE5CF: true, 0xE5D4: true, 0xE5E7: true, 0xE5EA: false,
		0xEA13: true, 0xEA30: true, 0xEA31: false,
		0xEB35: false, 0xEB37: true, 0xEB40: true, 0xEB42: false,
		0x0900: false, 0x0000: false, 0xFFFF: false,
	} {
		if got := kernalBufBusy(pc); got != want {
			t.Errorf("$%04X: %v", pc, got)
		}
	}
}

// fakeHalted is a halted CPU at pc with memory mem; writes counts the writes.
type fakeHalted struct {
	pc     uint16
	pcErr  error
	mem    [0x10000]byte
	writes int
}

func (h *fakeHalted) PC() (uint16, error) { return h.pc, h.pcErr }
func (h *fakeHalted) Read(_ string, addr uint16, n int) ([]byte, error) {
	return append([]byte(nil), h.mem[addr:int(addr)+n]...), nil
}
func (h *fakeHalted) Write(_ string, addr uint16, data []byte) error {
	h.writes++
	copy(h.mem[addr:], data)
	return nil
}

// Audit 73, R73-P2: in the KERNAL's buffer read the take-back changes
// nothing (lowering $C6 there makes the copy loop run over $0278-$0376);
// elsewhere it takes the unread tail out.
func TestTakeBackKeysPCGuard(t *testing.T) {
	fed := []byte("N\r")
	for _, c := range []struct {
		pc       uint16
		back     int
		busy     bool
		left     string
		count    byte
		noWrites bool
	}{
		{0xE5B7, 0, true, "\rQ", 2, true}, // after LDY $0277 in LP2
		{0xF146, 0, true, "\rQ", 2, true}, // GETIN found a key: SEI / JMP $E5B4
		{0xEB3C, 0, true, "\rQ", 2, true}, // the keyboard scan puts a key in
		{0xF142, 1, false, "Q", 1, false}, // before GETIN reads $C6
		{0x0900, 1, false, "Q", 1, false},
	} {
		h := &fakeHalted{pc: c.pc}
		h.mem[keyCount] = 2
		copy(h.mem[keyBuf:], "\rQ") // the unread RETURN of the feed and a key of the user's
		back, left, busy, err := takeBackKeys(h, fed)
		if err != nil || back != c.back || busy != c.busy || string(left) != c.left || h.mem[keyCount] != c.count || (h.writes == 0) != c.noWrites {
			t.Errorf("$%04X: back %d left %q busy %v err %v, $C6 %d, %d writes", c.pc, back, left, busy, err, h.mem[keyCount], h.writes)
		}
	}
	// nothing of the feed in the buffer: the PC is not even read
	h := &fakeHalted{pc: 0xE5B7, pcErr: errors.New("no pc")}
	h.mem[keyCount] = 1
	h.mem[keyBuf] = 'Q'
	if back, left, busy, err := takeBackKeys(h, fed); err != nil || back != 0 || busy || !bytes.Equal(left, []byte("Q")) {
		t.Errorf("not ours: %d %q %v %v", back, left, busy, err)
	}
}

// The time is up while the program is halted in the KERNAL's buffer read
// each time: the key stays (buffer_left names it) and the buffer is intact.
func TestAnswerKeysTakeBackSkipsKernalBufferRead(t *testing.T) {
	r := liveRig(t)
	ctx := context.Background()
	r.dbg.HaltPC = 0xE5BC
	go func() {
		for r.dbg.Count("Continue") < 1 {
			time.Sleep(2 * time.Millisecond)
		}
		_ = r.dbg.WriteMemory(ctx, debugger.BankRAM, 0xC6, []byte{0})
		r.dbg.StopAt(hookGetin, debugger.ReasonBreakpoint, "", 0)
	}()
	r.dbg.StopAt(0x0900, debugger.ReasonRunTo, "", 0)
	out := r.ok("answer_keys", map[string]any{"keys": []string{"{return}"}, "timeout_seconds": 1})
	if out["reason"] != "timeout" || out["buffer_left"] != "{return}" || out["unfed_keys"] != nil {
		t.Fatalf("%v", out)
	}
	if v, _ := r.dbg.ReadMemory(ctx, debugger.BankRAM, 0xC6, 1); v.Data[0] != 1 {
		t.Errorf("$C6 = %d", v.Data[0])
	}
}

// Audit 73, R73-R3: the reason the emulator is gone comes with the first
// call only; later calls give the short refusal.
func TestGoneReasonOnce(t *testing.T) {
	r := newRig(t, opts{})
	r.output = "x64sc: something broke\nlast words\n"
	r.init()
	r.ok("run", nil)
	s := <-r.sessions
	s.Stop()
	time.Sleep(300 * time.Millisecond)
	_, isErr, text := r.tool("registers", nil)
	if !isErr || !strings.Contains(text, "The emulator has ended") {
		t.Fatalf("first: %v %q", isErr, text)
	}
	for _, name := range []string{"registers", "screen"} {
		_, isErr, text = r.tool(name, nil)
		if !isErr || strings.Contains(text, "The emulator has ended") || strings.Contains(text, "last words") {
			t.Errorf("%s, later: %v %q", name, isErr, text)
		}
	}
}

// Audit 73, R73-R4: {stop} without the debugger says how to get it and how
// to type the PETSCII 3 it used to put in the buffer, which still works.
func TestTypeStopKeyRefusalWithoutDebugger(t *testing.T) {
	r := liveRigWith(t, map[string]any{"debug": false})
	_, isErr, text := r.tool("type", map[string]any{"text": "{stop}"})
	if !isErr || !strings.Contains(text, "debug true") || !strings.Contains(text, "{$03}") {
		t.Fatalf("%v %q", isErr, text)
	}
	if k, err := petsciiKeys("{$03}"); err != nil || !bytes.Equal(k, []byte{3}) {
		t.Errorf("{$03}: % x %v", k, err)
	}
}
