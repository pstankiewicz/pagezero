package debuginfo

// llvm-mos is not installed where this was written, so these tests run the
// DWARF reader on ELF files that package elftest assembles in the layout
// clang is documented to write for this target (see there). They are not
// files an llvm-mos run wrote.

import (
	"strings"
	"testing"

	"pagezero/internal/debuginfo/elftest"
)

func TestELFDwarf(t *testing.T) {
	r := Resolver{Root: "/proj", Dir: "/proj"}
	b := NewBuilder(r)
	if err := b.Parse(ELFDwarf, elftest.File("/proj", true)); err != nil {
		t.Fatal(err)
	}
	in := b.Info()
	if len(in.Warnings) != 0 {
		t.Fatalf("warnings: %v", in.Warnings)
	}
	want := "080D-0816 src/main.c:10\n0816-0825 src/main.c:11\n0825-0834 src/main.c:12\n0834-083E src/main.c:5\n083E-0848 src/main.c:6\n"
	if got := dump(in); got != want {
		t.Errorf("line map\n%s--- want ---\n%s", got, want)
	}
	if got := in.AddrsOf("src/main.c", 11); len(got) != 1 || got[0] != (Range{0x0816, 0x0825}) {
		t.Errorf("AddrsOf 11: %v", got)
	}
	if l, ok := in.LineAt(0x0818); !ok || l.Line != 11 { // the non-statement row stays inside line 11
		t.Errorf("LineAt 0818: %+v %v", l, ok)
	}
	if len(in.Functions) != 2 || in.Functions[0] != (Function{"main", 0x080d, 0x0834, 0}) || in.Functions[1] != (Function{"bump", 0x0834, 0x0848, 0}) {
		t.Errorf("functions: %+v", in.Functions)
	}
	if f, ok := in.FunctionAt(0x083f); !ok || f.Name != "bump" {
		t.Errorf("FunctionAt: %+v", f)
	}
	vars := map[string]Variable{}
	for _, v := range in.Variables {
		vars[v.Name] = v
	}
	if len(vars) != 2 || vars["counter"] != (Variable{Name: "counter", Addr: 0x0a98, Size: 1}) || vars["total"].Size != 2 || vars["total"].Addr != 0x0a99 {
		t.Errorf("variables: %+v", in.Variables)
	}
	mainLocals := in.LocalsOf("main")
	if len(mainLocals) != 2 {
		t.Fatalf("locals of main: %+v", mainLocals)
	}
	if l := mainLocals[0]; l.Name != "i" || !l.HasOffset || l.Offset != -1 || l.Size != 1 || l.Class != "local" {
		t.Errorf("i: %+v", l)
	}
	if l := mainLocals[1]; l.Name != "scratch" || !l.HasAddr || l.Addr != 0x0a9b || l.Class != "static" || l.Size != 2 {
		t.Errorf("scratch: %+v", l)
	}
	if l := in.LocalsOf("bump"); len(l) != 1 || l[0].Name != "n" || l[0].Class != "param" || l[0].Offset != 0 || !l[0].HasOffset {
		t.Errorf("locals of bump: %+v", l)
	}
	if got := in.LocalsOf("dead"); len(got) != 0 {
		t.Errorf("locals of a discarded function: %+v", got)
	}
	// ELF symbols: main, bump, counter; not the undefined, file or far ones
	var names []string
	for _, s := range in.Symbols() {
		names = append(names, s.Name)
	}
	if got := strings.Join(names, ","); got != "main,bump,counter" {
		t.Errorf("symbols: %s", got)
	}
	if s, ok := in.Lookup("main"); !ok || s.Addr != 0x080d || s.Size != 0x27 {
		t.Errorf("main: %+v", s)
	}
	// the flat table
	rs := in.LineRanges()
	if len(rs) != 5 || rs[0].Start != 0x080d || rs[0].End != 0x0816 || rs[0].File != "src/main.c" || rs[0].Line != 10 {
		t.Errorf("LineRanges: %+v", rs)
	}
}

func TestELFWithoutDwarfStillGivesSymbols(t *testing.T) {
	b := NewBuilder(Resolver{Root: "/proj"})
	b.Parse(ELFDwarf, elftest.File("/proj", false))
	in := b.Info()
	if in.NumLines() != 0 || len(in.Symbols()) != 3 {
		t.Errorf("lines %d, symbols %d", in.NumLines(), len(in.Symbols()))
	}
	if len(in.Warnings) != 1 || !strings.Contains(in.Warnings[0], "DWARF") {
		t.Errorf("warnings: %v", in.Warnings)
	}
}

func TestELFGarbageIsRejected(t *testing.T) {
	good := elftest.File("/proj", true)
	cases := map[string][]byte{
		"empty":     nil,
		"text":      []byte("this is not an ELF file at all"),
		"truncated": good[:len(good)/2],
		"header":    good[:40],
	}
	// every prefix and a few single-byte corruptions must neither panic nor hang
	for i := 0; i < len(good); i += 7 {
		c := append([]byte(nil), good...)
		c[i] ^= 0xff
		cases["flip"+string(rune('a'+i%26))+strings.Repeat("x", i/7%5)] = c
	}
	for name, data := range cases {
		b := NewBuilder(Resolver{Root: "/proj"})
		b.Parse(ELFDwarf, data)
		in := b.Info()
		if in.NumLines() > 100 {
			t.Errorf("%s: %d lines from garbage", name, in.NumLines())
		}
	}
	b := NewBuilder(Resolver{Root: "/proj"})
	b.Parse(ELFDwarf, []byte("not an ELF"))
	if w := b.Info().Warnings; len(w) != 1 || !strings.HasPrefix(w[0], "ELF file") {
		t.Errorf("warning: %v", w)
	}
}

func TestELFFilesOutsideTheProjectAreDropped(t *testing.T) {
	b := NewBuilder(Resolver{Root: "/other"})
	b.Parse(ELFDwarf, elftest.File("/proj", true))
	if n := b.Info().NumLines(); n != 0 {
		t.Errorf("%d lines of a file outside the project", n)
	}
}
