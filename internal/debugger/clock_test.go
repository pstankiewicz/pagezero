package debugger

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func (m *fakeTextMonitor) connections() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.conns
}

func newClockSession(t *testing.T) (*Session, *fakeVICE, *fakeTextMonitor) {
	t.Helper()
	m := newFakeTextMonitor(t)
	tm, err := NewTextMonitor(m.addr())
	if err != nil {
		t.Fatal(err)
	}
	s, f, _ := attach(t, Options{Clock: tm, History: tm})
	return s, f, m
}

func stopAt(t *testing.T, s *Session, f *fakeVICE, pc uint16) *Stop {
	t.Helper()
	f.setReg(rPC, pc)
	f.stopPlain(pc)
	waitFor(t, "a stop at "+hex4(pc), func() bool {
		st := s.LastStop()
		return s.State() == Stopped && st != nil && st.PC == pc
	})
	return s.LastStop()
}

func TestClockReadSandwichedAndOneConnection(t *testing.T) {
	m := newFakeTextMonitor(t)
	tm, _ := NewTextMonitor(m.addr())
	defer tm.Close()
	ctx := ctxT(t, 10*time.Second)
	for i := 0; i < 3; i++ {
		r, err := tm.ReadClock(ctx)
		if err != nil || r.Before != 5064180 || r.After != 5064180 {
			t.Fatalf("%+v %v", r, err)
		}
	}
	if v, err := tm.ResetClock(ctx); err != nil || v != 0 {
		t.Fatalf("reset: %d %v", v, err)
	}
	if n := m.connections(); n != 1 {
		t.Fatalf("%d connections", n)
	}
	want := strings.Repeat("stopwatch|", 6) + "stopwatch|stopwatch reset|stopwatch"
	if got := strings.Join(m.commands(), "|"); got != want {
		t.Fatalf("commands %q", got)
	}
}

func TestStopCyclesAndDelta(t *testing.T) {
	s, f, m := newClockSession(t)
	// The monitor is not touched while the program runs.
	time.Sleep(50 * time.Millisecond)
	if len(m.commands()) != 0 {
		t.Fatalf("commands while running: %q", m.commands())
	}
	m.setClock(5064180)
	st := stopAt(t, s, f, 0x2000)
	if !st.HasCycles || st.Cycles != 5064180 || st.HasSince {
		t.Fatalf("%+v", st)
	}
	if err := s.Continue(ctxT(t, 5*time.Second)); err != nil {
		t.Fatal(err)
	}
	m.setClock(5064680)
	st = stopAt(t, s, f, 0x2010)
	if !st.HasCycles || st.Cycles != 5064680 || !st.HasSince || st.CyclesSince != 500 {
		t.Fatalf("%+v", st)
	}
	// The history reader shares the connection.
	if _, err := s.History(ctxT(t, 5*time.Second), 6); err != nil {
		t.Fatal(err)
	}
	if n := m.connections(); n != 1 {
		t.Fatalf("%d connections", n)
	}
	s.Close()
	if n := m.connections(); n != 1 {
		t.Fatalf("%d connections after close", n)
	}
}

func TestStopCyclesRejectsAMovedCPU(t *testing.T) {
	// The stopwatch differs between the two readings.
	s, f, m := newClockSession(t)
	m.setMode("drift")
	if st := stopAt(t, s, f, 0x2000); st.HasCycles {
		t.Fatalf("cycles from a moving stopwatch: %+v", st)
	}
	// The registers differ afterwards.
	s2, f2, m2 := newClockSession(t)
	m2.mu.Lock()
	m2.onCmd = func(string) { f2.setReg(rX, 9) }
	m2.mu.Unlock()
	if st := stopAt(t, s2, f2, 0x2000); st.HasCycles {
		t.Fatalf("cycles with moved registers: %+v", st)
	}
}

func TestStopCyclesChainBreaksWithoutACount(t *testing.T) {
	s, f, m := newClockSession(t)
	m.setClock(100)
	stopAt(t, s, f, 0x2000)
	_ = s.Continue(ctxT(t, 5*time.Second))
	m.setMode("drift")
	if st := stopAt(t, s, f, 0x2001); st.HasCycles {
		t.Fatal("count from a moving stopwatch")
	}
	_ = s.Continue(ctxT(t, 5*time.Second))
	m.setMode("")
	m.setClock(900)
	st := stopAt(t, s, f, 0x2002)
	if !st.HasCycles || st.HasSince {
		t.Fatalf("a delta spanning a stop without a count: %+v", st)
	}
}

func TestStopCyclesUnavailableMonitorCostsOneTimeout(t *testing.T) {
	m := newFakeTextMonitor(t)
	m.setMode("silent")
	tm, _ := NewTextMonitor(m.addr())
	s, f, _ := attach(t, Options{Clock: tm})
	start := time.Now()
	if st := stopAt(t, s, f, 0x2000); st.HasCycles {
		t.Fatal("cycles from a silent monitor")
	}
	if time.Since(start) > 5*time.Second {
		t.Fatalf("took %v", time.Since(start))
	}
	n := len(m.commands())
	_ = s.Continue(ctxT(t, 5*time.Second))
	start = time.Now()
	stopAt(t, s, f, 0x2001)
	if time.Since(start) > time.Second || len(m.commands()) != n {
		t.Fatalf("the next stop asked again (%v, %d commands)", time.Since(start), len(m.commands())-n)
	}
}

func TestResetStopwatch(t *testing.T) {
	s, f, m := newClockSession(t)
	ctx := ctxT(t, 10*time.Second)
	m.setClock(1000)
	stopAt(t, s, f, 0x2000)
	if err := s.ResetStopwatch(ctx); err != nil {
		t.Fatal(err)
	}
	st := s.LastStop()
	if !st.HasCycles || st.Cycles != 0 || st.HasSince {
		t.Fatalf("%+v", st)
	}
	_ = s.Continue(ctx)
	m.setClock(321)
	st = stopAt(t, s, f, 0x2005)
	if st.Cycles != 321 || !st.HasSince || st.CyclesSince != 321 {
		t.Fatalf("%+v", st)
	}
	// While running the monitor is left alone.
	_ = s.Continue(ctx)
	if err := s.ResetStopwatch(ctx); !errors.Is(err, ErrNotStopped) {
		t.Fatalf("%v", err)
	}
	s2, _, _ := attach(t, Options{})
	if err := s2.ResetStopwatch(ctx); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("%v", err)
	}
}
