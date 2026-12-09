package vice

import (
	"slices"
	"testing"
)

func TestMemoryOption(t *testing.T) {
	got := Config{ConfirmOnExit: true, Model: "vic20pal", Memory: "8k"}.args(1, 0, Program{})
	want := []string{
		"-binarymonitor", "-binarymonitoraddress", "ip4://127.0.0.1:1",
		"-model", "vic20pal", "+warp", "-raminitrandomchance", "0", "-memory", "8k", "+autostart-warp",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if got := (Config{}).args(1, 0, Program{}); slices.Contains(got, "-memory") {
		t.Fatalf("-memory without a value: %q", got)
	}
	// A value that is not a known expansion never reaches the command line.
	if got := (Config{Memory: "8k -cartA x"}).args(1, 0, Program{}); slices.Contains(got, "-memory") {
		t.Fatalf("bad memory passed: %q", got)
	}
	for _, v := range []string{"none", "3k", "8k", "16k", "24k", "1,2,3,5"} {
		if !ValidMemory(v) {
			t.Errorf("%q refused", v)
		}
	}
	exe := writeFile(t, t.TempDir(), "xvic")
	for _, v := range []string{"all", "32k", "8K", "-8k", "1,2", " none", "8k\n"} {
		if ValidMemory(v) {
			t.Errorf("%q accepted", v)
		}
		if err := (&Config{Exe: exe, Memory: v}).validate(); err == nil {
			t.Errorf("validate accepted %q", v)
		}
	}
	if err := (&Config{Exe: exe, Memory: "1,2,3,5"}).validate(); err != nil {
		t.Error(err)
	}
}
