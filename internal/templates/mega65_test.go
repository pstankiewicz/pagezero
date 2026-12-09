package templates_test

import (
	"bytes"
	"os"
	"testing"

	"pagezero/internal/lang/basic"
	"pagezero/internal/templates"
)

// The MEGA65 templates build with the built-in tools: BASIC 65 with its $FE
// words, and 45GS02 machine code behind a BANK 0:SYS 8209 line at $2001.
func TestMEGA65TemplatesBuild(t *testing.T) {
	for _, c := range []struct{ id, dialect string }{{"mega65-basic", "basic65"}, {"mega65-asm", ""}} {
		tpl, ok := templates.Get(c.id)
		if !ok || tpl.Machine != "mega65" || tpl.Expansions() != nil {
			t.Fatalf("%s: %+v", c.id, tpl)
		}
		res, p := buildTemplate(t, c.id)
		if p.Machine != "mega65" || res.LoadAddress != 0x2001 || res.Dialect != c.dialect {
			t.Errorf("%s: machine %s load $%04X dialect %q", c.id, p.Machine, res.LoadAddress, res.Dialect)
		}
		prg, err := os.ReadFile(res.Output)
		if err != nil {
			t.Fatal(err)
		}
		if c.dialect != "" {
			// BORDER, BACKGROUND, FOREGROUND, SLEEP: $FE $3C, $FE $3B, $FE $39, $FE $0B.
			for _, w := range [][]byte{{0xFE, 0x3C}, {0xFE, 0x3B}, {0xFE, 0x39}, {0xFE, 0x0B}} {
				if !bytes.Contains(prg, w) {
					t.Errorf("%s: no % X in % X", c.id, w, prg)
				}
			}
			continue
		}
		start, ok := res.Debug.Lookup("start")
		sys, ok2 := basic.SysAddressAt(prg, 0x2001)
		if !ok || !ok2 || sys != uint16(start.Addr) || sys != 8209 {
			t.Errorf("%s: SYS %d %v, start %+v", c.id, sys, ok2, start)
		}
		// LDQ abs ($42 $42 $AD) and STA [zp],Z ($EA $92) are 45GS02 code.
		if off := 2 + 8209 - 0x2001; !bytes.HasPrefix(prg[off:], []byte{0x42, 0x42, 0xAD}) || !bytes.Contains(prg, []byte{0xEA, 0x92, 0xFB}) {
			t.Errorf("%s: code % X", c.id, prg[off:])
		}
	}
}
