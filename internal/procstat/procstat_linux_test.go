package procstat

import "testing"

func TestParseRollup(t *testing.T) {
	const rollup = `00400000-7ffc54ef7000 ---p 00000000 00:00 0                          [rollup]
Rss:              125184 kB
Pss:               60000 kB
Shared_Clean:      90000 kB
Shared_Dirty:       1000 kB
Private_Clean:      4000 kB
Private_Dirty:     30184 kB
Referenced:       125184 kB
`
	got, err := parseRollup([]byte(rollup))
	if err != nil {
		t.Fatal(err)
	}
	if want := int64(34184 * 1024); got != want {
		t.Errorf("parseRollup = %d, want %d", got, want)
	}
	for _, bad := range []string{"", "Private_Clean: 1 kB\n", "Private_Clean: x kB\nPrivate_Dirty: 1 kB\n"} {
		if _, err := parseRollup([]byte(bad)); err == nil {
			t.Errorf("parseRollup(%q): no error", bad)
		}
	}
}
