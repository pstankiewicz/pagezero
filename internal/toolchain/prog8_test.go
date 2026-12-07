package toolchain

// Fixtures here are written by hand from the formats found in Prog8's source
// (ErrorReporter.kt and Position.toClickableStr: "ERROR <file URI or
// path>:<line>:<col>: <text>", errors on stderr, warnings on stdout; colours
// unless -plaintext). prog8c itself was not run to make them.

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func p8Mapper() Mapper {
	if runtime.GOOS == "windows" {
		return Mapper{Root: `C:\proj`, Dir: `C:\proj\build\main.prog8`, Fold: true}
	}
	return Mapper{Root: "/proj", Dir: "/proj/build/main.prog8"}
}

func TestProg8ParseMessages(t *testing.T) {
	root := "/proj"
	uri := "file:///proj/src/main.p8"
	if runtime.GOOS == "windows" {
		root = `C:\proj`
		uri = "file:///C:/proj/src/main.p8"
	}
	_ = root
	out := strings.Join([]string{
		"Prog8 compiler v12.0 by Irmen de Jong",
		"\x1b[90m" + uri + ":12:5: \x1b[91m" + "ERROR undefined symbol: foo", // colour codes in odd places must not break it
		"ERROR " + uri + ":12:5: undefined symbol: foo",
		"WARN  " + uri + ":3:1: unused variable: x",
		"INFO  " + uri + ":4:2: something",
		"ERROR library:/prog8lib/c64/textio.p8:40:3: bad thing",
		"ERROR file:///other/place/x.p8:1:1: outside",
		"ERROR something without a position",
		"File not found: lib/missing.p8",
		"Error in codegeneration or assembler",
	}, "\r\n")
	ds := Prog8Parse("prog8c", out, p8Mapper())
	type want struct {
		file string
		line int
		col  int
		sev  Severity
		msg  string
	}
	wants := []want{
		{"src/main.p8", 12, 5, Error, "undefined symbol: foo"},
		{"src/main.p8", 3, 1, Warning, "unused variable: x"},
		{"src/main.p8", 4, 2, Info, "something"},
		{"", 0, 0, Error, "textio.p8:40: bad thing"},
		{"", 0, 0, Error, "x.p8:1: outside"},
		{"", 0, 0, Error, "something without a position"},
		{"", 0, 0, Error, "File not found: lib/missing.p8"},
	}
	if len(ds) != len(wants) {
		t.Fatalf("%d diagnostics, want %d: %+v", len(ds), len(wants), ds)
	}
	for i, w := range wants {
		d := ds[i]
		if d.File != w.file || d.Line != w.line || d.Col != w.col || d.Severity != w.sev || d.Message != w.msg || d.Tool != "prog8c" {
			t.Errorf("%d: got %+v, want %+v", i, d, w)
		}
	}
}

func TestProg8ParseColoured(t *testing.T) {
	uri := "file:///proj/src/main.p8"
	if runtime.GOOS == "windows" {
		uri = "file:///C:/proj/src/main.p8"
	}
	out := "\x1b[91mERROR \x1b[90m" + uri + ":7:9: \x1b[0mbad\n"
	// The reporter prints the level, then the position, then the text.
	ds := Prog8Parse("prog8c", out, p8Mapper())
	if len(ds) != 1 || ds[0].File != "src/main.p8" || ds[0].Line != 7 || ds[0].Col != 9 || ds[0].Message != "bad" {
		t.Errorf("%+v", ds)
	}
}

func TestProg8ParseEncodedAndWindowsPaths(t *testing.T) {
	cases := map[string]string{
		"file:///proj/my%20dir/a.p8":      "/proj/my dir/a.p8",
		"file:///C:/proj/a.p8":            "C:/proj/a.p8",
		`C:\proj\a.p8`:                    `C:\proj\a.p8`,
		"/proj/a.p8":                      "/proj/a.p8",
		"file:///proj/bad%zzescape/a.p8":  "/proj/bad%zzescape/a.p8",
		"library:/prog8lib/c64/textio.p8": "library:/prog8lib/c64/textio.p8",
	}
	for in, want := range cases {
		if got := prog8File(in); got != want {
			t.Errorf("prog8File(%q) = %q, want %q", in, got, want)
		}
	}
	f, line, col, text := prog8Location(`C:\proj\a.p8:3:4: msg here`)
	if f != `C:\proj\a.p8` || line != 3 || col != 4 || text != "msg here" {
		t.Errorf("windows: %q %d %d %q", f, line, col, text)
	}
}

func TestProg8Parse64tassOnGeneratedAsm(t *testing.T) {
	asm := "/proj/build/main.prog8/main.asm"
	if runtime.GOOS == "windows" {
		asm = `C:\proj\build\main.prog8\main.asm`
	}
	out := asm + ":19:7: error: not defined 'nothere'\r\n" + asm + ":20:1: warning: unused thing\n"
	ds := Prog8Parse("prog8c", out, p8Mapper())
	if len(ds) != 2 {
		t.Fatalf("%+v", ds)
	}
	if ds[0].File != "build/main.prog8/main.asm" || ds[0].Line != 19 || ds[0].Col != 7 || ds[0].Severity != Error || ds[0].Tool != "64tass" {
		t.Errorf("%+v", ds[0])
	}
	if ds[1].Severity != Warning {
		t.Errorf("%+v", ds[1])
	}
}

func TestProg8ParseIgnoresMapStepAndBoundsOutput(t *testing.T) {
	if ds := Prog8Parse(Prog8MapTool, "ERROR /proj/a.p8:1:1: x\n", p8Mapper()); len(ds) != 0 {
		t.Errorf("map step parsed: %+v", ds)
	}
	var sb strings.Builder
	for i := 0; i < 5000; i++ {
		sb.WriteString("ERROR /proj/a.p8:1:1: boom\n")
	}
	sb.WriteString("ERROR " + strings.Repeat("x:", 100000) + "\n")
	sb.WriteString(strings.Repeat("\x1b[", 100000) + "\n")
	if ds := Prog8Parse("prog8c", sb.String(), p8Mapper()); len(ds) != maxDiagnostics {
		t.Errorf("%d diagnostics, want the cap %d", len(ds), maxDiagnostics)
	}
}

func TestPlanProg8(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src", "main.p8")
	out := filepath.Join(dir, "build", "main.prg")
	tools := Prog8Tools{Prog8c: filepath.Join(dir, "prog8c.jar"), Jar: true, Java: filepath.Join(dir, "java"), Tass64: filepath.Join(dir, "bin", "64tass")}
	plan, f, err := PlanProg8(Prog8Request{Source: src, Output: out, Args: []string{"-noopt"}}, tools)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 2 {
		t.Fatalf("%d steps", len(plan.Steps))
	}
	c := plan.Steps[0]
	got := strings.Join(c.Args, " ")
	want := "-jar " + tools.Prog8c + " -target c64 -out " + f.Dir + " -asmlist -noopt " + filepath.Base(src)
	if c.Path != tools.Java || got != want || c.Tool != "prog8c" {
		t.Errorf("step 1: %s %s", c.Path, got)
	}
	if len(c.Env) != 1 || !strings.HasPrefix(c.Env[0], "PATH="+filepath.Dir(tools.Tass64)+string(filepath.ListSeparator)) {
		t.Errorf("env: %v", c.Env)
	}
	r := plan.Steps[1]
	joined := strings.Join(r.Args, " ")
	for _, must := range []string{"--no-output", "--line-numbers", "--vice-labels", "--list=" + f.List, f.Asm} {
		if !strings.Contains(joined, must) {
			t.Errorf("step 2 lacks %q: %s", must, joined)
		}
	}
	if !r.NeedsPrevious || r.Path != tools.Tass64 || r.Tool != Prog8MapTool {
		t.Errorf("step 2: %+v", r)
	}
	if plan.Artifacts.GeneratedAsm != f.Asm || plan.Artifacts.Listing != f.List || plan.Artifacts.PRG != out {
		t.Errorf("artifacts: %+v", plan.Artifacts)
	}

	// A launcher is run directly.
	tools.Jar = false
	plan, _, err = PlanProg8(Prog8Request{Source: src, Output: out}, tools)
	if err != nil || plan.Steps[0].Path != tools.Prog8c || plan.Steps[0].Args[0] != "-target" {
		t.Errorf("launcher: %v %+v", err, plan.Steps)
	}
}

func TestPlanProg8Refuses(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "main.p8")
	out := filepath.Join(dir, "main.prg")
	tools := Prog8Tools{Prog8c: "/x/prog8c", Tass64: "/x/64tass"}
	for name, c := range map[string]struct {
		r Prog8Request
		t Prog8Tools
	}{
		"relative source":  {Prog8Request{Source: "main.p8", Output: out}, tools},
		"option source":    {Prog8Request{Source: filepath.Join(dir, "-x.p8"), Output: out}, tools},
		"unsafe flag":      {Prog8Request{Source: src, Output: out, Args: []string{"-emu"}}, tools},
		"path flag":        {Prog8Request{Source: src, Output: out, Args: []string{"-srcdirs", "/etc"}}, tools},
		"no 64tass":        {Prog8Request{Source: src, Output: out}, Prog8Tools{Prog8c: "/x/prog8c"}},
		"jar without java": {Prog8Request{Source: src, Output: out}, Prog8Tools{Prog8c: "/x/p.jar", Jar: true, Tass64: "/x/64tass"}},
	} {
		if _, _, err := PlanProg8(c.r, c.t); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestFinishProg8(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "main.p8")
	out := filepath.Join(dir, "build", "main.prg")
	f := Prog8Names(Prog8Request{Source: src, Output: out})
	if err := FinishProg8(f, out); err == nil {
		t.Error("no error for a missing program")
	}
}
