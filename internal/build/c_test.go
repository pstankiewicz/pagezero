package build

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// The C program of the integration tests: a C file calling an assembly
// function, so one build exercises cc65, ca65 and ld65 together.
const (
	cMain = `unsigned char counter;
int total = 5;

extern unsigned char xfn(void);

static void bump(unsigned char n)
{
    counter += n;
    total = total + n;
}

int main(void)
{
    unsigned char i;
    for (i = 0; i < 3; ++i) {
        bump(i);
    }
    counter = xfn();
    return 0;
}
`
	cAsm = `.export _xfn
.segment "CODE"
_xfn:
    lda #42
    ldx #0
    rts
`
	cToml = "name = \"cdemo\"\n[[targets]]\nname = \"main\"\nlanguage = \"c\"\ncompiler = \"cc65\"\nsources = [\"src/main.c\", \"src/x.s\"]\n"
)

func needCC65(t *testing.T) {
	t.Helper()
	for _, n := range []string{"cc65", "ca65", "ld65"} {
		needTool(t, n)
	}
	if ResolvePrograms(settings.Default()).CC65Home == "" {
		t.Skip("the cc65 data directory is not found")
	}
}

// lineOf returns the 1-based line of the first line containing text.
func lineOf(t *testing.T, src, text string) int {
	t.Helper()
	for i, l := range strings.Split(src, "\n") {
		if strings.Contains(l, text) {
			return i + 1
		}
	}
	t.Fatalf("no line with %q", text)
	return 0
}

func TestBuildCC65WithAsm(t *testing.T) {
	needCC65(t)
	p := newProject(t, cToml, map[string]string{"src/main.c": cMain, "src/x.s": cAsm})
	res, err := Build(context.Background(), p, "main", Options{Settings: settings.Default()})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Tool != "cc65" || res.Language != "c" {
		t.Fatalf("result: %+v\n%s", res, res.ToolOutput)
	}
	if res.LoadAddress != 0x0801 || res.Size < 100 {
		t.Fatalf("PRG: load %#x, %d bytes", res.LoadAddress, res.Size)
	}
	data, err := os.ReadFile(res.Output)
	if err != nil || len(data) != res.Size {
		t.Fatalf("PRG file: %v (%d bytes)", err, len(data))
	}
	// the BASIC stub "10 SYS2061" cc65 starts the program with
	if data[6] != 0x9e || !strings.HasPrefix(string(data[7:11]), "2061") {
		t.Errorf("no BASIC SYS stub: % x", data[:14])
	}

	// generated assembly is kept for the 6502 view
	if len(res.Artifacts.Asm) != 1 {
		t.Fatalf("generated assembly: %v", res.Artifacts.Asm)
	}
	asm, err := os.ReadFile(res.Artifacts.Asm[0])
	if err != nil || !strings.Contains(string(asm), "_main") || !strings.Contains(string(asm), "_bump") {
		t.Fatalf("generated assembly: %v\n%.200s", err, asm)
	}
	if !strings.HasSuffix(filepath.ToSlash(res.Artifacts.Asm[0]), "build/main.gen/main.s") {
		t.Errorf("generated assembly is at %s", res.Artifacts.Asm[0])
	}

	// line map: C lines, both directions
	in := res.Debug
	if in == nil {
		t.Fatal("no debug info")
	}
	if len(in.Warnings) != 0 {
		t.Errorf("warnings: %v", in.Warnings)
	}
	for _, text := range []string{"counter += n;", "bump(i);", "counter = xfn();", "return 0;"} {
		line := lineOf(t, cMain, text)
		rs := in.AddrsOf("src/main.c", line)
		if len(rs) == 0 {
			t.Errorf("src/main.c:%d (%s) has no code", line, text)
			continue
		}
		loc, ok := in.LineAt(uint16(rs[0].Start))
		if !ok || loc.File != "src/main.c" || loc.Line != line {
			t.Errorf("src/main.c:%d starts at %04X which maps to %+v", line, rs[0].Start, loc)
		}
	}
	// the generated .s file is not source
	for _, f := range in.Files() {
		if strings.Contains(f, ".gen/") {
			t.Errorf("generated assembly in the line map: %s", f)
		}
	}
	// the hand-written assembly file is in the same map
	if rs := in.AddrsOf("src/x.s", 4); len(rs) == 0 {
		t.Errorf("src/x.s:4 (lda #42) has no code; files %v", in.Files())
	}
	// functions, variables and locals
	fn := map[string]bool{}
	for _, f := range in.Functions {
		fn[f.Name] = true
	}
	if !fn["main"] || !fn["bump"] {
		t.Errorf("functions: %v", in.Functions)
	}
	vars := map[string]int{}
	for _, v := range in.Variables {
		vars[v.Name] = v.Size
	}
	if vars["counter"] != 1 || vars["total"] != 2 {
		t.Errorf("variables: %v", in.Variables)
	}
	if ls := in.LocalsOf("main"); len(ls) != 1 || ls[0].Name != "i" || !ls[0].HasOffset {
		t.Errorf("locals of main: %+v", ls)
	}
	if ls := in.LocalsOf("bump"); len(ls) != 1 || ls[0].Name != "n" {
		t.Errorf("locals of bump: %+v", ls)
	}
	// the flat table lists every range once
	var total uint32
	for _, r := range in.LineRanges() {
		if r.File == "src/main.c" {
			total += r.End - r.Start
		}
	}
	if total < 20 {
		t.Errorf("C code is %d bytes in the line table", total)
	}
}

func TestBuildCC65ReleaseHasNoDebugFile(t *testing.T) {
	needCC65(t)
	p := newProject(t, cToml, map[string]string{"src/main.c": cMain, "src/x.s": cAsm})
	res, err := Build(context.Background(), p, "main", Options{Settings: settings.Default(), Profile: "release"})
	if err != nil || !res.OK {
		t.Fatalf("%v %+v\n%s", err, res, res.ToolOutput)
	}
	if res.Artifacts.DebugInfo != "" {
		t.Errorf("debug file in a release build: %s", res.Artifacts.DebugInfo)
	}
	if res.Debug == nil {
		t.Fatal("no labels")
	}
	if _, ok := res.Debug.Lookup("_main"); !ok && len(res.Debug.Symbols()) == 0 {
		t.Errorf("no labels at all")
	}
	if res.Debug.NumLines() != 0 {
		t.Errorf("source lines in a release build: %d", res.Debug.NumLines())
	}
}

func TestBuildCC65Errors(t *testing.T) {
	needCC65(t)
	bad := "int main(void)\n{\n    int x = ;\n    undefined_fn();\n    return 0;\n}\n"
	p := newProject(t, "[[targets]]\nlanguage = \"c\"\ncompiler = \"cc65\"\nsources = [\"src/main.c\"]\n", map[string]string{"src/main.c": bad})
	res, err := Build(context.Background(), p, "main", Options{Settings: settings.Default()})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.Output != "" || res.Debug != nil {
		t.Fatalf("a broken program built: %+v", res)
	}
	found := false
	for _, d := range res.Diagnostics {
		if d.File == "src/main.c" && d.Line == 3 && d.Severity == toolchain.Error && d.Tool == "cc65" {
			found = true
		}
	}
	if !found {
		t.Errorf("no error at src/main.c:3: %+v\n%s", res.Diagnostics, res.ToolOutput)
	}
}

func TestBuildCC65AssemblerError(t *testing.T) {
	needCC65(t)
	p := newProject(t, cToml, map[string]string{"src/main.c": cMain, "src/x.s": cAsm + "    bogus #1\n"})
	res, err := Build(context.Background(), p, "main", Options{Settings: settings.Default()})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK {
		t.Fatal("a broken assembly file built")
	}
	found := false
	for _, d := range res.Diagnostics {
		if d.File == "src/x.s" && d.Line == 7 && d.Tool == "ca65" {
			found = true
		}
	}
	if !found {
		t.Errorf("no ca65 error at src/x.s:7: %+v", res.Diagnostics)
	}
}

func TestBuildCIncludeDirsDefinesAndOptimize(t *testing.T) {
	needCC65(t)
	files := map[string]string{
		"inc/val.h":  "#define VALUE 7\n",
		"src/main.c": "#include \"val.h\"\nunsigned char r;\nint main(void) { r = VALUE + LEVEL; return 0; }\n",
	}
	p := newProject(t, "[[targets]]\nlanguage = \"c\"\ncompiler = \"cc65\"\noptimize = \"speed\"\ninclude_dirs = [\"inc\"]\nsources = [\"src/main.c\"]\n[profiles.debug]\ndefines = { LEVEL = 3 }\n", files)
	res, err := Build(context.Background(), p, "main", Options{Settings: settings.Default()})
	if err != nil || !res.OK {
		t.Fatalf("%v %+v\n%s", err, res, res.ToolOutput)
	}
	asm, _ := os.ReadFile(res.Artifacts.Asm[0])
	if !strings.Contains(string(asm), "lda     #$0A") && !strings.Contains(string(asm), "#$0A") {
		t.Errorf("VALUE + LEVEL = 10 not in the assembly:\n%s", asm)
	}
}

func TestBuildCErrors(t *testing.T) {
	files := map[string]string{"main.c": "int main(void){return 0;}\n", "main.h": "\n"}

	// no compiler installed at all
	p := newProject(t, "[[targets]]\nlanguage = \"c\"\nsources = [\"main.c\"]\n", files)
	_, err := Build(context.Background(), p, "main", Options{Programs: &toolchain.Programs{}})
	if !errors.Is(err, ErrNoCompiler) {
		t.Errorf("no compiler: %v", err)
	}
	// a named compiler that is missing
	p = newProject(t, "[[targets]]\nlanguage = \"c\"\ncompiler = \"oscar64\"\nsources = [\"main.c\"]\n", files)
	_, err = Build(context.Background(), p, "main", Options{Programs: &toolchain.Programs{}})
	if !errors.Is(err, ErrCompilerMissing) || !strings.Contains(err.Error(), "oscar64") {
		t.Errorf("missing oscar64: %v", err)
	}
	// a header listed as a source
	p = newProject(t, "[[targets]]\nlanguage = \"c\"\ncompiler = \"oscar64\"\nsources = [\"main.c\", \"main.h\"]\n", files)
	_, err = Build(context.Background(), p, "main", Options{Programs: &toolchain.Programs{Oscar64: "/x/oscar64"}})
	if err == nil || !strings.Contains(err.Error(), "main.h") {
		t.Errorf("header as source: %v", err)
	}
	// the user's default compiler is used for "auto"
	p = newProject(t, "[[targets]]\nsources = [\"main.c\"]\n", files)
	s := settings.Default()
	s.Tools.DefaultCompiler = "llvm-mos"
	_, err = Build(context.Background(), p, "main", Options{Settings: s, Programs: &toolchain.Programs{}})
	if !errors.Is(err, ErrCompilerMissing) || !strings.Contains(err.Error(), "llvm-mos") {
		t.Errorf("default compiler: %v", err)
	}
}
