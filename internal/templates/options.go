package templates

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"pagezero/internal/machine"
)

// Options are the choices a template takes besides the name.
type Options struct {
	// Expansion is the RAM expansion of a template for a machine that has
	// them ("none", "3k", "8k", ...); "" is the machine's first ("none").
	Expansion string
}

// ErrOption is returned for an option the template does not take.
var ErrOption = errors.New("the template does not take this option")

// Expansions lists the RAM expansions the template can be made with, or
// nil when it has no such choice.
func (t Template) Expansions() []string { return machine.Expansions(t.Machine) }

// optionVars returns the placeholders the options fill in. For a VIC-20
// template: @EXPANSION@ (the project key), @LOAD@ (the BASIC start, as
// $XXXX), @SYS@ (the address after the 12-byte BASIC stub, in decimal),
// @SYSBYTES@ (its digits as bytes of the stub), @SCREEN@ and @COLOR@.
func (t Template) optionVars(o Options) (map[string]string, error) {
	if t.Expansions() == nil {
		if o.Expansion != "" {
			return nil, fmt.Errorf("%w: expansion %q", ErrOption, o.Expansion)
		}
		return nil, nil
	}
	m, ok := machine.TargetFor(t.Machine, o.Expansion)
	if !ok {
		return nil, fmt.Errorf("%w: expansion %q", ErrOption, o.Expansion)
	}
	// 10 SYS nnnn: link (2), line number (2), SYS token (1), four digits,
	// the end of the line (1) and the end of the program (2).
	sys := int(m.BasicStart) + 12
	digits := strconv.Itoa(sys)
	if len(digits) != 4 {
		return nil, fmt.Errorf("templates: SYS %d does not fit the stub", sys)
	}
	var b strings.Builder
	for i := 0; i < len(digits); i++ {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("$3")
		b.WriteByte(digits[i])
	}
	return map[string]string{
		"@EXPANSION@": m.Expansion,
		"@LOAD@":      hex4(int(m.BasicStart)),
		"@NEXT@":      hex4(int(m.BasicStart) + 10),
		"@SYS@":       digits,
		"@SYSBYTES@":  b.String(),
		"@SCREEN@":    hex4(int(m.Memory.ScreenDefault)),
		"@COLOR@":     hex4(colorOf(m)),
	}, nil
}

// colorOf is the colour RAM of a VIC-20 profile: $9600 with the screen at
// $1E00, else $9400.
func colorOf(m machine.Profile) int {
	if m.Memory.ScreenDefault == 0x1E00 {
		return 0x9600
	}
	return 0x9400
}

func hex4(v int) string {
	const digits = "0123456789abcdef"
	return string([]byte{'$', digits[v>>12&15], digits[v>>8&15], digits[v>>4&15], digits[v&15]})
}
