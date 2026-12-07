package ide

import (
	"strings"
	"testing"
)

func TestSessionBreakpointsAreCleaned(t *testing.T) {
	long := strings.Repeat("x", maxBreakText+1)
	in := []BreakpointState{
		{File: "a.asm", Line: 1},
		{File: `src\b.asm`, Line: 2, Ignore: -5},
		{File: "/etc/passwd", Line: 1},
		{File: "../out.asm", Line: 1},
		{File: "a/../../b.asm", Line: 1},
		{File: `C:\x.asm`, Line: 1},
		{File: "c.asm", Line: 0},
		{File: "d.asm", Line: 1, Condition: long},
	}
	got := cleanBreakpoints(in)
	if len(got) != 2 || got[1].File != "src/b.asm" || got[1].Ignore != 0 {
		t.Fatalf("%+v", got)
	}
	many := make([]BreakpointState, maxSessionBreaks+50)
	for i := range many {
		many[i] = BreakpointState{File: "a.asm", Line: i + 1}
	}
	if n := len(cleanBreakpoints(many)); n != maxSessionBreaks {
		t.Fatalf("kept %d", n)
	}
}

func TestBreakpointsRestoreReplaces(t *testing.T) {
	var b Breakpoints
	b.Toggle("old.asm", 1)
	b.Restore([]BreakpointState{{File: "n.asm", Line: 4, Log: "hi"}, {File: "n.asm", Line: 4}})
	l := b.List()
	if len(l) != 1 || l[0].File != "n.asm" || l[0].Log != "hi" {
		t.Fatalf("%+v", l)
	}
	b.Restore(nil)
	if b.Len() != 0 {
		t.Fatal("not cleared")
	}
}
