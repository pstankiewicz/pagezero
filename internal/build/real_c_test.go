package build

// Opt-in tests with the real oscar64 and llvm-mos. They are skipped unless
// PAGEZERO_C_TOOLS=1 is set, and each is skipped when its compiler is not
// found: the program is taken from PAGEZERO_OSCAR64 or PAGEZERO_LLVM_MOS (an
// absolute path), else from PATH.
//
//	PAGEZERO_C_TOOLS=1 PAGEZERO_OSCAR64=/path/oscar64 \
//	PAGEZERO_LLVM_MOS=/path/mos-c64-clang go test ./internal/build -run RealC -v
//
// Verified with oscar64 1.32.273 (built from source) and llvm-mos SDK 23.4.0
// (clang 24.0.0git), both on macOS arm64.

import (
	"context"
	"os"
	"strings"
	"testing"

	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// realCSettings returns settings naming the compiler of kind, or skips.
func realCSettings(t *testing.T, kind toolchain.Kind) settings.Settings {
	t.Helper()
	if os.Getenv("PAGEZERO_C_TOOLS") != "1" {
		t.Skip("set PAGEZERO_C_TOOLS=1 to run the tests with the real C compilers")
	}
	s := settings.Default()
	env, name := "PAGEZERO_OSCAR64", "oscar64"
	if kind == toolchain.LLVMMOS {
		env, name = "PAGEZERO_LLVM_MOS", "mos-c64-clang"
	}
	path, err := settings.Resolve(os.Getenv(env), name)
	if err != nil {
		t.Skipf("%s not found: %v", name, err)
	}
	if kind == toolchain.LLVMMOS {
		s.Tools.LLVMMOS = path
	} else {
		s.Tools.Oscar64 = path
	}
	return s
}

// The synthetic program of the real C tests: two C files and a header in a
// project folder of its own.
const (
	realCUtilH = "#ifndef UTIL_H\n#define UTIL_H\nint add(int a, int b);\n#endif\n"
	realCUtil  = "#include \"util.h\"\n\nint add(int a, int b)\n{\n\tint sum = a + b;\n\treturn sum;\n}\n"
	realCMainO = "#include <c64/vic.h>\n#include \"util.h\"\n\nint counter = 3;\n\nint main(void)\n{\n\tint local = add(counter, 4);\n\tvic.color_border = local;\n\tfor (;;) {\n\t\tvic.color_border++;\n\t}\n\treturn 0;\n}\n"
	realCMainL = "#include <c64.h>\n#include \"util.h\"\n\nint counter = 3;\n\nint main(void)\n{\n\tint local = add(counter, 4);\n\tVIC.bordercolor = local;\n\tfor (;;) {\n\t\tVIC.bordercolor++;\n\t}\n\treturn 0;\n}\n"
)

func realCToml(compiler string) string {
	return "name = \"creal\"\n[[targets]]\nname = \"main\"\nlanguage = \"c\"\ncompiler = \"" + compiler +
		"\"\noptimize = \"none\"\ninclude_dirs = [\"inc\"]\nsources = [\"src/main.c\", \"src/util.c\"]\n"
}

func realCBuild(t *testing.T, kind toolchain.Kind, compiler, mainC string) *Result {
	t.Helper()
	s := realCSettings(t, kind)
	p := newProject(t, realCToml(compiler), map[string]string{
		"src/main.c": mainC, "src/util.c": realCUtil, "inc/util.h": realCUtilH,
	})
	res, err := Build(context.Background(), p, "main", Options{Settings: s, Trusted: true, Profile: "debug"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("build failed: %+v\n%s", res.Diagnostics, res.ToolOutput)
	}
	if res.Debug == nil || len(res.Debug.Warnings) != 0 {
		t.Fatalf("debug info: %+v", res.Debug)
	}
	return res
}

// realCCheckLines checks that the C lines of main.c and util.c map to code
// of the right instructions of the built program.
func realCCheckLines(t *testing.T, res *Result, mainC string) {
	t.Helper()
	prg, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	if res.LoadAddress != 0x0801 {
		t.Errorf("load address %#04x", res.LoadAddress)
	}
	callLine := lineOf(t, mainC, "add(counter, 4)")
	got := res.Debug.AddrsOf("src/main.c", callLine)
	if len(got) == 0 {
		t.Fatalf("no code for src/main.c:%d (lines %v)", callLine, res.Debug.LineRanges())
	}
	// The call of add is a JSR to the address of the function.
	add, ok := res.Debug.Lookup("add")
	if !ok {
		t.Fatalf("no symbol add")
	}
	found := false
	for _, r := range got {
		for a := int(r.Start); a+2 < int(r.End); a++ {
			off := a - 0x0801 + 2
			if off >= 2 && off+2 < len(prg) && prg[off] == 0x20 && uint16(prg[off+1])|uint16(prg[off+2])<<8 == add.Addr {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("the code of src/main.c:%d has no JSR %04X; ranges %v", callLine, add.Addr, got)
	}
	// The C line of the sum is in util.c.
	sumLine := lineOf(t, realCUtil, "int sum")
	if len(res.Debug.AddrsOf("src/util.c", sumLine)) == 0 {
		t.Errorf("no code for src/util.c:%d", sumLine)
	}
	// An address inside add maps back to util.c.
	if loc, ok := res.Debug.LineAt(add.Addr); !ok || loc.File != "src/util.c" {
		t.Errorf("LineAt(add) = %+v, %v", loc, ok)
	}
	if f, ok := res.Debug.FunctionAt(add.Addr); !ok || f.Name != "add" {
		t.Errorf("FunctionAt(add) = %+v, %v", f, ok)
	}
}

func TestRealCOscar64(t *testing.T) {
	res := realCBuild(t, toolchain.Oscar64, "oscar64", realCMainO)
	if res.Tool != "oscar64" || res.Language != "c" {
		t.Errorf("tool %q language %q", res.Tool, res.Language)
	}
	realCCheckLines(t, res, realCMainO)
	for _, f := range []string{res.Artifacts.Labels, res.Artifacts.Map, res.Artifacts.DebugInfo} {
		if st, err := os.Stat(f); err != nil || st.Size() == 0 {
			t.Errorf("artifact %q: %v", f, err)
		}
	}
	if v, ok := res.Debug.Lookup("counter"); !ok || v.Addr == 0 {
		t.Errorf("counter: %+v %v", v, ok)
	}
	if !strings.HasSuffix(res.Artifacts.Asm[0], ".asm") {
		t.Errorf("asm artifact %v", res.Artifacts.Asm)
	}
	locals := res.Debug.LocalsOf("main")
	if len(locals) != 1 || locals[0].Name != "local" {
		t.Errorf("locals of main: %+v", locals)
	}
	for _, l := range res.Debug.LocalsOf("add") {
		t.Logf("local of add: %+v", l)
	}
}

func TestRealCLLVMMOS(t *testing.T) {
	res := realCBuild(t, toolchain.LLVMMOS, "llvm-mos", realCMainL)
	if res.Tool != "llvm-mos" || res.Language != "c" {
		t.Errorf("tool %q language %q", res.Tool, res.Language)
	}
	if res.Artifacts.ELF == "" {
		t.Error("no ELF artifact")
	}
	realCCheckLines(t, res, realCMainL)
	if len(res.Artifacts.Asm) != 2 {
		t.Errorf("asm artifacts %v", res.Artifacts.Asm)
	}
	for _, f := range res.Artifacts.Asm {
		if st, err := os.Stat(f); err != nil || st.Size() == 0 {
			t.Errorf("asm %q: %v", f, err)
		}
	}
	for _, l := range res.Debug.LocalsOf("main") {
		t.Logf("local of main: %+v", l)
	}
	for _, l := range res.Debug.LocalsOf("add") {
		t.Logf("local of add: %+v", l)
	}
}
