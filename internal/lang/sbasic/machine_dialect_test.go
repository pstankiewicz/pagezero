package sbasic

import "testing"

// Structured BASIC makes BASIC V2 for a C64, so BASIC 3.5 and 7.0 are
// refused with one message and the rest of the source compiles as V2.
func TestMachineDialectRefused(t *testing.T) {
	for _, id := range []string{"basic35", "basic7"} {
		res, diags := Compile([]byte("#dialect "+id+"\nprint \"hi\"\n"), Options{})
		var found bool
		for _, d := range diags {
			if d.Key == "sb_machine_dialect" && d.Severity == Error {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: %v", id, diags)
		}
		if !res.Dialect.IsV2() {
			t.Errorf("%s: result dialect %v", id, res.Dialect.ID)
		}
	}
}
