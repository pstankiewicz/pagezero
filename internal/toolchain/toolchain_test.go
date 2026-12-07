package toolchain

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite golden files")

func foldCase() bool { return runtime.GOOS == "windows" || runtime.GOOS == "darwin" }

func TestGoldenParsers(t *testing.T) {
	cases := []struct {
		file string
		kind Kind
		tool string
	}{
		{"acme", ACME, "acme"}, {"tass", Tass64, "64tass"}, {"kick", KickAss, "kickass"},
		// Written by the real KickAssembler 5.25 (see docs/c-compilers.md).
		{"kick_real_multi", KickAss, "kickass"}, {"kick_real_one", KickAss, "kickass"},
		{"kick_real_overlap", KickAss, "kickass"}, {"kick_real_nofile", KickAss, "kickass"},
		{"ca65", CA65, "ca65"}, {"dasm", DASM, "dasm"},
		{"cc65", CC65, "cc65"}, {"llvm", LLVMMOS, "llvm-mos"}, {"oscar64", Oscar64, "oscar64"},
		// Written by the real oscar64 1.32.273 and llvm-mos SDK 23.4.0.
		{"oscar64_real", Oscar64, "oscar64"}, {"llvm_real", LLVMMOS, "llvm-mos"},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			root := t.TempDir()
			data, err := os.ReadFile(filepath.Join("testdata", c.file+".out"))
			if err != nil {
				t.Fatal(err)
			}
			in := strings.ReplaceAll(string(data), "{ROOT}", filepath.ToSlash(root))
			a, ok := ByKind(c.kind)
			if !ok {
				a, _ = CompilerByKind(c.kind)
			}
			m := NewMapper(root, root, foldCase())
			var sb strings.Builder
			for _, d := range a.Parse(c.tool, in, m) {
				sb.WriteString(d.String() + "\n")
			}
			// Same input with CRLF must give the same result.
			crlf := a.Parse(c.tool, strings.ReplaceAll(in, "\n", "\r\n"), m)
			if len(crlf) != strings.Count(sb.String(), "\n") {
				t.Errorf("CRLF gives %d diagnostics, LF %d", len(crlf), strings.Count(sb.String(), "\n"))
			}
			got := sb.String()
			golden := filepath.Join("testdata", c.file+".golden")
			if *update {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if w := strings.ReplaceAll(string(want), "\r\n", "\n"); w != got {
				t.Errorf("mismatch\n--- got ---\n%s--- want ---\n%s", got, w)
			}
		})
	}
}

func TestDetect(t *testing.T) {
	tests := []struct {
		text, suffix string
		want         Kind
	}{
		{"!to \"x.prg\", cbm\n", ".asm", ACME},
		{"  !byte 1\n", ".s", ACME},
		{"\t!BYTE 1\n", "", ACME},
		{"!tomato\n", "", ""},
		{".segment \"CODE\"\n", ".asm", CA65},
		{"  .proc main\n  rts\n  .endproc\n", "", CA65},
		{"  .import _foo, _bar\n", "", CA65},
		{"  .export _nothing\n", "", CA65},
		{"buf: .res 10\n", "", CA65},
		{":   inc $d021\n", "", CA65},
		{"    bne :-\n", "", CA65},
		{"    jmp :+\n", "", CA65},
		{"main:  .importzp ptr1\n", "", CA65},
		{"  .import source \"lib.asm\"\n", "", KickAss},
		{"  .proc main\n  rts\n  .pend\n", "", Tass64},
		{"  .segment foo\n", "", ""},
		{"  .cpu \"6502\"\n", "", Tass64},
		{"BasicUpstart2(start)\n", "", KickAss},
		{"x BasicUpstart (start)\n", "", KickAss},
		{"BasicUpstart\n", "", ""},
		{"  .pc = $0801\n", "", KickAss},
		{"// comment\n", "", KickAss},
		{".const X = 1\n", "", KickAss},
		{"  processor 6502\n  org $0801\n", "", DASM},
		{"processor: nop\n", "", ""},
		{"  lda #1\n", ".s", CA65},
		{"  lda #1\n", ".asm", ""},
		{"@loop:  dex\n", ".asm", ""},
		{"@loop:  dex\n", ".s", CA65},
		{"// kick\r\n.segment \"CODE\"\r\n", ".asm", CA65}, // ca65 directives beat kick comments
		{"!to \"a\"\n.segment \"CODE\"\n", "", ACME},
		{"", "", ""},
	}
	for _, tc := range tests {
		if got := Detect(tc.text, tc.suffix); got != tc.want {
			t.Errorf("Detect(%q, %q) = %q, want %q", tc.text, tc.suffix, got, tc.want)
		}
	}
}

func TestDetectPathologicalIsFast(t *testing.T) {
	inputs := []string{
		strings.Repeat(" ", detectHead),
		strings.Repeat("\n", detectHead),
		strings.Repeat(" jmp ", detectHead/5),
		strings.Repeat("BasicUpstart", detectHead/12),
		strings.Repeat(" \t", detectHead/2),
		strings.Repeat("a:", detectHead/2),
		strings.Repeat("\r", detectHead),
	}
	start := time.Now()
	for _, in := range inputs {
		Detect(in, ".s")
	}
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Fatalf("pathological inputs took %s", d)
	}
}

func TestParsersPathologicalAreFast(t *testing.T) {
	m := NewMapper(t.TempDir(), t.TempDir(), false)
	inputs := []string{
		strings.Repeat(": error: ", 100000),
		strings.Repeat(": ", 200000),
		strings.Repeat("(", 200000),
		strings.Repeat("Error - File , line 1 (", 20000),
		strings.Repeat(", line 1", 100000),
		strings.Repeat("Error: x\n", 100000),
		strings.Repeat("a:1:", 100000),
		strings.Repeat("\r", 300000),
	}
	start := time.Now()
	inputs = append(inputs,
		strings.Repeat(" : error 1: ", 20000),
		strings.Repeat(") : error 1: (1, 2) : ", 10000),
		strings.Repeat("(1, 2) : warning 3: ", 10000),
		strings.Repeat("ld.lld: error: x\n>>> referenced by a:1\n", 20000),
		strings.Repeat(">>> ", 100000),
		strings.Repeat("a: error: ", 100000),
		strings.Repeat("\n", 100000)+"clang: error: x",
	)
	for _, a := range append(Adapters(), Compilers()...) {
		for _, in := range inputs {
			a.Parse("x", in, m)
		}
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("pathological outputs took %s", d)
	}
}

func TestDiagnosticLimits(t *testing.T) {
	m := NewMapper(t.TempDir(), t.TempDir(), false)
	a, _ := ByKind(Tass64)
	var sb strings.Builder
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&sb, "f.asm:%d:1: error: m%d\n", i+1, i)
	}
	if got := a.Parse("64tass", sb.String(), m); len(got) != maxDiagnostics {
		t.Fatalf("got %d diagnostics", len(got))
	}
	long := "f.asm:1:1: error: " + strings.Repeat("x", maxLineLen)
	if got := a.Parse("64tass", long, m); len(got) != 0 {
		t.Fatalf("over-long line accepted: %d", len(got))
	}
	msg := "f.asm:1:1: error: " + strings.Repeat("é", 900) + "\x00\x1b[31m"
	got := a.Parse("64tass", msg, m)
	if len(got) != 1 || len(got[0].Message) > maxMessageLen || strings.ContainsAny(got[0].Message, "\x00\x1b") {
		t.Fatalf("bad message: %+v", got)
	}
}

func TestMapperKeepsOutsidePathsOut(t *testing.T) {
	root := t.TempDir()
	m := NewMapper(root, filepath.Join(root, "src"), false)
	for _, name := range []string{"../../etc/passwd", filepath.Join(filepath.Dir(root), "x.asm"), "", "a\x00b", string(filepath.Separator), "/usr/share/acme/lib.a"} {
		if got := m.Map(name); got != "" {
			t.Errorf("Map(%q) = %q", name, got)
		}
	}
	if got := m.Map("a/b.asm"); got != "src/a/b.asm" {
		t.Errorf("relative: %q", got)
	}
	if got := m.Map("../top.asm"); got != "top.asm" {
		t.Errorf("up: %q", got)
	}
	if got := m.Map(filepath.Join(root, "x.asm")); got != "x.asm" {
		t.Errorf("absolute: %q", got)
	}
	if got := m.Map(root); got != "" {
		t.Errorf("root itself: %q", got)
	}
	fm := NewMapper(root, root, true)
	if got := fm.Map(strings.ToUpper(filepath.Join(root, "X.ASM"))); got != "X.ASM" {
		t.Errorf("fold: %q", got)
	}
}

func testRequest(root string) Request {
	return Request{
		Root:    root,
		Sources: []string{filepath.Join(root, "src", "main.asm")},
		Output:  filepath.Join(root, "build", "main.prg"),
		Defines: map[string]int64{"ZED": 2, "ALPHA": -1},
	}
}

func TestPlans(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "cc65")
	bin := func(name string) string { return filepath.Join(root, "bin", name) }
	p := Programs{
		Acme: bin("acme"), Tass64: bin("64tass"), Java: bin("java"), KickAssJar: filepath.Join(root, "k", "KickAss.jar"),
		Ca65: bin("ca65"), Ld65: bin("ld65"), CC65Home: home, Dasm: bin("dasm"),
	}
	req := testRequest(root)
	want := map[Kind][]string{
		ACME:    {"-DALPHA=-1", "-DZED=2", req.Sources[0]},
		Tass64:  {"-D", "ALPHA=-1", "-D", "ZED=2", req.Sources[0]},
		KickAss: {":ALPHA=-1", ":ZED=2"},
		DASM:    {"-DALPHA=-1", "-DZED=2"},
	}
	for _, a := range Adapters() {
		plan, err := a.Plan(req, p)
		if err != nil {
			t.Fatalf("%s: %v", a.Kind(), err)
		}
		if plan.Artifacts.PRG != req.Output || len(plan.Steps) == 0 {
			t.Fatalf("%s: bad plan %+v", a.Kind(), plan)
		}
		for _, s := range plan.Steps {
			if !filepath.IsAbs(s.Path) || s.Dir != filepath.Join(root, "src") {
				t.Errorf("%s: bad step %+v", a.Kind(), s)
			}
		}
		if w, ok := want[a.Kind()]; ok {
			args := strings.Join(plan.Steps[0].Args, " ")
			if !strings.Contains(args, strings.Join(w, " ")) {
				t.Errorf("%s: args %q lack %q", a.Kind(), args, w)
			}
		}
		// A missing program is an error, never a fallback.
		if _, err := a.Plan(req, Programs{}); err == nil {
			t.Errorf("%s: planned without a program", a.Kind())
		}
		// Hostile definitions and source names are refused.
		bad := req
		bad.Defines = map[string]int64{"X;rm -rf": 1}
		if _, err := a.Plan(bad, p); err == nil {
			t.Errorf("%s: accepted a bad define", a.Kind())
		}
		bad = req
		bad.Sources = []string{filepath.Join(root, "-evil.asm")}
		if _, err := a.Plan(bad, p); err == nil {
			t.Errorf("%s: accepted an option-like source", a.Kind())
		}
	}
}

func TestCA65PlanLinksEntryFirstAndKeepsObjectsApart(t *testing.T) {
	root := t.TempDir()
	p := Programs{Ca65: "/bin/ca65", Ld65: "/bin/ld65", CC65Home: filepath.Join(root, "cc65")}
	req := Request{
		Root:      root,
		Sources:   []string{filepath.Join(root, "a", "x.s"), filepath.Join(root, "b", "X.s"), filepath.Join(root, "c.s")},
		Output:    filepath.Join(root, "build", "game.prg"),
		DebugInfo: true,
	}
	plan, err := ca65Adapter{}.Plan(req, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 4 || !plan.Steps[3].NeedsPrevious || plan.Steps[0].NeedsPrevious {
		t.Fatalf("steps: %+v", plan.Steps)
	}
	var objs []string
	for _, a := range plan.Steps[3].Args {
		if strings.HasSuffix(a, ".o") {
			objs = append(objs, filepath.Base(a))
		}
	}
	if strings.Join(objs, ",") != "x.o,X-1.o,c.o" {
		t.Fatalf("objects: %v", objs)
	}
	if plan.Artifacts.DebugInfo == "" || !strings.Contains(strings.Join(plan.Steps[3].Args, " "), "--dbgfile") {
		t.Fatal("no debug info requested")
	}
	req.DebugInfo = false
	plan, _ = ca65Adapter{}.Plan(req, p)
	if plan.Artifacts.DebugInfo != "" || strings.Contains(strings.Join(plan.Steps[3].Args, " "), "--dbgfile") {
		t.Fatal("debug info written without being asked")
	}
}

// ---- Run, with the test binary standing in for a tool ----

func TestMain(m *testing.M) {
	if mode := os.Getenv("TOOLCHAIN_FAKE_TOOL"); mode != "" {
		switch mode {
		case "echo":
			fmt.Println("hello out")
			fmt.Fprintln(os.Stderr, "hello err")
			os.Exit(3)
		case "flood":
			buf := strings.Repeat("x", 1024) + "\n"
			for i := 0; i < 4096; i++ {
				fmt.Print(buf)
			}
		case "sleep":
			time.Sleep(30 * time.Second)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func fakeStep(t *testing.T, mode string) Command {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TOOLCHAIN_FAKE_TOOL", mode)
	return Command{Path: exe, Dir: t.TempDir(), Tool: "fake"}
}

func TestRunCapturesAndSkips(t *testing.T) {
	c := fakeStep(t, "echo")
	link := c
	link.NeedsPrevious = true
	res, err := Run(context.Background(), Plan{Steps: []Command{c, link}}, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.Steps[0].ExitCode != 3 || !res.Steps[1].Skipped {
		t.Fatalf("result: %+v", res)
	}
	out := res.Steps[0].Output
	if !strings.Contains(out, "hello out") || !strings.Contains(out, "hello err") {
		t.Fatalf("output %q", out)
	}
}

func TestRunLimitsOutput(t *testing.T) {
	c := fakeStep(t, "flood")
	res, err := Run(context.Background(), Plan{Steps: []Command{c}}, RunOptions{MaxOutput: 10000})
	if err != nil || !res.OK {
		t.Fatalf("err=%v ok=%v", err, res.OK)
	}
	if len(res.Steps[0].Output) != 10000 || !res.Steps[0].Truncated {
		t.Fatalf("kept %d bytes, truncated=%v", len(res.Steps[0].Output), res.Steps[0].Truncated)
	}
}

func TestRunTimeout(t *testing.T) {
	c := fakeStep(t, "sleep")
	start := time.Now()
	_, err := Run(context.Background(), Plan{Steps: []Command{c}}, RunOptions{Timeout: 300 * time.Millisecond})
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatal("did not stop in time")
	}
}

func TestRunRefusesBadCommands(t *testing.T) {
	if _, err := Run(context.Background(), Plan{Steps: []Command{{Path: "tool"}}}, RunOptions{}); err == nil {
		t.Fatal("ran a relative program path")
	}
	missing := filepath.Join(t.TempDir(), "nope")
	if _, err := Run(context.Background(), Plan{Steps: []Command{{Path: missing}}}, RunOptions{}); err == nil {
		t.Fatal("ran a missing program")
	}
}

// ---- real tools: skipped when not installed ----

func realPrograms(t *testing.T) Programs {
	t.Helper()
	look := func(n string) string {
		p, err := exec.LookPath(n)
		if err != nil {
			return ""
		}
		abs, _ := filepath.Abs(p)
		return abs
	}
	p := Programs{Acme: look("acme"), Tass64: look("64tass"), Ca65: look("ca65"), Ld65: look("ld65"), Dasm: look("dasm")}
	p.CC65Home = FindCC65Home("", p.Ca65)
	return p
}

func TestRealTools(t *testing.T) {
	p := realPrograms(t)
	good := map[Kind]string{
		ACME:   "* = $0801\n  lda #1\n  sta $d020\n  rts\n",
		Tass64: "* = $0801\n  lda #1\n  sta $d020\n  rts\n",
		CA65:   ".segment \"CODE\"\n  lda #1\n  sta $d020\n  rts\n",
		DASM:   "  processor 6502\n  org $0801\n  lda #1\n  sta $d020\n  rts\n",
	}
	bad := map[Kind]string{
		ACME:   "* = $0801\n  lda #1\n  sta BORDR\n  rts\n",
		Tass64: "* = $0801\n  lda #1\n  sta BORDR\n  rts\n",
		CA65:   ".segment \"CODE\"\n  lda #1\n  sta $d020\n  bad\n",
		DASM:   "  processor 6502\n  org $0801\n  lda #1\n  sta BORDR\n  rts\n",
	}
	badLine := map[Kind]int{ACME: 3, Tass64: 3, CA65: 4, DASM: 4}
	for _, kind := range []Kind{ACME, Tass64, CA65, DASM} {
		a, _ := ByKind(kind)
		if checkPrograms(kind, p) != nil {
			t.Run(string(kind), func(t *testing.T) { t.Skipf("%s is not installed", kind) })
			continue
		}
		t.Run(string(kind), func(t *testing.T) {
			if kind == DASM {
				t.Log("DASM adapter is not verified against the real tool in CI")
			}
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(root, "src", "main.s")
			req := Request{
				Root: root, Sources: []string{src}, Output: filepath.Join(root, "build", "main.prg"),
				Defines: map[string]int64{"DEBUG": 1}, DebugInfo: true, FoldCase: foldCase(),
			}
			m := NewMapper(root, filepath.Join(root, "src"), foldCase())
			if err := os.WriteFile(src, []byte(good[kind]), 0o644); err != nil {
				t.Fatal(err)
			}
			plan, err := a.Plan(req, p)
			if err != nil {
				t.Fatal(err)
			}
			res, err := Run(context.Background(), plan, RunOptions{})
			if err != nil || !res.OK {
				t.Fatalf("good source failed: %v\n%s", err, res.Output())
			}
			prg, err := os.ReadFile(plan.Artifacts.PRG)
			if err != nil || len(prg) < 3 {
				t.Fatalf("no prg: %v", err)
			}
			if kind != DASM && (prg[0] != 0x01 || prg[1] != 0x08) {
				t.Errorf("load address %02x%02x", prg[1], prg[0])
			}
			if plan.Artifacts.Labels != "" {
				if _, err := os.Stat(plan.Artifacts.Labels); err != nil {
					t.Errorf("labels not written: %v", err)
				}
			}
			if ds := Diagnostics(a, res, m); len(countSev(ds, Error)) != 0 {
				t.Errorf("errors on a good source: %v", ds)
			}

			if err := os.WriteFile(src, []byte(bad[kind]), 0o644); err != nil {
				t.Fatal(err)
			}
			res, err = Run(context.Background(), plan, RunOptions{})
			if err != nil || res.OK {
				t.Fatalf("bad source: err=%v ok=%v", err, res.OK)
			}
			ds := countSev(Diagnostics(a, res, m), Error)
			if len(ds) == 0 {
				t.Fatalf("no diagnostic parsed from:\n%s", res.Output())
			}
			if ds[0].File != "src/main.s" || ds[0].Line != badLine[kind] {
				t.Errorf("diagnostic %v, want src/main.s:%d\n%s", ds[0], badLine[kind], res.Output())
			}
		})
	}
}

func countSev(ds []Diagnostic, s Severity) []Diagnostic {
	var out []Diagnostic
	for _, d := range ds {
		if d.Severity == s {
			out = append(out, d)
		}
	}
	return out
}
