package memdoc

import (
	"strings"
	"testing"

	c64io "pagezero/internal/c64/io"
)

// TestAgreesWithRegisterPanel: the names of the registers the debugger's
// register panel shows (package io) are names of the same cells here, and
// the bit fields of the panel lie inside bits that this data documents.
func TestAgreesWithRegisterPanel(t *testing.T) {
	s := c64(t)
	for _, chip := range c64io.Chips() {
		for i := range chip.Regs {
			r := &chip.Regs[i]
			if r.Addr < 2 {
				continue // the processor port is RAM-layer data
			}
			e := s.find(LayerIO, r.Addr)
			if e == nil || e.Lo != r.Addr {
				t.Errorf("%s %s: no register entry at %s", chip.Name, r.Name, hex4(r.Addr))
				continue
			}
			known := false
			for _, n := range append([]string{e.Name}, e.Aliases...) {
				if strings.EqualFold(n, r.Name) {
					known = true
				}
			}
			// The panel gives CIA 2 the names of CIA 1 for the registers the
			// two chips share; the data uses the names of the reference books.
			if !known && chip.Name != "CIA 2" {
				t.Errorf("%s: the register panel calls %s %q, the data %q %v", chip.Name, hex4(r.Addr), r.Name, e.Name, e.Aliases)
			}
			if (r.Access == c64io.WriteOnly) != (e.Access == WriteOnly) || (r.Access == c64io.ReadOnly) != (e.Access == ReadOnly) {
				t.Errorf("%s %s: access differs: panel %s, data %s", chip.Name, r.Name, r.Access, e.Access)
			}
			for _, pf := range r.Fields {
				lo, hi := int(pf.Shift), int(pf.Shift)+int(pf.Width)-1
				covered := false
				for _, f := range e.Fields {
					if int(f.Lo) <= lo && hi <= int(f.Hi) || lo <= int(f.Lo) && int(f.Hi) <= hi {
						covered = true
					}
				}
				if !covered {
					t.Errorf("%s %s: panel field %s (bits %s) has no documented bits", chip.Name, r.Name, pf.Name, pf.Bits())
				}
			}
		}
	}
}

// TestNamesAreUniqueExceptKnown: a name belongs to one cell, except the few
// that the reference books use twice.
func TestNamesAreUniqueExceptKnown(t *testing.T) {
	s := c64(t)
	allowed := map[string]bool{"MEMSIZ": true, "DDRA": true, "DDRB": true, "TALO": true, "TAHI": true, "TBLO": true, "TBHI": true,
		"TOD10": true, "TODHR": true, "SDR": true}
	for name := range s.names {
		hits := s.ByName(name)
		if len(hits) > 1 && !allowed[name] {
			var at []string
			for _, h := range hits {
				at = append(at, hex4(h.Addr()))
			}
			t.Errorf("name %s belongs to several cells: %v", name, at)
		}
	}
}
