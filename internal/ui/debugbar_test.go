package ui

import (
	"context"
	"image"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/ide/idetest"
	"pagezero/internal/vice/binmon"
)

// barItem finds a toolbar button by id.
func barItem(s *state, id string) (dbgItem, bool) {
	for _, it := range s.debugBarItems() {
		if it.id == id {
			return it, true
		}
	}
	return dbgItem{}, false
}

// drawnTexts runs a frame and returns the texts drawn in it.
func barTexts(h *harness) map[string]bool {
	seen := map[string]bool{}
	textSpy = func(s string) { seen[s] = true }
	defer func() { textSpy = nil }()
	h.frame()
	return seen
}

func TestDebugBarShownWithTheSessionAndEnabledByState(t *testing.T) {
	r := newDriveRig(t, "en")
	r.frame()
	if r.s.debugBarShown() {
		t.Fatal("the toolbar is shown without a session")
	}
	r.startDebugging()
	r.stopComputer(2)
	if !r.s.debugBarShown() {
		t.Fatal("no toolbar in a debug session")
	}
	seen := barTexts(r.harness)
	for _, l := range []string{"Continue", "Stop", "Step Into", "Step Over", "Step Out", "Run to Cursor", "Computer", "Drive 8"} {
		if !seen[l] {
			t.Errorf("the toolbar does not show %q", l)
		}
	}
	// Stopped: everything can act; the fake records no timeline, so the
	// reverse group is absent.
	for _, id := range []string{"continue", "stop", "stepInto", "stepOver", "stepOut", "runToCursor", "target00", "target10"} {
		if it, ok := barItem(r.s, id); !ok || !it.enabled {
			t.Errorf("%s: present %v, enabled %v", id, ok, it.enabled)
		}
	}
	// The target buttons say what they debug.
	if it, ok := barItem(r.s, "target10"); !ok || !strings.Contains(r.s.debugBarTip(it), "disk drive") {
		t.Errorf("Drive 8 tooltip %q", r.s.debugBarTip(it))
	}
	// Without a timeline Step Back stays, disabled, and the tooltip says why.
	if it, ok := barItem(r.s, "stepBack"); !ok || it.enabled || it.why == "" {
		t.Errorf("Step Back without rewind: present %v, enabled %v, why %q", ok, it.enabled, it.why)
	} else if tip := r.s.debugBarTip(it); !strings.Contains(tip, "Settings") || strings.Contains(tip, "rewind = true") {
		t.Errorf("tooltip %q does not say how to turn rewind on", tip)
	}
	if _, ok := barItem(r.s, "undoStep"); ok {
		t.Error("Undo Step without rewind")
	}
	if it, _ := barItem(r.s, "target00"); !it.on {
		t.Error("the computer is not marked as the target")
	}
	// The buttons run the same commands as the keys.
	it, _ := barItem(r.s, "stepInto")
	it.act()
	r.waitFor("the step", func() bool { return r.fake.Count("StepInto") == 1 })
	r.frame()
	// Running: Pause instead of Continue, the steps are dimmed.
	if _, ok := barItem(r.s, "continue"); ok {
		t.Error("Continue while running")
	}
	if it, ok := barItem(r.s, "pause"); !ok || !it.enabled {
		t.Error("no Pause while running")
	}
	for _, id := range []string{"stepInto", "stepOver", "stepOut", "runToCursor", "target10"} {
		if it, _ := barItem(r.s, id); it.enabled {
			t.Errorf("%s is enabled while running", id)
		}
	}
	if it, _ := barItem(r.s, "stop"); !it.enabled {
		t.Error("Stop is disabled while running")
	}
	// The toolbar stays when the dock is hidden.
	r.stopComputer(3)
	r.s.disp.Do(ide.CmdToggleDebugDock)
	if !r.s.dbg.hidden || !r.s.debugBarShown() {
		t.Fatal("hiding the dock hid the toolbar")
	}
	if it, _ := barItem(r.s, "dock"); it.on {
		t.Error("the dock button is on with the dock hidden")
	}
	if !barTexts(r.harness)["Step Over"] {
		t.Error("the toolbar is not drawn with the dock hidden")
	}
}

func TestDebugBarHasNoTargetWithoutDriveDebugging(t *testing.T) {
	r := newDebugRig(t) // BASIC: no drive debugging
	r.startDebugging()
	r.stopAt(1)
	for _, it := range r.s.debugBarItems() {
		if strings.HasPrefix(it.id, "target") {
			t.Fatalf("a target button in a BASIC session: %+v", it)
		}
	}
}

// rewindFake is the fake session with a timeline to go back in.
type rewindFake struct{ *idetest.Session }

func (rewindFake) RewindEnabled() bool         { return true }
func (rewindFake) Rewind() debugger.RewindInfo { return debugger.RewindInfo{} }
func (f rewindFake) StepBack(context.Context, bool) error {
	f.StopAt(0x0801, debugger.ReasonRewind, "", 0)
	return nil
}
func (rewindFake) StepBackOver(context.Context) error      { return nil }
func (rewindFake) RunBack(context.Context, []uint16) error { return nil }
func (rewindFake) RewindTo(context.Context, uint64) error  { return nil }

func TestDebugBarReverseGroupWithRewind(t *testing.T) {
	root := writeProject(t, map[string]string{"pagezero.toml": uiDriveToml, "src/main.asm": uiDriveMain, "src/drive.asm": uiDriveSrc})
	deps, _ := fakeDeps(t, true)
	fake := idetest.New()
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) {
		return rewindFake{fake}, nil
	}
	h := newHarness(t, filepath.Join(root, "src", "main.asm"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	r := &debugRig{harness: h, fake: fake}
	r.startDebugging()
	fake.StopAt(0x0803, debugger.ReasonBreakpoint, "src/main.asm", 3)
	r.waitFor("stop", func() bool { return r.s.dbgStatus.Stopped() })
	for _, id := range []string{"stepBack", "stepBackOver", "runBack"} {
		if it, ok := barItem(r.s, id); !ok || !it.enabled {
			t.Errorf("%s: present %v, enabled %v", id, ok, it.enabled)
		}
	}
	r.size = image.Pt(1600, 700) // wide enough for the labels
	if !barTexts(r.harness)["Step Back"] {
		t.Error("Step Back is not drawn")
	}
}

func TestDriveStopFollowsTheProgram(t *testing.T) {
	r := newDriveRig(t, "en")
	r.startDebugging()
	r.stopComputer(2)
	main := r.s.cur
	// The drive breakpoint: the target becomes the drive by itself, the
	// editor opens drive.asm on the drive's line and keeps the computer's
	// line in main.asm with the hollow arrow.
	r.stopDrive(1, 4)
	if r.s.ctl.Debug().TargetUnit() != 8 {
		t.Fatalf("target %d", r.s.ctl.Debug().TargetUnit())
	}
	if rel := r.s.relPath(r.s.cur); rel != "src/drive.asm" {
		t.Fatalf("the editor shows %q", rel)
	}
	if ed := r.s.cur.ed; ed.Exec != 1 || !ed.ExecDrive {
		t.Fatalf("drive line: Exec %d drive %v", ed.Exec, ed.ExecDrive)
	}
	if ed := main.ed; ed.ExecHost != 4 || ed.Exec != 0 {
		t.Fatalf("computer line in main.asm: host %d exec %d", ed.ExecHost, ed.Exec)
	}
	if it, _ := barItem(r.s, "target10"); !it.on {
		t.Error("Drive 8 is not marked as the target")
	}
	seen := barTexts(r.harness)
	if !seen["Drive 8 — 1541 CPU"] {
		t.Errorf("the registers do not name the drive: %v", seen)
	}
	if st := r.s.describeDebug(r.s.dbgStatus); !strings.Contains(st, "src/drive.asm:1") {
		t.Errorf("status %q", st)
	}
	// The toolbar's Computer button: the source follows at once.
	it, _ := barItem(r.s, "target00")
	gen := r.s.dbgStatus.Gen
	it.act()
	r.waitFor("the switch", func() bool {
		return r.s.dbgStatus.Gen != gen && r.s.dbg.have && r.s.dbg.snap.Gen == r.s.dbgStatus.Gen
	})
	r.frame()
	if r.drive.Count("SetTarget 0") != 1 {
		t.Fatalf("calls %v", r.drive.Calls())
	}
	if rel := r.s.relPath(r.s.cur); rel != "src/main.asm" {
		t.Fatalf("the editor shows %q after the switch", rel)
	}
	if ed := r.s.cur.ed; ed.Exec != 4 || ed.ExecDrive || ed.ExecHost != 0 {
		t.Fatalf("computer line: %d %v host %d", ed.Exec, ed.ExecDrive, ed.ExecHost)
	}
	if !barTexts(r.harness)["Computer — 6510 CPU"] {
		t.Error("the registers do not name the computer")
	}
	// And back to the drive.
	it, _ = barItem(r.s, "target10")
	gen = r.s.dbgStatus.Gen
	it.act()
	r.waitFor("the switch back", func() bool {
		return r.s.dbgStatus.Gen != gen && r.s.dbg.have && r.s.dbg.snap.Gen == r.s.dbgStatus.Gen
	})
	r.frame()
	if rel := r.s.relPath(r.s.cur); rel != "src/drive.asm" || r.s.cur.ed.Exec != 1 || main.ed.ExecHost != 4 {
		t.Fatalf("after the switch back: %q %d host %d", rel, r.s.cur.ed.Exec, main.ed.ExecHost)
	}
}

func TestDebugBarLabelsInPolish(t *testing.T) {
	tr, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	en, _ := i18n.New("en")
	for _, k := range []string{"dbgbar_continue", "dbgbar_pause", "dbgbar_stop", "dbgbar_step_into", "dbgbar_step_over", "dbgbar_step_out",
		"dbgbar_run_to_cursor", "dbgbar_step_back", "dbgbar_step_back_over", "dbgbar_run_back", "dbgbar_panels", "dbg_regs_computer", "dbg_target_drive_ro"} {
		if tr.T(k) == en.T(k) || tr.T(k) == k {
			t.Errorf("%s is not translated: %q", k, tr.T(k))
		}
	}
	r := newDriveRig(t, "pl")
	r.startDebugging()
	r.stopDrive(1, 4)
	seen := barTexts(r.harness)
	if !seen["Stacja 8 — procesor 1541"] {
		t.Errorf("Polish registers title missing: %v", seen)
	}
}

// TestVICButtonsDoNotOverlap checks the button row of the VIC lines tab at
// several dock widths in English and Polish: no two buttons overlap, none
// leaves the dock, and the frame strip starts below the last row of buttons.
func TestVICButtonsDoNotOverlap(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		r := newDriveRig(t, lang)
		r.startDebugging()
		r.stopComputer(3)
		r.fake.VIC = vicSynthetic(0x0802)
		r.s.disp.Do(ide.CmdCaptureVICFrame)
		r.waitFor("a capture", func() bool { return r.s.dbgStatus.VIC.Capture != nil && !r.s.dbgStatus.VIC.Busy })
		for _, w := range []int{1280, 800, 560, 420} {
			r.size = image.Pt(w, 700)
			r.frame()
			r.frame()
			d := r.s.dbg
			btns := d.btnRects
			if len(btns) != 5 {
				t.Fatalf("%s %d: %d buttons", lang, w, len(btns))
			}
			bottom := 0
			for i, a := range btns {
				if a.Max.X > r.size.X-r.s.mainOrg.X {
					t.Errorf("%s %d: button %d ends at %d, past the dock", lang, w, i, a.Max.X)
				}
				for _, b := range btns[i+1:] {
					if a.Overlaps(b) {
						t.Errorf("%s %d: buttons %v and %v overlap", lang, w, a, b)
					}
				}
				bottom = max(bottom, a.Max.Y)
			}
			var chart image.Rectangle
			for _, z := range d.zones {
				if z.r.Dy() > d.rowH && z.r.Dx() > 100 {
					chart = z.r
				}
			}
			if chart.Empty() || chart.Min.Y < bottom {
				t.Errorf("%s %d: the strip %v starts above the buttons' bottom %d", lang, w, chart, bottom)
			}
		}
	}
}

func TestDebugBarHasBuildWhileDebugging(t *testing.T) {
	r := newDriveRig(t, "en")
	r.frame()
	r.startDebugging()
	r.stopComputer(2)
	it, ok := barItem(r.s, "build")
	if !ok || !it.enabled || it.cmd != ide.CmdBuild {
		t.Fatalf("Build in the debug bar: present %v, enabled %v", ok, it.enabled)
	}
}

// With no drive 8 the target cycle goes on to drive 9 (R66A-R2); with neither
// drive it says so and the target stays the computer.
func TestTargetCycleReachesDrive9WithoutDrive8(t *testing.T) {
	r := newDriveRig(t, "en")
	r.startDebugging()
	r.stopComputer(2)
	r.drive.FailSpace = map[binmon.MemSpace]error{binmon.MemDrive8: debugger.ErrNoDrive}
	r.s.switchDebugTarget()
	r.waitFor("drive 9", func() bool { return r.drive.Count("SetTarget 2") == 1 && r.s.ctl.Debug().TargetUnit() == 9 })
	if r.drive.Count("SetTarget 1") != 1 {
		t.Fatalf("calls %v", r.drive.Calls())
	}
	// No drive 9 either: the status names drive 8 and the target stays.
	r.drive.FailSpace[binmon.MemDrive9] = debugger.ErrNoDrive
	r.s.switchDebugTarget() // from 9 the cycle goes to the computer
	r.waitFor("computer", func() bool { return r.s.ctl.Debug().TargetUnit() == 0 })
	r.s.switchDebugTarget()
	r.waitFor("no drive", func() bool { return strings.Contains(r.s.status, "8") && r.drive.Count("SetTarget 2") == 2 })
	if r.s.ctl.Debug().TargetUnit() != 0 {
		t.Fatalf("target %d", r.s.ctl.Debug().TargetUnit())
	}
}
