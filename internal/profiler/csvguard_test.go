package profiler

import "testing"

// A field a spreadsheet may take for a formula is prefixed, also after a
// leading tab or CR (audit 65B, R65B-R4).
func TestCSVFieldFormulaGuard(t *testing.T) {
	for _, in := range []string{"=cmd", "+1", "-1", "@sum", "\t=cmd", "\r=cmd"} {
		got := csvField(in)
		if got == "" || got[0] != '\'' && got[1] != '\'' {
			t.Errorf("%q not guarded: %q", in, got)
		}
	}
	if got := csvField("main"); got != "main" {
		t.Errorf("plain field changed: %q", got)
	}
}
