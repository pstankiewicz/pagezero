package coverage

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debuginfo"
)

func testInfo() *debuginfo.Info {
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj"})
	b.AddLine(debuginfo.Line{File: "main.asm", Line: 3, Start: 0x800, End: 0x802})
	b.AddLine(debuginfo.Line{File: "main.asm", Line: 4, Start: 0x802, End: 0x804})
	b.AddLine(debuginfo.Line{File: "main.asm", Line: 5, Start: 0x804, End: 0x806}) // never ran
	b.AddLine(debuginfo.Line{File: "main.asm", Line: 6, Start: 0x806, End: 0x809})
	b.AddLine(debuginfo.Line{File: "main.asm", Line: 6, Start: 0x900, End: 0x902}) // second piece of line 6
	b.AddLine(debuginfo.Line{File: "main.asm", Line: 8, Start: 0x810, End: 0x814, Data: true})
	b.AddLine(debuginfo.Line{File: "main.asm", Line: 9, Start: 0x814, End: 0x818}) // !byte, by its text
	b.AddLine(debuginfo.Line{File: "lib/x.c", Line: 1, Start: 0xA00, End: 0xA03})
	b.AddLine(debuginfo.Line{File: "prog.bas", Line: 10, Start: 0x801, End: 0x810, Basic: 10})
	return b.Info()
}

func ran() []Ran {
	return []Ran{
		{Addr: 0x800, Count: 1}, {Addr: 0x802, Count: 5}, {Addr: 0x808, Count: 2},
		{Addr: 0x900, Count: 7}, {Addr: 0xA00, Count: 1},
		{Addr: 0xFFF0, Count: 3}, // no source: ignored
	}
}

func src(file string) []string {
	if file != "main.asm" {
		return nil
	}
	return strings.Split("\n\n        lda #0\n        sta $d020\n        inc $d021\n        rts\n\n!byte 1\n        !byte 1,2,3", "\n")
}

func TestComputeMapsAddressesToLines(t *testing.T) {
	r := Compute(testInfo(), ran(), Options{Source: src})
	if len(r.Files) != 2 || r.Files[0].Path != "lib/x.c" || r.Files[1].Path != "main.asm" {
		t.Fatalf("files = %+v", r.Files)
	}
	want := map[int]State{3: Executed, 4: Executed, 5: Missed, 6: Executed, 7: NoCode, 8: NoCode, 9: NoCode, 99: NoCode}
	for line, st := range want {
		if got := r.StateOf("main.asm", line); got != st {
			t.Errorf("main.asm:%d = %d, want %d", line, got, st)
		}
	}
	if r.StateOf("lib/x.c", 1) != Executed || r.StateOf("nope.c", 1) != NoCode || r.StateOf(`lib\x.c`, 1) != Executed {
		t.Error("lib/x.c state")
	}
	// The count of a line is the highest of its instructions: line 6 has 2 and 7.
	for _, l := range r.Files[1].Lines {
		if l.Line == 6 && l.Hits != 7 {
			t.Errorf("line 6 hits = %d", l.Hits)
		}
		if l.Line == 4 && l.Hits != 5 {
			t.Errorf("line 4 hits = %d", l.Hits)
		}
	}
}

func TestBasicLinesAreNotCode(t *testing.T) {
	r := Compute(testInfo(), ran(), Options{})
	for _, f := range r.Files {
		if f.Path == "prog.bas" {
			t.Error("BASIC line counted as code")
		}
	}
}

func TestPercent(t *testing.T) {
	r := Compute(testInfo(), ran(), Options{Source: src})
	// main.asm: lines 3 4 5 6 (9 is data by text); 3 of 4 ran. x.c: 1 of 1.
	f := r.Files[1]
	if len(f.Lines) != 4 || f.Executed != 3 || f.Percent() != 75 {
		t.Errorf("main.asm: %d lines, %d ran, %.1f%%", len(f.Lines), f.Executed, f.Percent())
	}
	c, e := r.Total()
	if c != 5 || e != 4 || r.Percent() != 80 {
		t.Errorf("total %d/%d = %.1f", e, c, r.Percent())
	}
	// Without the source the !byte line is code that never ran.
	r = Compute(testInfo(), ran(), Options{})
	if c, e := r.Total(); c != 6 || e != 4 {
		t.Errorf("without source: %d/%d", e, c)
	}
	if p := (&Report{}).Percent(); p != 100 {
		t.Errorf("empty = %v", p)
	}
	if r := Compute(nil, ran(), Options{}); len(r.Files) != 0 {
		t.Error("nil info")
	}
}

func TestLCOV(t *testing.T) {
	r := Compute(testInfo(), ran(), Options{Source: src})
	var b bytes.Buffer
	if err := r.WriteLCOV(&b); err != nil {
		t.Fatal(err)
	}
	want := "TN:pagezero\n" +
		"SF:lib/x.c\nDA:1,1\nLF:1\nLH:1\nend_of_record\n" +
		"SF:main.asm\nDA:3,1\nDA:4,5\nDA:5,0\nDA:6,7\nLF:4\nLH:3\nend_of_record\n"
	if b.String() != want {
		t.Errorf("lcov:\n%s\nwant:\n%s", b.String(), want)
	}
	b.Reset()
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "main.asm") || !strings.Contains(b.String(), " 75.0%  3/4 lines") || !strings.Contains(b.String(), "Total") || !strings.Contains(b.String(), " 80.0%  4/5 lines") {
		t.Errorf("text:\n%s", b.String())
	}
}

func TestIsDataDirective(t *testing.T) {
	yes := []string{"!byte 1,2", "  .byte $01 ; x", "tab .word start", "tab: .text \"hi\"", "msg  dc.b 1", "        !fill 8", "  HEX 00 01"}
	no := []string{"", "  lda #1", "loop inx", "loop: dex ; .byte", "  jsr byte", "  ; !byte", "x = 5"}
	for _, s := range yes {
		if !IsDataDirective(s) {
			t.Errorf("%q should be data", s)
		}
	}
	for _, s := range no {
		if IsDataDirective(s) {
			t.Errorf("%q should be code", s)
		}
	}
}

func TestLinearOnBigInput(t *testing.T) {
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj"})
	for i := 0; i < 20000; i++ {
		b.AddLine(debuginfo.Line{File: "big.asm", Line: i + 1, Start: uint32(i * 3), End: uint32(i*3 + 3)})
	}
	var ex []Ran
	for i := 0; i < 20000; i += 2 {
		ex = append(ex, Ran{Addr: uint16(i * 3), Count: 1})
	}
	r := Compute(b.Info(), ex, Options{})
	if c, e := r.Total(); c != 20000 || e != 10000 {
		t.Errorf("%d/%d", e, c)
	}
}

func TestRangeMaxMatchesBruteForce(t *testing.T) {
	counts := make([]uint64, 1<<16)
	for i := 0; i < 3000; i++ {
		counts[(i*7919)%65536] = uint64(i%97 + 1)
	}
	m := newRangeMax(counts)
	for i := 0; i < 5000; i++ {
		s := (i * 104729) % 65536
		e := s + (i*31)%9000
		if e > 65536 {
			e = 65536
		}
		var want uint64
		for a := s; a < e; a++ {
			want = max(want, counts[a])
		}
		if got := m.max(s, e); got != want {
			t.Fatalf("max(%d,%d) = %d, want %d", s, e, got, want)
		}
	}
	if newRangeMax(make([]uint64, 1<<16)).max(0, 65536) != 0 {
		t.Fatal("an empty table gave a count")
	}
}

// Many ranges that each cover the whole address space must not cost ranges
// times span.
func TestComputeManyLargeRanges(t *testing.T) {
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj"})
	const n = 50000
	for i := 0; i < n; i++ {
		b.AddLine(debuginfo.Line{File: "big.asm", Line: i + 1, Start: 0, End: 1 << 16})
	}
	ex := []Ran{{Addr: 0x1000, Count: 3}, {Addr: 0xF000, Count: 9}}
	start := time.Now()
	r := Compute(b.Info(), ex, Options{})
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("Compute took %v", d)
	}
	if r == nil {
		t.Fatal("no report")
	}
}

func BenchmarkComputeLargeRanges(b *testing.B) {
	bd := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj"})
	for i := 0; i < 20000; i++ {
		bd.AddLine(debuginfo.Line{File: "big.asm", Line: i + 1, Start: 0, End: 1 << 16})
	}
	info := bd.Info()
	ex := []Ran{{Addr: 0x1000, Count: 3}}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Compute(info, ex, Options{})
	}
}

func TestLCOVPathWithLineBreak(t *testing.T) {
	r := &Report{Files: []File{{Path: "a.asm\nSF:/etc/passwd\r", Lines: []Line{{Line: 1, Hits: 1}}, Executed: 1}}}
	var b bytes.Buffer
	if err := r.WriteLCOV(&b); err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(b.String(), "\n") {
		if strings.HasPrefix(l, "SF:") && l != "SF:a.asm?SF:/etc/passwd?" {
			t.Errorf("unexpected SF line %q", l)
		}
	}
	if strings.Count(b.String(), "end_of_record") != 1 || strings.Contains(b.String(), "\r") {
		t.Errorf("forged record: %q", b.String())
	}
}
