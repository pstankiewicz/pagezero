package ide

import (
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/ide/idetest"
)

// R65D-R4: the symbol PC is in is marked also when PC is exactly on it.
func TestSymbolsAroundPCMarkTheCurrentOne(t *testing.T) {
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj"})
	for i, n := range []string{"a", "b", "c"} {
		b.AddSymbol(debuginfo.Symbol{Name: n, Addr: uint16(0x900 + 0x10*i)})
	}
	d := newDebug(idetest.New(), &Breakpoints{}, b.Info(), false, nil)
	defer d.Close()
	for _, c := range []struct {
		pc  uint16
		cur string
		off int
	}{{0x910, "b", 0}, {0x915, "b", 5}} {
		snap := Snapshot{Regs: debugger.Registers{PC: c.pc}}
		d.fetchSymbols(&snap)
		n := 0
		for _, s := range snap.Syms {
			if s.Current {
				n++
				if s.Name != c.cur || s.Offset != c.off {
					t.Errorf("pc %#x: current %+v", c.pc, s)
				}
			}
		}
		if n != 1 {
			t.Errorf("pc %#x: %d current symbols in %+v", c.pc, n, snap.Syms)
		}
	}
}
