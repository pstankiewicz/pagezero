package pascal

import (
	"strings"
	"testing"
	"time"
)

// Unclosed headers must not make Definitions quadratic (audit 53, A53-P1).
func TestDefinitionsLinear(t *testing.T) {
	for _, unit := range []string{"procedure p(\n", "function f(a:integer\n", "procedure p\n"} {
		src := []byte(strings.Repeat(unit, 500000/len(unit)))
		start := time.Now()
		defs := Definitions(src)
		if d := time.Since(start); d > speedFactor*2*time.Second {
			t.Errorf("%q: Definitions took %v", unit, d)
		}
		if len(defs) == 0 {
			t.Errorf("%q: no definitions", unit)
		}
	}
}

func TestDefinitionsHeaderStopsAtNextProcedure(t *testing.T) {
	defs := Definitions([]byte("procedure a(x: integer\nprocedure b(y: integer);\nbegin end;\n"))
	if len(defs) != 2 || defs[0].Name != "a" || defs[1].Name != "b" || defs[1].Detail == "" {
		t.Fatalf("got %+v", defs)
	}
}
