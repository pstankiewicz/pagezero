package sbasic

import (
	"os/exec"
	"strings"
	"testing"

	"pagezero/internal/c64emu"
	"pagezero/internal/lang/basic"
)

// romRun compiles src, runs it on the built-in emulator with the ROMs of the
// local VICE and returns what the program POKEd into $C000. It skips without
// the ROMs.
func romRun(t *testing.T, src string) byte {
	t.Helper()
	exe, err := exec.LookPath("x64sc")
	if err != nil {
		t.Skip("no VICE installation (x64sc) on the PATH")
	}
	set, err := c64emu.LoadROMs(c64emu.ROMSource{ViceExe: exe})
	if err != nil {
		t.Skip("the ROMs of the VICE installation were not found:", err)
	}
	res, ds := compile(src)
	if HasErrors(ds) {
		t.Fatalf("errors: %v", ds)
	}
	prg, _, _ := basic.Tokenize([]byte(res.Text), basic.Options{})
	m, err := c64emu.New(c64emu.Config{ROMs: set})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Autostart(prg, c64emu.StartRUN, 0); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 600; i++ {
		m.RunFrame()
	}
	return m.Peek(0xC000)
}

func TestConstIfDataAfterThenIsNotSeenByRead(t *testing.T) {
	read := "\nread a\npoke 49152,a\n"
	cases := []struct {
		name, src string
		want      string // fragment that must (or must not, with !) be in the listing
		reads     byte
	}{
		{"false", "const d = 0\nif d then data 7\ndata 3" + read, "", 3},
		{"true", "const d = 1\nif d then data 7\ndata 3" + read, "", 3},
		{"true with more", "const d = 1\nif d then data 7:poke 53280,1\ndata 3" + read, "poke 53280", 3},
		{"false nested one line", "const d = 0\nif d then if x then data 5\ndata 3" + read, "", 3},
		{"false in block", "const d = 0\nif d then\n if x then data 5\nend if\ndata 3" + read, "", 3},
		{"false after colon", "const d = 0\nif d then print: data 7\ndata 3" + read, "data 7", 7},
		{"false block start", "const d = 0\nif d then\n data 7\nend if\ndata 3" + read, "data 7", 7},
	}
	for _, c := range cases {
		got := joined(t, c.src)
		if c.want == "" && strings.Contains(got, "data 7") && c.reads == 3 && !strings.Contains(got, "if") {
			t.Errorf("%s: DATA moved to a statement start: %s", c.name, got)
		}
		if strings.Contains(c.name, "nested") || strings.Contains(c.name, "in block") {
			if strings.Contains(got, "data 5") {
				t.Errorf("%s: DATA after THEN kept: %s", c.name, got)
			}
		}
		if c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s: missing %q: %s", c.name, c.want, got)
		}
		if v := romRun(t, c.src); v != c.reads {
			t.Errorf("%s: READ gave %d, want %d: %s", c.name, v, c.reads, got)
		}
	}
}

func TestConstIfDroppedLineIsStillChecked(t *testing.T) {
	for _, src := range []string{
		"const d = 0\nif d then goto nowhere\n",
		"if \"Ab\" < \"aB\" then print \"r1\" else print \"r0\"\n",
	} {
		_, ds := compile(src)
		if !HasErrors(ds) {
			t.Errorf("no error for %q", src)
		}
	}
	// a valid dropped line still compiles to nothing, and its label stays unused
	src := "const d = 0\nif d then goto there\nprint 1\nthere:\nprint 2\n"
	_, ds := compile(src)
	if HasErrors(ds) {
		t.Errorf("valid dropped line: %v", ds)
	}
	if got := joined(t, src); strings.Contains(got, "goto") {
		t.Errorf("dropped goto emitted: %s", got)
	}
}
