package templates_test

import (
	"bytes"
	"os"
	"testing"

	"pagezero/internal/lang/basic"
	"pagezero/internal/templates"
)

// The X16 templates build for the X16 with the built-in tools: X16 BASIC
// with its $CE words, and 65C02 machine code behind a SYS 2061 stub.
func TestX16TemplatesBuild(t *testing.T) {
	for _, c := range []struct{ id, dialect string }{{"x16-basic", "x16"}, {"x16-asm", ""}} {
		tpl, ok := templates.Get(c.id)
		if !ok || tpl.Machine != "x16" || tpl.Expansions() != nil {
			t.Fatalf("%s: %+v", c.id, tpl)
		}
		res, p := buildTemplate(t, c.id)
		if p.Machine != "x16" || res.LoadAddress != 0x0801 || res.Dialect != c.dialect {
			t.Errorf("%s: machine %s load $%04X dialect %q", c.id, p.Machine, res.LoadAddress, res.Dialect)
		}
		prg, err := os.ReadFile(res.Output)
		if err != nil {
			t.Fatal(err)
		}
		if c.dialect != "" {
			// SCREEN, COLOR, CLS: $CE $86, $CE $8D, $CE $90.
			for _, w := range [][]byte{{0xCE, 0x86}, {0xCE, 0x8D}, {0xCE, 0x90}} {
				if !bytes.Contains(prg, w) {
					t.Errorf("%s: no % X in % X", c.id, w, prg)
				}
			}
			continue
		}
		start, ok := res.Debug.Lookup("start")
		sys, ok2 := basic.SysAddressAt(prg, 0x0801)
		if !ok || !ok2 || sys != uint16(start.Addr) || sys != 0x080D {
			t.Errorf("%s: SYS %d %v, start %+v", c.id, sys, ok2, start)
		}
		// STZ abs ($9C) and BRA ($80) are 65C02 opcodes.
		if off := 2 + 0x080D - 0x0801; prg[off] != 0x9C || !bytes.Contains(prg, []byte{0x80}) {
			t.Errorf("%s: code % X", c.id, prg[off:])
		}
	}
}
