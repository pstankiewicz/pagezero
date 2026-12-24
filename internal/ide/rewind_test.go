package ide

import (
	"context"
	"errors"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/ide/idetest"
	"pagezero/internal/project"
)

// A session without the timeline (any other than VICE's debugger with
// rewind on) refuses the rewind commands cleanly.
func TestRewindRefusedWithoutTimeline(t *testing.T) {
	d := newDebug(idetest.New(), &Breakpoints{}, nil, false, nil)
	if d.CanRewind() {
		t.Fatal("a fake session can rewind")
	}
	for name, f := range map[string]func() error{
		"step back":      d.StepBack,
		"step back over": d.StepBackOver,
		"run back":       func() error { return d.RunBack("a.asm", 3) },
		"rewind to":      func() error { return d.RewindTo(1) },
	} {
		if err := f(); !errors.Is(err, ErrNoRewind) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if info := d.RewindInfo(); info.Enabled || len(info.Entries) != 0 {
		t.Fatalf("info %+v", info)
	}
}

// The keys of the rewind commands are unique in every preset and OS.
func TestRewindKeys(t *testing.T) {
	for _, preset := range []string{PresetVSCode, PresetJetBrains} {
		for _, mac := range []bool{false, true} {
			bs := presetBindings(preset, mac)
			for _, c := range []Command{CmdStepBack, CmdStepBackOver, CmdRunBack} {
				found := false
				for _, b := range bs {
					if b.Command != c {
						continue
					}
					found = true
					for _, o := range bs {
						if o.Command != c && o.Name == b.Name && o.Modifiers == b.Modifiers {
							t.Errorf("%s mac=%v: %s and %s share %v+%s", preset, mac, c, o.Command, b.Modifiers, b.Name)
						}
					}
				}
				if !found {
					t.Errorf("%s mac=%v: %s has no key", preset, mac, c)
				}
			}
		}
	}
}

// fakeRewinder is a session that can rewind and records the Run Back asked.
type fakeRewinder struct {
	*idetest.Session
	runBacks int
}

func (f *fakeRewinder) RewindEnabled() bool                     { return true }
func (f *fakeRewinder) Rewind() debugger.RewindInfo             { return debugger.RewindInfo{Enabled: true} }
func (f *fakeRewinder) StepBack(context.Context, bool) error    { return nil }
func (f *fakeRewinder) StepBackOver(context.Context) error      { return nil }
func (f *fakeRewinder) RewindTo(context.Context, uint64) error  { return nil }
func (f *fakeRewinder) RunBack(context.Context, []uint16) error { f.runBacks++; return nil }

// Run Back on a line of drive code is refused with its own error: the
// timeline is the computer's (R66A-B2).
func TestRunBackRefusesDriveCodeLines(t *testing.T) {
	bps := &Breakpoints{}
	bps.SetProject(&project.Project{Debug: project.Debug{DriveCode: []string{"src/drive.asm"}}})
	fr := &fakeRewinder{Session: idetest.New()}
	d := newDebug(fr, bps, nil, false, nil)
	if err := d.RunBack("src/drive.asm", 3); !errors.Is(err, ErrRewindDriveLine) {
		t.Fatalf("drive line: %v", err)
	}
	if fr.runBacks != 0 {
		t.Fatal("a search ran")
	}
	if err := d.RunBack("src/main.asm", 3); err != nil {
		t.Fatalf("computer line: %v", err)
	}
}
