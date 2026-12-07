package debuginfo

// Several tests here are ported from tests/c64_asm/test_debug_parts.py and
// tests/c64_asm/test_dbgfile.py of the C64 Studio plugin for Untitled 3000
// (MIT License, Copyright (c) 2026 Marcin Staniszczak and contributors); see
// THIRD_PARTY_NOTICES.md for the license text.

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// proj is a fake project folder: the Resolver is lexical, so no file needs to
// exist.
func proj() Resolver { return Resolver{Root: "/proj"} }

func loc(t *testing.T, in *Info, addr uint16) string {
	t.Helper()
	l, ok := in.LineAt(addr)
	if !ok {
		return "-"
	}
	s := fmt.Sprintf("%s:%d", l.File, l.Line)
	if l.Col != 0 {
		s += fmt.Sprintf(":%d", l.Col)
	}
	return s
}

func TestOverlapPicksTheMostSpecificRange(t *testing.T) {
	b := NewBuilder(proj())
	b.AddLine(Line{File: "a.c", Line: 1, Start: 0x800, End: 0x820, Prio: 1}) // asm, big
	b.AddLine(Line{File: "a.c", Line: 2, Start: 0x808, End: 0x80C, Prio: 1}) // asm, small
	b.AddLine(Line{File: "a.c", Line: 3, Start: 0x80A, End: 0x818, Prio: 2}) // C: wins over both
	b.AddLine(Line{File: "a.c", Line: 4, Start: 0x80A, End: 0x818, Prio: 2}) // same range: first wins
	b.AddLine(Line{File: "a.c", Line: 5, Start: 0xFFFE, End: 0x10000})       // up to the top
	b.AddLine(Line{File: "../x.c", Line: 1, Start: 0x900, End: 0x910})       // outside the project
	b.AddLine(Line{File: "a.c", Line: 0, Start: 0x900, End: 0x910})          // bad line
	b.AddLine(Line{File: "a.c", Line: 9, Start: 0x910, End: 0x910})          // empty
	b.AddLine(Line{File: "a.c", Line: 9, Start: 0x20000, End: 0x20010})      // out of the address space
	in := b.Info()
	want := map[uint16]string{
		0x7FF: "-", 0x800: "a.c:1", 0x807: "a.c:1", 0x808: "a.c:2", 0x809: "a.c:2", 0x80A: "a.c:3",
		0x817: "a.c:3", 0x818: "a.c:1", 0x81F: "a.c:1", 0x820: "-", 0x900: "-", 0xFFFD: "-", 0xFFFE: "a.c:5", 0xFFFF: "a.c:5",
	}
	for a, w := range want {
		if got := loc(t, in, a); got != w {
			t.Errorf("LineAt(%04X) = %s, want %s", a, got, w)
		}
	}
	if got := in.AddrsOf("a.c", 3); !reflect.DeepEqual(got, []Range{{0x80A, 0x818}}) {
		t.Errorf("AddrsOf 3 = %v", got)
	}
	if got := in.AddrsOf("a.c", 4); !reflect.DeepEqual(got, []Range{{0x80A, 0x818}}) {
		t.Errorf("AddrsOf 4 = %v (a shadowed line still has its addresses)", got)
	}
	if in.AddrsOf("a.c", 6) != nil || in.AddrsOf("nope.c", 1) != nil || in.AddrsOf("a.c", -1) != nil {
		t.Error("AddrsOf for a line without code")
	}
	if got := in.AddrsOf("a.c", 5); !reflect.DeepEqual(got, []Range{{0xFFFE, 0x10000}}) {
		t.Errorf("AddrsOf 5 = %v", got)
	}
	if !reflect.DeepEqual(in.Files(), []string{"a.c"}) {
		t.Errorf("files %v", in.Files())
	}
}

func TestSymbols(t *testing.T) {
	b := NewBuilder(proj())
	for _, s := range []Symbol{
		{Name: "loop", Addr: 0x810}, {Name: "start", Addr: 0x80D}, {Name: "also", Addr: 0x810},
		{Name: "_main", Addr: 0x900, Size: 20, Scope: "", Segment: "CODE"}, {Name: "local", Addr: 0x80D, Scope: "start"},
	} {
		if !b.AddSymbol(s) {
			t.Fatalf("symbol %v refused", s)
		}
	}
	for _, bad := range []Symbol{{Name: ""}, {Name: strings.Repeat("x", 300)}, {Name: "n", Size: -1}} {
		if b.AddSymbol(bad) {
			t.Errorf("symbol %.20q accepted", bad.Name)
		}
	}
	in := b.Info()
	s, off, ok := in.Symbol(0x815)
	if !ok || s.Name != "loop" || off != 5 {
		t.Errorf("Symbol(815) = %v %d %v", s, off, ok)
	}
	if s, off, _ := in.Symbol(0x80D); s.Name != "start" || off != 0 { // first added of two at 80D
		t.Errorf("Symbol(80D) = %v %d", s, off)
	}
	if _, _, ok := in.Symbol(0x80C); ok {
		t.Error("a symbol before the first one")
	}
	if s, off, _ := in.Symbol(0xFFFF); s.Name != "_main" || off != 0xFFFF-0x900 {
		t.Errorf("Symbol(FFFF) = %v %d", s, off)
	}
	if got := in.SymbolsAt(0x810); len(got) != 2 || got[0].Name != "loop" || got[1].Name != "also" {
		t.Errorf("SymbolsAt = %v", got)
	}
	if n, ok := in.LabelAt(0x80D); !ok || n != "start" {
		t.Errorf("LabelAt = %q %v", n, ok)
	}
	if _, ok := in.LabelAt(0x80E); ok {
		t.Error("LabelAt between labels")
	}
	if s, ok := in.Lookup("main"); !ok || s.Addr != 0x900 || s.Size != 20 { // C name finds _main
		t.Errorf("Lookup(main) = %v %v", s, ok)
	}
	if s, ok := in.Lookup("loop"); !ok || s.Addr != 0x810 {
		t.Errorf("Lookup(loop) = %v", s)
	}
	if _, ok := in.Lookup("nothing"); ok {
		t.Error("Lookup of a missing name")
	}
	if _, ok := in.Lookup(""); ok {
		t.Error("Lookup of the empty name")
	}
}

func TestSegmentsAndFunctions(t *testing.T) {
	b := NewBuilder(proj())
	b.AddSegment(Segment{Name: "DATA", Start: 0x900, Size: 3})
	b.AddSegment(Segment{Name: "CODE", Start: 0x810, Size: 0x20})
	b.AddSegment(Segment{Name: "TOP", Start: 0xFFF0, Size: 0x100}) // clipped to the address space
	b.funcs = append(b.funcs, Function{Name: "main", Start: 0x819, End: 0x82C}, Function{Name: "f", Start: 0x810, End: 0x819})
	in := b.Info()
	if s, ok := in.SegmentAt(0x82F); !ok || s.Name != "CODE" {
		t.Errorf("SegmentAt(82F) = %v %v", s, ok)
	}
	if _, ok := in.SegmentAt(0x830); ok {
		t.Error("SegmentAt past the end")
	}
	if s, ok := in.SegmentAt(0xFFFF); !ok || s.Name != "TOP" || s.Size != 0x10 {
		t.Errorf("SegmentAt(FFFF) = %v", s)
	}
	if f, ok := in.FunctionAt(0x819); !ok || f.Name != "main" {
		t.Errorf("FunctionAt = %v", f)
	}
	if f, ok := in.FunctionAt(0x818); !ok || f.Name != "f" {
		t.Errorf("FunctionAt = %v", f)
	}
	if _, ok := in.FunctionAt(0x82C); ok {
		t.Error("FunctionAt past the end")
	}
	if in.Functions[0].Name != "f" {
		t.Error("functions sorted by address")
	}
}

func TestFoldCaseFiles(t *testing.T) {
	b := NewBuilder(Resolver{Root: "C:/Proj", FoldCase: true})
	b.AddLine(Line{File: `c:\proj\SRC\Main.asm`, Line: 4, Start: 0x800, End: 0x802})
	b.AddLine(Line{File: `src/main.asm`, Line: 5, Start: 0x802, End: 0x803}) // relative: Dir is Root
	in := b.Info()
	if !reflect.DeepEqual(in.Files(), []string{"SRC/Main.asm"}) { // one file, in the first spelling
		t.Errorf("files %v", in.Files())
	}
	if got := in.AddrsOf("src/MAIN.ASM", 4); len(got) != 1 {
		t.Errorf("AddrsOf with another case: %v", got)
	}
	if got := in.AddrsOf(`src\main.asm`, 5); len(got) != 1 {
		t.Errorf("AddrsOf with backslashes: %v", got)
	}
}

func TestLimitsAreWarnings(t *testing.T) {
	b := NewBuilder(proj())
	for i := 0; i < 5; i++ {
		b.Warn("w")
	}
	for i := 0; i < 100; i++ {
		b.Warn("x")
	}
	in := b.Info()
	if len(in.Warnings) != maxWarnings {
		t.Errorf("%d warnings", len(in.Warnings))
	}
	if in.NumLines() != 0 {
		t.Error("lines")
	}
	// queries on an empty Info do not fail
	if _, ok := in.LineAt(0); ok {
		t.Error("LineAt on empty")
	}
	if _, _, ok := in.Symbol(0); ok {
		t.Error("Symbol on empty")
	}
}
