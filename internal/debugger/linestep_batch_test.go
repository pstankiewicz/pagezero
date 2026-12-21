package debugger

import (
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"pagezero/internal/vice/binmon"
)

// A line step that runs on sets one checkpoint for each line start. Each
// command has its own deadline: a batch slower than one CallTimeout still
// goes through (audit 47, A47-P3).
func TestStepLineBatchHasADeadlinePerCheckpoint(t *testing.T) {
	old := lineStepLimit
	lineStepLimit = 1
	t.Cleanup(func() { lineStepLimit = old })
	s, f, _ := attach(t, Options{LineTable: cstepTable(), CallTimeout: 300 * time.Millisecond})
	ctx := ctxT(t, 10*time.Second)
	lineStopAt(t, s, f, 0x20D)
	f.mu.Lock()
	f.override[binmon.CmdCheckpointSet] = func(r fakeReq) [][]byte {
		time.Sleep(100 * time.Millisecond) // 8 starts: 800 ms in all
		f.handleLocked(r)
		return nil
	}
	f.mu.Unlock()
	if err := s.StepLine(ctx, StepOver); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the step", func() bool { return f.count(binmon.CmdAdvanceInstructions) == 1 })
	exits := f.count(binmon.CmdExit)
	f.stopPlain(0x20E)
	waitFor(t, "the resume", func() bool { return f.count(binmon.CmdExit) > exits })
	for _, a := range cstepStarts {
		if len(f.cpAt(a)) != 1 {
			t.Fatalf("no checkpoint at $%04X", a)
		}
	}
	if s.State() != Running {
		t.Fatalf("state %v", s.State())
	}
	f.hit(0x206, f.cpAt(0x206)[0])
	st, err := s.WaitStopped(ctx)
	if err != nil || st.Reason != ReasonStep || st.PC != 0x206 {
		t.Fatalf("%+v %v", st, err)
	}
}

// failCheckpointsOutside makes VICE refuse every checkpoint that does not
// start at keep.
func failCheckpointsOutside(f *fakeVICE, keep uint16) {
	f.mu.Lock()
	f.override[binmon.CmdCheckpointSet] = func(r fakeReq) [][]byte {
		if binary.LittleEndian.Uint16(r.body) != keep {
			return [][]byte{frame(uint8(binmon.CmdCheckpointSet), binmon.ErrCodeGeneral, r.id, nil)}
		}
		f.handleLocked(r)
		return nil
	}
	f.mu.Unlock()
}

func waitLineStepError(t *testing.T, evs *events) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case ev := <-evs.ch:
			if ev.Kind == EventError && errors.Is(ev.Err, ErrLineStepHalted) {
				return
			}
		case <-deadline:
			t.Fatal("no line step error")
		}
	}
}

// A checkpoint of the batch that fails ends the step as a pause where the CPU
// is: the session is not left Running with a halted CPU, and the checkpoints
// set so far are deleted.
func TestStepLineBatchFailureStopsAsAPause(t *testing.T) {
	old := lineStepLimit
	lineStepLimit = 1
	t.Cleanup(func() { lineStepLimit = old })
	s, f, evs := lineSession(t)
	ctx := ctxT(t, 10*time.Second)
	lineStopAt(t, s, f, 0x20D)
	failCheckpointsOutside(f, 0x100) // the first start is set, the next one fails
	if err := s.StepLine(ctx, StepOver); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the step", func() bool { return f.count(binmon.CmdAdvanceInstructions) == 1 })
	f.stopPlain(0x20E)
	st, err := s.WaitStopped(ctx)
	if err != nil || st.Reason != ReasonPause || st.PC != 0x20E {
		t.Fatalf("%+v %v", st, err)
	}
	if f.isRunning() {
		t.Fatal("the CPU runs under a stop")
	}
	waitFor(t, "the set checkpoint to go", func() bool { return len(f.cpAt(0x100)) == 0 })
	waitLineStepError(t, evs)
	// The session is usable: a continue runs the program.
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	if s.State() != Running {
		t.Fatalf("state %v", s.State())
	}
}

// An internal hold in the middle of a line step lets the step go on by
// running to the line starts; when those checkpoints cannot be set, the step
// stops as a pause instead of letting the program run free.
func TestStepLineArmFailureStopsAsAPause(t *testing.T) {
	s, f, evs := lineSession(t)
	ctx := ctxT(t, 10*time.Second)
	lineStopAt(t, s, f, 0x200)
	if err := s.StepLine(ctx, StepOver); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the step", func() bool { return f.count(binmon.CmdAdvanceInstructions) == 1 })
	failCheckpointsOutside(f, 0x300) // the user's breakpoint is set, the line starts are not
	f.setReg(rPC, 0x201)
	if _, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x300}); err != nil {
		t.Fatal(err)
	}
	st, err := s.WaitStopped(ctx)
	if err != nil || st.Reason != ReasonPause || st.PC != 0x201 {
		t.Fatalf("%+v %v", st, err)
	}
	if f.isRunning() {
		t.Fatal("the CPU runs under a stop")
	}
	waitLineStepError(t, evs)
}
