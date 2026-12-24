package debugger

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"pagezero/internal/vice/binmon"
)

// fakeDrive is a DriveMonitor that records the commands.
type fakeDrive struct {
	mu     sync.Mutex
	regs   Registers
	mem    [0x10000]byte
	device binmon.MemSpace
	cmds   []string
	onGo   func(cmd string)
}

func (d *fakeDrive) DriveRegisters(_ context.Context, space binmon.MemSpace) (Registers, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !IsDrive(space) {
		return Registers{}, errors.New("not a drive")
	}
	return d.regs, nil
}

func (d *fakeDrive) DriveMemory(_ context.Context, _ binmon.MemSpace, addr uint16, n int) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]byte(nil), d.mem[addr:int(addr)+n]...), nil
}

func (d *fakeDrive) Device(_ context.Context, space binmon.MemSpace) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.device = space
	d.cmds = append(d.cmds, "device "+map[binmon.MemSpace]string{0: "c", 1: "8", 2: "9"}[space])
	return nil
}

func (d *fakeDrive) DriveGo(_ context.Context, cmd string) error {
	d.mu.Lock()
	d.cmds = append(d.cmds, cmd)
	f := d.onGo
	d.mu.Unlock()
	if f != nil {
		go f(cmd)
	}
	return nil
}

func (d *fakeDrive) DeleteCheckpoint(_ context.Context, n uint32) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cmds = append(d.cmds, "del")
	return nil
}

func (d *fakeDrive) SetCheckpointEnabled(_ context.Context, n uint32, on bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cmds = append(d.cmds, fmt.Sprintf("%s %d", map[bool]string{true: "enable", false: "disable"}[on], n))
	return nil
}

func (d *fakeDrive) commands() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.cmds...)
}

// driveLines maps drive.asm lines 3 and 4 to $0500 and $0503.
type driveLinesMap struct{}

func (driveLinesMap) AddrsOf(file string, line int) []uint16 {
	if file == "src/drive.asm" && line == 3 {
		return []uint16{0x0500}
	}
	if file == "src/drive.asm" && line == 4 {
		return []uint16{0x0503}
	}
	return nil
}

func (driveLinesMap) LineAt(addr uint16) (string, int, bool) {
	switch addr {
	case 0x0500:
		return "src/drive.asm", 3, true
	case 0x0503:
		return "src/drive.asm", 4, true
	}
	return "", 0, false
}

func TestDriveBreakpointStopAndStep(t *testing.T) {
	drv := &fakeDrive{regs: Registers{PC: 0x0500, A: 1, SP: 0x45}}
	s, f, _ := attach(t, Options{Drive: drv, DriveLines: driveLinesMap{}})
	f.mu.Lock()
	f.res = map[string]int{"Drive8Type": 1541, "Drive8TrueEmulation": 1, "Drive9Type": 0}
	f.mu.Unlock()
	ctx := ctxT(t, 10e9)

	p, err := s.AddBreakpoint(ctx, BreakpointSpec{File: "src/drive.asm", Line: 3, Space: binmon.MemDrive8})
	if err != nil {
		t.Fatal(err)
	}
	if p.Space != binmon.MemDrive8 || len(p.Addrs) != 1 || p.Addrs[0] != 0x0500 {
		t.Fatalf("%+v", p)
	}
	// The request carries the drive's memory space as its ninth byte.
	var set *fakeReq
	for _, r := range f.requests() {
		if r.cmd == binmon.CmdCheckpointSet {
			r := r
			set = &r
		}
	}
	if set == nil || len(set.body) != 9 || set.body[8] != 1 {
		t.Fatalf("checkpoint set %+v", set)
	}
	num := f.cpAt(0x0500)[0]
	// The drive hits it; the computer's PC is elsewhere.
	f.hit(0xE5CF, num)
	st, err := s.WaitStopped(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Reason != ReasonBreakpoint || !st.HasDrive || st.Space != binmon.MemDrive8 || st.Drive.PC != 0x0500 ||
		st.PC != 0xE5CF || st.File != "src/drive.asm" || st.Line != 3 {
		t.Fatalf("stop %+v", st)
	}
	if s.Target() != binmon.MemDrive8 {
		t.Fatal("the target did not follow the drive hit")
	}
	// A drive hit that comes while the monitor is open (the drive catching
	// up) is no hit of the next stop.
	f.mu.Lock()
	f.sendEventLocked(binmon.EvCheckpointInfo, f.cpBody(num, true))
	f.mu.Unlock()

	// Step the drive: through the text monitor, no binary advance.
	adv := f.count(binmon.CmdAdvanceInstructions)
	drv.onGo = func(cmd string) {
		drv.mu.Lock()
		drv.regs.PC = 0x0503
		drv.mu.Unlock()
		f.stopPlain(0xE5CF)
	}
	if err := s.DriveStep(ctx, StepInto); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the step", func() bool { st := s.LastStop(); return st != nil && st.Reason == ReasonStep && s.State() == Stopped })
	st = s.LastStop()
	if st.Drive.PC != 0x0503 || st.Line != 4 || !st.DriveChanged.PC || len(st.Points) != 0 {
		t.Fatalf("after the step %+v", st)
	}
	if f.count(binmon.CmdAdvanceInstructions) != adv {
		t.Fatal("the drive was stepped through the binary monitor")
	}
	// The stop parks the drive's checkpoints again after the step ("z").
	if got := drv.commands(); got[len(got)-2] != "z" || got[len(got)-1] != "disable 1" {
		t.Fatalf("commands %v", got)
	}
	// Drive memory comes through the drive monitor.
	drv.mu.Lock()
	drv.mem[0x0300] = 7
	drv.mu.Unlock()
	if b, err := s.DriveMemory(ctx, 0x0300, 1); err != nil || b[0] != 7 {
		t.Fatalf("%v %v", b, err)
	}

	// Back to the computer: "device c:" and the stop is the computer's.
	if err := s.SetTarget(ctx, binmon.MemMain); err != nil {
		t.Fatal(err)
	}
	st = s.LastStop()
	if st.HasDrive || st.Space != binmon.MemMain || st.Line == 4 {
		t.Fatalf("computer stop %+v", st)
	}
	if got := drv.commands(); got[len(got)-1] != "device c" {
		t.Fatalf("commands %v", got)
	}
	// Drive 9 is not attached.
	if err := s.SetTarget(ctx, binmon.MemDrive9); !errors.Is(err, ErrNoDrive) {
		t.Fatalf("drive 9: %v", err)
	}
}

func TestDriveNeedsTrueDriveEmulation(t *testing.T) {
	drv := &fakeDrive{}
	s, f, _ := attach(t, Options{Drive: drv, DriveLines: driveLinesMap{}})
	f.mu.Lock()
	f.res = map[string]int{"Drive8Type": 1541, "Drive8TrueEmulation": 0}
	f.mu.Unlock()
	ctx := ctxT(t, 10e9)
	if _, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0500, Space: binmon.MemDrive8}); !errors.Is(err, ErrNoTrueDrive) {
		t.Fatalf("%v", err)
	}
	if err := s.EnableTrueDrive(ctx, 8); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0500, Space: binmon.MemDrive8}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBreakpoint(ctx, BreakpointSpec{Basic: true, BasicLine: 10, Space: binmon.MemDrive8}); err == nil {
		t.Fatal("a BASIC breakpoint on a drive")
	}
}

func TestDriveTargetNeedsMonitor(t *testing.T) {
	s, f, _ := attach(t, Options{})
	f.stopPlain(0x0810)
	ctx := ctxT(t, 10e9)
	if _, err := s.WaitStopped(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTarget(ctx, binmon.MemDrive8); !errors.Is(err, ErrNoDriveMonitor) {
		t.Fatalf("%v", err)
	}
	if err := s.DriveStep(ctx, StepInto); !errors.Is(err, ErrNoDriveMonitor) {
		t.Fatalf("%v", err)
	}
}

func TestParseTextRegisters(t *testing.T) {
	r, err := parseTextRegisters([]byte("  ADDR A  X  Y  SP 00 01 NV-BDIZC  STOPWATCH\n.;0502 ff 04 00 45 00 00 00100011    3052384\n(8:$0502) "))
	if err != nil || r.PC != 0x0502 || r.A != 0xFF || r.X != 4 || r.Y != 0 || r.SP != 0x45 || r.P != 0x23 {
		t.Fatalf("%+v %v", r, err)
	}
	for _, bad := range []string{"", ".;05 ff", ".;0502 ff 04 00 45 00 00 0010001", ".;0502 ff 04 00 45 00 00 0010002x", ".;zzzz ff 04 00 45 00 00 00100011"} {
		if _, err := parseTextRegisters([]byte(bad)); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestParseTextMemory(t *testing.T) {
	// The layout of VICE 3.10's hex dump.
	text := ">8:0300  01 02 03 04  05 06 07 08  09 0a 0b 0c  0d 0e 0f 10   ................\n" +
		">8:0310  aa bb                                                ..\n(8:$0312) "
	b, err := parseTextMemory([]byte(text), "8", 0x0300, 18)
	if err != nil || len(b) != 18 || b[0] != 1 || b[15] != 0x10 || b[16] != 0xAA || b[17] != 0xBB {
		t.Fatalf("% x %v", b, err)
	}
	// The measured answer for two bytes.
	b, err = parseTextMemory([]byte(">8:0300  01 01                                                aa\n(8:$0302) "), "8", 0x0300, 2)
	if err != nil || b[0] != 1 || b[1] != 1 {
		t.Fatalf("% x %v", b, err)
	}
	if _, err := parseTextMemory([]byte(">8:0400  01 01\n"), "8", 0x0300, 2); err == nil {
		t.Error("wrong address accepted")
	}
	if _, err := parseTextMemory([]byte(">8:0300  01\n"), "8", 0x0300, 2); err == nil {
		t.Error("short dump accepted")
	}
	if _, err := parseTextMemory([]byte(">8:0300  0g 01\n"), "8", 0x0300, 2); err == nil {
		t.Error("bad digit accepted")
	}
}

func TestDriveUnitSpace(t *testing.T) {
	for unit := 8; unit <= 11; unit++ {
		if DriveUnit(DriveSpace(unit)) != unit {
			t.Fatal(unit)
		}
	}
	if DriveSpace(7) != binmon.MemMain || DriveUnit(binmon.MemMain) != 0 || IsDrive(5) {
		t.Fatal("non-drives")
	}
	if p, _ := devicePrefix(binmon.MemDrive10); p != "10" {
		t.Fatal(p)
	}
}

// hostLinesMap maps the computer's $E5CF to src/main.asm line 7.
type hostLinesMap struct{}

func (hostLinesMap) AddrsOf(string, int) []uint16 { return nil }

func (hostLinesMap) LineAt(addr uint16) (string, int, bool) {
	if addr == 0xE5CF {
		return "src/main.asm", 7, true
	}
	return "", 0, false
}

// TestDriveStopKeepsTheComputersLine: a stop shown for a drive carries the
// drive's line as its line and the computer's as HostFile and HostLine; a
// stop shown for the computer has no host line.
func TestDriveStopKeepsTheComputersLine(t *testing.T) {
	drv := &fakeDrive{regs: Registers{PC: 0x0500}}
	s, f, _ := attach(t, Options{Drive: drv, DriveLines: driveLinesMap{}, Lines: hostLinesMap{}})
	f.mu.Lock()
	f.res = map[string]int{"Drive8Type": 1541, "Drive8TrueEmulation": 1}
	f.mu.Unlock()
	ctx := ctxT(t, 10e9)
	if _, err := s.AddBreakpoint(ctx, BreakpointSpec{File: "src/drive.asm", Line: 3, Space: binmon.MemDrive8}); err != nil {
		t.Fatal(err)
	}
	f.hit(0xE5CF, f.cpAt(0x0500)[0])
	st, err := s.WaitStopped(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !st.HasDrive || st.File != "src/drive.asm" || st.Line != 3 || !st.HasHostLine || st.HostFile != "src/main.asm" || st.HostLine != 7 {
		t.Fatalf("drive stop %+v", st)
	}
	if err := s.SetTarget(ctx, binmon.MemMain); err != nil {
		t.Fatal(err)
	}
	st = s.LastStop()
	if st.HasDrive || st.File != "src/main.asm" || st.Line != 7 || st.HasHostLine {
		t.Fatalf("computer stop %+v", st)
	}
	// And back to the drive: both lines again.
	if err := s.SetTarget(ctx, binmon.MemDrive8); err != nil {
		t.Fatal(err)
	}
	st = s.LastStop()
	if !st.HasDrive || st.Line != 3 || st.HostLine != 7 {
		t.Fatalf("drive stop again %+v", st)
	}
}
