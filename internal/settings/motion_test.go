package settings

import (
	"os"
	"strings"
	"testing"
)

// Reduce motion is saved as one line in [ui], read back, and unknown or
// missing values follow the system.
func TestSetUIReduceMotion(t *testing.T) {
	p := t.TempDir() + "/settings.toml"
	if err := os.WriteFile(p, []byte("# mine\n[ui]\ntheme = \"nord\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, _, err := Load(p)
	if err != nil || s.UI.Motion() != MotionSystem {
		t.Fatalf("default %q, %v", s.UI.Motion(), err)
	}
	for _, mode := range []string{MotionReduce, MotionFull, MotionSystem, MotionReduce} {
		if err := SetUIReduceMotion(p, mode); err != nil {
			t.Fatal(err)
		}
		s, _, err := Load(p)
		if err != nil || s.UI.Motion() != mode || s.UI.Theme != "nord" {
			t.Fatalf("after %q: %+v, %v", mode, s.UI, err)
		}
	}
	b, _ := os.ReadFile(p)
	if !strings.HasPrefix(string(b), "# mine\n") || strings.Count(string(b), "reduce_motion =") != 1 {
		t.Fatalf("the file was rewritten:\n%s", b)
	}
	for _, bad := range []string{"", "On", "maybe", "x\"y"} {
		if err := SetUIReduceMotion(p, bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	for v, want := range map[string]string{"": MotionSystem, "later": MotionSystem, "ON": MotionReduce, "true": MotionReduce, " off ": MotionFull} {
		if got := (UI{ReduceMotion: v}).Motion(); got != want {
			t.Errorf("%q: %q, want %q", v, got, want)
		}
	}
	if err := os.WriteFile(p, []byte("[ui]\nreduce_motion = \"some-future-mode\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if s, _, err := Load(p); err != nil || s.UI.Motion() != MotionSystem {
		t.Fatalf("an unknown value: %q, %v", s.UI.Motion(), err)
	}
}
