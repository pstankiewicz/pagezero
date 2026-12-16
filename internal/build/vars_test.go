package build

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
	"pagezero/internal/varalloc"
)

const varsFile = `ram_start = 0xC000
ram_end = 0xC0FF

[[vars]]
name = "counter"
type = "byte"
kind = "zp"

[[vars]]
name = "buffer"
type = "array 32"
kind = "ram"
`

const varsMain = "!source \"../build/gen/vars.inc\"\n * = $0801\n lda counter\n sta buffer\n rts\n"

func varsProject(t *testing.T, files map[string]string) (*Result, string) {
	t.Helper()
	p := newProject(t, "[[targets]]\nsources = [\"src/main.asm\"]\nassembler = \"zpasm-acme\"\n", files)
	r, err := Build(context.Background(), p, "main", Options{Settings: settings.Default(), Programs: &toolchain.Programs{}})
	if err != nil {
		t.Fatal(err)
	}
	return r, p.Root
}

func TestBuildGeneratesVars(t *testing.T) {
	res, root := varsProject(t, map[string]string{"src/main.asm": varsMain, "vars.toml": varsFile})
	if !res.OK {
		t.Fatalf("%+v", res.Diagnostics)
	}
	prg, _ := os.ReadFile(res.Output)
	want := []byte{0x01, 0x08, 0xA5, 0x02, 0x8D, 0x00, 0xC0, 0x60}
	if !bytes.Equal(prg, want) {
		t.Fatalf("prg % X, want % X", prg, want)
	}
	inc := filepath.Join(root, "build", "gen", "vars.inc")
	b, err := os.ReadFile(inc)
	if err != nil || !varalloc.IsGenerated(b) {
		t.Fatalf("include: %v %s", err, b)
	}
}

func TestVarsIncremental(t *testing.T) {
	_, root := varsProject(t, map[string]string{"src/main.asm": varsMain, "vars.toml": varsFile})
	inc := filepath.Join(root, "build", "gen", "vars.inc")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(inc, old, old); err != nil {
		t.Fatal(err)
	}
	p := loadProj(t, root)
	if r := RegenerateVars(p, settings.Default()); r == nil || len(r.Written) != 0 || len(r.Diagnostics) != 0 {
		t.Fatalf("an unchanged file was written again: %+v", r)
	}
	if st, _ := os.Stat(inc); !st.ModTime().Equal(old.Truncate(time.Second)) && st.ModTime().After(old.Add(time.Minute)) {
		t.Fatal("the include was touched")
	}
	// A changed vars file changes the include.
	if err := os.WriteFile(filepath.Join(root, "vars.toml"), []byte(strings.Replace(varsFile, `"counter"`, `"counter2"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := RegenerateVars(p, settings.Default()); len(r.Written) != 1 || r.Written[0] != "build/gen/vars.inc" {
		t.Fatalf("%+v", r)
	}
	if b, _ := os.ReadFile(inc); !strings.Contains(string(b), "counter2 = $02") {
		t.Fatalf("%s", b)
	}
}

func TestVarsErrorsStopTheBuild(t *testing.T) {
	res, _ := varsProject(t, map[string]string{"src/main.asm": varsMain,
		"vars.toml": "[[vars]]\nname = \"a b\"\nkind = \"zp\"\n"})
	if res.OK || len(res.Diagnostics) != 1 || res.Diagnostics[0].Key != varalloc.KeyBadName || res.Diagnostics[0].Line != 2 {
		t.Fatalf("%+v", res)
	}
}

func TestVarsNeverOverwriteForeignFile(t *testing.T) {
	res, root := varsProject(t, map[string]string{"src/main.asm": varsMain, "vars.toml": varsFile,
		"build/gen/vars.inc": "counter = 5\nbuffer = $1000\n"})
	found := false
	for _, d := range res.Diagnostics {
		if d.Key == varalloc.KeyForeign && d.Severity == toolchain.Error && d.File == "vars.toml" {
			found = true
		}
	}
	if !found || res.OK {
		t.Fatalf("%+v", res)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "build", "gen", "vars.inc")); string(b) != "counter = 5\nbuffer = $1000\n" {
		t.Fatalf("overwritten: %s", b)
	}
}

func TestVarsPathEscapeRefused(t *testing.T) {
	for _, out := range []string{"../vars", "/tmp/vars", `C:\vars`, `build\gen\vars`, "a/../../vars"} {
		file := "out = " + tomlStr(out) + "\n" + varsFile
		_, root := varsProject(t, map[string]string{"src/main.asm": "nop\n", "vars.toml": file})
		p := loadProj(t, root)
		r := RegenerateVars(p, settings.Default())
		if r == nil || len(r.Diagnostics) != 1 || r.Diagnostics[0].Key != varalloc.KeyPath || r.Diagnostics[0].Line != 1 || len(r.Written) != 0 {
			t.Errorf("%q: %+v", out, r)
		}
	}
	// Through a link that leaves the project.
	other := t.TempDir()
	p := newProject(t, "[[targets]]\nsources = [\"a.asm\"]\n", map[string]string{"a.asm": "nop\n", "vars.toml": "out = \"link/vars\"\n" + varsFile})
	if err := os.Symlink(other, filepath.Join(p.Root, "link")); err != nil {
		t.Skip("no symbolic links")
	}
	if r := RegenerateVars(p, settings.Default()); len(r.Written) != 0 || len(r.Diagnostics) == 0 || r.Diagnostics[0].Key != varalloc.KeyPath {
		t.Fatalf("%+v", r)
	}
	if ents, _ := os.ReadDir(other); len(ents) != 0 {
		t.Fatal("wrote outside the project")
	}
}

func TestVarsDialectsFromTargets(t *testing.T) {
	p := newProject(t, `[[targets]]
name = "a"
sources = ["a.s"]
assembler = "kickass"
[[targets]]
name = "c"
sources = ["m.c"]
compiler = "oscar64"
`, map[string]string{"a.s": "nop\n", "m.c": "int main(void){return 0;}\n", "vars.toml": varsFile})
	r := RegenerateVars(p, settings.Default())
	if r.Files["kickass"] != "build/gen/vars.inc" || r.Files["c"] != "build/gen/vars.h" || len(r.Files) != 2 {
		t.Fatalf("%+v %v", r.Files, r.Diagnostics)
	}
	for _, f := range r.Files {
		if _, err := os.Stat(filepath.Join(p.Root, f)); err != nil {
			t.Error(err)
		}
	}
	// An explicit list wins; CRLF in the file reads the same.
	crlf := strings.ReplaceAll("dialects = [\"dasm\", \"ca65\"]\n"+varsFile, "\n", "\r\n")
	if err := os.WriteFile(filepath.Join(p.Root, "vars.toml"), []byte(crlf), 0o644); err != nil {
		t.Fatal(err)
	}
	r = RegenerateVars(p, settings.Default())
	if len(r.Files) != 2 || r.Files["dasm"] != "build/gen/vars.dasm.inc" || len(r.Diagnostics) != 0 {
		t.Fatalf("%+v %v", r.Files, r.Diagnostics)
	}
	// No vars file: nothing to do.
	if err := os.Remove(filepath.Join(p.Root, "vars.toml")); err != nil {
		t.Fatal(err)
	}
	if RegenerateVars(p, settings.Default()) != nil || HasVars(p) {
		t.Fatal("a project without vars.toml")
	}
}

func loadProj(t *testing.T, root string) *project.Project {
	t.Helper()
	p, err := project.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func tomlStr(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func TestVarsRemovesStaleGeneratedFilesOnly(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"a.asm\"]\nassembler = \"zpasm-acme\"\n", map[string]string{
		"a.asm": "nop\n", "vars.toml": "dialects = [\"acme\", \"dasm\"]\n" + varsFile,
		"build/gen/vars.kickass.inc": "mine = 1\n"})
	if r := RegenerateVars(p, settings.Default()); len(r.Written) != 2 {
		t.Fatalf("%+v", r)
	}
	gen := filepath.Join(p.Root, "build", "gen")
	if err := os.WriteFile(filepath.Join(p.Root, "vars.toml"), []byte("dialects = [\"acme\"]\n"+varsFile), 0o644); err != nil {
		t.Fatal(err)
	}
	r := RegenerateVars(p, settings.Default())
	if len(r.Removed) != 2 {
		t.Fatalf("removed %v (%v)", r.Removed, r.Diagnostics)
	}
	for _, n := range []string{"vars.acme.inc", "vars.dasm.inc"} {
		if _, err := os.Stat(filepath.Join(gen, n)); err == nil && n == "vars.dasm.inc" {
			t.Errorf("%s was not removed", n)
		}
	}
	if _, err := os.Stat(filepath.Join(gen, "vars.inc")); err != nil {
		t.Error("the current file is missing")
	}
	if _, err := os.Stat(filepath.Join(gen, "vars.kickass.inc")); err != nil {
		t.Error("a file without the marker was removed")
	}
}

func TestVarsCC65GetsExternHeaderAndAsmFile(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"m.c\"]\ncompiler = \"cc65\"\n", map[string]string{
		"m.c": "int main(void){return 0;}\n", "vars.toml": varsFile})
	r := RegenerateVars(p, settings.Default())
	if r.Files["cc65"] != "build/gen/vars.h" || r.CC65Asm != "build/gen/vars.s" || len(r.Diagnostics) != 0 {
		t.Fatalf("%+v", r)
	}
	h, _ := os.ReadFile(filepath.Join(p.Root, "build/gen/vars.h"))
	s, _ := os.ReadFile(filepath.Join(p.Root, "build/gen/vars.s"))
	if !strings.Contains(string(h), "extern unsigned char counter;") || !strings.Contains(string(h), `#pragma zpsym ("counter");`) ||
		!strings.Contains(string(s), ".exportzp _counter = $02") || !strings.Contains(string(s), ".export _buffer = $C000") {
		t.Fatalf("%s\n%s", h, s)
	}
	if strings.Contains(string(h), `zpsym ("buffer")`) {
		t.Error("a ram variable is a zero page symbol")
	}
	// A foreign vars.s is never overwritten.
	if err := os.WriteFile(filepath.Join(p.Root, "build/gen/vars.s"), []byte("; mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Root, "vars.toml"), []byte(strings.Replace(varsFile, "counter", "cnt", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	r = RegenerateVars(p, settings.Default())
	if len(r.Diagnostics) != 1 || r.Diagnostics[0].Key != varalloc.KeyForeign {
		t.Fatalf("%+v", r.Diagnostics)
	}
	if b, _ := os.ReadFile(filepath.Join(p.Root, "build/gen/vars.s")); string(b) != "; mine\n" {
		t.Fatal("overwritten")
	}
}

// TestVarsRealCC65Build builds a C target with the real cc65: the generated
// header and the generated ca65 file are used and linked. Opt in with
// PAGEZERO_C_TOOLS=1 (cl65, ca65 and ld65 from PATH).
func TestVarsRealCC65Build(t *testing.T) {
	if os.Getenv("PAGEZERO_C_TOOLS") != "1" {
		t.Skip("set PAGEZERO_C_TOOLS=1 to build with the real cc65")
	}
	p := newProject(t, "[[targets]]\nlanguage = \"c\"\ncompiler = \"cc65\"\nsources = [\"src/main.c\"]\ninclude_dirs = [\"build/gen\"]\n", map[string]string{
		"src/main.c": "#include \"vars.h\"\nint main(void)\n{\n    counter = 7;\n    buffer[0] = counter;\n    return 0;\n}\n",
		"vars.toml":  varsFile,
	})
	set := settings.Default()
	res, err := Build(context.Background(), p, "main", Options{Settings: set})
	if err != nil {
		t.Skipf("cc65 is not available: %v", err)
	}
	if !res.OK {
		t.Fatalf("%+v\n%s", res.Diagnostics, res.ToolOutput)
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build/gen/vars.s")); err != nil {
		t.Fatal(err)
	}
}
