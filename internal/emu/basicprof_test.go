package emu

import (
	"context"
	"testing"
	"time"

	"pagezero/internal/c64emu"
	"pagezero/internal/lang/basic"
	"pagezero/internal/profiler"
)

// The BASIC line profile on the real ROMs: every cycle is in a line or in
// direct mode, the starts are counted at NEWSTT (a FOR loop on one line is
// one start, a GOSUB target starts every time), and the run ends at READY.
func TestRealBasicProfileAttribution(t *testing.T) {
	roms := realROMs(t)
	src := "10 fori=1to50:a=a+1:next\n20 forj=1to10:gosub100:next\n30 end\n100 b=b+1:return\n"
	prg, _, diags := basic.Tokenize([]byte(src), basic.Options{})
	if prg == nil {
		t.Fatal(diags)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	res, err := RunProfile(ctx, ProfileRun{ROMs: roms, PRG: prg, Frames: 3000, UntilReady: true})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Started || !res.Ended || !res.CountsStarts || res.Frames >= 3000 {
		t.Fatalf("started %v ended %v counts %v after %d frames: %+v", res.Started, res.Ended, res.CountsStarts, res.Frames, res.Profile)
	}
	p := res.Profile
	var sum uint64
	for _, s := range p.Stats {
		sum += s.Cycles
	}
	if sum != p.Total || p.Total+p.Direct != p.Elapsed {
		t.Errorf("cycles: lines %d, total %d, direct %d, elapsed %d", sum, p.Total, p.Direct, p.Elapsed)
	}
	starts := map[int]uint64{10: 1, 20: 1, 30: 1, 100: 10}
	for line, want := range starts {
		s, ok := p.Stat(line)
		if !ok || s.Count != want || s.Cycles == 0 {
			t.Errorf("line %d: %+v, want %d starts", line, s, want)
		}
	}
	if len(p.Stats) != 4 {
		t.Errorf("lines %+v", p.Stats)
	}
	// 50 loop passes cost more than one END.
	l10, _ := p.Stat(10)
	l30, _ := p.Stat(30)
	if l10.Cycles <= 10*l30.Cycles {
		t.Errorf("line 10 %d cycles, line 30 %d", l10.Cycles, l30.Cycles)
	}
}

// A run that is cancelled ends at once with the profile so far.
func TestRealBasicProfileCancel(t *testing.T) {
	roms := realROMs(t)
	prg, _, _ := basic.Tokenize([]byte("10 goto 10\n"), basic.Options{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := RunProfile(ctx, ProfileRun{ROMs: roms, PRG: prg, Frames: 100000})
	if err == nil || res.Frames > 25 || res.Profile == nil {
		t.Errorf("err %v after %d frames", err, res.Frames)
	}
}

// Without the program reaching an end, the run takes its frames; the only
// line is hot and is started once per pass.
func TestRealBasicProfileFrames(t *testing.T) {
	roms := realROMs(t)
	prg, _, _ := basic.Tokenize([]byte("10 goto 10\n"), basic.Options{})
	res, err := RunProfile(context.Background(), ProfileRun{ROMs: roms, PRG: prg, Frames: 300, UntilReady: true})
	if err != nil || res.Ended || res.Frames != 300 {
		t.Fatalf("err %v ended %v frames %d", err, res.Ended, res.Frames)
	}
	s, ok := res.Profile.Stat(10)
	if !ok || s.Percent != 100 || s.Count < 1000 {
		t.Errorf("%+v", s)
	}
}

// The session's profile is started and read between frames.
func TestSessionBasicProfileOff(t *testing.T) {
	if ProfileOf(nil) != nil {
		t.Error("no profile gives nil")
	}
}

// The same run gives the routine profile: BASIC's own routines by name, and
// every counted cycle in some routine.
func TestRealRoutineProfile(t *testing.T) {
	roms := realROMs(t)
	src := "10 fori=1to300:ab=ab+cd:next\n"
	prg, _, _ := basic.Tokenize([]byte(src), basic.Options{})
	res, err := RunProfile(context.Background(), ProfileRun{ROMs: roms, PRG: prg, Frames: 3000, UntilReady: true})
	if err != nil || !res.Ended || res.Routines == nil {
		t.Fatalf("err %v ended %v", err, res.Ended)
	}
	a := profiler.Analyze(res.Routines, profiler.NewInfoSource(nil, nil).WithROM(profiler.C64ROMNames()))
	names := map[string]float64{}
	var sum uint64
	for _, h := range a.Hot {
		names[h.Name] = h.Percent
		sum += h.Cycles
	}
	if names["PTRGET"] == 0 || names["CHRGET"] == 0 {
		t.Errorf("no PTRGET or CHRGET in %v", names)
	}
	if sum == 0 || sum > res.Routines.Total {
		t.Errorf("routines %d of %d", sum, res.Routines.Total)
	}
}

func TestRealBasicProfileSpan(t *testing.T) {
	roms := realROMs(t)
	src := "10 fork=1to5\n20 fori=1to200:next\n30 next\n40 end\n"
	prg, _, diags := basic.Tokenize([]byte(src), basic.Options{})
	if prg == nil {
		t.Fatal(diags)
	}
	for _, c := range []struct {
		from, to int
		count    uint64
	}{{20, 30, 5}, {20, 20, 4}, {30, 20, 4}, {40, 20, 0}} {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		res, err := RunProfile(ctx, ProfileRun{ROMs: roms, PRG: prg, Frames: 3000, UntilReady: true, Spans: true, SpanFrom: c.from, SpanTo: c.to})
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		sp := res.Span
		if sp == nil || sp.Count != c.count || sp.From != c.from || sp.To != c.to {
			t.Fatalf("%d-%d: span %+v, want %d", c.from, c.to, sp, c.count)
		}
		if c.count == 0 {
			if !sp.Open || sp.MinCycles != 0 {
				t.Errorf("%d-%d: %+v", c.from, c.to, sp)
			}
			continue
		}
		if sp.MinCycles == 0 || sp.MinCycles > sp.AvgCycles || sp.AvgCycles > sp.MaxCycles {
			t.Errorf("%d-%d cycles: %+v", c.from, c.to, sp)
		}
		if sp.AvgCycles < 100000 {
			// NEXT to the next line: under a jiffy, and the last pass of 30
			// is left open.
			if !sp.Open || sp.MaxJiffies > 1 {
				t.Errorf("%d-%d short span: %+v", c.from, c.to, sp)
			}
			continue
		}
		// TI counts 60 jiffies a second, about 16400 cycles each on PAL.
		perJiffy := float64(sp.AvgCycles) / sp.AvgJiffies
		if sp.MaxJiffies == 0 || perJiffy < 12000 || perJiffy > 22000 {
			t.Errorf("%d-%d jiffies: %+v (%.0f cycles a jiffy)", c.from, c.to, sp, perJiffy)
		}
	}
	// Without Spans there is no span.
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if res, err := RunProfile(ctx, ProfileRun{ROMs: roms, PRG: prg, Frames: 3000, UntilReady: true}); err != nil || res.Span != nil {
		t.Fatalf("span %+v, %v", res.Span, err)
	}
}

// R70-P2: a span from the entry of a SUB starts at the GOSUB that calls its
// first line, not at the turns of a loop that begins there.
func TestRealBasicProfileSpanSubEntry(t *testing.T) {
	roms := realROMs(t)
	src := "10 fori=1to3:k=0:gosub100:next\n20 end\n100 k=k+1:ifk<8then100\n110 return\n"
	prg, _, diags := basic.Tokenize([]byte(src), basic.Options{})
	if prg == nil {
		t.Fatal(diags)
	}
	var per, entry *struct{ MinCycles, MaxCycles uint64 }
	for _, fromEntry := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		res, err := RunProfile(ctx, ProfileRun{ROMs: roms, PRG: prg, Frames: 3000, UntilReady: true, Spans: true, SpanFrom: 100, SpanTo: 110, SpanFromEntry: fromEntry})
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		if res.Span == nil || res.Span.Count != 3 || res.SpanEntryKnown != fromEntry {
			t.Fatalf("entry %v: span %+v known %v", fromEntry, res.Span, res.SpanEntryKnown)
		}
		got := &struct{ MinCycles, MaxCycles uint64 }{res.Span.MinCycles, res.Span.MaxCycles}
		if fromEntry {
			entry = got
		} else {
			per = got
		}
	}
	if entry.MinCycles < 6*per.MaxCycles {
		t.Errorf("entry span %d cycles, per-turn span %d: the loop is not inside the call", entry.MinCycles, per.MaxCycles)
	}
}

// The variable lookups on the real ROMs: A, B, C and I are made once in the
// order of their first use, C is read ten more times and X is made and set ten
// times. A lookup's cost grows with its place in the table.
func TestRealBasicProfileVariables(t *testing.T) {
	roms := realROMs(t)
	src := "10 a=1:b=2:c=3:fori=1to10:x=c:next:end\n"
	prg, _, diags := basic.Tokenize([]byte(src), basic.Options{})
	if prg == nil {
		t.Fatal(diags)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	res, err := RunProfile(ctx, ProfileRun{ROMs: roms, PRG: prg, Frames: 3000, UntilReady: true})
	if err != nil || !res.Ended {
		t.Fatalf("err %v ended %v", err, res.Ended)
	}
	type want struct {
		lookups uint64
		pos     int
	}
	exp := map[string]want{"A": {1, 0}, "B": {1, 1}, "C": {11, 2}, "I": {1, 3}, "X": {10, 4}}
	if len(res.Vars) != len(exp) {
		t.Fatalf("vars %+v", res.Vars)
	}
	byName := map[string]c64emu.VarStat{}
	for i, v := range res.Vars {
		if v.Pos != i {
			t.Errorf("not in table order: %+v", res.Vars)
		}
		byName[string(rune(v.Name0&0x7F))] = v
	}
	for n, w := range exp {
		v := byName[n]
		if v.Lookups != w.lookups || v.Pos != w.pos || v.Cycles == 0 || !v.Created {
			t.Errorf("%s: %+v, want %+v", n, v, w)
		}
	}
	// X: made after A, B, C, I (4 entries looked at), then 9 times found at place 4
	if x := byName["X"]; x.Scanned != 4+9*5 {
		t.Errorf("X scanned %d, want %d", x.Scanned, 4+9*5)
	}
	// the later in the table, the dearer a lookup
	if byName["C"].Cycles/byName["C"].Lookups >= byName["X"].Cycles/byName["X"].Lookups {
		t.Errorf("C %+v is not cheaper per lookup than X %+v", byName["C"], byName["X"])
	}
	var sum uint64
	for _, v := range res.Vars {
		sum += v.Cycles
	}
	if sum == 0 || sum >= res.Profile.Total {
		t.Errorf("search cycles %d of %d", sum, res.Profile.Total)
	}
}

// TI, ST and TI$ are read through ISVAR: the search finds nothing and BASIC
// makes no entry, so they are not counted as created (and Q, never assigned,
// is no table place either).
func TestRealBasicProfileReadOnlyNames(t *testing.T) {
	roms := realROMs(t)
	src := "10 a=1:t=ti:s=st:b$=ti$:print q:end\n"
	prg, _, diags := basic.Tokenize([]byte(src), basic.Options{})
	if prg == nil {
		t.Fatal(diags)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	res, err := RunProfile(ctx, ProfileRun{ROMs: roms, PRG: prg, Frames: 3000, UntilReady: true})
	if err != nil || !res.Ended {
		t.Fatalf("err %v ended %v", err, res.Ended)
	}
	created := map[string]int{}
	read := map[string]bool{}
	for _, v := range res.Vars {
		n := string(rune(v.Name0&0x7F)) + string(rune(v.Name1&0x7F))
		if v.Name1&0x80 != 0 {
			n += "$"
		}
		if v.Created {
			created[n] = v.Pos
		} else {
			read[n] = true
		}
	}
	// A, T, S, B$ are made in this order; TI, ST, TI$ and Q are only read
	if len(created) != 4 || created["A\x00"] != 0 || created["T\x00"] != 1 || created["S\x00"] != 2 || created["B\x00$"] != 3 {
		t.Errorf("created %v", created)
	}
	if len(read) != 4 || !read["TI"] || !read["TI$"] || !read["ST"] || !read["Q\x00"] {
		t.Errorf("read only %v", read)
	}
}
