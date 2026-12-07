package ui

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/gpu/headless"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/ide/idetest"
	"pagezero/internal/machine"
	"pagezero/internal/profiler"
)

// shotSource gives synthetic routines to the timeline of the screenshots.
type shotSource struct{}

func (shotSource) LineAt(uint16) (string, int, bool) { return "", 0, false }

func (shotSource) RoutineAt(pc uint16) (profiler.Routine, bool) {
	switch {
	case pc >= 0xC000 && pc < 0xC100:
		return profiler.Routine{Name: "music_play", Addr: 0xC000, File: "music.asm", Line: 12, HasLine: true, Project: true, Player: true}, true
	case pc >= 0x0900 && pc < 0x0980:
		return profiler.Routine{Name: "irq_top", Addr: 0x0900, File: "main.asm", Line: 40, HasLine: true, Project: true}, true
	case pc >= 0x0980 && pc < 0x0A00:
		return profiler.Routine{Name: "scroller", Addr: 0x0980, File: "main.asm", Line: 71, HasLine: true, Project: true}, true
	case pc >= 0x0810 && pc < 0x0900:
		return profiler.Routine{Name: "main_loop", Addr: 0x0810, File: "main.asm", Line: 12, HasLine: true, Project: true}, true
	}
	return profiler.Routine{}, false
}

// shotFrames builds frames of one machine: the main loop all the time, the
// interrupt at the top (lines 0 to 3), the music player at line 20 (about
// two lines), the scroller at line 120 (about 12 lines).
func shotEntries(tm machine.Timing, frames int) []profiler.Entry {
	cpl := uint64(tm.CyclesPerLine)
	f := cpl * uint64(tm.Lines)
	var out []profiler.Entry
	add := func(from, to uint64, pc uint16) {
		for c := from; c < to; c += 3 {
			out = append(out, profiler.Entry{PC: pc + uint16(c%7), Clock: c, Opcode: 0xD0})
		}
	}
	base := f * 10
	for k := 0; k < frames; k++ {
		o := base + uint64(k)*f
		add(o, o+3*cpl, 0x0900)
		add(o+3*cpl, o+20*cpl, 0x0810)
		add(o+20*cpl, o+22*cpl+30, 0xC000)
		add(o+22*cpl+30, o+120*cpl, 0x0810)
		add(o+120*cpl, o+132*cpl, 0x0980)
		add(o+132*cpl, o+f, 0x0810)
	}
	return out
}

const shotBasic = `10 rem main loop of the demo
20 poke 53280,0 : poke 53281,0
30 for i=0 to 255
40 poke 1024+i,i and 63
50 next i
60 gosub 200
70 gosub 300
80 gosub 400
90 goto 60
200 rem scroll the colour ram
210 for i=0 to 39
220 poke 55296+i,peek(55297+i)
230 next i
240 return
300 rem move the sprites
310 for s=0 to 7
320 poke 53248+s*2,peek(53248+s*2)+1
330 next s
340 return
400 rem play the music
410 sys 49152
420 return
`

// TestProfilerScreenshots renders the two profiler tabs and the heat map with
// synthetic data. It runs only with PZ_SHOTS=<dir>, because it needs a GPU
// context.
func TestProfilerScreenshots(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.bas\"]\n",
		"a.bas":         shotBasic,
	})
	deps, _ := fakeDeps(t, true)
	fake := idetest.New()
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return fake, nil }
	h := newHarness(t, filepath.Join(root, "a.bas"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.size = image.Pt(1280, 800)
	r := &debugRig{harness: h, fake: fake}
	r.startDebugging()
	r.fake.StopAt(0xA7D8, debugger.ReasonBreakpoint, "a.bas", 6)
	r.waitFor("stop", func() bool { return r.s.dbgStatus.Stopped() })
	r.frame()

	// The profile: lines of a.bas with cycles, and routines.
	a := &profiler.Analysis{Total: 3_940_000, Heat: map[string]map[int]uint64{"a.bas": {}}}
	lineCycles := map[int]uint64{
		2: 12_000, 3: 4_000, 4: 1_900_000, 5: 300_000, 6: 40_000, 7: 30_000, 8: 22_000, 9: 6_000,
		11: 200_000, 12: 90_000, 13: 800_000, 14: 120_000, 16: 15_000, 17: 15_000, 18: 9_000,
		19: 380_000, 20: 6_000, 21: 24_000, 22: 18_000,
	}
	for l, c := range lineCycles {
		a.Heat["a.bas"][l] = c
		if c > a.MaxLine {
			a.MaxLine = c
		}
	}
	for _, h := range []profiler.Hot{
		{Routine: profiler.Routine{Name: "main_loop", Addr: 0x0810, File: "main.asm", Line: 12, HasLine: true, Project: true}, Cycles: 2_130_000, Calls: 1},
		{Routine: profiler.Routine{Name: "scroller", Addr: 0x0980, File: "main.asm", Line: 71, HasLine: true, Project: true}, Cycles: 940_000, Calls: 51},
		{Routine: profiler.Routine{Name: "music_play", Addr: 0xC000, File: "music.asm", Line: 12, HasLine: true, Project: true, Player: true}, Cycles: 410_000, Calls: 197},
		{Routine: profiler.Routine{Name: "irq_top", Addr: 0x0900, File: "main.asm", Line: 40, HasLine: true, Project: true}, Cycles: 380_000, Calls: 197},
		{Routine: profiler.Routine{Name: "$FF48", Addr: 0xFF48}, Cycles: 62_000, Calls: 197},
		{Routine: profiler.Routine{Name: "clear_screen", Addr: 0x0850, File: "main.asm", Line: 30, HasLine: true, Project: true}, Cycles: 18_000, Calls: 3},
	} {
		h.Percent = 100 * float64(h.Cycles) / float64(a.Total)
		a.Hot = append(a.Hot, h)
	}

	tl := profiler.NewTimeline(machine.C64.PAL)
	if _, err := tl.Add(shotEntries(machine.C64.PAL, 3), profiler.Stop{Line: 0, Cycle: 1, HasRaster: true}, shotSource{}); err != nil {
		t.Fatal(err)
	}
	s := r.s
	k := &s.keep
	info := s.ctl.Debug().Info()
	k.a, k.aSess, k.aInfo = a, s.sessionN, info
	k.tl, k.tlSess, k.tlInfo = tl, s.sessionN, info
	k.resSeen = s.ctl.Status().Result
	h.frame()

	w, err := headless.NewWindow(h.size.X, h.size.Y)
	if err != nil {
		t.Skipf("no headless GPU context: %v", err)
	}
	defer w.Release()
	shot := func(name string) {
		h.frame()
		h.frame()
		if err := w.Frame(&h.ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: w.Size()})
		if err := w.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
	s.dbg.tab = tabProfile
	shot("profiler-tab.png")

	s.dbg.tab = tabTimeline
	shot("timeline-tab.png")
	// The pointer over the music player's lines.
	var chart image.Rectangle
	for _, z := range s.dbg.zones {
		if z.r.Dy() > s.dbg.rowH && z.r.Dx() > 300 {
			chart = z.r
		}
	}
	if !chart.Empty() {
		s.dbg.mouse = image.Pt(chart.Min.X+chart.Dx()*21/312, chart.Min.Y+4)
	}
	shot("timeline-hover.png")

	// After the session: the dock keeps the two tabs.
	s.dbg.mouse = image.Pt(-1, -1)
	endSession(t, r)
	s.dbg.tab = tabProfile
	shot("profiler-after-session.png")
	if s.keep.a == nil {
		t.Fatal("the result was lost")
	}
}
