package profiler

import (
	"testing"

	"pagezero/internal/machine"
)

func TestTuneRoutineAt(t *testing.T) {
	tune := Tune{Name: "Song", Start: 0x0845, End: 0x0852, Init: 0x0845, Play: 0x084C}

	// A tune the build does not hold gets its own routine.
	src := NewInfoSource(nil, nil).WithTunes([]Tune{tune})
	r, ok := src.RoutineAt(0x0848)
	if !ok || r.Name != "Song" || r.Tune != "Song" || !r.Player || r.Project || r.Addr != 0x084C {
		t.Fatalf("%+v %v", r, ok)
	}
	if _, ok := src.RoutineAt(0x0852); ok {
		t.Fatal("End is exclusive")
	}
	if _, ok := src.RoutineAt(0x0844); ok {
		t.Fatal("below the tune")
	}

	// Without play the entry is init, without both the first byte.
	if e := (Tune{Start: 0x1000, Init: 0x1003}).entry(); e != 0x1003 {
		t.Fatalf("%x", e)
	}
	if e := (Tune{Start: 0x1000}).entry(); e != 0x1000 {
		t.Fatalf("%x", e)
	}

	// Where the build has code, the routine keeps its name and is marked.
	src = NewInfoSource(testInfo(t), nil).WithTunes([]Tune{tune})
	r, ok = src.RoutineAt(0x084D)
	if !ok || r.Name != "irq" || r.Tune != "Song" || !r.Player || !r.Project {
		t.Fatalf("%+v %v", r, ok)
	}
	if r, _ := src.RoutineAt(0x0839); r.Tune != "" || r.Player {
		t.Fatalf("main is in no tune: %+v", r)
	}

	var nilSrc *InfoSource
	if _, ok := nilSrc.RoutineAt(0x0848); ok {
		t.Fatal("nil source")
	}
}

func TestTuneInTimelineAndProfile(t *testing.T) {
	tm := machine.C64.PAL
	f := uint64(tm.CyclesPerLine * tm.Lines)
	from := 7 * f
	entries := synth(tm, from, from+f*2, 100, 630)
	// The build knows nothing: the handler at $0845.. is only a tune.
	src := NewInfoSource(nil, nil).WithTunes([]Tune{{Name: "Song", Start: 0x0845, End: 0x0852, Play: 0x0845}})
	tl := NewTimeline(tm)
	if _, err := tl.Add(entries, Stop{}, src); err != nil {
		t.Fatal(err)
	}
	if _, lines, ok := tl.PlayerTime(Merged); !ok || lines < 9 || lines > 11 {
		t.Fatalf("player time %v lines %v", ok, lines)
	}
	found := false
	for _, r := range tl.Routines {
		if r.Name == "Song" && r.Tune == "Song" && r.Player {
			found = true
		}
	}
	if !found {
		t.Fatalf("%+v", tl.Routines)
	}

	p := &Profile{Total: 1000, Instrs: []InstrStat{
		{Addr: 0x0845, Cycles: 300, Count: 10, Func: 0x0845},
		{Addr: 0x084D, Cycles: 200, Count: 10, Func: 0x0845},
		{Addr: 0x0841, Cycles: 500, Count: 100, Func: 0x0841},
	}}
	a := Analyze(p, src)
	var song *Hot
	for i := range a.Hot {
		if a.Hot[i].Name == "Song" {
			song = &a.Hot[i]
		}
	}
	if song == nil || song.Cycles != 500 || song.Calls != 10 || !song.Player || song.Tune != "Song" {
		t.Fatalf("%+v", a.Hot)
	}
	// The tune is attributed, not "outside"; the unknown rest is.
	if a.Outside != 500 {
		t.Fatalf("outside %d", a.Outside)
	}
}
