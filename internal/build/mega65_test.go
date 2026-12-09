package build

import (
	"context"
	"errors"
	"testing"

	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// ca65 is refused for the MEGA65 (its layouts load at $0801); C and the
// guest languages are refused when the project is read.
func TestMEGA65RefusesCa65(t *testing.T) {
	p := newProject(t, "machine = \"mega65\"\n[[targets]]\nsources = [\"a.s\"]\n", map[string]string{"a.s": ".segment \"CODE\"\n\tlda #1\n"})
	_, err := Build(context.Background(), p, "main", Options{Settings: settings.Default(), Trusted: true,
		Programs: &toolchain.Programs{Ca65: "/x/ca65", Ld65: "/x/ld65", CC65Home: "/x"}})
	var k *toolchain.Keyed
	if !errors.As(err, &k) || k.Key != "bld_c64_only" || k.Arg != "ca65" {
		t.Errorf("ca65: %v", err)
	}
}
