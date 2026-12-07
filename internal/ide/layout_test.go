package ide

import (
	"testing"

	"pagezero/internal/debuginfo"
)

func layoutInfo(lines ...debuginfo.Line) *debuginfo.Info {
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/p"})
	for _, l := range lines {
		b.AddLine(l)
	}
	return b.Info()
}

func TestSameLayout(t *testing.T) {
	a := layoutInfo(debuginfo.Line{File: "/p/m.asm", Line: 1, Start: 0x800, End: 0x802}, debuginfo.Line{File: "/p/m.asm", Line: 2, Start: 0x802, End: 0x803})
	same := layoutInfo(debuginfo.Line{File: "/p/m.asm", Line: 1, Start: 0x800, End: 0x802}, debuginfo.Line{File: "/p/m.asm", Line: 2, Start: 0x802, End: 0x803})
	moved := layoutInfo(debuginfo.Line{File: "/p/m.asm", Line: 1, Start: 0x800, End: 0x802}, debuginfo.Line{File: "/p/m.asm", Line: 2, Start: 0x803, End: 0x804})
	shifted := layoutInfo(debuginfo.Line{File: "/p/m.asm", Line: 1, Start: 0x800, End: 0x802}, debuginfo.Line{File: "/p/m.asm", Line: 3, Start: 0x802, End: 0x803})
	fewer := layoutInfo(debuginfo.Line{File: "/p/m.asm", Line: 1, Start: 0x800, End: 0x802})
	if !SameLayout(a, a) || !SameLayout(a, same) || !SameLayout(nil, nil) {
		t.Fatal("equal layouts differ")
	}
	for name, other := range map[string]*debuginfo.Info{"moved": moved, "line numbers": shifted, "fewer": fewer, "nil": nil} {
		if SameLayout(a, other) || SameLayout(other, a) {
			t.Errorf("%s counts as the same", name)
		}
	}
}
