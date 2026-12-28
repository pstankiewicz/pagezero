package vice

import (
	"slices"
	"testing"
)

func TestVICIIModelArgs(t *testing.T) {
	if got := (Config{}).args(1, 0, Program{}); slices.Contains(got, "-VICIImodel") {
		t.Fatalf("default passes a model: %q", got)
	}
	for _, m := range VICIIModels {
		got := Config{VICIIModel: m}.args(1, 0, Program{})
		i := slices.Index(got, "-VICIImodel")
		if i < 0 || got[i+1] != m {
			t.Fatalf("%s: %q", m, got)
		}
		if j := slices.Index(got, "-model"); j < 0 || j > i {
			t.Fatalf("%s: -VICIImodel must follow -model: %q", m, got)
		}
	}
	// an unknown or hostile value is never passed
	for _, m := range []string{"6569 -x", "-8565", "8565\n", "X"} {
		if got := (Config{VICIIModel: m}).args(1, 0, Program{}); slices.Contains(got, "-VICIImodel") || slices.Contains(got, m) {
			t.Fatalf("%q passed: %q", m, got)
		}
	}
}

func TestValidVICIIModel(t *testing.T) {
	for _, m := range VICIIModels {
		if !ValidVICIIModel(m) {
			t.Errorf("%s refused", m)
		}
	}
	for _, m := range []string{"", "8565 ", "6581", "6569R1", "-6569"} {
		if ValidVICIIModel(m) {
			t.Errorf("%q accepted", m)
		}
	}
	for m, want := range map[string]bool{"6569": false, "6569r1": false, "8565": false, "6572": false, "6567": true, "8562": true, "6567r56a": true} {
		if VICIIModelNTSC(m) != want {
			t.Errorf("%s ntsc %v", m, !want)
		}
	}
}
