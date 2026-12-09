package ide

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/debugger"
	"pagezero/internal/ide/idetest"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
	"pagezero/internal/vice/binmon"
)

// A C64 program that carries drive code: the drive part is assembled at the
// drive's $0500 with !pseudopc and named in [debug] drive_code.
const (
	driveToml = "[[targets]]\nname = \"main\"\nsources = [\"src/main.asm\"]\n\n[debug]\ndrive_code = [\"src/drive.asm\"]\n"
	driveMain = "        * = $0801\nstart   lda #1\n        sta $d020\n        rts\ndrvcode\n!pseudopc $0500 {\n!source \"drive.asm\"\n}\n"
	driveSrc  = "dloop   inx\n        inc $0300\n        jmp dloop\n"
)

func driveProject(t *testing.T) (*project.Project, *build.Result) {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{project.FileName: driveToml, "src/main.asm": driveMain, "src/drive.asm": driveSrc} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, err := project.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	res, err := build.Build(context.Background(), p, "main", build.Options{Settings: settings.Default(), Programs: &toolchain.Programs{}})
	if err != nil || !res.OK || res.Debug == nil {
		t.Fatalf("build: %v %+v", err, res)
	}
	return p, res
}

func TestDriveLinesFromPseudopc(t *testing.T) {
	p, res := driveProject(t)
	drive := NewDriveLines(res.Debug, p.IsDriveCode)
	if drive == nil {
		t.Fatal("no drive lines")
	}
	// The drive code's lines have the drive's addresses ...
	if got := drive.AddrsOf("src/drive.asm", 1); !slices.Equal(got, []uint16{0x0500}) {
		t.Fatalf("line 1 at %x", got)
	}
	if f, l, ok := drive.LineAt(0x0501); !ok || f != "src/drive.asm" || l != 2 {
		t.Fatalf("$0501: %s %d %v", f, l, ok)
	}
	if got := drive.AddrsOf("src/main.asm", 2); got != nil {
		t.Fatalf("a computer line in the drive's map: %x", got)
	}
	if _, _, ok := drive.LineAt(0x0801); ok {
		t.Fatal("a computer address in the drive's map")
	}
	// ... and are not the computer's.
	comp := NewComputerLines(res.Debug, p.IsDriveCode)
	if got := comp.AddrsOf("src/drive.asm", 1); got != nil {
		t.Fatalf("drive line in the computer's map: %x", got)
	}
	if _, _, ok := comp.LineAt(0x0500); ok {
		t.Fatal("drive address in the computer's map")
	}
	if got := comp.AddrsOf("src/main.asm", 2); !slices.Equal(got, []uint16{0x0801}) {
		t.Fatalf("main line 2 at %x", got)
	}
	// Without drive code nothing is split.
	if NewDriveLines(res.Debug, nil) != nil {
		t.Fatal("drive lines without drive code")
	}
}

func TestDriveBreakpointsUnitAndPersistence(t *testing.T) {
	p, res := driveProject(t)
	var b Breakpoints
	b.SetProject(p)
	b.Toggle("src/drive.asm", 2)
	b.Toggle("src/main.asm", 2)
	b.ToggleAddrUnit(0x0500, 8)
	b.ToggleAddr(0x0500) // the computer's $0500 is another breakpoint
	if b.ToggleAddrUnit(0x0500, 7) {
		t.Fatal("unit 7 accepted")
	}
	b.ResolveDrive(NewComputerLines(res.Debug, p.IsDriveCode), NewDriveLines(res.Debug, p.IsDriveCode))
	units := map[string]int{}
	for _, x := range b.List() {
		if !x.Resolved {
			t.Errorf("unresolved %+v", x)
		}
		key := x.File
		if x.ByAddr {
			key = "addr" + string(rune('0'+x.Unit/8))
		}
		units[key] = x.Unit
	}
	if units["src/drive.asm"] != 8 || units["src/main.asm"] != 0 || units["addr1"] != 8 || units["addr0"] != 0 || len(units) != 4 {
		t.Fatalf("units %v", units)
	}
	if _, ok := b.GetAddrUnit(0x0500, 8); !ok {
		t.Fatal("drive address breakpoint lost")
	}
	// Saved and restored with the unit; a line's unit comes from the project.
	st := b.Export()
	st = append(st, BreakpointState{Addr: true, Line: 0x0600, Unit: 3}, BreakpointState{File: "src/main.asm", Line: 3, Unit: 9})
	var c Breakpoints
	c.SetProject(p)
	c.Restore(cleanBreakpoints(st))
	if _, ok := c.GetAddrUnit(0x0500, 8); !ok || c.Len() != 5 {
		t.Fatalf("restored %+v", c.List())
	}
	for _, x := range c.List() {
		if x.File == "src/main.asm" && x.Unit != 0 || x.File == "src/drive.asm" && x.Unit != 8 {
			t.Fatalf("restored unit %+v", x)
		}
	}
}

// driveFake is the idetest fake with the drive part of a session.
type driveFake struct {
	*idetest.Session
	mu     sync.Mutex
	target binmon.MemSpace
	calls  []string
}

func (f *driveFake) note(s string) {
	f.mu.Lock()
	f.calls = append(f.calls, s)
	f.mu.Unlock()
}

func (f *driveFake) driveCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *driveFake) Target() binmon.MemSpace {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.target
}

func (f *driveFake) SetTarget(_ context.Context, s binmon.MemSpace) error {
	f.mu.Lock()
	f.target = s
	f.mu.Unlock()
	f.note("SetTarget")
	return nil
}

func (f *driveFake) EnableTrueDrive(context.Context, int) error {
	f.note("EnableTrueDrive")
	return nil
}
func (f *driveFake) DriveStep(_ context.Context, m debugger.StepMode) error {
	f.note("DriveStep " + map[debugger.StepMode]string{debugger.StepInto: "into", debugger.StepOver: "over", debugger.StepOut: "out"}[m])
	return nil
}
func (f *driveFake) DriveContinue(context.Context) error      { f.note("DriveContinue"); return nil }
func (f *driveFake) DriveRunTo(context.Context, uint16) error { f.note("DriveRunTo"); return nil }
func (f *driveFake) DriveRunToLine(context.Context, string, int) error {
	f.note("DriveRunToLine")
	return nil
}
func (f *driveFake) DriveMemory(_ context.Context, addr uint16, n int) ([]byte, error) {
	b := make([]byte, n)
	for i := range b {
		b[i] = 0xEA // NOP
	}
	return b, nil
}

func TestDriveTargetRouting(t *testing.T) {
	p, res := driveProject(t)
	fake := &driveFake{Session: idetest.New()}
	bps := &Breakpoints{}
	bps.SetProject(p)
	d := newDebug(fake, bps, res.Debug, false, nil)
	d.mach.ID = "c64"
	d.start()
	defer d.Close()
	fake.StopAt(0x0801, debugger.ReasonBreakpoint, "src/main.asm", 2)
	waitCond(t, "the stop", func() bool { return d.Status().Stopped() })

	// The computer is the target: the computer steps.
	d.StepInto()
	waitCond(t, "computer step", func() bool { return fake.Count("StepInto") == 1 })
	fake.StopAt(0x0801, debugger.ReasonStep, "src/main.asm", 2)
	waitCond(t, "the stop", func() bool { return d.Status().Stopped() })

	done := make(chan error, 1)
	d.SetTarget(8, func(err error) { done <- err })
	if err := <-done; err != nil || d.TargetUnit() != 8 {
		t.Fatalf("%v %d", err, d.TargetUnit())
	}
	d.StepInto()
	d.StepOver()
	d.StepOut()
	d.Continue()
	d.RunToAddr(0x0503)
	d.RunToLine("src/drive.asm", 3)
	want := []string{"SetTarget", "DriveStep into", "DriveStep over", "DriveStep out", "DriveContinue", "DriveRunTo", "DriveRunToLine"}
	waitCond(t, "the drive calls", func() bool { return len(fake.driveCalls()) == len(want) })
	got := fake.driveCalls()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("calls %v", got)
	}
	if fake.Count("StepInto") != 1 || fake.Count("Continue") != 0 {
		t.Fatalf("the computer was stepped: %v", fake.Calls())
	}
	// A drive line breakpoint reaches the session in drive 8's space.
	bps.Toggle("src/drive.asm", 2)
	d.SyncBreakpoints()
	waitCond(t, "the drive breakpoint", func() bool { return fake.Count("AddBreakpoint space=1") == 1 })
}

func TestDriveDebugRefusedOutsideC64(t *testing.T) {
	fake := &driveFake{Session: idetest.New()}
	d := newDebug(fake, &Breakpoints{}, nil, false, nil)
	d.mach.ID = "x16"
	done := make(chan error, 1)
	d.SetTarget(8, func(err error) { done <- err })
	if err := <-done; err != ErrNoDriveDebug {
		t.Fatalf("%v", err)
	}
	d.mach.ID = "c64"
	d.basic = true
	d.SetTarget(8, func(err error) { done <- err })
	if err := <-done; err != ErrNoDriveDebug {
		t.Fatalf("basic: %v", err)
	}
}
