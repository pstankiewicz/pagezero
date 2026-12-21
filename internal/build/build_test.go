package build

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	"pagezero/internal/machine"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

const goodSrc = "* = $0801\n  lda #1\n  sta $d020\n  rts\n"

// newProject writes files (slash path -> content) and a pagezero.toml.
func newProject(t *testing.T, toml string, files map[string]string) *project.Project {
	t.Helper()
	root := t.TempDir()
	files[project.FileName] = toml
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, err := project.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func needTool(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s is not installed", name)
	}
}

func TestBuildACMEAndDetection(t *testing.T) {
	needTool(t, "acme")
	p := newProject(t, "[[targets]]\nsources = [\"src/main.asm\"]\n", map[string]string{
		"src/main.asm": "!zone main\n" + goodSrc,
	})
	res, err := Build(context.Background(), p, "main", Options{Settings: settings.Default()})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Tool != "acme" || res.LoadAddress != 0x0801 || res.Size < 3 {
		t.Fatalf("result: %+v\n%s", res, res.ToolOutput)
	}
	if want := filepath.Join(p.Root, "build", "main.prg"); res.Output != want {
		t.Fatalf("output %q, want %q", res.Output, want)
	}
	if res.Artifacts.Labels == "" || res.Artifacts.Listing == "" {
		t.Fatalf("artifacts: %+v", res.Artifacts)
	}
}

func TestBuildErrorsAndStaleOutput(t *testing.T) {
	needTool(t, "64tass")
	p := newProject(t, "[[targets]]\nsources = [\"main.tas\"]\n", map[string]string{
		"main.tas":       "  .cpu \"6502\"\n" + goodSrc,
		"build/main.prg": "stale",
	})
	res, err := Build(context.Background(), p, "main", Options{})
	if err != nil || !res.OK || res.Tool != "64tass" {
		t.Fatalf("good build: %v %+v\n%s", err, res, res.ToolOutput)
	}
	if err := os.WriteFile(filepath.Join(p.Root, "main.tas"), []byte("  .cpu \"6502\"\n"+strings.Replace(goodSrc, "$d020", "BORDR", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = Build(context.Background(), p, "main", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.Output != "" || !res.HasErrors() {
		t.Fatalf("expected a failed build: %+v", res)
	}
	d := res.Diagnostics[0]
	if d.File != "main.tas" || d.Line != 4 || d.Tool != "64tass" {
		t.Fatalf("diagnostic: %v", d)
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build", "main.prg")); err == nil {
		t.Fatal("stale output left in place")
	}
}

func TestBuildCA65(t *testing.T) {
	needTool(t, "ca65")
	needTool(t, "ld65")
	p := newProject(t, "[[targets]]\nassembler = \"ca65\"\nsources = [\"main.s\", \"util.s\"]\n", map[string]string{
		"main.s": ".import util\n.segment \"CODE\"\n  jsr util\n  rts\n",
		"util.s": ".export util\n.segment \"CODE\"\nutil: lda #1\n  rts\n",
	})
	res, err := Build(context.Background(), p, "main", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.LoadAddress != 0x0801 {
		t.Fatalf("result: %+v\n%s", res, res.ToolOutput)
	}
	if res.Artifacts.DebugInfo == "" {
		t.Fatal("debug profile wrote no debug info")
	}
	res, err = Build(context.Background(), p, "main", Options{Profile: "release"})
	if err != nil || !res.OK || res.Artifacts.DebugInfo != "" {
		t.Fatalf("release: %v %+v", err, res)
	}
}

func TestBuildMissingTool(t *testing.T) {
	p := newProject(t, "[[targets]]\nassembler = \"acme\"\nsources = [\"a.asm\"]\n", map[string]string{"a.asm": goodSrc})
	_, err := Build(context.Background(), p, "main", Options{Programs: &toolchain.Programs{}})
	if !errors.Is(err, ErrToolMissing) || !strings.Contains(err.Error(), "Tools and Emulators") || strings.Contains(err.Error(), "tools.acme") {
		t.Fatalf("err = %v", err)
	}
}

func TestBuildUndetectableUsesZPAsm(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"a.asm\"]\n", map[string]string{"a.asm": "* = $0801\n  lda #1\n"})
	// With no external assembler and no hint the built-in zpasm builds.
	res, err := Build(context.Background(), p, "main", Options{Programs: &toolchain.Programs{}})
	if err != nil || !res.OK || res.Tool != "zpasm" {
		t.Fatalf("err = %v, res = %+v", err, res)
	}
	// A settings default wins over zpasm.
	s := settings.Default()
	s.Tools.DefaultAssembler = "64tass"
	_, err = Build(context.Background(), p, "main", Options{Settings: s, Programs: &toolchain.Programs{Acme: "/x/acme"}})
	if !errors.Is(err, ErrToolMissing) || !strings.Contains(err.Error(), "64tass") {
		t.Fatalf("err = %v", err)
	}
}

func TestSeveralSourcesNeedCA65(t *testing.T) {
	p := newProject(t, "[[targets]]\nassembler = \"acme\"\nsources = [\"a.asm\", \"b.asm\"]\n",
		map[string]string{"a.asm": goodSrc, "b.asm": goodSrc})
	_, err := Build(context.Background(), p, "main", Options{Programs: &toolchain.Programs{Acme: "/x/acme"}})
	if err == nil || !strings.Contains(err.Error(), "one entry source") {
		t.Fatalf("err = %v", err)
	}
}

func TestBuildUnknownTargetAndProfile(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"a.asm\"]\n", map[string]string{"a.asm": goodSrc})
	if _, err := Build(context.Background(), p, "nope", Options{}); err == nil {
		t.Fatal("unknown target built")
	}
	if _, err := Build(context.Background(), p, "main", Options{Profile: "beta"}); err == nil {
		t.Fatal("unknown profile built")
	}
}

type fakeCompiler struct {
	got  CompileRequest
	body []byte
	diag []toolchain.Diagnostic
	err  error
}

func (f *fakeCompiler) Compile(_ context.Context, r CompileRequest) (CompileResult, error) {
	f.got = r
	if f.body != nil {
		if err := os.WriteFile(r.Output, f.body, 0o644); err != nil {
			return CompileResult{}, err
		}
	}
	return CompileResult{Diagnostics: f.diag}, f.err
}

func TestPluggableCompiler(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"hello.bas\"]\n", map[string]string{"hello.bas": "10 print 1\n"})
	if _, err := Build(context.Background(), p, "main", Options{}); !errors.Is(err, ErrNoCompiler) {
		t.Fatalf("err = %v", err)
	}
	fc := &fakeCompiler{body: []byte{0x01, 0x08, 0, 0}}
	res, err := Build(context.Background(), p, "main", Options{Compilers: map[project.Language]Compiler{project.LangBASIC: fc}})
	if err != nil || !res.OK || res.LoadAddress != 0x0801 || res.Tool != "basic" {
		t.Fatalf("%v %+v", err, res)
	}
	if fc.got.Machine.ID != machine.C64.ID || !fc.got.Debug || filepath.Base(fc.got.Output) != "main.prg" || fc.got.Language != project.LangBASIC {
		t.Fatalf("request: %+v", fc.got)
	}

	// A compiler that reports an error and writes nothing.
	fc = &fakeCompiler{diag: []toolchain.Diagnostic{{File: "hello.bas", Line: 10, Severity: toolchain.Error, Message: "?SYNTAX ERROR", Tool: "basic"}}}
	res, err = Build(context.Background(), p, "main", Options{Compilers: map[project.Language]Compiler{project.LangBASIC: fc}})
	if err != nil || res.OK || len(res.Diagnostics) != 1 {
		t.Fatalf("%v %+v", err, res)
	}
	// A compiler that claims success but wrote nothing, or something absurd.
	fc = &fakeCompiler{}
	res, _ = Build(context.Background(), p, "main", Options{Compilers: map[project.Language]Compiler{project.LangBASIC: fc}})
	if res.OK || !res.HasErrors() {
		t.Fatalf("missing output accepted: %+v", res)
	}
	fc = &fakeCompiler{body: []byte{1}}
	res, _ = Build(context.Background(), p, "main", Options{Compilers: map[project.Language]Compiler{project.LangBASIC: fc}})
	if res.OK {
		t.Fatalf("1-byte output accepted")
	}
	fc = &fakeCompiler{err: errors.New("boom")}
	if _, err := Build(context.Background(), p, "main", Options{Compilers: map[project.Language]Compiler{project.LangBASIC: fc}}); err == nil {
		t.Fatal("compiler error swallowed")
	}
}

func TestOutputSymlinkEscapeIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need privileges on Windows")
	}
	p := newProject(t, "[[targets]]\nsources = [\"a.bas\"]\n", map[string]string{"a.bas": "10 end\n"})
	outside := t.TempDir()
	// The project was valid when loaded; now build/ becomes a link elsewhere.
	if err := os.Symlink(outside, filepath.Join(p.Root, "build")); err != nil {
		t.Fatal(err)
	}
	fc := &fakeCompiler{body: []byte{1, 8, 0}}
	_, err := Build(context.Background(), p, "main", Options{Compilers: map[project.Language]Compiler{project.LangBASIC: fc}})
	if err == nil || !strings.Contains(err.Error(), "outside the project folder") {
		t.Fatalf("err = %v", err)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("wrote outside the project: %v", entries)
	}
}

func TestResolveProgramsUsesSettingsOnly(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Cleanup(settings.SetExtraDirs(func() []string { return nil }))
	s := settings.Default()
	if pr := ResolvePrograms(s); pr.Acme != "" || pr.Tass64 != "" {
		t.Fatalf("found programs with empty PATH: %+v", pr)
	}
	s.Tools.KickAssJar = "relative/KickAss.jar"
	if pr := ResolvePrograms(s); pr.KickAssJar != "" {
		t.Fatal("relative jar accepted")
	}
}

// TestNoConfigKeyInMissingToolText: a missing tool names the next step in
// words, never a settings key such as "set tools.x" (ux-principles 2.5).
func TestNoConfigKeyInMissingToolText(t *testing.T) {
	for _, dir := range []string{".", "../toolchain"} {
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(b), "set tools.") || strings.Contains(string(b), " in the settings\"") {
				t.Errorf("%s names a config key in a user message", f)
			}
		}
	}
}

// B47-P2: the last line of a failed tool is cut on a character boundary and
// loses control and escape bytes.
func TestFailureTextCleansToolLine(t *testing.T) {
	long := strings.Repeat("a", 292) + "é" + "tail"
	r := toolchain.Result{Steps: []toolchain.StepResult{{
		Command:  toolchain.Command{Tool: "x"},
		ExitCode: 1,
		Output:   "first\n\x1b[31mred\x07 " + long + "\n",
	}}}
	got := failureText(r)
	if !utf8.ValidString(got) {
		t.Fatalf("invalid UTF-8: %q", got)
	}
	if strings.ContainsAny(got, "\x1b\x07") {
		t.Fatalf("control bytes kept: %q", got)
	}
	if !strings.Contains(got, "[31mred ") || strings.Contains(got, "tail") {
		t.Fatalf("got %q", got)
	}
	if got2 := cleanToolLine("ab\xffcd", 10); got2 != "abcd" {
		t.Fatalf("invalid byte kept: %q", got2)
	}
}

func TestCleanToolLineCutsOnRune(t *testing.T) {
	s := strings.Repeat("a", 9) + "é" // é occupies bytes 9 and 10
	if got := cleanToolLine(s, 10); got != strings.Repeat("a", 9) {
		t.Fatalf("got %q", got)
	}
}
