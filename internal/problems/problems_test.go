package problems

import (
	"testing"

	"pagezero/internal/toolchain"
)

func sample() []Problem {
	return []Problem{
		{File: "b.bas", Line: 2, Severity: toolchain.Warning, Message: "w2"},
		{File: "b.bas", Line: 9, Severity: toolchain.Error, Message: "e-b9"},
		{File: "a.bas", Line: 5, Col: 3, Severity: toolchain.Error, Message: "e-a5c3"},
		{File: "a.bas", Line: 5, Col: 1, Severity: toolchain.Error, Message: "e-a5c1"},
		{Severity: toolchain.Info, Message: "i"},
	}
}

func TestSetSortsAndCounts(t *testing.T) {
	l := New()
	l.Set(sample())
	var got []string
	for i := range l.Len() {
		got = append(got, l.At(i).Message)
	}
	want := []string{"e-a5c1", "e-a5c3", "e-b9", "w2", "i"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order %v, want %v", got, want)
		}
	}
	if l.Errors != 3 || l.Warnings != 1 || l.Infos != 1 || l.Selected() != -1 {
		t.Fatalf("counts %d/%d/%d sel %d", l.Errors, l.Warnings, l.Infos, l.Selected())
	}
}

func TestNextPrevWrap(t *testing.T) {
	l := New()
	if _, ok := l.Next(); ok {
		t.Fatal("Next on an empty list")
	}
	if _, ok := l.Prev(); ok {
		t.Fatal("Prev on an empty list")
	}
	l.Set(sample())
	p, _ := l.Next()
	if p.Message != "e-a5c1" {
		t.Fatalf("first Next = %q", p.Message)
	}
	for range 4 {
		l.Next()
	}
	if p, _ := l.Next(); p.Message != "e-a5c1" {
		t.Fatalf("Next did not wrap: %q", p.Message)
	}
	if p, _ := l.Prev(); p.Message != "i" {
		t.Fatalf("Prev did not wrap: %q", p.Message)
	}
	l.Set(sample())
	if p, _ := l.Prev(); p.Message != "i" {
		t.Fatalf("Prev with no selection = %q", p.Message)
	}
}

func TestMoveClamps(t *testing.T) {
	l := New()
	l.Move(1) // empty: no panic
	l.Set(sample())
	l.Move(1)
	if l.Selected() != 0 {
		t.Fatalf("selected %d", l.Selected())
	}
	l.Move(100)
	if l.Selected() != 4 {
		t.Fatalf("selected %d", l.Selected())
	}
	l.Move(-100)
	if l.Selected() != 0 {
		t.Fatalf("selected %d", l.Selected())
	}
	l.Select(99)
	if _, ok := l.Current(); ok {
		t.Fatal("Current after an out-of-range Select")
	}
}

func TestExtraLayerSurvivesSet(t *testing.T) {
	l := New()
	ed := []Problem{
		{File: "m.c", Line: 3, Col: 1, Severity: toolchain.Error, Message: "x", Tool: "clangd"},
		{File: "m.c", Line: 9, Col: 2, Severity: toolchain.Warning, Message: "y", Tool: "clangd"},
	}
	l.SetExtra(ed)
	l.Set([]Problem{{File: "a.c", Line: 1, Severity: toolchain.Error, Message: "build"}})
	if l.Len() != 3 || l.Errors != 2 || l.Warnings != 1 {
		t.Fatalf("len %d errors %d warnings %d", l.Len(), l.Errors, l.Warnings)
	}
	// A build with no problems leaves the editor's ones.
	l.Set(nil)
	if l.Len() != 2 {
		t.Fatalf("len %d", l.Len())
	}
	// The selection follows its problem when the editor's set changes.
	l.Select(1)
	want := l.At(1)
	l.SetExtra(append([]Problem{{File: "m.c", Line: 1, Severity: toolchain.Error, Message: "new"}}, ed...))
	if got, ok := l.Current(); !ok || got != want {
		t.Fatalf("selection %v %v, want %v", got, ok, want)
	}
	l.SetExtra(nil)
	if l.Len() != 0 || l.Selected() != -1 {
		t.Fatalf("len %d sel %d", l.Len(), l.Selected())
	}
}

func TestLimit(t *testing.T) {
	var ps []Problem
	for i := range MaxProblems + 50 {
		ps = append(ps, Problem{Line: i + 1, Severity: toolchain.Error})
	}
	l := New()
	l.Set(ps)
	if l.Len() != MaxProblems || l.Dropped != 50 || l.Errors != MaxProblems+50 {
		t.Fatalf("len %d dropped %d errors %d", l.Len(), l.Dropped, l.Errors)
	}
}

func TestBuildAndEditorDuplicatesListedOnce(t *testing.T) {
	l := New()
	l.Set([]Problem{
		{File: "a.bas", Line: 2, Col: 4, Severity: toolchain.Warning, Message: "build", Key: "bas_byte", Arg: "POKE\x1f300", Tool: "basic"},
		{File: "a.bas", Line: 3, Col: 1, Severity: toolchain.Warning, Message: "only build", Key: "bas_byte", Arg: "POKE\x1f300"},
		{File: "a.bas", Line: 2, Col: 4, Severity: toolchain.Warning, Message: "keyless"},
	})
	l.SetExtra([]Problem{{File: "a.bas", Line: 2, Col: 4, Severity: toolchain.Error, Message: "live", Key: "bas_byte", Arg: "POKE\x1f300", Tool: "assist"}})
	if l.Len() != 3 || l.Errors != 1 || l.Warnings != 2 {
		t.Fatalf("len %d errors %d warnings %d", l.Len(), l.Errors, l.Warnings)
	}
	for i := range l.Len() {
		if l.At(i).Message == "build" {
			t.Fatal("the build's copy is still listed")
		}
	}
}

func TestFilterListsOnlyWhatItAcceptsAndKeepsCounts(t *testing.T) {
	l := New()
	l.Set([]Problem{
		{File: "a.asm", Line: 1, Severity: toolchain.Error, Tool: "acme"},
		{File: "a.asm", Line: 2, Severity: toolchain.Error, Tool: "6502 test"},
		{File: "b.asm", Line: 3, Severity: toolchain.Info, Tool: "6502 test"},
	})
	l.SetFilter(func(p Problem) bool { return p.Tool == "6502 test" })
	if !l.Filtered() || l.Len() != 2 || l.Errors != 2 || l.Infos != 1 {
		t.Fatalf("len %d errors %d infos %d", l.Len(), l.Errors, l.Infos)
	}
	l.Set([]Problem{{Tool: "acme", Severity: toolchain.Error}})
	if l.Len() != 0 {
		t.Fatal("the filter was lost by Set")
	}
	l.SetFilter(nil)
	if l.Filtered() || l.Len() != 1 {
		t.Fatalf("len %d after clearing", l.Len())
	}
}

// The assembler's missing start address error and the assistant's entry of
// the same fault are one entry: the assistant's (it is localised and has the
// quick fix), with the severity of the error.
func TestNoStartAddressListedOnce(t *testing.T) {
	var l List
	asm := Problem{File: "a.asm", Line: 1, Col: 9, Severity: toolchain.Error, Tool: "zpasm", Message: "No start address: add `*= $c000` (or another address) before the first instruction"}
	as := Problem{File: "a.asm", Line: 1, Col: 9, Severity: toolchain.Warning, Tool: "assist", Key: "mc_no_origin", Message: "no start address"}
	l.Set([]Problem{asm, as})
	l.SetExtra([]Problem{as})
	if l.Len() != 1 || l.Errors != 1 || l.Warnings != 0 {
		t.Fatalf("%d problems, %d errors, %d warnings", l.Len(), l.Errors, l.Warnings)
	}
	if p := l.At(0); p.Key != "mc_no_origin" || p.Severity != toolchain.Error {
		t.Errorf("entry %+v", p)
	}
	// no assistant entry yet: the assembler's error is listed
	l.SetExtra(nil)
	l.Set([]Problem{asm})
	if p := l.At(0); l.Len() != 1 || p.Tool != "zpasm" || p.Key != "mc_no_origin" {
		t.Errorf("%d problems, first %+v", l.Len(), p)
	}
	// no assembler error (not built yet): the assistant's warning is listed
	l.Set(nil)
	l.SetExtra([]Problem{as})
	if l.Len() != 1 || l.Warnings != 1 {
		t.Errorf("%d problems", l.Len())
	}
}

// C47-R2: the selection follows a problem the language server moved.
func TestSetExtraKeepsSelectionOfMovedProblem(t *testing.T) {
	l := New()
	a := Problem{File: "a.c", Line: 5, Message: "x", Tool: "clangd", Severity: toolchain.Error}
	b := Problem{File: "a.c", Line: 9, Message: "y", Tool: "clangd", Severity: toolchain.Error}
	l.SetExtra([]Problem{a, b})
	l.Select(1)
	b.Line = 12
	l.SetExtra([]Problem{a, b})
	if i := l.Selected(); i != 1 {
		t.Fatalf("selected %d, want 1", i)
	}
	l.SetExtra([]Problem{a})
	if l.Selected() != -1 {
		t.Fatalf("selection kept for a problem that is gone")
	}
}
