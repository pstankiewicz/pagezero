package sfx

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/zpasm"
)

// shim is the init and play entry points of a test tune, in the dialect of
// the target: init starts effect idx, play is the player's tick.
func shim(tg Target, idx int) string {
	d := asmOf(tg)
	label := func(n string) string {
		if d.colon {
			return n + ":"
		}
		return n
	}
	var b strings.Builder
	if tg == TargetKickAss {
		b.WriteString("*=$1000\n")
	} else if tg != TargetCA65 {
		b.WriteString("* = $1000\n")
	}
	b.WriteString("        jmp au_init\n        jmp au_play\n")
	b.WriteString(label("au_init") + "\n")
	fmt.Fprintf(&b, "        jsr sfx_init\n        ldx #%d\n        jsr sfx_play\n        rts\n", idx)
	b.WriteString(label("au_play") + "\n        jmp sfx_tick\n")
	return b.String()
}

func TestPlayerInEngineZpasm(t *testing.T) {
	b := bank()
	for idx, e := range b.Effects {
		for _, tg := range []Target{TargetACME, TargetTass64} {
			player, err := Export(b, Options{Target: tg})
			if err != nil {
				t.Fatal(err)
			}
			zd := zpasm.ACME
			if tg == TargetTass64 {
				zd = zpasm.Tass64
			}
			src := shim(tg, idx) + player
			res := zpasm.Assemble(zpasm.Options{Dialect: zd, Entry: "a.asm", Files: zpasm.MapSource{"a.asm": src}})
			if !res.OK() {
				t.Fatalf("%s: %v", tg, res.Diagnostics)
			}
			got := runTune(t, psidFrom(res.Start, res.Image(), e.Name, ClockPAL), e.Length+10)
			checkRun(t, fmt.Sprintf("zpasm %s %s", tg, e.Name), got, expectFrames(e, ClockPAL))
		}
	}
}

// The tune of Tune plays the same.
func TestTuneInEngine(t *testing.T) {
	b := bank()
	for idx, e := range b.Effects {
		data, err := Tune(b, idx, ClockPAL)
		if err != nil {
			t.Fatal(err)
		}
		got := runTune(t, data, e.Length+10)
		checkRun(t, "Tune "+e.Name, got, expectFrames(e, ClockPAL))
	}
	if _, err := Tune(b, 9, ClockPAL); err == nil {
		t.Error("an effect that does not exist")
	}
}

// Two effects on different voices run at the same time and do not disturb
// each other.
func TestTwoEffectsAtOnce(t *testing.T) {
	b := bank()
	player, err := Export(b, Options{Target: TargetACME})
	if err != nil {
		t.Fatal(err)
	}
	src := "* = $1000\n jmp au_init\n jmp au_play\nau_init\n jsr sfx_init\n ldx #0\n jsr sfx_play\n ldx #1\n jsr sfx_play\n rts\nau_play\n jmp sfx_tick\n" + player
	res := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "a.asm", Files: zpasm.MapSource{"a.asm": src}})
	if !res.OK() {
		t.Fatal(res.Diagnostics)
	}
	got := runTune(t, psidFrom(res.Start, res.Image(), "two", ClockPAL), 45)
	// The writes of the two effects, frame by frame: voice 3's (laser) come
	// first (the slot loop runs 2, 1, 0), then voice 1's (boom).
	l, bm := expectFrames(laser(), ClockPAL), expectFrames(boom(), ClockPAL)
	first := -1
	for i, g := range got {
		if len(g) > 0 {
			first = i
			break
		}
	}
	for k := 0; k < 30; k++ {
		var want []reg
		if k < len(l) {
			want = append(want, l[k]...)
		}
		want = append(want, bm[k]...)
		g := got[first+k]
		if len(g) != len(want) {
			t.Fatalf("frame %d: %v, want %v", k, g, want)
		}
		for i := range g {
			if g[i] != want[i] {
				t.Fatalf("frame %d: %v, want %v", k, g, want)
			}
		}
	}
}

func realTools(t *testing.T) {
	t.Helper()
	if os.Getenv("PAGEZERO_REAL_TOOLS") != "1" {
		t.Skip("set PAGEZERO_REAL_TOOLS=1 to run the tests with the real assemblers")
	}
}

func runCmd(t *testing.T, dir, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
}

// build assembles the shim and the player with a real tool and returns the
// PSID of effect idx.
func build(t *testing.T, tg Target, b *Bank, idx int) []byte {
	t.Helper()
	player, err := Export(b, Options{Target: tg})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.asm"), []byte(shim(tg, idx)+player), 0o644); err != nil {
		t.Fatal(err)
	}
	var prg []byte
	switch tg {
	case TargetACME:
		exe, err := exec.LookPath("acme")
		if err != nil {
			t.Skip("no acme")
		}
		runCmd(t, dir, exe, "-f", "cbm", "-o", "o.prg", "a.asm")
	case TargetTass64:
		exe, err := exec.LookPath("64tass")
		if err != nil {
			t.Skip("no 64tass")
		}
		runCmd(t, dir, exe, "-a", "-o", "o.prg", "a.asm")
	case TargetKickAss:
		jar := os.Getenv("PAGEZERO_KICKASS_JAR")
		java := os.Getenv("PAGEZERO_JAVA")
		if java == "" {
			java, _ = exec.LookPath("java")
		}
		if jar == "" || java == "" || exec.Command(java, "-version").Run() != nil {
			t.Skip("set PAGEZERO_KICKASS_JAR and have a working java (or PAGEZERO_JAVA)")
		}
		runCmd(t, dir, java, "-jar", jar, "a.asm", "-o", "o.prg")
	case TargetCA65:
		ca, e1 := exec.LookPath("ca65")
		ld, e2 := exec.LookPath("ld65")
		if e1 != nil || e2 != nil {
			t.Skip("no ca65 and ld65")
		}
		cfg := "MEMORY { M: file = %O, start = $1000, size = $8000; }\nSEGMENTS { CODE: load = M, type = rw; }\n"
		if err := os.WriteFile(filepath.Join(dir, "t.cfg"), []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
		runCmd(t, dir, ca, "-o", "a.o", "a.asm")
		runCmd(t, dir, ld, "-C", "t.cfg", "-o", "o.bin", "a.o")
		bin, err := os.ReadFile(filepath.Join(dir, "o.bin"))
		if err != nil {
			t.Fatal(err)
		}
		return psidFrom(0x1000, bin, b.Effects[idx].Name, ClockPAL)
	}
	prg, err = os.ReadFile(filepath.Join(dir, "o.prg"))
	if err != nil {
		t.Fatal(err)
	}
	load := int(prg[0]) | int(prg[1])<<8
	return psidFrom(load, prg[2:], b.Effects[idx].Name, ClockPAL)
}

func TestPlayerInEngineRealAssemblers(t *testing.T) {
	realTools(t)
	b := bank()
	for _, tg := range []Target{TargetACME, TargetTass64, TargetKickAss, TargetCA65} {
		t.Run(string(tg), func(t *testing.T) {
			for idx, e := range b.Effects {
				got := runTune(t, build(t, tg, b, idx), e.Length+10)
				checkRun(t, string(tg)+" "+e.Name, got, expectFrames(e, ClockPAL))
			}
		})
	}
}
