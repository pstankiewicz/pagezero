package vice

import (
	"os"
	"slices"
	"testing"
)

// The fast boot of a guest language starts VICE at FastSpeed percent; without
// it there is no -speed option.
func TestWarpArgs(t *testing.T) {
	cfg := Config{Exe: os.Args[0], SoundDevice: "dummy"}
	if slices.Contains(cfg.args(1, 0, Program{}), "-speed") {
		t.Error("-speed without Warp")
	}
	cfg.Warp = true
	got := cfg.args(1, 0, Program{})
	if i := slices.Index(got, "-speed"); i < 0 || got[i+1] != "10000" {
		t.Errorf("no -speed 10000: %q", got)
	}
}
