package toolchain

// Cases ported from tests/c64_asm/test_assemblers.py, test_ca65.py and
// test_cc65.py of the c64_asm plugin of C64 Studio for Untitled 3000 (MIT
// License, Copyright (c) 2026 Marcin Staniszczak and contributors). The
// expected values are the plugin's; where PageZero differs by design the
// case says so (see docs/parity.md).

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// test_detect and test_ca65_syntax, test_a_cheap_local_label_alone_does_not_pick_ca65
func TestParityDetect(t *testing.T) {
	for _, c := range []struct {
		text, suffix string
		want         Kind
	}{
		{"!to \"x.prg\", cbm\n", "", ACME},
		{"  !byte 1\n", "", ACME},
		{"BasicUpstart2(start)\n", "", KickAss},
		{"// hello\nlda #1\n", "", KickAss},
		{"  .cpu \"6502\"\n", "", Tass64},
		// the plugin picks an installed 64tass for plain code; PageZero
		// picks nothing and the build falls back on zpasm (differs by design)
		{"lda #1\n", "", ""},
		// ca65 syntax
		{".segment \"CODE\"\n", "", CA65},
		{"  .proc main\n  rts\n  .endproc\n", "", CA65},
		{"  .import _foo, _bar\n", "", CA65},
		{"  .export _nothing\n_nothing: rts\n", "", CA65},
		{"buf: .res 10\n", "", CA65},
		{"@loop:  dex\n", ".s", CA65},
		{":   inc $d021\n", "", CA65},
		{"    bne :-\n", "", CA65},
		{"  .import source \"lib.asm\"\n", "", KickAss},
		{"  .proc main\n  rts\n  .pend\n", "", Tass64},
		{"  .segment foo\n", "", ""},
		{"!byte 1\n", "", ACME},
		// a cheap local label alone is not ca65 in an .asm file
		{"// a KickAssembler file\nBasicUpstart2(start)\nstart:\n  jsr init\n  rts\ninit: {\n@done:  rts\n}\n", ".asm", KickAss},
		{"@loop:  dex\n  bne @loop\n", ".asm", ""},
		{"@loop:  dex\n", ".s", CA65},
		{".segment \"CODE\"\n@loop: dex\n", ".asm", CA65},
		// a .s file is ca65's unless its syntax is another assembler's
		{"  lda #1\n", ".s", CA65},
		{"  !byte 1\n", ".s", ACME},
	} {
		if got := Detect(c.text, c.suffix); got != c.want {
			t.Errorf("Detect(%q, %q) = %q, want %q", c.text, c.suffix, got, c.want)
		}
	}
}

// test_a_long_run_of_blank_lines_is_quick_to_classify (the .s detection part)
func TestParityBlankRunsAreNotCA65(t *testing.T) {
	const n = 20000
	for _, blank := range []string{strings.Repeat("\n", n), strings.Repeat(" \n", n/2), strings.Repeat("\t\r\n", n/3)} {
		if got := Detect(blank, ""); got != "" {
			t.Errorf("blank text detected as %q", got)
		}
		if got := Detect(blank[:n/2]+".segment \"CODE\"\n", ""); got != CA65 {
			t.Errorf("blank run then .segment: %q", got)
		}
	}
}

func parityPrograms(root string) Programs {
	bin := func(n string) string { return filepath.Join(root, "bin", n) }
	return Programs{Acme: bin("acme"), Tass64: bin("64tass"), Java: bin("java"), KickAssJar: filepath.Join(root, "KickAss.jar")}
}

// test_plans
func TestParityPlans(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "game.asm")
	req := Request{Root: root, Sources: []string{src}, Output: filepath.Join(root, "build", "game.prg"),
		Defines: map[string]int64{"X": 1}}
	p := parityPrograms(root)

	plan, err := acmeAdapter{}.Plan(req, p)
	if err != nil {
		t.Fatal(err)
	}
	a := plan.Artifacts
	want := []string{
		"--format", "cbm", "--outfile", a.PRG, "--vicelabels", a.Labels,
		"-l", filepath.Join(root, "build", "game.sym"), "--report", a.Listing, "-DX=1", src,
	}
	if !reflect.DeepEqual(plan.Steps[0].Args, want) || plan.Steps[0].Path != p.Acme {
		t.Errorf("acme argv\n got %v\nwant %v", plan.Steps[0].Args, want)
	}
	if a.PRG != filepath.Join(root, "build", "game.prg") || a.Symbols != filepath.Join(root, "build", "game.sym") {
		t.Errorf("artifacts %+v", a)
	}

	// 64tass: the plugin's --cbm-prg and --vice-labels
	plan, err = tassAdapter{}.Plan(req, p)
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Join(plan.Steps[0].Args, " ")
	for _, w := range []string{"--cbm-prg", "--vice-labels"} {
		if !strings.Contains(args, w) {
			t.Errorf("64tass argv lacks %s: %s", w, args)
		}
	}

	// KickAssembler: java -jar <jar> <source>
	plan, err = kickAdapter{}.Plan(req, p)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Steps[0].Path != p.Java || !reflect.DeepEqual(plan.Steps[0].Args[:3], []string{"-jar", p.KickAssJar, src}) {
		t.Errorf("kickass argv %v %v", plan.Steps[0].Path, plan.Steps[0].Args)
	}
	// KickAssembler without its jar: the plugin says so by name; PageZero's
	// message names the missing program too.
	if _, err := (kickAdapter{}).Plan(req, Programs{Java: p.Java}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "kick") {
		t.Errorf("no jar: %v", err)
	}
	// no ACME: an error naming it
	if _, err := (acmeAdapter{}).Plan(req, Programs{}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "acme") {
		t.Errorf("no acme: %v", err)
	}
}

// test_messages
func TestParityMessages(t *testing.T) {
	root := t.TempDir()
	m := NewMapper(root, root, false)
	acme := "Error - File game.asm, line 12 (Zone <untitled>): Value not defined (foo).\n" +
		"Warning - File lib/x.asm, line 3: Label name starts with a shift-space character.\n" +
		"Serious error - File game.asm, line 1 (Zone <untitled>): Cannot open input file.\n" +
		"Warning - File game.asm, line 1 (Zone <untitled>): Output file already chosen.\n"
	a, _ := ByKind(ACME)
	got := a.Parse("acme", acme, m)
	want := []Diagnostic{
		{File: "game.asm", Line: 12, Severity: Error, Message: "Value not defined (foo)."},
		{File: "lib/x.asm", Line: 3, Severity: Warning, Message: "Label name starts with a shift-space character."},
		{File: "game.asm", Line: 1, Severity: Error, Message: "Cannot open input file."},
	}
	checkDiags(t, "acme", got, want)

	tass := "game.asm:7:9: error: not defined symbol 'foo'\ngame.asm:2:1: warning: unused\n"
	ta, _ := ByKind(Tass64)
	got = ta.Parse("64tass", tass, m)
	if len(got) != 2 || got[0].Line != 7 || got[1].Line != 2 {
		t.Errorf("64tass: %v", got)
	}

	kick := "Error: Unknown symbol 'foo'\nat line 5, column 9 in game.asm\n\n"
	ka, _ := ByKind(KickAss)
	checkDiags(t, "kickass", ka.Parse("java", kick, m), []Diagnostic{
		{File: "game.asm", Line: 5, Col: 9, Severity: Error, Message: "Unknown symbol 'foo'"},
	})

	// test_acme_names_the_symbol_list_itself: ACME's notes about -l / --vicelabels
	// being chosen twice are not problems of the program.
	for _, text := range []string{"Label dump file already chosen.", "Symbol list file already chosen."} {
		out := "Warning - File game.asm, line 2 (Zone <untitled>): " + text
		if got := a.Parse("acme", out, m); len(got) != 0 {
			t.Errorf("%q gave %v", text, got)
		}
	}
	// the symbol list is ours: -l names it first
	root2 := t.TempDir()
	plan, _ := acmeAdapter{}.Plan(Request{Root: root2, Sources: []string{filepath.Join(root2, "game.asm")}, Output: filepath.Join(root2, "build", "game.prg")}, parityPrograms(root2))
	i := indexOf(plan.Steps[0].Args, "-l")
	if i < 0 || plan.Steps[0].Args[i+1] != plan.Artifacts.Symbols {
		t.Errorf("-l: %v", plan.Steps[0].Args)
	}
	ta2, _ := tassAdapter{}.Plan(Request{Root: root2, Sources: []string{filepath.Join(root2, "game.asm")}, Output: filepath.Join(root2, "build", "game.prg")}, parityPrograms(root2))
	if ta2.Artifacts.Symbols != "" { // 64tass's own -l is its labels
		t.Errorf("64tass symbols %q", ta2.Artifacts.Symbols)
	}
}

func indexOf(s []string, v string) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return -1
}

func checkDiags(t *testing.T, name string, got, want []Diagnostic) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s: got %v, want %d diagnostics", name, got, len(want))
		return
	}
	for i, w := range want {
		g := got[i]
		if g.File != w.File || g.Line != w.Line || g.Col != w.Col || g.Severity != w.Severity || g.Message != w.Message {
			t.Errorf("%s[%d]: got %+v, want %+v", name, i, g, w)
		}
	}
}

const (
	parityOutput218 = "/p/game.c(4): Error: Undefined symbol: 'y'\n/p/game.c(7): Warning: 'x' is defined but never used\n"
	parityOutputNew = "game.c:12:5: error: ';' expected\ngame.c:3: Warning: Unused parameter\n"
	parityOutputLd  = "ld65: Warning: /usr/share/cc65/cfg/c64.cfg(45): Segment 'EXEHDR' does not exist\n" +
		"Unresolved external '_missing' referenced in:\n" +
		"  /p/build/obj/game.c.s(32)\n" +
		"  /p/build/obj/util.c.s(10)\n" +
		"ld65: Error: 1 unresolved external(s) found - cannot create output file\n"
)

// test_parse_messages (cc65, ca65 and ld65 output)
func TestParityParseMessages(t *testing.T) {
	root := "/p"
	m := NewMapper(root, root, false)
	c, _ := CompilerByKind(CC65)
	got := c.Parse("cc65", parityOutput218, m)
	checkDiags(t, "cc65 2.18", got, []Diagnostic{
		{File: "game.c", Line: 4, Severity: Error, Message: "Undefined symbol: 'y'"},
		{File: "game.c", Line: 7, Severity: Warning, Message: "'x' is defined but never used"},
	})
	got = c.Parse("cc65", parityOutputNew, m)
	if len(got) != 2 || got[0].Line != 12 || got[0].Col != 5 || got[0].Severity != Error || got[1].Line != 3 || got[1].Severity != Warning {
		t.Errorf("cc65 new style: %v", got)
	}
	// ld65: the unresolved external is listed with each place; the plugin
	// reports a warning in a file outside the project with its path, PageZero
	// reports it without a place and keeps the text (differs by design).
	l, _ := ByKind(CA65)
	got = l.Parse("ld65", parityOutputLd, m)
	if len(got) != 4 {
		t.Fatalf("ld65: %d diagnostics: %v", len(got), got)
	}
	if got[0].Severity != Warning || !strings.Contains(got[0].Message, "Segment 'EXEHDR' does not exist") {
		t.Errorf("ld65 warning: %+v", got[0])
	}
	if !strings.Contains(got[1].Message, "Unresolved external '_missing'") || got[1].Line != 32 || !strings.HasSuffix(got[1].File, "game.c.s") {
		t.Errorf("ld65 first place: %+v", got[1])
	}
	if got[2].Line != 10 || !strings.HasSuffix(got[2].File, "util.c.s") {
		t.Errorf("ld65 second place: %+v", got[2])
	}
	if got[3].File != "" || got[3].Line != 0 || got[3].Severity != Error || !strings.Contains(got[3].Message, "1 unresolved external(s) found - cannot create output file") {
		t.Errorf("ld65 summary: %+v", got[3])
	}
	// the number of messages is capped (the plugin: 200)
	many := strings.Repeat("x.c(1): Error: e\n", 500)
	if n := len(c.Parse("cc65", many, NewMapper(root, root, false))); n == 0 || n > maxDiagnostics {
		t.Errorf("capped to %d, max %d", n, maxDiagnostics)
	}
}

// test_plan_optimisation
func TestParityCC65Optimisation(t *testing.T) {
	root := t.TempDir()
	p := cPrograms(root)
	src := filepath.Join(root, "a.c")
	plan := func(o Optimize) string {
		pl, err := cc65Adapter{}.Plan(Request{Root: root, Sources: []string{src}, Output: filepath.Join(root, "b", "a.prg"), Optimize: o}, p)
		if err != nil {
			t.Fatal(err)
		}
		return argString(pl.Steps[0])
	}
	if args := plan(OptNone); strings.Contains(args, "-O") {
		t.Errorf("none: %s", args)
	}
	if args := plan(OptSpeed); !strings.Contains(args, "-Oi") || !strings.Contains(args, "-Or") {
		t.Errorf("speed: %s", args)
	}
	// "-O; rm" and other free text: the plugin refuses a setting that is not
	// -O / -Oi...; PageZero has no free-text setting, only the enum
	// (ParseOptimize), so there is nothing to inject.
	if _, ok := ParseOptimize("-O; rm"); ok {
		t.Error("ParseOptimize accepted free text")
	}
}

// test_library_home, test_library_home_through_a_symbolic_link,
// test_find_suite_refuses_without_a_library_folder
func TestParityCC65Home(t *testing.T) {
	mk := func(home string) {
		if err := os.MkdirAll(filepath.Join(home, "cfg"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "cfg", "c64-asm.cfg"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root, err := filepath.EvalSymlinks(t.TempDir()) // macOS: /var is a link to /private/var
	if err != nil {
		t.Fatal(err)
	}
	prefix := filepath.Join(root, "brew")
	home := filepath.Join(prefix, "share", "cc65")
	mk(home)
	ca65 := filepath.Join(prefix, "bin", "ca65")
	if err := os.MkdirAll(filepath.Dir(ca65), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ca65, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CC65_HOME", "")
	if got := FindCC65Home("", ca65); got != home {
		t.Errorf("layout: %q, want %q", got, home)
	}
	// CC65_HOME wins when it is a library folder; a relative one is ignored
	other := filepath.Join(root, "home")
	mk(other)
	t.Setenv("CC65_HOME", other)
	if got := FindCC65Home("", ca65); got != other {
		t.Errorf("CC65_HOME: %q", got)
	}
	t.Setenv("CC65_HOME", "relative")
	if got := FindCC65Home("", ca65); got != home {
		t.Errorf("relative CC65_HOME: %q", got)
	}
	t.Setenv("CC65_HOME", "")
	// the Windows snapshot's layout (<prefix>\cfg next to bin\)
	snap := filepath.Join(root, "snapshot")
	mk(snap)
	if err := os.MkdirAll(filepath.Join(snap, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := FindCC65Home("", filepath.Join(snap, "bin", "ca65")); got != "" {
		// ca65 does not exist there, so EvalSymlinks fails: nothing is guessed
		t.Errorf("a missing ca65 gave %q", got)
	}
	// through a symbolic link
	link := filepath.Join(root, "bin", "ca65")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(ca65, link); err == nil {
		if got := FindCC65Home("", link); got != home {
			t.Errorf("through a link: %q, want %q", got, home)
		}
	}
	// no library folder: nothing runs
	bare := filepath.Join(root, "bare", "bin", "ca65")
	if err := os.MkdirAll(filepath.Dir(bare), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bare, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := FindCC65Home("", bare); got != "" {
		t.Errorf("bare install: %q", got)
	}
}
