package debuginfo

// The fixtures in testdata/prog8 are hand-written to mimic prog8c's generated
// assembly (the "; source: file:line   text" comments follow
// AsmGen6502Internal.outputSourceLine in Prog8's source); main.lines.lst is the
// real output of 64tass 1.60 for main.asm with --line-numbers. prog8c itself
// was not run to make them.

import (
	"os"
	"strings"
	"testing"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/prog8/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestProg8SourceRef(t *testing.T) {
	cases := []struct {
		in   string
		file string
		line int
		ok   bool
	}{
		{`/proj/src/main.p8:5   	txt.print("hi")`, "/proj/src/main.p8", 5, true},
		{`/proj/main.p8:12`, "/proj/main.p8", 12, true},
		{`C:\proj\main.p8:7   x = 1`, `C:\proj\main.p8`, 7, true},
		{`C:/proj/my dir/main.p8:7   x`, `C:/proj/my dir/main.p8`, 7, true},
		{`/proj/a.p8:3   x = a:1  y`, "/proj/a.p8", 3, true},
		{`/proj/a.p8:0   x`, "", 0, false},
		{`/proj/a.p8:x`, "", 0, false},
		{`/proj/a.p8:12x`, "", 0, false},
		{`/proj/a.p8:99999999999   x`, "", 0, false},
		{``, "", 0, false},
		{`:5`, "", 0, false},
	}
	for _, c := range cases {
		file, line, ok := prog8SourceRef([]byte(c.in))
		if file != c.file || line != c.line || ok != c.ok {
			t.Errorf("%q: got %q %d %v, want %q %d %v", c.in, file, line, ok, c.file, c.line, c.ok)
		}
	}
}

func TestProg8Map(t *testing.T) {
	m := ParseProg8Asm(readFixture(t, "main.asm"))
	if m.Len() != 3 {
		t.Fatalf("%d markers, want 3", m.Len())
	}
	cases := []struct {
		asmLine int
		file    string
		line    int
		ok      bool
	}{
		{1, "", 0, false},
		{14, "", 0, false}, // before the first comment
		{15, "/proj/src/main.p8", 5, true},
		{18, "/proj/src/main.p8", 5, true},
		{19, "/proj/src/main.p8", 6, true},
		{21, "/proj/src/lib.p8", 2, true},
		{9999, "/proj/src/lib.p8", 2, true},
	}
	for _, c := range cases {
		file, line, ok := m.At(c.asmLine)
		if file != c.file || line != c.line || ok != c.ok {
			t.Errorf("asm line %d: got %q %d %v, want %q %d %v", c.asmLine, file, line, ok, c.file, c.line, c.ok)
		}
	}
}

func TestProg8Listing(t *testing.T) {
	b := NewBuilder(Resolver{Root: "/proj"})
	b.ParseProg8(readFixture(t, "main.asm"), readFixture(t, "main.lines.lst"))
	in := b.Info()
	if len(in.Warnings) != 0 {
		t.Fatalf("warnings: %v", in.Warnings)
	}
	want := map[uint16]string{
		0x0817: "-", // entry code before any source comment
		0x081b: "src/main.p8:5",
		0x0821: "src/main.p8:5", // the last byte of the jsr
		0x0822: "src/main.p8:6",
		0x0824: "src/main.p8:6",
		0x0825: "src/lib.p8:2",
		0x0826: "-", // string data is not a source line
		0x0829: "src/lib.p8:2",
	}
	for addr, w := range want {
		if got := loc(t, in, addr); got != w {
			t.Errorf("$%04x: got %s, want %s", addr, got, w)
		}
	}
	// Three instructions of line 5 form one range.
	if r := in.AddrsOf("src/main.p8", 5); len(r) != 1 || r[0] != (Range{0x081b, 0x0822}) {
		t.Errorf("line 5 ranges: %v", r)
	}
	if r := in.AddrsOf("src/lib.p8", 2); len(r) != 2 {
		t.Errorf("lib.p8:2 ranges: %v", r)
	}
	if r := in.AddrsOf("src/main.p8", 99); len(r) != 0 {
		t.Errorf("line 99 ranges: %v", r)
	}
}

func TestProg8CRLFAndWindowsPaths(t *testing.T) {
	asm := strings.ReplaceAll(string(readFixture(t, "main.asm")), "/proj/src/", `C:\proj\src\`)
	asm = strings.ReplaceAll(asm, "\n", "\r\n")
	list := strings.ReplaceAll(string(readFixture(t, "main.lines.lst")), "\n", "\r\n")
	b := NewBuilder(Resolver{Root: `C:\proj`, FoldCase: true})
	b.ParseProg8([]byte(asm), []byte(list))
	in := b.Info()
	if got := loc(t, in, 0x081b); got != "src/main.p8:5" {
		t.Errorf("$081b: %s (warnings %v)", got, in.Warnings)
	}
	if got := loc(t, in, 0x0822); got != "src/main.p8:6" {
		t.Errorf("$0822: %s", got)
	}
}

func TestProg8OutsideProjectAndNoMarkers(t *testing.T) {
	// A library module is outside the project: its code is not mapped.
	asm := "\t; source: library:/prog8lib/c64/textio.p8:3   x\n\tinc $d020\n"
	list := ":1\t;******  Processing input file: m.asm\n\n2\t.0801\tee 20 d0\t\tinc $d020\n"
	b := NewBuilder(Resolver{Root: "/proj", Exists: func(string) bool { return false }})
	b.ParseProg8([]byte(asm), []byte(list))
	if in := b.Info(); in.NumLines() != 0 {
		t.Errorf("library line was mapped: %d", in.NumLines())
	}

	b = NewBuilder(Resolver{Root: "/proj"})
	b.ParseProg8([]byte("\tinc $d020\n"), []byte(list))
	if in := b.Info(); len(in.Warnings) != 1 || in.NumLines() != 0 {
		t.Errorf("no markers: warnings %v lines %d", in.Warnings, in.NumLines())
	}
}

func TestProg8ContinuationLines(t *testing.T) {
	asm := "\t; source: /proj/a.p8:4   x\n\t.byte 1\n\tlda #1\n\tsta $d020\n"
	// Code that wraps onto a continuation line (no line number) extends the
	// range; data continuation lines are dropped with their data line.
	list := ":1\t;******  Processing input file: m.asm\n\n" +
		"3\t.0801\ta9 01\t\tlda #1\n" +
		" \t.0803\t8d 20 d0\n" +
		"2\t>0810\t01\t\t.byte 1\n" +
		" \t>0811\t02\n"
	b := NewBuilder(Resolver{Root: "/proj"})
	b.ParseProg8([]byte(asm), []byte(list))
	in := b.Info()
	if r := in.AddrsOf("a.p8", 4); len(r) != 1 || r[0] != (Range{0x0801, 0x0806}) {
		t.Errorf("ranges: %v", r)
	}
}

func TestProg8HostileInput(t *testing.T) {
	long := strings.Repeat("a", 70<<10)
	asm := "\t; source: " + long + ":1\n\t; source: ::::\n\t; source: /proj/a.p8:1\n"
	b := NewBuilder(Resolver{Root: "/proj"})
	b.ParseProg8([]byte(asm), []byte("garbage\n\x00\xff\n"))
	b.Info()
	// Many colons must stay linear.
	m := ParseProg8Asm([]byte("\t; source: " + strings.Repeat(":1", 30000) + "\n"))
	_ = m
}

func FuzzProg8(f *testing.F) {
	f.Add([]byte("\t; source: /a.p8:1  x\n"), []byte(":1\t;******  Processing input file: m.asm\n1\t.0801\tea\t\tnop\n"))
	f.Fuzz(func(t *testing.T, asm, list []byte) {
		b := NewBuilder(Resolver{Root: "/proj"})
		b.ParseProg8(asm, list)
		b.Info()
	})
}
