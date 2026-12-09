package builtin

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/lang/basic"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// newProject writes files (slash path -> content) and loads the project.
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

func buildTarget(t *testing.T, p *project.Project) *build.Result {
	t.Helper()
	res, err := build.Build(context.Background(), p, "main", build.Options{Compilers: Compilers()})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestBASICBuildsPRG(t *testing.T) {
	// CRLF source: the output must be the same as for LF.
	src := "10 print \"hi\"\r\n20 goto 10\r\n"
	p := newProject(t, "[[targets]]\nsources = [\"game.bas\"]\n", map[string]string{"game.bas": src})
	res := buildTarget(t, p)
	if !res.OK || res.Tool != "basic" || res.LoadAddress != 0x0801 {
		t.Fatalf("result: %+v", res)
	}
	want, _, diags := basic.Tokenize([]byte("10 print \"hi\"\n20 goto 10\n"), basic.Options{})
	if len(diags) != 0 {
		t.Fatalf("reference diagnostics: %v", diags)
	}
	got, err := os.ReadFile(filepath.Join(p.Root, "build", "main.prg"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) || res.Size != len(want) {
		t.Fatalf("prg % x, want % x (size %d)", got, want, res.Size)
	}
	if res.Artifacts.PRG == "" {
		t.Fatal("no PRG artifact")
	}
}

func TestBASICWarningsDoNotFail(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"a.bas\"]\n", map[string]string{"a.bas": "print 1\n"})
	res := buildTarget(t, p)
	if !res.OK {
		t.Fatalf("a line without a number must only warn: %+v", res.Diagnostics)
	}
	if len(res.Diagnostics) != 1 || res.Diagnostics[0].Severity != toolchain.Warning || res.Diagnostics[0].Line != 1 {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
}

// The checks beyond petcat's (basic.Lint) show up as warnings and never
// stop a build.
func TestBASICLintWarnings(t *testing.T) {
	src := "10 goto 99\n20 score=1:scale=2\n30 a=total\n40 PRINT \"X\"\n"
	p := newProject(t, "[[targets]]\nsources = [\"a.bas\"]\n", map[string]string{"a.bas": src})
	res := buildTarget(t, p)
	if !res.OK {
		t.Fatalf("warnings stopped the build: %+v", res.Diagnostics)
	}
	lines := map[int]int{}
	for _, d := range res.Diagnostics {
		if d.Key == "bas_unreachable" {
			continue // the assistant: line 20 never runs after GOTO 99
		}
		if d.Severity != toolchain.Warning || d.File != "a.bas" {
			t.Errorf("diagnostic %+v", d)
		}
		lines[d.Line]++
	}
	if lines[1] != 1 || lines[2] != 3 || lines[3] != 1 || lines[4] != 1 {
		t.Errorf("warnings per line: %v\n%+v", lines, res.Diagnostics)
	}
}

// The assistant's findings are in the build's problems, as warnings at
// most: certain run time errors do not stop the build either.
func TestBASICAssistantInBuild(t *testing.T) {
	src := "10 poke 1024,300:a(20)=1\n20 return\n"
	p := newProject(t, "[[targets]]\nsources = [\"a.bas\"]\n", map[string]string{"a.bas": src})
	res := buildTarget(t, p)
	if !res.OK {
		t.Fatalf("the assistant stopped the build: %+v", res.Diagnostics)
	}
	keys := map[string]toolchain.Severity{}
	for _, d := range res.Diagnostics {
		keys[d.Key] = d.Severity
	}
	for _, k := range []string{"bas_byte", "bas_array_no_dim", "bas_return_main"} {
		if sev, ok := keys[k]; !ok || sev != toolchain.Warning {
			t.Errorf("%s: %v %v in %+v", k, sev, ok, res.Diagnostics)
		}
	}
}

func TestSBASICAssistantInBuild(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"a.sbas\"]\n", map[string]string{"a.sbas": "print 1\npoke 1024,300\n"})
	res := buildTarget(t, p)
	if !res.OK {
		t.Fatalf("%+v", res.Diagnostics)
	}
	found := false
	for _, d := range res.Diagnostics {
		if d.Key == "bas_byte" && d.File == "a.sbas" && d.Line == 2 && d.Severity == toolchain.Warning {
			found = true
		}
	}
	if !found {
		t.Fatalf("%+v", res.Diagnostics)
	}
}

func TestBASICOrderAndDuplicateFail(t *testing.T) {
	src := "10 print 1\n30 print 2\n20 print 3\n30 print 4\n"
	p := newProject(t, "[[targets]]\nsources = [\"a.bas\"]\n", map[string]string{"a.bas": src})
	res := buildTarget(t, p)
	if res.OK {
		t.Fatal("out-of-order and duplicate line numbers must fail the build")
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build", "main.prg")); err == nil {
		t.Fatal("a failed build left a PRG behind")
	}
	lines := map[int]string{}
	for _, d := range res.Diagnostics {
		if d.Severity == toolchain.Error {
			if d.File != "a.bas" || d.Tool != "basic" {
				t.Fatalf("diagnostic %+v", d)
			}
			lines[d.Line] = d.Message
		}
	}
	if lines[3] == "" || lines[4] == "" {
		t.Fatalf("errors should be on source lines 3 and 4, got %v", lines)
	}
}

func TestBASICUnknownControlCode(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"a.bas\"]\n", map[string]string{"a.bas": "10 print 1\n20 print \"{nope}\"\n"})
	res := buildTarget(t, p)
	if res.OK || !res.HasErrors() {
		t.Fatalf("unknown {code} must fail: %+v", res)
	}
	if d := res.Diagnostics[0]; d.Line != 2 || d.File != "a.bas" {
		t.Fatalf("diagnostic %+v", d)
	}
}

func TestBASICTwoSources(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"a.bas\", \"b.bas\"]\n", map[string]string{"a.bas": "10 end\n", "b.bas": "20 end\n"})
	res := buildTarget(t, p)
	if res.OK || len(res.Diagnostics) != 1 || !strings.Contains(res.Diagnostics[0].Message, "exactly one") {
		t.Fatalf("result: %+v", res)
	}
}

const sbasSrc = `' demo
include "lib/util.sbas"

score = 0
start:
  print "score"; score
  call bump(1)
  goto start
`

const sbasLib = `sub bump(n)
  score = score + n
end sub
`

func TestSBASICBuildsPRGWithInclude(t *testing.T) {
	p := newProject(t, "[[targets]]\nlanguage = \"sbasic\"\nsources = [\"src/main.sbas\"]\n", map[string]string{
		"src/main.sbas":     strings.ReplaceAll(sbasSrc, "lib/", "../src/lib/"),
		"src/lib/util.sbas": sbasLib,
	})
	res := buildTarget(t, p)
	if !res.OK || res.Tool != "sbasic" {
		t.Fatalf("result: %+v", res)
	}
	prg, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	if len(prg) < 10 || prg[0] != 0x01 || prg[1] != 0x08 {
		t.Fatalf("not a BASIC PRG: % x", prg)
	}
	// The PRG must be what the tokenizer makes of the compiled text: the
	// listing is the contract between the two.
	text, err := basic.Detokenize(prg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), "print") {
		t.Fatalf("detokenized program:\n%s", text)
	}
}

func TestSBASICMapsSourceErrors(t *testing.T) {
	// The jump to a missing label is an error of the compiler, in the
	// included file; the main file is fine.
	p := newProject(t, "[[targets]]\nlanguage = \"sbasic\"\nsources = [\"main.sbas\"]\n", map[string]string{
		"main.sbas":  "include \"lib/x.sbas\"\nprint 1\n",
		"lib/x.sbas": "print 2\n\nprint 3\ngoto nowhere\n",
	})
	res := buildTarget(t, p)
	if res.OK {
		t.Fatal("a jump to a missing label must fail")
	}
	var found bool
	for _, d := range res.Diagnostics {
		if d.Severity == toolchain.Error && d.File == "lib/x.sbas" && d.Line == 4 && d.Tool == "sbasic" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no error on lib/x.sbas:4 in %+v", res.Diagnostics)
	}
}

// The structured compiler passes strings through, so an unknown {code} is
// found by the tokenizer. The error must be on the source line of the .sbas
// file (the generated listing has other line numbers), also in an include.
func TestSBASICMapsTokenizerErrors(t *testing.T) {
	p := newProject(t, "[[targets]]\nlanguage = \"sbasic\"\nsources = [\"main.sbas\"]\n", map[string]string{
		"main.sbas":  "print 1\ninclude \"lib.sbas\"\nprint 2\nprint \"{nope}\"\n",
		"lib.sbas":   "' comment\n\nprint 5\nprint \"{bad}\"\n",
		"unused.txt": "x",
	})
	res := buildTarget(t, p)
	if res.OK {
		t.Fatalf("unknown control codes must fail the build: %+v", res.Diagnostics)
	}
	got := map[string]bool{}
	for _, d := range res.Diagnostics {
		if d.Severity == toolchain.Error {
			got[d.File+":"+strconv.Itoa(d.Line)] = true
		}
	}
	if !got["main.sbas:4"] || !got["lib.sbas:4"] || len(got) != 2 {
		t.Fatalf("errors on %v, want main.sbas:4 and lib.sbas:4 in %+v", got, res.Diagnostics)
	}
}

func TestSBASICIncludeCannotLeaveProject(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.sbas"), []byte("print 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	inc := filepath.ToSlash(filepath.Join(outside, "secret.sbas"))
	p := newProject(t, "[[targets]]\nlanguage = \"sbasic\"\nsources = [\"main.sbas\"]\n", map[string]string{
		"main.sbas": "include \"" + inc + "\"\nprint 2\n",
	})
	res := buildTarget(t, p)
	if res.OK {
		t.Fatal("an include outside the project folder must fail")
	}
	found := false
	for _, d := range res.Diagnostics {
		found = found || d.Key == "sb_inc_outside" && d.Line == 1
	}
	if !found {
		t.Errorf("no sb_inc_outside on line 1: %+v", res.Diagnostics)
	}
	// ../ out of the project is refused by the compiler too
	p = newProject(t, "[[targets]]\nlanguage = \"sbasic\"\nsources = [\"main.sbas\"]\n", map[string]string{
		"main.sbas": "include \"..\\\\x.sbas\"\r\nprint 2\r\n",
	})
	res = buildTarget(t, p)
	found = false
	for _, d := range res.Diagnostics {
		found = found || d.Key == "sb_inc_outside"
	}
	if res.OK || !found {
		t.Errorf("..\\x.sbas: %+v", res.Diagnostics)
	}
}
