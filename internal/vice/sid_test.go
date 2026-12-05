package vice

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestValidSIDAddress(t *testing.T) {
	for _, a := range []uint16{0xD420, 0xD440, 0xD7E0, 0xDE00, 0xDE20, 0xDFE0} {
		if !ValidSIDAddress(a) {
			t.Errorf("$%04X should be valid", a)
		}
	}
	for _, a := range []uint16{0, 0xD400, 0xD410, 0xD430, 0xD421, 0xD800, 0xD7F0, 0xDA00, 0xDDE0, 0xDFF0, 0xE000, 0xFFE0} {
		if ValidSIDAddress(a) {
			t.Errorf("$%04X should not be valid", a)
		}
	}
}

// The addresses are the ones the real x64sc names in its -help output
// (opt-in: PAGEZERO_VICE_TESTS=1 and x64sc on PATH).
func TestValidSIDAddressMatchesVICEHelp(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to compare with the real x64sc")
	}
	exe, err := exec.LookPath(DefaultExeName())
	if err != nil {
		t.Skip("no x64sc")
	}
	out, _ := exec.Command(exe, "-help").CombinedOutput()
	var listed []uint16
	for _, l := range strings.Split(string(out), "\n") {
		if !strings.HasPrefix(l, "\tSpecify base address for 2nd SID.") {
			continue
		}
		l = l[strings.IndexByte(l, '(')+1:]
		for _, f := range strings.Split(strings.TrimSuffix(strings.TrimSpace(l), ")"), "/") {
			var v uint16
			for _, c := range strings.TrimPrefix(f, "0x") {
				v = v<<4 | uint16(strings.IndexRune("0123456789ABCDEF", c))
			}
			listed = append(listed, v)
		}
	}
	if len(listed) < 40 {
		t.Fatalf("could not read the address list from -help (%d)", len(listed))
	}
	var ours []uint16
	for a := 0; a <= 0xFFFF; a += 0x20 {
		if ValidSIDAddress(uint16(a)) {
			ours = append(ours, uint16(a))
		}
	}
	if !slices.Equal(ours, listed) {
		t.Errorf("our addresses differ from VICE's:\n%x\n%x", ours, listed)
	}
	if !strings.Contains(string(out), "-sidextra <amount>\n\tamount of extra SID chips. (0..3)") {
		t.Error("the limit of -sidextra is not 0..3 any more")
	}
}

func TestSIDArgs(t *testing.T) {
	if a, err := SIDArgs(nil); err != nil || a != nil {
		t.Errorf("%v %v", a, err)
	}
	got, err := SIDArgs([]uint16{0xD420, 0xDE00, 0xD7E0})
	want := []string{"-sidextra", "3", "-sid2address", "0xd420", "-sid3address", "0xde00", "-sid4address", "0xd7e0"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("%v %v", got, err)
	}
	for _, bad := range [][]uint16{
		{0xD400}, {0xD430}, {0xD420, 0xD420}, {0xD420, 0xD440, 0xD460, 0xD480},
	} {
		if _, err := SIDArgs(bad); err == nil {
			t.Errorf("%x accepted", bad)
		}
	}
}

func TestConfigArgsHaveTheSIDChips(t *testing.T) {
	c := Config{SIDChips: []uint16{0xD420}, ExtraArgs: []string{"-sidextra", "1"}}
	got := c.args(4711, 0, Program{})
	i := slices.Index(got, "-sid2address")
	if i < 2 || got[i-2] != "-sidextra" || got[i-1] != "1" || got[i+1] != "0xd420" {
		t.Errorf("%v", got)
	}
	// The user's own options stay after ours.
	if slices.Index(got[i:], "-sidextra") < 0 {
		t.Errorf("%v", got)
	}
	c.SIDChips = []uint16{0xD430}
	exe, _ := os.Executable()
	c.Exe = exe
	if err := c.validate(); err == nil {
		t.Error("a bad SID address passed validate")
	}
}
