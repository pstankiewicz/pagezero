package ide

import (
	"errors"
	"testing"

	"pagezero/internal/ide/idetest"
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
