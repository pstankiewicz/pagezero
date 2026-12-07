package debugger

import (
	"context"
	"errors"
	"testing"
	"time"
)

// scriptStep is where the fake CPU stops next and what its stopwatch reads.
type scriptStep struct {
	pc    uint16
	clock uint64
}

// script makes the fake CPU "run": every command that resumes it ends in the
// next stop of the script, at a checkpoint when one is set there.
func script(f *fakeVICE, m *fakeTextMonitor, steps []scriptStep) {
	i := 0
	next := func() {
		if i >= len(steps) {
			return
		}
		st := steps[i]
		i++
		go func() {
			m.setClock(st.clock)
			f.setReg(rPC, st.pc)
			f.hit(st.pc, f.cpAt(st.pc)...)
		}()
	}
	f.mu.Lock()
	f.onExit = func(*fakeVICE) { next() }
	f.onAdv = func(*fakeVICE, bool) { next() }
	f.mu.Unlock()
}

func TestMeasureFunction(t *testing.T) {
	s, f, m := newClockSession(t)
	ctx := ctxT(t, 20*time.Second)
	// LDX #3; loop: DEX; BNE loop; RTS
	f.poke(0x2000, 0xA2, 0x03, 0xCA, 0xD0, 0xFD, 0x60)
	m.setClock(1000)
	stopAt(t, s, f, 0x1000)
	user, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x2002})
	if err != nil {
		t.Fatal(err)
	}
	script(f, m, []scriptStep{
		{0x2000, 5000}, {0x2005, 5016}, {0x1003, 5022}, // call 1: 16 + 6 for the RTS
		{0x2000, 6000}, {0x2005, 6020}, {0x1003, 6026}, // call 2: 20 + 6
	})
	res, err := s.MeasureFunction(ctx, MeasureSpec{Entry: 0x2000, Size: 6, Calls: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Samples) != 2 || res.Samples[0] != 22 || res.Samples[1] != 26 || res.Min != 22 || res.Max != 26 || res.Avg() != 24 {
		t.Fatalf("%+v avg %v", res, res.Avg())
	}
	if s.State() != Stopped {
		t.Fatalf("state %v", s.State())
	}
	// The session's breakpoints are gone, the user's is back.
	pts := s.Points()
	if len(pts) != 1 || pts[0].ID != user.ID || !pts[0].Enabled {
		t.Fatalf("%+v", pts)
	}
	if len(f.cpAt(0x2000)) != 0 || len(f.cpAt(0x2005)) != 0 {
		t.Fatal("temporary checkpoints left in VICE")
	}
	if n := m.connections(); n != 1 {
		t.Fatalf("%d connections", n)
	}
}

func TestMeasureFunctionStepsOutWithoutASize(t *testing.T) {
	s, f, m := newClockSession(t)
	ctx := ctxT(t, 20*time.Second)
	f.poke(0x2000, 0xE8, 0x60)
	f.poke(0x01F9, 0x03, 0x10) // the JSR return address on the stack, minus one
	f.poke(0x1001, 0x20)       // the JSR itself
	stopAt(t, s, f, 0x1000)
	script(f, m, []scriptStep{{0x2000, 100}, {0x1004, 108}})
	res, err := s.MeasureFunction(ctx, MeasureSpec{Entry: 0x2000})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Samples) != 1 || res.Samples[0] != 8 {
		t.Fatalf("%+v", res)
	}
}

func TestMeasureFunctionCancel(t *testing.T) {
	s, f, m := newClockSession(t)
	f.poke(0x2000, 0xE8, 0x60)
	m.setClock(10)
	stopAt(t, s, f, 0x1000)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()
	res, err := s.MeasureFunction(ctx, MeasureSpec{Entry: 0x2000, Size: 2})
	if err == nil || len(res.Samples) != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	if s.State() != Stopped || len(s.Points()) != 0 {
		t.Fatalf("state %v, points %+v", s.State(), s.Points())
	}
}

func TestMeasureFunctionRefusals(t *testing.T) {
	ctx := ctxT(t, 10*time.Second)
	s, _, _ := attach(t, Options{})
	if _, err := s.MeasureFunction(ctx, MeasureSpec{Entry: 0x2000}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("%v", err)
	}
	s, f, _ := newClockSession(t)
	stopAt(t, s, f, 0x1000)
	for _, spec := range []MeasureSpec{{Calls: -1}, {Calls: MaxMeasureCalls + 1}, {Size: -2}} {
		if _, err := s.MeasureFunction(ctx, spec); err == nil {
			t.Errorf("%+v accepted", spec)
		}
	}
	// Something else stops the program: an error, and the points are back.
	user, _ := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x3000})
	f.mu.Lock()
	f.onExit = func(*fakeVICE) { go func() { f.setReg(rPC, 0x3000); f.stopPlain(0x3000) }() }
	f.mu.Unlock()
	if _, err := s.MeasureFunction(ctx, MeasureSpec{Entry: 0x2000, Size: 2}); err == nil {
		t.Fatal("an unrelated stop was taken for the function")
	}
	if pts := s.Points(); len(pts) != 1 || pts[0].ID != user.ID || !pts[0].Enabled {
		t.Fatalf("%+v", pts)
	}
}
