package project

import "testing"

func TestReservedNameConsoleAndSuperscripts(t *testing.T) {
	for _, n := range []string{"CONIN$", "conout$", "CONIN$.asm", "COM\u00b9", "com\u00b2.txt", "LPT\u00b3", "lpt\u00b9.s", "COM1", "con"} {
		if !ReservedName(n) {
			t.Errorf("%q should be reserved", n)
		}
		if CheckRelPath("src/"+n) == nil {
			t.Errorf("CheckRelPath accepts src/%s", n)
		}
	}
	for _, n := range []string{"CONIN", "COM", "COM\u2074", "console$", "lpt0"} {
		if ReservedName(n) {
			t.Errorf("%q should not be reserved", n)
		}
	}
}
