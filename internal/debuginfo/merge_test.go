package debuginfo

import "testing"

func partInfo(t *testing.T, file string, start, end uint32, label string) *Info {
	t.Helper()
	b := NewBuilder(proj())
	if !b.AddLine(Line{File: "/proj/" + file, Line: 3, Start: start, End: end}) {
		t.Fatal("line dropped")
	}
	b.AddSymbol(Symbol{Name: label, Addr: uint16(start)})
	return b.Info()
}

func TestMergeCartridgeParts(t *testing.T) {
	a := partInfo(t, "boot.asm", 0x8000, 0x8010, "boot")
	c := partInfo(t, "lvl.asm", 0x8000, 0x8004, "level") // bank 1, same address, smaller range
	d := partInfo(t, "hi.asm", 0xA000, 0xA010, "hi")
	m := Merge([]Part{{Info: c, Bank: 1}, {Info: a, Bank: 0}, {Info: d, Bank: 0, Shift: 0x100}, {Info: nil}})
	if m == nil {
		t.Fatal("nil")
	}
	// The lower bank wins an address both cover, although the other range is smaller.
	if l, ok := m.LineAt(0x8002); !ok || l.File != "boot.asm" || l.Line != 3 {
		t.Fatalf("LineAt($8002) = %+v %v", l, ok)
	}
	// Every program's lines can still be found by file and line.
	if rs := m.AddrsOf("lvl.asm", 3); len(rs) != 1 || rs[0].Start != 0x8000 || rs[0].End != 0x8004 {
		t.Fatalf("AddrsOf(lvl.asm) = %+v", rs)
	}
	// A shifted program is where it was placed.
	if rs := m.AddrsOf("hi.asm", 3); len(rs) != 1 || rs[0].Start != 0xA100 {
		t.Fatalf("AddrsOf(hi.asm) = %+v", rs)
	}
	if l, ok := m.LineAt(0xA100); !ok || l.File != "hi.asm" {
		t.Fatalf("LineAt($A100) = %+v %v", l, ok)
	}
	if _, ok := m.LineAt(0xA000); ok {
		t.Fatal("the unshifted address still has a line")
	}
	for _, n := range []string{"boot", "level", "hi"} {
		if _, ok := m.Lookup(n); !ok {
			t.Errorf("symbol %s is missing", n)
		}
	}
	if s, _ := m.Lookup("hi"); s.Addr != 0xA100 {
		t.Errorf("hi at $%04X", s.Addr)
	}
	if Merge(nil) != nil || Merge([]Part{{}}) != nil {
		t.Fatal("empty merge")
	}
	// A shift that pushes a program past $FFFF drops it.
	if x := Merge([]Part{{Info: a, Shift: 0x8000}}); x == nil {
		t.Fatal("nil")
	} else if _, ok := x.LineAt(0x10000 - 1); ok {
		t.Fatal("line past the end")
	}
}
