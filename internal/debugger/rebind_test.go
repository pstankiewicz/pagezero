package debugger

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"pagezero/internal/vice/binmon"
)

// A Rebind whose bind fails leaves the old connection in charge: when it
// ends, the session still reports the exit.
func TestRebindFailedBindKeepsReportingTheOldEnd(t *testing.T) {
	s, f, evs := attach(t, Options{})
	f2 := newFake(t)
	f2.silent[binmon.CmdRegistersAvailable] = true // the new VICE never answers
	c2 := f2.client(t)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if err := s.Rebind(ctx, c2); err == nil {
		t.Fatal("Rebind succeeded without an answer")
	}
	f.closeConn()
	ev := evs.next(t, EventExited, 3*time.Second)
	if ev.State != Exited {
		t.Fatalf("%+v", ev)
	}
	if s.State() != Exited {
		t.Fatal(s.State())
	}
}

// A Rebind that binds but cannot hold the new CPU forgets the checkpoint
// numbers of the old VICE: no stale owner, no point marked installed.
func TestRebindFailedHoldForgetsOldCheckpoints(t *testing.T) {
	s, _, _ := attach(t, Options{})
	ctx := ctxT(t, 10*time.Second)
	if _, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0810}); err != nil {
		t.Fatal(err)
	}
	if err := s.StopOnInterrupts(ctx, InterruptStops{NMI: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.StopOnBasicError(ctx, true); err != nil {
		t.Fatal(err)
	}
	if err := s.StartWriteCount(ctx, 0xD020, 0xD021); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	before := len(s.cps)
	s.mu.Unlock()
	if before == 0 {
		t.Fatal("no checkpoints set")
	}

	f2 := newFake(t)
	f2.override[binmon.CmdPing] = func(r fakeReq) [][]byte {
		return [][]byte{frame(uint8(r.cmd), binmon.ErrCodeGeneral, r.id, nil)}
	}
	err := s.Rebind(ctx, f2.client(t))
	if err == nil || !strings.Contains(err.Error(), "points are not set") {
		t.Fatalf("Rebind: %v", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.cps) != 0 {
		t.Fatalf("stale checkpoint owners: %v", s.cps)
	}
	for _, p := range s.points {
		if p.installed || len(p.nums) != 0 {
			t.Fatalf("point %d still installed: %v", p.ID, p.nums)
		}
	}
	if s.irq.irqCP != 0 || s.irq.nmiCP != 0 || !s.irq.want.NMI {
		t.Fatalf("interrupt stops %+v", s.irq)
	}
	if s.basicErr == nil || s.basicErr.cp != 0 {
		t.Fatalf("BASIC error stop %+v", s.basicErr)
	}
	if s.wc == nil {
		t.Fatal("write count forgotten")
	}
	for _, n := range s.wc.nums {
		if n != 0 {
			t.Fatalf("write count numbers %v", s.wc.nums)
		}
	}
}

// Close ends the event loop although the launcher keeps the connection open.
func TestCloseStopsTheEventLoop(t *testing.T) {
	s, _, _ := attach(t, Options{})
	s.mu.Lock()
	b := s.b
	s.mu.Unlock()
	s.Close()
	select {
	case <-b.loopCh:
	case <-time.After(3 * time.Second):
		t.Fatal("the event loop runs after Close")
	}
	if b.c.Err() != nil {
		t.Fatal("Close closed the launcher's connection")
	}
}

// The stopwatch answer is found when the marker is cut by reads and comes
// after more stale text than the kept window.
func TestStopwatchAtSplitMarker(t *testing.T) {
	for _, stale := range []int{0, 100, stopwatchMax + 5000} {
		a, b := net.Pipe()
		go func() {
			defer b.Close()
			cmd := make([]byte, 64)
			if _, err := b.Read(cmd); err != nil {
				return
			}
			noise := strings.Repeat("BREAK: 1  C:$0810\n", stale/18+1)[:stale]
			msg := noise + "Stopwatch: 4242 cycles\n(C:$e5cf) "
			for len(msg) > 0 { // odd-sized writes cut the marker
				n := min(7, len(msg))
				if _, err := b.Write([]byte(msg[:n])); err != nil {
					return
				}
				msg = msg[n:]
			}
		}()
		a.SetDeadline(time.Now().Add(5 * time.Second))
		v, err := stopwatchAt(a)
		a.Close()
		if err != nil || v != 4242 {
			t.Fatalf("stale %d: %d, %v", stale, v, err)
		}
	}
}
