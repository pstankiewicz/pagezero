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
