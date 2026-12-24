package debugger

import (
	"testing"

	"pagezero/internal/vice/binmon"
)

// stepOntoBreakpoint makes a step (not the breakpoint) arrive at the
// breakpoint at $0810, the way a real VICE leaves it armed.
func stepOntoBreakpoint(t *testing.T) (*Session, *fakeVICE, *point, uint32) {
	t.Helper()
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 10e9)
	if _, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0810}); err != nil {
		t.Fatal(err)
	}
	num := f.cpAt(0x0810)[0]
	f.stopPlain(0x080D)
	if _, err := s.WaitStopped(ctx); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.onAdv = func(*fakeVICE, bool) { go f.stopPlain(0x0810) }
	f.mu.Unlock()
	if err := s.StepInto(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the step", func() bool { st := s.LastStop(); return st != nil && st.PC == 0x0810 && s.State() == Stopped })
	if st := s.LastStop(); st.Reason != ReasonStep {
		t.Fatalf("stop %+v", st)
	}
	f.mu.Lock()
	f.onAdv = nil
	f.mu.Unlock()
	s.mu.Lock()
	p := s.points[s.cps[num].point]
	s.mu.Unlock()
	return s, f, p, num
}

func hitsOf(s *Session, p *point) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return p.Hits
}

// Continue from a breakpoint a step arrived at runs: the repeated report at
// the start PC is no hit, the next one is (R67B-B2).
func TestContinueFromAStepOntoABreakpointMovesOn(t *testing.T) {
	s, f, p, num := stepOntoBreakpoint(t)
	ctx := ctxT(t, 10e9)
	exits := 0
	f.mu.Lock()
	f.onExit = func(*fakeVICE) {
		exits++
		f.regs[rX] = uint16(exits)
		go f.hit(0x0810, num) // first: nothing ran; second: once round the loop
	}
	f.mu.Unlock()
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the loop", func() bool { st := s.LastStop(); return st != nil && st.Seq == 3 && s.State() == Stopped })
	st := s.LastStop()
	if st.Reason != ReasonBreakpoint || st.PC != 0x0810 || st.Registers.X != 2 {
		t.Fatalf("stop %+v", st)
	}
	if h := hitsOf(s, p); h != 1 || exits != 2 {
		t.Fatalf("hits %d exits %d", h, exits)
	}
}

// Continue from a stop the breakpoint itself made: VICE does not report it
// again, so a hit at the same PC is a real one (a JMP * loop) and stops.
func TestContinueFromABreakpointStopCountsTheNextHit(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 10e9)
	if _, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0810}); err != nil {
		t.Fatal(err)
	}
	num := f.cpAt(0x0810)[0]
	f.hit(0x0810, num)
	if _, err := s.WaitStopped(ctx); err != nil {
		t.Fatal(err)
	}
	exits := f.count(binmon.CmdExit)
	f.mu.Lock()
	f.onExit = func(*fakeVICE) { go f.hit(0x0810, num) }
	f.mu.Unlock()
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the loop", func() bool { st := s.LastStop(); return st != nil && st.Seq == 2 && s.State() == Stopped })
	if st := s.LastStop(); st.Reason != ReasonBreakpoint || s.Points()[0].Hits != 2 || f.count(binmon.CmdExit) != exits+1 {
		t.Fatalf("stop %+v hits %d exits %d", st, s.Points()[0].Hits, f.count(binmon.CmdExit)-exits)
	}
}

// Step Over a JSR from a breakpoint a step arrived at: the temporary
// checkpoint after the JSR stays for the second resume (R67B-B2).
func TestStepOverFromAStepOntoABreakpointMovesOn(t *testing.T) {
	s, f, p, num := stepOntoBreakpoint(t)
	ctx := ctxT(t, 10e9)
	f.poke(0x0810, 0x20, 0x00, 0xC0) // JSR $C000
	exits := 0
	f.mu.Lock()
	f.onExit = func(*fakeVICE) {
		exits++
		n := exits
		go func() {
			if n == 1 {
				f.hit(0x0810, num)
				return
			}
			f.hit(0x0813, f.cpAt(0x0813)...)
		}()
	}
	f.mu.Unlock()
	if err := s.StepOver(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the step", func() bool { st := s.LastStop(); return st != nil && st.Seq == 3 && s.State() == Stopped })
	st := s.LastStop()
	if st.Reason != ReasonStep || st.PC != 0x0813 {
		t.Fatalf("stop %+v", st)
	}
	if h := hitsOf(s, p); h != 0 || exits != 2 {
		t.Fatalf("hits %d exits %d", h, exits)
	}
}
