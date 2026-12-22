package debugger

import (
	"errors"
	"testing"
	"time"

	"pagezero/internal/vice/binmon"
)

// addHits is what VICE does when the CPU stores to the checkpoint's byte.
func (f *fakeVICE) addHits(addr uint16, n uint32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, cp := range f.cps {
		if cp.spec.Start == addr {
			cp.hits += n
		}
	}
}

func (f *fakeVICE) cpCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.cps)
}

func TestWriteCountSetsOneNonStoppingStoreCheckpointPerByte(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 10*time.Second)
	if err := s.StartWriteCount(ctx, 0x0400, 0x0403); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the CPU to run again", f.isRunning)
	if f.cpCount() != 4 {
		t.Fatalf("%d checkpoints", f.cpCount())
	}
	for a := uint16(0x0400); a < 0x0404; a++ {
		nums := f.cpAt(a)
		if len(nums) != 1 {
			t.Fatalf("%04x: %v", a, nums)
		}
		f.mu.Lock()
		cp := f.cps[nums[0]]
		ok := !cp.spec.Stop && cp.spec.Op == binmon.OpStore && cp.spec.End == a && cp.enabled
		f.mu.Unlock()
		if !ok {
			t.Fatalf("%04x: %+v", a, cp.spec)
		}
	}
	if st, en, ok := s.WriteCountRange(); !ok || st != 0x0400 || en != 0x0403 {
		t.Fatalf("range %04x-%04x %v", st, en, ok)
	}
	f.addHits(0x0400, 3)
	f.addHits(0x0403, 70000)
	wc, err := s.WriteCounts(ctx)
	if err != nil || wc == nil {
		t.Fatalf("%v %v", wc, err)
	}
	if wc.Start != 0x0400 || len(wc.Counts) != 4 || wc.Counts[0] != 3 || wc.Counts[1] != 0 || wc.Counts[3] != 70000 {
		t.Fatalf("%+v", wc)
	}
	waitFor(t, "the CPU to run again", f.isRunning)
	f.addHits(0x0401, 2)
	out, err := s.StopWriteCount(ctx)
	if err != nil || out == nil || out.Counts[0] != 3 || out.Counts[1] != 2 {
		t.Fatalf("%+v %v", out, err)
	}
	if f.cpCount() != 0 {
		t.Fatalf("%d checkpoints left", f.cpCount())
	}
	if _, _, ok := s.WriteCountRange(); ok {
		t.Fatal("range after stop")
	}
	waitFor(t, "the CPU to run again", f.isRunning)
	if wc, err := s.WriteCounts(ctx); wc != nil || err != nil {
		t.Fatalf("counts after stop: %v %v", wc, err)
	}
	if out, err := s.StopWriteCount(ctx); out != nil || err != nil {
		t.Fatalf("second stop: %v %v", out, err)
	}
}

func TestWriteCountRangeIsCapped(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 5*time.Second)
	for _, r := range [][2]uint16{{0x0410, 0x0400}, {0x0400, 0x0400 + MaxWriteCountBytes}, {0, 0xFFFF}} {
		if err := s.StartWriteCount(ctx, r[0], r[1]); !errors.Is(err, ErrWriteCountRange) {
			t.Errorf("%04x-%04x: %v", r[0], r[1], err)
		}
	}
	if f.cpCount() != 0 {
		t.Fatalf("%d checkpoints", f.cpCount())
	}
	if err := s.StartWriteCount(ctx, 0x0400, 0x0400+MaxWriteCountBytes-1); err != nil {
		t.Fatal(err)
	}
	if f.cpCount() != MaxWriteCountBytes {
		t.Fatalf("%d checkpoints", f.cpCount())
	}
	// A second start replaces the first: nothing is left of it.
	if err := s.StartWriteCount(ctx, 0x0800, 0x0801); err != nil {
		t.Fatal(err)
	}
	if f.cpCount() != 2 || len(f.cpAt(0x0400)) != 0 {
		t.Fatalf("%d checkpoints", f.cpCount())
	}
}

func TestWriteCountNoticesALostCheckpoint(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 5*time.Second)
	if err := s.StartWriteCount(ctx, 0x0400, 0x0402); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	for n, cp := range f.cps {
		if cp.spec.Start == 0x0401 {
			delete(f.cps, n)
		}
	}
	f.mu.Unlock()
	if _, err := s.WriteCounts(ctx); err == nil {
		t.Fatal("a lost checkpoint was not noticed")
	}
	// Stopping still removes what is left.
	if _, err := s.StopWriteCount(ctx); err != nil {
		t.Fatal(err)
	}
	if f.cpCount() != 0 {
		t.Fatalf("%d checkpoints left", f.cpCount())
	}
}

func TestWriteCountIsRemovedByClose(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 5*time.Second)
	if err := s.StartWriteCount(ctx, 0x0400, 0x0407); err != nil {
		t.Fatal(err)
	}
	if f.cpCount() != 8 {
		t.Fatalf("%d checkpoints", f.cpCount())
	}
	s.Close()
	if f.cpCount() != 0 {
		t.Fatalf("%d checkpoints left after Close", f.cpCount())
	}
}

func TestWriteCountSurvivesANewEmulator(t *testing.T) {
	s, f, evs := attach(t, Options{})
	ctx := ctxT(t, 10*time.Second)
	if err := s.StartWriteCount(ctx, 0x0400, 0x0401); err != nil {
		t.Fatal(err)
	}
	f.addHits(0x0400, 5)
	if _, err := s.WriteCounts(ctx); err != nil {
		t.Fatal(err)
	}
	f.closeConn()
	evs.next(t, EventExited, 3*time.Second)
	f2 := newFake(t)
	if err := s.Rebind(ctx, f2.client(t)); err != nil {
		t.Fatal(err)
	}
	if f2.cpCount() != 2 {
		t.Fatalf("%d checkpoints in the new emulator", f2.cpCount())
	}
	f2.addHits(0x0400, 2)
	wc, err := s.WriteCounts(ctx)
	if err != nil || wc.Counts[0] != 7 {
		t.Fatalf("%+v %v", wc, err)
	}
	// Stop after the emulator went away: no VICE call, the counts come back.
	f2.closeConn()
	evs.next(t, EventExited, 3*time.Second)
	out, err := s.StopWriteCount(ctx)
	if err != nil || out == nil || out.Counts[0] != 7 {
		t.Fatalf("%+v %v", out, err)
	}
}

// A report of a write checkpoint that reaches a stop is no cause of it: a
// pause still publishes.
func TestWriteCountHitReportDoesNotHideAPause(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 10*time.Second)
	if err := s.StartWriteCount(ctx, 0x0400, 0x0400); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the CPU to run again", f.isRunning)
	f.hit(0x0810, f.cpAt(0x0400)...)
	st, err := s.WaitStopped(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Reason == ReasonBreakpoint || len(st.Points) != 0 {
		t.Fatalf("the write checkpoint was taken for a breakpoint: %+v", st)
	}
}

// VICE's hit count is 32 bits: a count that goes round is carried on, so the
// total never falls (audit 47, A47-R2).
func TestWriteCountCarriesPast32Bits(t *testing.T) {
	if got := extendHits(0, 5); got != 5 {
		t.Fatalf("%d", got)
	}
	if got := extendHits(0xFFFFFFF0, 3); got != 1<<32+3 {
		t.Fatalf("%d", got)
	}
	if got := extendHits(1<<32+3, 7); got != 1<<32+7 {
		t.Fatalf("%d", got)
	}
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 10*time.Second)
	if err := s.StartWriteCount(ctx, 0x0400, 0x0400); err != nil {
		t.Fatal(err)
	}
	f.addHits(0x0400, 0xFFFFFFF0)
	if wc, err := s.WriteCounts(ctx); err != nil || wc.Counts[0] != 0xFFFFFFF0 {
		t.Fatalf("%+v %v", wc, err)
	}
	f.addHits(0x0400, 0x20) // VICE's counter wraps to 0x10
	if wc, err := s.WriteCounts(ctx); err != nil || wc.Counts[0] != 1<<32+0x10 {
		t.Fatalf("%+v %v", wc, err)
	}
	out, err := s.StopWriteCount(ctx)
	if err != nil || out.Counts[0] != 1<<32+0x10 {
		t.Fatalf("%+v %v", out, err)
	}
}
