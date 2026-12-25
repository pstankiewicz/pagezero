package profiler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"pagezero/internal/debuginfo"
)

// fakeRunner answers "prof" commands from canned text, like the text monitor.
type fakeRunner struct {
	answers map[string]string
	cmds    []string
}

func (f *fakeRunner) Run(_ context.Context, cmd string) ([]byte, error) {
	f.cmds = append(f.cmds, cmd)
	if a, ok := f.answers[cmd]; ok {
		return []byte(a), nil
	}
	return []byte("(C:$0842) "), nil // a non-function: no answer but the prompt
}

func fixtureRunner(t *testing.T, loc string) *fakeRunner {
	return &fakeRunner{answers: map[string]string{
		"prof flat 1000":    string(fixture(t, "flat_"+loc+".txt")),
		"prof disass 083f":  string(fixture(t, "disass_logic_"+loc+".txt")),
		"prof disass ff48":  string(fixture(t, "disass_irq_"+loc+".txt")),
		"prof disass a7ed":  "",
		"prof disass e422 ": "",
	}}
}

// The project of the fixtures: main at $0839 calls logic at $083F, the raster
// handler is at $0845.
func testInfo(t *testing.T) *debuginfo.Info {
	t.Helper()
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/p"})
	for _, l := range []debuginfo.Line{
		{File: "/p/main.asm", Line: 10, Start: 0x0839, End: 0x083F},
		{File: "/p/main.asm", Line: 14, Start: 0x083F, End: 0x0841},
		{File: "/p/main.asm", Line: 15, Start: 0x0841, End: 0x0842},
		{File: "/p/main.asm", Line: 16, Start: 0x0842, End: 0x0844},
		{File: "/p/main.asm", Line: 17, Start: 0x0844, End: 0x0845},
		{File: "/p/main.asm", Line: 22, Start: 0x0845, End: 0x084C},
		{File: "/p/main.asm", Line: 24, Start: 0x084C, End: 0x084D},
		{File: "/p/main.asm", Line: 25, Start: 0x084D, End: 0x084F},
		{File: "/p/main.asm", Line: 26, Start: 0x084F, End: 0x0852},
	} {
		if !b.AddLine(l) {
			t.Fatalf("line %+v dropped", l)
		}
	}
	for _, s := range []debuginfo.Symbol{
		{Name: "main", Addr: 0x0839}, {Name: "logic", Addr: 0x083F}, {Name: "loop", Addr: 0x0841, Scope: "logic"},
		{Name: "irq", Addr: 0x0845}, {Name: ".again", Addr: 0x084C},
	} {
		b.AddSymbol(s)
	}
	return b.Info()
}

func TestCollectAndAnalyze(t *testing.T) {
	for _, loc := range []string{"pl", "C", "en"} {
		r := fixtureRunner(t, loc)
		p, err := Collect(context.Background(), r)
		if err != nil {
			t.Fatalf("%s: %v", loc, err)
		}
		if p.Total < 1000000 || len(p.Funcs) == 0 || p.Funcs[0].Addr != 0x083F {
			t.Fatalf("%s: %+v", loc, p)
		}
		// Only the functions with cycles were asked for, and the hottest first.
		if len(r.cmds) < 3 || r.cmds[1] != "prof disass 083f" {
			t.Fatalf("%s: commands %q", loc, r.cmds)
		}
		a := Analyze(p, NewInfoSource(testInfo(t), nil))
		if len(a.Hot) < 2 || a.Hot[0].Name != "logic" || a.Hot[0].Addr != 0x083F || !a.Hot[0].Project {
			t.Fatalf("%s: hot %+v", loc, a.Hot)
		}
		if a.Hot[0].Line != 14 || a.Hot[0].File != "main.asm" {
			t.Fatalf("%s: hot[0] %+v", loc, a.Hot[0])
		}
		var irq *Hot
		for i := range a.Hot {
			if a.Hot[i].Name == "irq" {
				irq = &a.Hot[i]
			}
		}
		if irq == nil || irq.Cycles < 70000 || irq.Calls < 50 {
			t.Fatalf("%s: irq %+v", loc, irq)
		}
		// The loop of the raster handler is the hottest line of it.
		if a.CyclesAt("main.asm", 25) <= a.CyclesAt("main.asm", 22) || a.CyclesAt("main.asm", 15) == 0 {
			t.Fatalf("%s: heat %v", loc, a.Heat)
		}
		if a.MaxLine != a.CyclesAt("main.asm", 16) {
			t.Fatalf("%s: max %d, bne line %d", loc, a.MaxLine, a.CyclesAt("main.asm", 16))
		}
		if h := a.HeatAt("main.asm", 16); h != 1 {
			t.Fatalf("hottest line heat %v", h)
		}
		if h := a.HeatAt("main.asm", 99); h != 0 {
			t.Fatalf("a line without code has heat %v", h)
		}
		// The KERNAL part of the IRQ function is outside the project.
		if a.Outside == 0 {
			t.Fatalf("%s: nothing outside", loc)
		}
		found := false
		for _, h := range a.Hot {
			if !h.Project && strings.HasPrefix(h.Name, "$") {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s: no outside routine: %+v", loc, a.Hot)
		}
	}
}

func TestCollectUnsupported(t *testing.T) {
	r := &fakeRunner{answers: map[string]string{"prof flat 1000": "ERROR -- Unknown command: prof\n(C:$0842) "}}
	if _, err := Collect(context.Background(), r); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("%v", err)
	}
}

func TestCollectCaps(t *testing.T) {
	var flat strings.Builder
	flat.WriteString("        Total      %          Self      %\n------------- ------ ------------- ------\n")
	r := &fakeRunner{answers: map[string]string{}}
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&flat, "%13d %5.1f%% %13d %5.1f%% %04x\n", 1000-i, 0.1, 1000-i, 0.1, 0x1000+i)
	}
	fmt.Fprintf(&flat, "%13d %5.1f%% %13d %5.1f%% ROOT\n", 1000000, 100.0, 0, 0.0)
	r.answers["prof flat 1000"] = flat.String()
	p, err := Collect(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Truncated || len(r.cmds) != 1+MaxFunctions {
		t.Fatalf("truncated %v, %d commands", p.Truncated, len(r.cmds))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Collect(ctx, r); err == nil {
		t.Fatal("a cancelled collection went on")
	}
}

// CollectAll reads every function that ran (coverage needs the cold ones),
// Collect only the hottest.
func TestCollectAllReadsEveryFunction(t *testing.T) {
	var flat strings.Builder
	flat.WriteString("        Total      %          Self      %\n------------- ------ ------------- ------\n")
	r := &fakeRunner{answers: map[string]string{}}
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&flat, "%13d %5.1f%% %13d %5.1f%% %04x\n", 1000-i, 0.1, 1000-i, 0.1, 0x1000+i)
	}
	fmt.Fprintf(&flat, "%13d %5.1f%% %13d %5.1f%% ROOT\n", 1000000, 100.0, 0, 0.0)
	r.answers["prof flat 1000"] = flat.String()
	p, err := CollectAll(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if p.Truncated || len(r.cmds) != 1+300 {
		t.Fatalf("truncated %v, %d commands", p.Truncated, len(r.cmds))
	}
}

func TestIsPlayerName(t *testing.T) {
	yes := []string{"music_play", "musicPlay", "sid_play", "SIDPlay", "player", "irq.player", "play", "Music", "mus_irq", "tracker_tick"}
	no := []string{"display", "playfield", "playground", "logic", "main", "update_sprites", "plays", "displayList", "sidebar", ""}
	for _, n := range yes {
		if !IsPlayerName(n) {
			t.Errorf("%q is not a player", n)
		}
	}
	for _, n := range no {
		if IsPlayerName(n) {
			t.Errorf("%q is a player", n)
		}
	}
}

func TestPlayerRanges(t *testing.T) {
	info := testInfo(t)
	src := NewInfoSource(info, []AddrRange{{0x0845, 0x0852}})
	r, ok := src.RoutineAt(0x0846)
	if !ok || r.Name != "irq" || !r.Player {
		t.Fatalf("%+v %v", r, ok)
	}
	if r, _ := src.RoutineAt(0x0839); r.Player {
		t.Fatal("main is a player")
	}
	// A label in the middle of a routine does not split it; a local label of
	// a scope does not name it either.
	if r, ok := src.RoutineAt(0x0842); !ok || r.Name != "logic" {
		t.Fatalf("%+v", r)
	}
	if r, ok := src.RoutineAt(0x084D); !ok || r.Name != "irq" {
		t.Fatalf("%+v", r)
	}
	if _, ok := src.RoutineAt(0xFF48); ok {
		t.Fatal("the KERNAL belongs to a routine of the project")
	}
	var nilSrc *InfoSource
	if _, ok := nilSrc.RoutineAt(1); ok {
		t.Fatal("nil source")
	}
}

func TestExport(t *testing.T) {
	p, err := Collect(context.Background(), fixtureRunner(t, "C"))
	if err != nil {
		t.Fatal(err)
	}
	a := Analyze(p, NewInfoSource(testInfo(t), nil))
	a.Hot = append(a.Hot, Hot{Routine: Routine{Name: `=evil,"x"`, Addr: 1}, Cycles: 1})
	var b bytes.Buffer
	if err := WriteCSV(&b, a); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if !strings.HasPrefix(out, "routine,address,file,line,cycles,percent,calls,project,player\nlogic,$083F,main.asm,14,") {
		t.Fatalf("%.200s", out)
	}
	if !strings.Contains(out, `"'=evil,""x"""`) {
		t.Fatalf("formula not defused:\n%s", out)
	}
	if !strings.Contains(out, "\nfile,line,cycles,percent\nmain.asm,16,") {
		t.Fatalf("no line table:\n%s", out)
	}
	b.Reset()
	if err := WriteText(&b, a, 2); err != nil || strings.Count(b.String(), "\n") != 3 {
		t.Fatalf("%q %v", b.String(), err)
	}
}

// A line that is not a table row (714 bytes in VICE 3.10, or 4 KiB) before,
// between or after the table is skipped; it is not an error.
func TestCollectSkipsLongLines(t *testing.T) {
	for _, n := range []int{714, 4096} {
		long := strings.Repeat("x", n) + "\n"
		r := fixtureRunner(t, "en")
		r.answers["prof flat 1000"] = long + r.answers["prof flat 1000"] + long
		r.answers["prof disass 083f"] = long + r.answers["prof disass 083f"] + long
		p, err := Collect(context.Background(), r)
		if err != nil {
			t.Fatalf("%d bytes: %v", n, err)
		}
		if len(p.Funcs) == 0 || len(p.Instrs) == 0 {
			t.Fatalf("%d bytes: empty profile %+v", n, p)
		}
	}
}

// An unreadable answer names the monitor command that produced it.
func TestCollectErrorNamesCommand(t *testing.T) {
	r := fixtureRunner(t, "en")
	r.answers["prof flat 1000"] = strings.Repeat("x", maxHardLine+1)
	_, err := Collect(context.Background(), r)
	if !errors.Is(err, ErrBadText) || !strings.Contains(err.Error(), `"prof flat 1000"`) {
		t.Fatalf("flat: %v", err)
	}
	r = fixtureRunner(t, "en")
	r.answers["prof disass 083f"] = "Function 083f\n" + strings.Repeat("x", maxHardLine+1)
	_, err = Collect(context.Background(), r)
	if !errors.Is(err, ErrBadText) || !strings.Contains(err.Error(), `"prof disass 083f"`) {
		t.Fatalf("disass: %v", err)
	}
}
