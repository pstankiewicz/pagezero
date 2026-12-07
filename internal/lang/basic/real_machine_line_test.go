package basic_test

import (
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
)

// TestRealVICEMachineScreenLine checks Machine.ScreenLineChars: the screen
// editor takes a line of exactly that many characters (as LIST shows it) and
// refuses one more.
func TestRealVICEMachineScreenLine(t *testing.T) {
	for _, mc := range []struct {
		m viceMachine
		d *basic.Dialect
	}{{machinePlus4, basic.BASIC35}, {machineC128, basic.BASIC7}} {
		t.Run(mc.m.model, func(t *testing.T) {
			v := startVICE(t, mc.m)
			stored := func(chars int) bool {
				v.typeKeys([]byte("NEW\r"))
				// "10 REM " is 7 characters as LIST shows them.
				v.typeKeys([]byte("10 REM " + strings.Repeat("X", chars-7) + "\r"))
				return len(v.program()) > 2+4+1+2
			}
			if n := mc.d.ScreenLine(); !stored(n) || stored(n+1) {
				t.Errorf("the editor does not stop at %d characters", n)
			}
		})
	}
}
