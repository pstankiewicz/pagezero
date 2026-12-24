package debugger

import (
	"fmt"
	"testing"

	"pagezero/internal/vice/binmon"
)

// A step that starts on a breakpoint the previous step arrived at must move:
// VICE reports the checkpoint again before any instruction ran (R66A-B1).
func TestStepFromABreakpointMovesOn(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 10e9)
	p, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0810, Ignore: 0})
	if err != nil {
		t.Fatal(err)
	}
	num := f.cpAt(0x0810)[0]
	f.hit(0x0810, num)
	if _, err := s.WaitStopped(ctx); err != nil {
		t.Fatal(err)
	}
	if got := s.Points()[0].Hits; got != 1 {
		t.Fatalf("hits %d", got)
	}
	adv := 0
	f.mu.Lock()
	f.onAdv = func(*fakeVICE, bool) {
		adv++
		n := adv
		go func() {
			if n == 1 {
				f.hit(0x0810, num) // the checkpoint again, nothing ran
			} else {
				f.stopPlain(0x0813)
			}
		}()
	}
	f.mu.Unlock()
	if err := s.StepInto(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the step", func() bool { st := s.LastStop(); return st != nil && st.PC == 0x0813 && s.State() == Stopped })
	st := s.LastStop()
	if st.Reason != ReasonStep || len(st.Points) != 0 {
		t.Fatalf("stop %+v", st)
	}
	if got := s.Points()[0].Hits; got != 1 || p.ID == 0 {
		t.Fatalf("hits %d", got)
	}
	if adv != 2 {
		t.Fatalf("advances %d", adv)
	}
}

// The same on a drive, through the text monitor; an ignore count is not
// consumed by the hit that never ran.
func TestDriveStepFromABreakpointMovesOn(t *testing.T) {
	drv := &fakeDrive{regs: Registers{PC: 0x0500, SP: 0x45}}
	s, f, _ := attach(t, Options{Drive: drv, DriveLines: driveLinesMap{}})
	f.mu.Lock()
	f.res = map[string]int{"Drive8Type": 1541, "Drive8TrueEmulation": 1}
	f.mu.Unlock()
	ctx := ctxT(t, 10e9)
	p, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0500, Space: binmon.MemDrive8})
	if err != nil {
		t.Fatal(err)
	}
	num := f.cpAt(0x0500)[0]
	f.hit(0xE5CF, num)
	if _, err := s.WaitStopped(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPointIgnore(p.ID, 1); err != nil { // would swallow the next real hit
		t.Fatal(err)
	}
	gos := 0
	drv.onGo = func(cmd string) {
		gos++
		f.mu.Lock()
		f.running = true
		f.sendEventLocked(binmon.EvResumed, pcBody(0xE5CF))
		f.mu.Unlock()
		if gos == 1 {
			f.hit(0xE5CF, num) // the same PC again
			return
		}
		drv.mu.Lock()
		drv.regs.PC = 0x0503
		drv.mu.Unlock()
		f.stopPlain(0xE5CF)
	}
	if err := s.DriveStep(ctx, StepInto); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the step", func() bool {
		st := s.LastStop()
		return st != nil && st.HasDrive && st.Drive.PC == 0x0503 && s.State() == Stopped
	})
	st := s.LastStop()
	if st.Reason != ReasonStep {
		t.Fatalf("stop %+v", st)
	}
	if pts := s.Points(); pts[0].Hits != 0 {
		t.Fatalf("hits %d", pts[0].Hits)
	}
	cmds := drv.commands()
	zs := 0
	for _, c := range cmds {
		if c == "z" {
			zs++
		}
	}
	if zs != 2 {
		t.Fatalf("commands %v", cmds)
	}
}

// Run Back is about the computer's timeline: a drive's points are not in the
// scan and not in the checkpoint fallback (R66A-B3).
func TestRunBackSkipsDriveBreakpoints(t *testing.T) {
	drv := &fakeDrive{regs: Registers{PC: 0x0500}}
	s, f, _ := attach(t, Options{Drive: drv})
	f.mu.Lock()
	f.res = map[string]int{"Drive8Type": 1541, "Drive8TrueEmulation": 1}
	f.mu.Unlock()
	ctx := ctxT(t, 10e9)
	if _, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0500, Space: binmon.MemDrive8}); err != nil {
		t.Fatal(err)
	}
	cpu, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0810})
	if err != nil {
		t.Fatal(err)
	}
	// A drive point is not in the scan.
	ranges, ok := s.scanRanges(searchSpec{})
	if !ok || len(ranges) != 1 || ranges[0] != [2]uint16{0x0810, 0x0810} {
		t.Fatalf("ranges %v %v", ranges, ok)
	}
	nums := s.userCheckpointNums()
	want := f.cpAt(0x0810)
	if len(nums) != 1 || len(want) != 1 || nums[0] != want[0] || cpu.ID == 0 {
		t.Fatalf("checkpoints %v, want %v", nums, want)
	}
}

// While the program is stopped in drive code the drive's checkpoints are
// disabled (a tight loop with one would wedge the binary monitor's catch-up),
// and they are enabled again before anything resumes (R66A-R1).
func TestDriveCheckpointsAreParkedAtAStop(t *testing.T) {
	drv := &fakeDrive{regs: Registers{PC: 0x0500, SP: 0x45}}
	s, f, _ := attach(t, Options{Drive: drv, DriveLines: driveLinesMap{}})
	f.mu.Lock()
	f.res = map[string]int{"Drive8Type": 1541, "Drive8TrueEmulation": 1}
	f.mu.Unlock()
	ctx := ctxT(t, 10e9)
	if _, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0500, Space: binmon.MemDrive8}); err != nil {
		t.Fatal(err)
	}
	num := f.cpAt(0x0500)[0]
	f.hit(0xE5CF, num)
	if _, err := s.WaitStopped(ctx); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("disable %d", num)
	has := func(c string) int {
		n := 0
		for _, got := range drv.commands() {
			if got == c {
				n++
			}
		}
		return n
	}
	if has(want) != 1 {
		t.Fatalf("commands %v", drv.commands())
	}
	// A refresh does not park twice.
	if err := s.RefreshStop(ctx); err != nil {
		t.Fatal(err)
	}
	if has(want) != 1 || has(fmt.Sprintf("enable %d", num)) != 0 {
		t.Fatalf("commands %v", drv.commands())
	}
	drv.onGo = func(string) { f.stopPlain(0xE5CF) }
	if err := s.DriveContinue(ctx); err != nil {
		t.Fatal(err)
	}
	cmds := drv.commands()
	if cmds[len(cmds)-2] != fmt.Sprintf("enable %d", num) || cmds[len(cmds)-1] != "x" {
		t.Fatalf("commands %v", cmds)
	}
}

// A line step that starts on a breakpoint moves on too: the repeated hit at
// the start PC is not a hit.
func TestStepLineFromABreakpointMovesOn(t *testing.T) {
	s, f, _ := lineSession(t)
	ctx := ctxT(t, 10e9)
	if _, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x200}); err != nil {
		t.Fatal(err)
	}
	num := f.cpAt(0x200)[0]
	f.setReg(rSP, 0xF0)
	f.hit(0x200, num)
	if _, err := s.WaitStopped(ctx); err != nil {
		t.Fatal(err)
	}
	adv := 0
	f.mu.Lock()
	f.onAdv = func(*fakeVICE, bool) {
		adv++
		n := adv
		go func() {
			if n == 1 {
				f.hit(0x200, num)
			} else {
				f.stopPlain(0x203)
			}
		}()
	}
	f.mu.Unlock()
	if err := s.StepLine(ctx, StepOver); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the step", func() bool { st := s.LastStop(); return st != nil && st.PC == 0x203 && s.State() == Stopped })
	if st := s.LastStop(); st.Reason != ReasonStep || len(st.Points) != 0 {
		t.Fatalf("stop %+v", st)
	}
	if got := s.Points()[0].Hits; got != 1 || adv != 2 {
		t.Fatalf("hits %d advances %d", got, adv)
	}
}
