package emu

import (
	"context"
	"testing"
	"time"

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
	t.Logf("%v", names)
	if names["PTRGET"] == 0 || names["CHRGET"] == 0 {
		t.Errorf("no PTRGET or CHRGET in %v", names)
	}
	if sum == 0 || sum > res.Routines.Total {
		t.Errorf("routines %d of %d", sum, res.Routines.Total)
	}
}
