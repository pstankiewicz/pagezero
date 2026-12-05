package toolchain

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func cRequest(root string) Request {
	return Request{
		Root: root,
		Sources: []string{
			filepath.Join(root, "src", "main.c"),
			filepath.Join(root, "src", "irq.s"),
			filepath.Join(root, "src", "util.c"),
		},
		Output:      filepath.Join(root, "build", "game.prg"),
		Defines:     map[string]int64{"ZED": 2, "ALPHA": -1},
		DebugInfo:   true,
		IncludeDirs: []string{filepath.Join(root, "inc")},
	}
}

func cPrograms(root string) Programs {
	bin := func(n string) string { return filepath.Join(root, "bin", n) }
	return Programs{
		CC65: bin("cc65"), Ca65: bin("ca65"), Ld65: bin("ld65"), CC65Home: filepath.Join(root, "cc65"),
		Oscar64: bin("oscar64"), LLVMMOS: bin("mos-c64-clang"),
	}
}

func argString(c Command) string { return strings.Join(c.Args, " ") }

func TestCC65Plan(t *testing.T) {
	root := t.TempDir()
	p := cPrograms(root)
	req := cRequest(root)
	plan, err := cc65Adapter{}.Plan(req, p)
	if err != nil {
		t.Fatal(err)
	}
	// cc65 for both C files, then ca65 for the three, then ld65
	var tools []string
	for _, s := range plan.Steps {
		tools = append(tools, s.Tool)
	}
	if got := strings.Join(tools, ","); got != "cc65,cc65,ca65,ca65,ca65,ld65" {
		t.Fatalf("steps %s", got)
	}
	gen := filepath.Join(root, "build", "game.gen")
	if len(plan.Artifacts.Asm) != 2 || plan.Artifacts.Asm[0] != filepath.Join(gen, "main.s") || plan.Artifacts.Asm[1] != filepath.Join(gen, "util.s") {
		t.Fatalf("generated assembly: %v", plan.Artifacts.Asm)
	}
	cc := argString(plan.Steps[0])
	for _, want := range []string{"-t c64", "-g", "-O ", "-I " + filepath.Join(root, "inc"), "-I " + filepath.Join(root, "cc65", "include"), "-D ALPHA=-1 -D ZED=2", "-o " + filepath.Join(gen, "main.s")} {
		if !strings.Contains(cc, want) {
			t.Errorf("cc65 args lack %q: %s", want, cc)
		}
	}
	if !strings.HasSuffix(cc, req.Sources[0]) {
		t.Errorf("cc65 does not end with the source: %s", cc)
	}
	// the assembler step of the generated file depends on the compile steps
	if !plan.Steps[2].NeedsPrevious || plan.Steps[3].NeedsPrevious || !plan.Steps[4].NeedsPrevious || !plan.Steps[5].NeedsPrevious {
		t.Errorf("NeedsPrevious: %v %v %v %v", plan.Steps[2].NeedsPrevious, plan.Steps[3].NeedsPrevious, plan.Steps[4].NeedsPrevious, plan.Steps[5].NeedsPrevious)
	}
	if !strings.HasSuffix(argString(plan.Steps[3]), req.Sources[1]) || strings.Contains(argString(plan.Steps[3]), ".gen") {
		t.Errorf("the assembly file is assembled directly: %s", argString(plan.Steps[3]))
	}
	link := argString(plan.Steps[5])
	if !strings.Contains(link, "--dbgfile "+plan.Artifacts.DebugInfo) || !strings.HasSuffix(link, "c64.lib") || !strings.Contains(link, "-t c64") {
		t.Errorf("ld65 args: %s", link)
	}
	var objs []string
	for _, a := range plan.Steps[5].Args {
		if strings.HasSuffix(a, ".o") {
			objs = append(objs, filepath.Base(a))
		}
	}
	if strings.Join(objs, ",") != "main.o,irq.o,util.o" {
		t.Errorf("link order: %v", objs)
	}

	// optimisation levels and release builds
	req.Optimize, req.DebugInfo = OptNone, false
	plan, _ = cc65Adapter{}.Plan(req, p)
	if cc = argString(plan.Steps[0]); strings.Contains(cc, "-O") || strings.Contains(cc, "-g") || plan.Artifacts.DebugInfo != "" {
		t.Errorf("none/release: %s", cc)
	}
	req.Optimize = OptSpeed
	plan, _ = cc65Adapter{}.Plan(req, p)
	if cc = argString(plan.Steps[0]); !strings.Contains(cc, "-O -Oi -Or -Os") {
		t.Errorf("speed: %s", cc)
	}

	// C++ is not cc65's
	req.Sources = []string{filepath.Join(root, "a.cpp")}
	if _, err := (cc65Adapter{}).Plan(req, p); err == nil {
		t.Error("cc65 planned a C++ file")
	}
	// missing pieces
	p2 := p
	p2.Ld65 = ""
	if _, err := (cc65Adapter{}).Plan(cRequest(root), p2); err == nil {
		t.Error("planned without ld65")
	}
}

func TestLLVMMOSPlan(t *testing.T) {
	root := t.TempDir()
	p := cPrograms(root)
	req := cRequest(root)
	plan, err := llvmAdapter{}.Plan(req, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 3 {
		t.Fatalf("steps: %d", len(plan.Steps))
	}
	main := plan.Steps[0]
	if main.Path != p.LLVMMOS || main.NeedsPrevious {
		t.Errorf("main step: %+v", main)
	}
	a := argString(main)
	for _, want := range []string{"-O2", "-g", "-I " + filepath.Join(root, "inc"), "-DALPHA=-1 -DZED=2", "-o " + req.Output, req.Sources[1]} {
		if !strings.Contains(a, want) {
			t.Errorf("args lack %q: %s", want, a)
		}
	}
	if plan.Artifacts.ELF != req.Output+".elf" {
		t.Errorf("ELF: %s", plan.Artifacts.ELF)
	}
	// the -S steps run only after a good build, one per C file
	for i, name := range []string{"main.s", "util.s"} {
		s := plan.Steps[i+1]
		if !s.NeedsPrevious || !strings.Contains(argString(s), "-S") || !strings.Contains(argString(s), filepath.Join(root, "build", "game.gen", name)) {
			t.Errorf("-S step %d: %+v", i, s)
		}
	}
	if len(plan.Artifacts.Asm) != 2 {
		t.Errorf("Asm: %v", plan.Artifacts.Asm)
	}

	req.DebugInfo, req.Optimize = false, OptSize
	plan, _ = llvmAdapter{}.Plan(req, p)
	if a = argString(plan.Steps[0]); strings.Contains(a, "-g") || !strings.Contains(a, "-Os") {
		t.Errorf("size/release: %s", a)
	}

	// C++ needs the ++ driver next to the C one
	req.Sources = []string{filepath.Join(root, "a.cpp")}
	if _, err := (llvmAdapter{}).Plan(req, p); err == nil {
		t.Error("planned C++ without the C++ driver")
	}
	if err := os.MkdirAll(filepath.Join(root, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "bin", "mos-c64-clang++")
	if err := os.WriteFile(want, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	plan, err = llvmAdapter{}.Plan(req, p)
	if err != nil || plan.Steps[0].Path != want {
		t.Errorf("C++ driver: %v %v", err, plan.Steps)
	}
}

func TestOscar64Plan(t *testing.T) {
	root := t.TempDir()
	p := cPrograms(root)
	req := cRequest(root)
	req.Sources = []string{filepath.Join(root, "src", "main.c"), filepath.Join(root, "src", "util.c")}
	plan, err := oscar64Adapter{}.Plan(req, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 1 {
		t.Fatalf("steps: %d", len(plan.Steps))
	}
	s := plan.Steps[0]
	if s.Dir != filepath.Join(root, "src") {
		t.Errorf("dir %s", s.Dir)
	}
	// paths are short: relative to the working directory
	out := filepath.Join("..", "build", "game.prg")
	for _, want := range []string{"-tm=c64", "-tf=prg", "-o=" + out, "-O1", "-g", "-i=" + filepath.Join("..", "inc"), "-dALPHA=-1", "-dZED=2", "main.c", "util.c"} {
		if !strings.Contains(" "+argString(s)+" ", want) {
			t.Errorf("args lack %q: %s", want, argString(s))
		}
	}
	base := filepath.Join(root, "build", "game.")
	a := plan.Artifacts
	if a.PRG != base+"prg" || a.Labels != base+"lbl" || a.Map != base+"map" || a.DebugInfo != base+"dbj" || len(a.Asm) != 1 || a.Asm[0] != base+"asm" {
		t.Errorf("artifacts: %+v", a)
	}
	req.DebugInfo, req.Optimize = false, OptSpeed
	plan, _ = oscar64Adapter{}.Plan(req, p)
	if args := argString(plan.Steps[0]); strings.Contains(args, "-g") || !strings.Contains(args, "-O3") || plan.Artifacts.DebugInfo != "" {
		t.Errorf("speed/release: %s", args)
	}
	// assembly files are not oscar64's
	if _, err := (oscar64Adapter{}).Plan(cRequest(root), p); err == nil || !strings.Contains(err.Error(), "irq.s") {
		t.Errorf("assembly file accepted: %v", err)
	}
	// its path buffers hold 200 bytes
	long := req
	long.Output = filepath.Join(root, strings.Repeat("d", 120), strings.Repeat("e", 100), "game.prg")
	long.Sources = []string{filepath.Join(root, "main.c")}
	if _, err := (oscar64Adapter{}).Plan(long, p); err == nil {
		t.Error("a path over oscar64's buffer size was accepted")
	}
}

func TestCompilerPlansRefuseHostileInput(t *testing.T) {
	root := t.TempDir()
	p := cPrograms(root)
	for _, a := range Compilers() {
		req := cRequest(root)
		req.Sources = []string{filepath.Join(root, "src", "main.c")}
		if _, err := a.Plan(req, p); err != nil {
			t.Fatalf("%s: %v", a.Kind(), err)
		}
		bad := req
		bad.Defines = map[string]int64{"X;rm -rf": 1}
		if _, err := a.Plan(bad, p); err == nil {
			t.Errorf("%s: accepted a bad define", a.Kind())
		}
		bad = req
		bad.Sources = []string{filepath.Join(root, "-evil.c")}
		if _, err := a.Plan(bad, p); err == nil {
			t.Errorf("%s: accepted an option-like source", a.Kind())
		}
		bad = req
		bad.Sources = []string{filepath.Join(root, "main.h")}
		if _, err := a.Plan(bad, p); err == nil {
			t.Errorf("%s: accepted a header as a source", a.Kind())
		}
		bad = req
		bad.IncludeDirs = []string{"inc"}
		if _, err := a.Plan(bad, p); err == nil {
			t.Errorf("%s: accepted a relative include folder", a.Kind())
		}
		bad = req
		bad.Machine = "c128"
		if _, err := a.Plan(bad, p); err == nil {
			t.Errorf("%s: accepted another machine", a.Kind())
		}
		if _, err := a.Plan(req, Programs{}); err == nil {
			t.Errorf("%s: planned without a program", a.Kind())
		}
	}
	if k, ok := ParseCompiler("oscar64"); !ok || k != Oscar64 {
		t.Error("ParseCompiler")
	}
	if _, ok := ParseCompiler("acme"); ok {
		t.Error("an assembler is not a compiler")
	}
	if _, ok := ParseKind("cc65"); ok {
		t.Error("a compiler is not an assembler")
	}
	if got := AvailableCompilers(Programs{Oscar64: "/x"}); len(got) != 1 || got[0] != Oscar64 {
		t.Errorf("available: %v", got)
	}
}

// Messages with Windows paths and CRLF line ends, as the compilers print them
// on Windows. The project is on another drive in these lines, so the file
// cannot be mapped into it; the position must still be read right and the
// name kept in the message.
func TestCompilerMessagesWithWindowsPaths(t *testing.T) {
	root := t.TempDir()
	m := NewMapper(root, root, true)
	cases := []struct {
		kind    Kind
		text    string
		line    int
		col     int
		message string
	}{
		{CC65, `C:\proj\src\main.c(5): Error: Expression expected`, 5, 0, "Expression expected"},
		{LLVMMOS, `C:\proj\src\main.c:5:9: error: expected ';' after expression`, 5, 9, "expected ';' after expression"},
		{Oscar64, `C:\proj\src\main.c(5, 9) : error 3002: Undefined identifier 'x'`, 5, 9, "Undefined identifier 'x'"},
	}
	for _, c := range cases {
		a, _ := CompilerByKind(c.kind)
		for _, nl := range []string{"\n", "\r\n"} {
			ds := a.Parse(string(c.kind), c.text+nl+"next line"+nl, m)
			if len(ds) != 1 {
				t.Errorf("%s: %d diagnostics from %q", c.kind, len(ds), c.text)
				continue
			}
			d := ds[0]
			if d.Severity != Error || !strings.Contains(d.Message, c.message) {
				t.Errorf("%s: %+v", c.kind, d)
			}
			if runtime.GOOS == "windows" {
				// not under the project: the position moves into the message
				if d.File != "" || !strings.Contains(d.Message, "main.c:5") {
					t.Errorf("%s: %+v", c.kind, d)
				}
			} else if d.File != "" && (d.Line != c.line || d.Col != c.col) {
				t.Errorf("%s: position %d:%d, want %d:%d (%+v)", c.kind, d.Line, d.Col, c.line, c.col, d)
			}
		}
	}
}

// lld names the place of an undefined symbol as "base.c:4 (full path:4)"; the
// full path is the one that counts, also with a drive letter and CRLF.
func TestLLDReferencedByUsesFullPath(t *testing.T) {
	for in, want := range map[string]string{
		`link.c:4 (/work/proj/src/link.c:4)`:   `/work/proj/src/link.c:4`,
		`link.c:4 (C:\work\proj\src\link.c:4)`: `C:\work\proj\src\link.c:4`,
		`src/other.c:3`:                        `src/other.c:3`,
		`a.c:1 (`:                              `a.c:1 (`,
		`x.c:2 (/p/a (1).c:2)`:                 `/p/a (1).c:2`,
		``:                                     ``,
		`(`:                                    `(`,
	} {
		if got := lldPlace(in); got != want {
			t.Errorf("lldPlace(%q) = %q, want %q", in, got, want)
		}
	}
	root := t.TempDir()
	m := NewMapper(root, root, true)
	a, _ := CompilerByKind(LLVMMOS)
	text := "ld.lld: error: undefined symbol: nolink\r\n>>> referenced by link.c:4 (" + filepath.Join(root, "src", "link.c") + ":4)\r\n>>>               out.prg.lto.o:(main)\r\n"
	ds := a.Parse("llvm-mos", text, m)
	if len(ds) != 1 || ds[0].File != "src/link.c" || ds[0].Line != 4 {
		t.Errorf("diagnostics: %+v", ds)
	}
}

func TestClassifySource(t *testing.T) {
	for name, want := range map[string]SourceType{
		"a.c": SrcC, "A.C": SrcC, "a.cpp": SrcCXX, "a.cc": SrcCXX, "a.s": SrcAsm, "a.asm": SrcAsm, "a.a65": SrcAsm,
		"a.h": SrcOther, "a": SrcOther, "a.bas": SrcOther,
	} {
		if got := ClassifySource(name); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}
