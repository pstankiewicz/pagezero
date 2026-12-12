package vice

import (
	"slices"
	"testing"

	"pagezero/internal/machine"
)

// The command line of each machine: its own -model for PAL and NTSC, no
// -memory, and the C128's +go64 after PageZero's options and before the
// program, so a saved C64-mode setting never starts it as a C64.
func TestMachineArgs(t *testing.T) {
	for _, c := range []struct {
		m         machine.Profile
		pal, ntsc string
		extra     []string
	}{
		{machine.Plus4, "plus4", "plus4ntsc", nil},
		{machine.C128, "c128", "ntsc", []string{"+go64"}},
		{machine.VIC20, "vic20pal", "vic20ntsc", nil},
	} {
		for _, ntsc := range []bool{false, true} {
			cfg := Config{Model: c.m.ViceModelFor(ntsc), ExtraArgs: c.m.ViceArgs}
			got := cfg.args(1, 0, Program{Path: "/p/a.prg", Kind: KindPRG})
			want := c.pal
			if ntsc {
				want = c.ntsc
			}
			if i := slices.Index(got, "-model"); i < 0 || got[i+1] != want {
				t.Errorf("%s ntsc=%v: %q", c.m.ID, ntsc, got)
			}
			if slices.Contains(got, "-memory") {
				t.Errorf("%s: -memory in %q", c.m.ID, got)
			}
			a := slices.Index(got, "-autostart")
			for _, x := range c.extra {
				if i := slices.Index(got, x); i < 0 || i > a {
					t.Errorf("%s: %s missing or after the program: %q", c.m.ID, x, got)
				}
			}
		}
	}
}
