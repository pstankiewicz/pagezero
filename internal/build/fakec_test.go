package build

// End-to-end tests of the llvm-mos and oscar64 paths of the build with the
// test binary standing in for the compilers, because neither is installed
// where this was written. The fakes write what the real tools are documented
// to write (see debuginfo/elftest and debuginfo/testdata/oscar64): the PRG,
// the ELF file next to it (llvm-mos), the .asm, .lbl, .map and .dbj files
// (oscar64), and a warning on stderr in each tool's message format. These
// tests prove the wiring (command line, artifacts, message mapping, debug
// info loading), not the tools' real behaviour.

import (
	"context"
	"os"
	"pagezero/internal/testenv"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/debuginfo/elftest"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

const fakeEnv = "PAGEZERO_FAKE_COMPILER"

var fakePRG = []byte{0x01, 0x08, 0x0b, 0x08, 0x0a, 0x00, 0x9e, '2', '0', '6', '1', 0, 0, 0, 0xea, 0x60}

func TestMain(m *testing.M) {
	if mode := os.Getenv(fakeEnv); mode != "" {
		os.Exit(runFakeC(mode, os.Args[1:]))
	}
	testenv.Exit(m.Run())
}

func writeFake(path string, data []byte) {
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, data, 0o644)
}

func runFakeC(mode string, args []string) int {
	switch mode {
	case "pack":
		return runFakePack(args)
	case "spin":
		return runFakeSpin(args)
	case "cc65":
		// cc65 on one C file: the messages name the file as given, and a header.
		var out string
		for i, a := range args {
			if a == "-o" && i+1 < len(args) {
				out = args[i+1]
			}
		}
		src := args[len(args)-1]
		os.Stderr.WriteString(src + "(5): Warning: Constant is long\n/usr/include/x.h(1): Error: elsewhere\n")
		writeFake(out, []byte("; generated\n"))
		return 0
	case "llvm":
		var out string
		asm := false
		for i, a := range args {
			if a == "-o" && i+1 < len(args) {
				out = args[i+1]
			}
			if a == "-S" {
				asm = true
			}
		}
		if os.Getenv("FAKE_FAIL") != "" {
			os.Stderr.WriteString("main.c:3:5: error: use of undeclared identifier 'foo'\n    3 |     foo();\n      |     ^\n")
			return 1
		}
		if asm {
			writeFake(out, []byte("\t.text\n\t.globl\tmain\nmain:\n\trts\n"))
			return 0
		}
		os.Stderr.WriteString("main.c:9:3: warning: unused variable 'u' [-Wunused-variable]\n")
		writeFake(out, fakePRG)
		if os.Getenv("FAKE_NOELF") == "" {
			writeFake(out+".elf", elftest.File(os.Getenv("FAKE_COMPDIR"), true))
		}
		return 0
	case "oscar":
		var out string
		for _, a := range args {
			if v, ok := strings.CutPrefix(a, "-o="); ok {
				out = v
			}
		}
		if os.Getenv("FAKE_FAIL") != "" {
			os.Stderr.WriteString("main.c(3, 5) : error 3002: Undefined identifier 'foo'\n")
			return 20
		}
		os.Stderr.WriteString("main.c(9, 3) : warning 3015: Unused variable 'u'\n")
		b := strings.TrimSuffix(out, filepath.Ext(out))
		writeFake(b+".prg", fakePRG)
		writeFake(b+".asm", []byte("; Compiled with oscar64\n"))
		writeFake(b+".map", []byte("map\n"))
		writeFake(b+".lbl", []byte("al 080d .main\nal 0834 .bump\n"))
		if os.Getenv("FAKE_NODBJ") == "" {
			data, _ := os.ReadFile(os.Getenv("FAKE_DBJ"))
			writeFake(b+".dbj", data)
		}
		return 0
	}
	return 2
}

func fakePrograms(t *testing.T, mode string) toolchain.Programs {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeEnv, mode)
	return toolchain.Programs{LLVMMOS: exe, Oscar64: exe}
}

func TestBuildLLVMMOSWithFakeCompiler(t *testing.T) {
	p := newProject(t, "[[targets]]\nlanguage = \"c\"\ncompiler = \"llvm-mos\"\nsources = [\"src/main.c\", \"src/irq.s\"]\n",
		map[string]string{"src/main.c": "int main(void){return 0;}\n", "src/irq.s": "rts\n"})
	progs := fakePrograms(t, "llvm")
	t.Setenv("FAKE_COMPDIR", filepath.ToSlash(p.Root))
	res, err := Build(context.Background(), p, "main", Options{Programs: &progs})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Tool != "llvm-mos" || res.LoadAddress != 0x0801 {
		t.Fatalf("result: %+v\n%s", res, res.ToolOutput)
	}
	// the warning is mapped into the project
	if len(res.Diagnostics) != 1 || res.Diagnostics[0].File != "src/main.c" || res.Diagnostics[0].Line != 9 || res.Diagnostics[0].Col != 3 || res.Diagnostics[0].Severity != toolchain.Warning {
		t.Errorf("diagnostics: %+v", res.Diagnostics)
	}
	// generated assembly for the C file only, kept in the build folder
	if len(res.Artifacts.Asm) != 1 || !strings.HasSuffix(filepath.ToSlash(res.Artifacts.Asm[0]), "build/main.gen/main.s") {
		t.Fatalf("generated assembly: %v", res.Artifacts.Asm)
	}
	if data, err := os.ReadFile(res.Artifacts.Asm[0]); err != nil || !strings.Contains(string(data), "main:") {
		t.Errorf("assembly file: %v %q", err, data)
	}
	// the line table of the ELF is the line map
	in := res.Debug
	if in == nil || len(in.Warnings) != 0 {
		t.Fatalf("debug info: %+v", in)
	}
	if rs := in.AddrsOf("src/main.c", 11); len(rs) != 1 || rs[0].Start != 0x0816 {
		t.Errorf("src/main.c:11: %v (files %v)", rs, in.Files())
	}
	if l, ok := in.LineAt(0x083A); !ok || l.File != "src/main.c" || l.Line != 5 {
		t.Errorf("LineAt 083A: %+v %v", l, ok)
	}
	if f, ok := in.FunctionAt(0x0840); !ok || f.Name != "bump" {
		t.Errorf("FunctionAt: %+v", f)
	}
	if res.Artifacts.ELF == "" || !strings.HasSuffix(res.Artifacts.ELF, "main.prg.elf") {
		t.Errorf("ELF: %q", res.Artifacts.ELF)
	}
}

func TestBuildLLVMMOSFailureAndMissingELF(t *testing.T) {
	p := newProject(t, "[[targets]]\nlanguage = \"c\"\ncompiler = \"llvm-mos\"\nsources = [\"src/main.c\"]\n",
		map[string]string{"src/main.c": "int main(void){foo();}\n"})
	progs := fakePrograms(t, "llvm")
	t.Setenv("FAKE_FAIL", "1")
	res, err := Build(context.Background(), p, "main", Options{Programs: &progs})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.Output != "" || res.Debug != nil || len(res.Diagnostics) != 1 || res.Diagnostics[0].Line != 3 || res.Diagnostics[0].Severity != toolchain.Error {
		t.Fatalf("result: %+v", res)
	}
	// no -S step after a failed compile: the diagnostic is not doubled
	if len(res.Artifacts.Asm) != 1 {
		t.Errorf("Asm: %v", res.Artifacts.Asm)
	}
	if _, err := os.Stat(res.Artifacts.Asm[0]); err == nil {
		t.Error("assembly written by a skipped step")
	}

	// a good build that leaves no ELF file: a warning, not a failure
	t.Setenv("FAKE_FAIL", "")
	t.Setenv("FAKE_NOELF", "1")
	res, err = Build(context.Background(), p, "main", Options{Programs: &progs})
	if err != nil || !res.OK {
		t.Fatalf("no ELF: %v %+v", err, res)
	}
	if res.Debug == nil || res.Debug.NumLines() != 0 || len(res.Debug.Warnings) != 1 || !strings.Contains(res.Debug.Warnings[0], "ELF") {
		t.Errorf("no ELF: %+v", res.Debug)
	}
	if res.Artifacts.ELF != "" {
		t.Errorf("ELF %q", res.Artifacts.ELF)
	}
}

func TestBuildOscar64WithFakeCompiler(t *testing.T) {
	p := newProject(t, "[[targets]]\nlanguage = \"c\"\ncompiler = \"oscar64\"\noptimize = \"speed\"\nsources = [\"src/main.c\"]\n[profiles.debug]\ndefines = { LEVEL = 2 }\n",
		map[string]string{"src/main.c": "int main(void){return 0;}\n"})
	progs := fakePrograms(t, "oscar")
	// the .dbj names sources the way oscar64 was called: relative to src/
	dbj := strings.ReplaceAll(readFixture(t, "../debuginfo/testdata/oscar64/hello.dbj"), `"src/main.c"`, `"main.c"`)
	dbj = strings.ReplaceAll(dbj, `"other/outside.c"`, `"../other/outside.c"`)
	dbjPath := filepath.Join(t.TempDir(), "hello.dbj")
	if err := os.WriteFile(dbjPath, []byte(dbj), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_DBJ", dbjPath)
	res, err := Build(context.Background(), p, "main", Options{Programs: &progs})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Tool != "oscar64" || res.LoadAddress != 0x0801 {
		t.Fatalf("result: %+v\n%s", res, res.ToolOutput)
	}
	if len(res.Diagnostics) != 1 || res.Diagnostics[0].File != "src/main.c" || res.Diagnostics[0].Line != 9 || res.Diagnostics[0].Severity != toolchain.Warning {
		t.Errorf("diagnostics: %+v", res.Diagnostics)
	}
	if len(res.Artifacts.Asm) != 1 || !strings.HasSuffix(filepath.ToSlash(res.Artifacts.Asm[0]), "build/main.asm") {
		t.Errorf("listing: %v", res.Artifacts.Asm)
	}
	in := res.Debug
	if in == nil || len(in.Warnings) != 0 {
		t.Fatalf("debug info: %+v", in)
	}
	if rs := in.AddrsOf("src/main.c", 11); len(rs) != 1 || rs[0].Start != 0x0816 {
		t.Errorf("src/main.c:11: %v (files %v)", rs, in.Files())
	}
	if len(in.Functions) != 2 || len(in.LocalsOf("main")) != 2 {
		t.Errorf("functions %v, locals of main %v", in.Functions, in.LocalsOf("main"))
	}

	// a release build has no .dbj: the labels come from the VICE file
	res, err = Build(context.Background(), p, "main", Options{Programs: &progs, Profile: "release", Settings: settings.Default()})
	if err != nil || !res.OK {
		t.Fatalf("release: %v %+v", err, res)
	}
	if res.Artifacts.DebugInfo != "" || res.Debug == nil || res.Debug.NumLines() != 0 {
		t.Fatalf("release artifacts: %+v", res.Artifacts)
	}
	if s, ok := res.Debug.Lookup("bump"); !ok || s.Addr != 0x0834 {
		t.Errorf("label bump: %+v %v", s, ok)
	}

	// a failing compile
	t.Setenv("FAKE_FAIL", "1")
	res, err = Build(context.Background(), p, "main", Options{Programs: &progs})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || len(res.Diagnostics) != 1 || res.Diagnostics[0].Line != 3 || res.Diagnostics[0].Severity != toolchain.Error || res.Diagnostics[0].File != "src/main.c" {
		t.Fatalf("failed build: %+v", res)
	}
}

func readFixture(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.FromSlash(rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestBuildOscar64RefusesAssemblyFiles(t *testing.T) {
	p := newProject(t, "[[targets]]\nlanguage = \"c\"\ncompiler = \"oscar64\"\nsources = [\"main.c\", \"x.s\"]\n",
		map[string]string{"main.c": "int main(void){return 0;}\n", "x.s": "rts\n"})
	progs := fakePrograms(t, "oscar")
	_, err := Build(context.Background(), p, "main", Options{Programs: &progs})
	if err == nil || !strings.Contains(err.Error(), "x.s") {
		t.Fatalf("assembly file with oscar64: %v", err)
	}
}

func TestResolveCompilerPrograms(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	s := settings.Default()
	s.Tools.Oscar64, s.Tools.LLVMMOS, s.Tools.CC65 = exe, exe, exe
	got := ResolvePrograms(s)
	if got.Oscar64 != exe || got.LLVMMOS != exe || got.CC65 != exe {
		t.Errorf("programs: %+v", got)
	}
	s.Tools.Oscar64 = filepath.Join(t.TempDir(), "missing")
	s.Tools.LLVMMOS = "relative/dir/clang"
	got = ResolvePrograms(s)
	if got.Oscar64 != "" || got.LLVMMOS != "" {
		t.Errorf("a missing or relative program was accepted: %+v", got)
	}
}
