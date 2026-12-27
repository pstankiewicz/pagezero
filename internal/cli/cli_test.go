package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/ide"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
	"pagezero/internal/vice"
)

const (
	goodSrc = `* = $0801
start   lda #1
        sta $d020
        rts
; @test "stores one" call start expect a=1 mem[$d020]=1 cycles<=20
; @test "slow check" call start expect cycles<=2
`
	passSrc = `* = $0801
start   lda #1
        rts
; @test "loads one" call start expect a=1
`
	tomlOne = "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/main.asm\"]\n"
)

// mkProject writes a project folder.
func mkProject(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// exec runs a command with the default settings and captures both streams.
func exec(t *testing.T, env Env, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var so, se bytes.Buffer
	env.Stdout, env.Stderr = &so, &se
	if env.LoadSettings == nil {
		env.LoadSettings = func() (settings.Settings, error) { return settings.Default(), nil }
	}
	code = Main(args, env)
	return code, so.String(), se.String()
}

// execBoth is exec with stdout and stderr in one string: errors go to stderr,
// results to stdout.
func execBoth(t *testing.T, env Env, args ...string) (code int, all string) {
	t.Helper()
	code, so, se := exec(t, env, args...)
	return code, so + se
}

func TestIsCommand(t *testing.T) {
	for _, c := range []string{"build", "test", "run", "mcp", "lsp", "dap", "help"} {
		if !IsCommand(c) {
			t.Errorf("%s is not a command", c)
		}
	}
	for _, c := range []string{"", "-version", "./build", "Build", "mcpx"} {
		if IsCommand(c) {
			t.Errorf("%q is a command", c)
		}
	}
}

func TestHelpListsTheCommands(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"help", "build"}, {"help", "test"}, {"help", "run"}} {
		code, out, errOut := exec(t, Env{}, args...)
		if code != ExitOK || errOut != "" {
			t.Fatalf("%v: code %d, stderr %q", args, code, errOut)
		}
		if len(args) == 1 {
			for _, want := range []string{"pagezero build", "pagezero test", "pagezero run", "pagezero mcp", "pagezero lsp", "pagezero dap", "Exit codes"} {
				if !strings.Contains(out, want) {
					t.Errorf("help lacks %q:\n%s", want, out)
				}
			}
		} else if !strings.Contains(out, "usage: pagezero "+args[1]) || !strings.Contains(out, "-target") {
			t.Errorf("%v: %q", args, out)
		}
	}
	if code, out, _ := exec(t, Env{}, "help", "mcp"); code != ExitOK || !strings.Contains(out, "usage: pagezero mcp [-h] [-idle-timeout minutes] [project-dir]") {
		t.Errorf("help mcp: %d %q", code, out)
	}
	if code, out, _ := exec(t, Env{}, "help", "dap"); code != ExitOK || !strings.Contains(out, "usage: pagezero dap [-h] [project-dir]") {
		t.Errorf("help dap: %d %q", code, out)
	}
	if code, _, errOut := exec(t, Env{}, "help", "nope"); code != ExitUsage || !strings.Contains(errOut, `unknown command "nope"`) {
		t.Errorf("help nope: %d %q", code, errOut)
	}
}

func TestUsageErrors(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, "no command"},
		{[]string{"frobnicate"}, `unknown command "frobnicate"`},
		{[]string{"build", "-nope"}, `unknown flag "-nope"`},
		{[]string{"build", "a", "b"}, "more than one project folder"},
		{[]string{"test", "-json=maybe"}, "does not fit"},
		{[]string{"run", "-json"}, "unknown flag"}, // run has no -json
		{[]string{"build", "-target"}, "needs a value"},
	} {
		code, out, errOut := exec(t, Env{}, c.args...)
		// A flag error prints the usage of the command, the others the hint.
		hint := "pagezero help"
		if len(c.args) > 1 && c.args[0] != "help" && c.want != "more than one project folder" {
			hint = "usage: pagezero " + c.args[0]
		}
		if code != ExitUsage || out != "" || !strings.Contains(errOut, c.want) || !strings.Contains(errOut, hint) {
			t.Errorf("%v: code %d, stdout %q, stderr %q", c.args, code, out, errOut)
		}
	}
}

func TestParseKeepsFlagsAndFolderInAnyOrder(t *testing.T) {
	c := &cmd{env: Env{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}}
	for _, args := range [][]string{
		{"-json", "-target", "x", "dir"},
		{"dir", "-json", "-target", "x"},
		{"-target=x", "dir", "-json"},
		{"-json", "-target", "x", "--", "dir"},
	} {
		o, _, ok := c.parse("build", args)
		if !ok || o.dir != "dir" || o.target != "x" || !o.json {
			t.Errorf("%v: %+v ok=%v", args, o, ok)
		}
	}
	// after "--" a name that looks like a flag is the folder
	if o, _, ok := c.parse("build", []string{"--", "-odd"}); !ok || o.dir != "-odd" {
		t.Errorf("-- -odd: %+v", o)
	}
}

func TestBuildTextAndJSON(t *testing.T) {
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": goodSrc})
	code, out, errOut := exec(t, Env{}, "build", root)
	if code != ExitOK || errOut != "" || !strings.Contains(out, "main: built build/main.prg, 8 bytes (zpasm") {
		t.Fatalf("build: %d %q %q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(root, "build", "main.prg")); err != nil {
		t.Fatal(err)
	}
	// the second build has nothing to do, as in the IDE
	if code, out, _ := exec(t, Env{}, "build", root); code != ExitOK || !strings.Contains(out, "main: up to date, build/main.prg.") {
		t.Fatalf("second build: %d %q", code, out)
	}
	// -rebuild builds again
	if _, out, _ := exec(t, Env{}, "build", root, "-rebuild"); !strings.Contains(out, "built build/main.prg") {
		t.Fatalf("rebuild: %q", out)
	}

	code, out, _ = exec(t, Env{}, "build", "-json", root)
	var doc BuildDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("not one JSON document: %v\n%s", err, out)
	}
	if strings.Count(strings.TrimSpace(out), "\n") != 0 {
		t.Errorf("JSON is more than one line: %q", out)
	}
	if code != ExitOK || !doc.OK || doc.Command != "build" || doc.Target != "main" || doc.Output != "build/main.prg" ||
		doc.Size != 8 || doc.LoadAddress == nil || *doc.LoadAddress != 0x801 || doc.Tool != "zpasm" ||
		doc.Language != "asm" || !doc.UpToDate || doc.Problems == nil || len(doc.Problems) != 0 {
		t.Fatalf("code %d doc %+v", code, doc)
	}
	// every key of the schema the manual lists
	var keys map[string]any
	_ = json.Unmarshal([]byte(out), &keys)
	for _, k := range []string{"command", "ok", "project", "target", "profile", "language", "tool", "output", "size",
		"load_address", "up_to_date", "errors", "warnings", "problems"} {
		if _, ok := keys[k]; !ok {
			t.Errorf("key %q missing in %s", k, out)
		}
	}
}

func TestBuildFailureAndProblemFormat(t *testing.T) {
	root := mkProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nname = \"main\"\nsources = [\"src/main.asm\"]\n",
		"src/main.asm":  "* = $0801\r\n        lda #$zz\r\n        rts\r\n", // CRLF
	})
	code, out := execBoth(t, Env{}, "build", root)
	if code != ExitFailed {
		t.Fatalf("code %d", code)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < 2 || !strings.HasPrefix(lines[0], "src/main.asm:2:") || !strings.Contains(lines[0], ": error: ") ||
		strings.ContainsRune(out, '\r') || !strings.Contains(lines[len(lines)-1], "main: build failed, ") {
		t.Fatalf("output:\n%s", out)
	}
	code, out = execBoth(t, Env{}, "build", "-json", root)
	var doc BuildDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if code != ExitFailed || doc.OK || doc.Errors == 0 || len(doc.Problems) == 0 || doc.Output != "" ||
		doc.Problems[0].File != "src/main.asm" || doc.Problems[0].Line != 2 || doc.Problems[0].Severity != "error" {
		t.Fatalf("code %d doc %+v", code, doc)
	}
}

func TestProjectProblemsExitTwo(t *testing.T) {
	empty := t.TempDir()
	broken := mkProject(t, map[string]string{"pagezero.toml": "[[targets]]\nname = \"main\"\nexe = \"/bin/sh\"\nsources = [\"a.asm\"]\n"})
	good := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": goodSrc})
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"no folder", []string{"build", filepath.Join(empty, "nope")}, "does not exist"},
		{"no project", []string{"build", empty}, "There is no pagezero.toml"},
		{"broken toml", []string{"build", broken}, "pagezero.toml: error: "},
		{"unknown target", []string{"build", good, "-target", "other"}, `no target "other". Targets: main.`},
		{"a file", []string{"build", filepath.Join(good, "src", "main.asm")}, "is a file"},
		{"test, no project", []string{"test", empty}, "There is no pagezero.toml"},
		{"run, no project", []string{"run", empty}, "There is no pagezero.toml"},
	} {
		code, out, errOut := exec(t, Env{}, c.args...)
		if code != ExitUsage || !strings.Contains(out+errOut, c.want) {
			t.Errorf("%s: code %d, %q %q", c.name, code, out, errOut)
		}
	}
	// the JSON mode answers with a document too
	code, out, _ := exec(t, Env{}, "build", "-json", empty)
	var doc BuildDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil || code != ExitUsage || doc.OK || len(doc.Problems) != 1 {
		t.Errorf("json: %d %q %v", code, out, err)
	}
	// pagezero.toml itself names the project
	if code, _, _ := exec(t, Env{}, "build", filepath.Join(good, project.FileName)); code != ExitOK {
		t.Errorf("a path to pagezero.toml: %d", code)
	}
}

func TestCurrentDirectoryIsTheDefault(t *testing.T) {
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": goodSrc})
	code, out, _ := exec(t, Env{Getwd: func() (string, error) { return root, nil }}, "build")
	if code != ExitOK || !strings.Contains(out, "built build/main.prg") {
		t.Fatalf("%d %q", code, out)
	}
}

func TestTargetOption(t *testing.T) {
	root := mkProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nname = \"one\"\nsources = [\"a.asm\"]\n[[targets]]\nname = \"two\"\nsources = [\"b.asm\"]\n",
		"a.asm":         "* = $0801\n rts\n",
		"b.asm":         "* = $0900\n rts\n",
	})
	if _, out, _ := exec(t, Env{}, "build", root); !strings.Contains(out, "one: built build/one.prg") {
		t.Errorf("default target: %q", out)
	}
	if _, out, _ := exec(t, Env{}, "build", "-target", "two", root); !strings.Contains(out, "two: built build/two.prg") {
		t.Errorf("-target two: %q", out)
	}
}

func TestBuildRespectsTrust(t *testing.T) {
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": goodSrc})
	var got []bool
	env := func(trusted bool) Env {
		return Env{
			LoadSettings: func() (settings.Settings, error) {
				s := settings.Default()
				if trusted {
					c, err := settings.CanonicalFolder(root)
					if err != nil {
						t.Fatal(err)
					}
					s.Trust.Folders = []string{c}
				}
				return s, nil
			},
			Build: func(_ context.Context, _ *project.Project, _ string, o build.Options) (*build.Result, error) {
				got = append(got, o.Trusted)
				if !o.Trusted {
					return nil, build.ErrNeedsTrust
				}
				return &build.Result{Target: "main", OK: true}, nil
			},
		}
	}
	code, out := execBoth(t, env(false), "build", root)
	if code != ExitUsage || !strings.Contains(out, "File > Trust Project Folder") || !strings.Contains(out, "not trusted") {
		t.Fatalf("untrusted: %d %q", code, out)
	}
	code, out = execBoth(t, env(false), "build", "-json", root)
	var doc BuildDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil || code != ExitUsage || doc.OK || !strings.Contains(doc.Error, "Trust Project Folder") {
		t.Fatalf("untrusted json: %d %q", code, out)
	}
	if code, _, _ := exec(t, env(true), "build", root); code != ExitOK {
		t.Fatalf("trusted: %d", code)
	}
	if len(got) != 3 || got[0] || got[1] || !got[2] {
		t.Errorf("Trusted options %v", got)
	}
}

func TestBuildToolMissingSaysTheNextStep(t *testing.T) {
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": goodSrc})
	env := Env{Build: func(context.Context, *project.Project, string, build.Options) (*build.Result, error) {
		return nil, build.ErrToolMissing
	}}
	code, out := execBoth(t, env, "build", root)
	if code != ExitFailed || !strings.Contains(out, "choose Tools") {
		t.Fatalf("%d %q", code, out)
	}
}

func TestBuildCancelled(t *testing.T) {
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": goodSrc})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	code, out := execBoth(t, Env{Ctx: ctx}, "build", root)
	if code != ExitSignal || !strings.Contains(out, "Cancelled.") {
		t.Fatalf("%d %q", code, out)
	}
}

func TestSettingsErrorIsAProjectError(t *testing.T) {
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": goodSrc})
	env := Env{LoadSettings: func() (settings.Settings, error) { return settings.Default(), errors.New("settings: bad") }}
	code, out := execBoth(t, env, "build", root)
	if code != ExitUsage || !strings.Contains(out, "settings file cannot be read") {
		t.Fatalf("%d %q", code, out)
	}
}

func TestTestPassAndFail(t *testing.T) {
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": goodSrc})
	code, out, errOut := exec(t, Env{}, "test", root)
	if code != ExitFailed || !strings.Contains(errOut, `error: Test "slow check" failed`) || strings.Contains(out, "error:") {
		t.Fatalf("code %d %q", code, errOut)
	}
	out += errOut
	for _, want := range []string{
		`src/main.asm:5:3: info: Test "stores one" passed (`,
		`src/main.asm:6:3: error: Test "slow check" failed (`,
		"cycles = ",
		"6502 tests: 1 passed, 1 failed, 0 need ROMs.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}

	code, out, _ = exec(t, Env{}, "test", "-json", root)
	var doc TestDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if code != ExitFailed || doc.OK || doc.Passed != 1 || doc.Failed != 1 || len(doc.Tests) != 2 || doc.Command != "test" {
		t.Fatalf("code %d doc %+v", code, doc)
	}
	if r := doc.Tests[0]; r.Name != "stores one" || r.Status != "pass" || r.File != "src/main.asm" || r.Line != 5 || r.Cycles == 0 {
		t.Errorf("row 0: %+v", r)
	}
	if r := doc.Tests[1]; r.Status != "fail" || !strings.Contains(r.Message, "failed") {
		t.Errorf("row 1: %+v", r)
	}

	// -run picks tests by a part of the name, in any case
	code, out, _ = exec(t, Env{}, "test", root, "-run", "STORES")
	if code != ExitOK || !strings.Contains(out, "6502 tests: 1 passed, 0 failed") || strings.Contains(out, "slow check") {
		t.Fatalf("-run: %d %q", code, out)
	}
}

func TestTestAllPass(t *testing.T) {
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": passSrc})
	code, out, _ := exec(t, Env{}, "test", root)
	if code != ExitOK || !strings.Contains(out, "1 passed, 0 failed") {
		t.Fatalf("%d %q", code, out)
	}
	code, out, _ = exec(t, Env{}, "test", "-json", root)
	var doc TestDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil || code != ExitOK || !doc.OK || doc.Problems == nil {
		t.Fatalf("%d %v %s", code, err, out)
	}
}

func TestTestWithoutTestsAndWithBadDirective(t *testing.T) {
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": "* = $0801\n rts\n"})
	if code, out := execBoth(t, Env{}, "test", root); code != ExitOK || !strings.Contains(out, "No tests found") {
		t.Fatalf("no tests: %d %q", code, out)
	}
	bad := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": "* = $0801\ngo rts\n; @test \"x\" jump go\n"})
	code, out := execBoth(t, Env{}, "test", bad)
	if code != ExitFailed || !strings.Contains(out, "src/main.asm:3:") || !strings.Contains(out, "error") {
		t.Fatalf("bad directive: %d %q", code, out)
	}
}

func TestTestBrokenSourceFailsTheBuild(t *testing.T) {
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": "* = $0801\n lda #$zz\n; @test \"x\" call start\n"})
	code, out := execBoth(t, Env{}, "test", root)
	if code != ExitFailed || !strings.Contains(out, "src/main.asm:2:") || !strings.Contains(out, "cannot run") {
		t.Fatalf("%d %q", code, out)
	}
}

func TestOneLine(t *testing.T) {
	if got := oneLine("a\r\nb\tc\x00d  e\n", 100); got != "a b c d e" {
		t.Errorf("%q", got)
	}
	if got := oneLine(strings.Repeat("x", 50), 10); got != "xxxxxxxxxx..." {
		t.Errorf("%q", got)
	}
	if got := oneLine(strings.Repeat("é", 50), 11); !strings.HasSuffix(got, "...") || strings.ContainsRune(got, '\ufffd') {
		t.Errorf("%q", got)
	}
}

func TestOneLineStripsC1AndBidi(t *testing.T) {
	if got := oneLine("bad\u009b31m \u202eevil\u2066x\u2069\u2028", 100); strings.ContainsAny(got, "\u009b\u202e\u2066\u2069\u2028") || got != "bad 31m evil x" {
		t.Errorf("%q", got)
	}
	ps := problemsOf([]toolchain.Diagnostic{{File: "a\x1b]0;pwn\x07.asm", Message: "m", Tool: "acme\x1b[2J"}})
	if strings.ContainsRune(ps[0].File, 0x1b) || strings.ContainsRune(ps[0].Tool, 0x1b) {
		t.Errorf("%+v", ps[0])
	}
}

func TestProblemString(t *testing.T) {
	for _, c := range []struct {
		p    Problem
		want string
	}{
		{Problem{File: "src/a.asm", Line: 3, Col: 4, Severity: "error", Message: "m"}, "src/a.asm:3:4: error: m"},
		{Problem{File: "src/a.asm", Line: 3, Severity: "warning", Message: "m"}, "src/a.asm:3: warning: m"},
		{Problem{File: "a.asm", Severity: "info", Message: "m"}, "a.asm: info: m"},
		{Problem{Severity: "error", Message: "m"}, "error: m"},
	} {
		if got := c.p.String(); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}

// fakeSession is an emulator that ends when told to.
type fakeSession struct {
	done chan struct{}
	once sync.Once
	err  error
}

func (s *fakeSession) Stop() error             { s.once.Do(func() { close(s.done) }); return nil }
func (s *fakeSession) Exited() <-chan struct{} { return s.done }
func (s *fakeSession) ExitErr() error          { return s.err }
func (s *fakeSession) Output() string          { return "" }

// fakeVICE writes a file that passes for the emulator program.
func fakeVICE(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script tools")
	}
	p := filepath.Join(t.TempDir(), "x64sc")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// runEnv makes the environment of a run with a fake emulator that ends after
// life (or with Stop).
func runEnv(t *testing.T, set settings.Settings, life time.Duration, exitErr error, launched *[]vice.Program) Env {
	t.Helper()
	return Env{
		LoadSettings: func() (settings.Settings, error) { return set, nil },
		NewController: func(wake func()) *ide.Controller {
			deps := ide.Deps{
				LoadSettings: func() (settings.Settings, error) { return set, nil },
				SettingsPath: func() (string, error) { return "settings.toml", nil },
				Build:        build.Build,
				Launch: func(_ context.Context, _ vice.Config, prog vice.Program) (ide.Session, error) {
					*launched = append(*launched, prog)
					s := &fakeSession{done: make(chan struct{}), err: exitErr}
					if life > 0 {
						time.AfterFunc(life, func() { _ = s.Stop() })
					}
					return s, nil
				},
				Shutdown: func() error { return nil },
			}
			return ide.NewController(deps, wake)
		},
	}
}

func TestRunBuildsLaunchesAndWaits(t *testing.T) {
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": goodSrc})
	set := settings.Default()
	set.Vice = map[string]string{"c64": fakeVICE(t)}
	var launched []vice.Program
	code, out, errOut := exec(t, runEnv(t, set, 150*time.Millisecond, nil, &launched), "run", root)
	if code != ExitOK || errOut != "" {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	if len(launched) != 1 || !strings.HasSuffix(filepath.ToSlash(launched[0].Path), "build/main.prg") {
		t.Fatalf("launched %+v", launched)
	}
	if !strings.Contains(out, "main: built build/main.prg") || !strings.Contains(out, "main is running in VICE") {
		t.Errorf("output %q", out)
	}
}

func TestRunStopsOnCancel(t *testing.T) {
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": goodSrc})
	set := settings.Default()
	set.Vice = map[string]string{"c64": fakeVICE(t)}
	var launched []vice.Program
	env := runEnv(t, set, 0, nil, &launched) // the emulator never ends by itself
	ctx, cancel := context.WithCancel(context.Background())
	env.Ctx = ctx
	time.AfterFunc(300*time.Millisecond, cancel)
	code, out, _ := exec(t, env, "run", root)
	if code != ExitSignal || !strings.Contains(out, "Stopped.") {
		t.Fatalf("%d %q", code, out)
	}
}

func TestRunCrashedEmulator(t *testing.T) {
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": goodSrc})
	set := settings.Default()
	set.Vice = map[string]string{"c64": fakeVICE(t)}
	var launched []vice.Program
	code, out := execBoth(t, runEnv(t, set, 100*time.Millisecond, errors.New("exit status 1"), &launched), "run", root)
	if code != ExitFailed || !strings.Contains(out, "The emulator ended with an error.") {
		t.Fatalf("%d %q", code, out)
	}
}

func TestRunBuildFailureAndMissingVICE(t *testing.T) {
	bad := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": " lda #$zz\n"})
	var launched []vice.Program
	set := settings.Default()
	set.Vice = map[string]string{"c64": fakeVICE(t)}
	code, out := execBoth(t, runEnv(t, set, time.Millisecond, nil, &launched), "run", bad)
	if code != ExitFailed || len(launched) != 0 || !strings.Contains(out, "src/main.asm:1:") || !strings.Contains(out, "build failed") {
		t.Fatalf("build failure: %d %q", code, out)
	}

	good := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": goodSrc})
	set = settings.Default()
	set.Vice = map[string]string{"c64": filepath.Join(t.TempDir(), "missing-vice")}
	code, out = execBoth(t, runEnv(t, set, time.Millisecond, nil, &launched), "run", good)
	if code != ExitFailed || len(launched) != 0 || !strings.Contains(out, "VICE is not set. Open PageZero, choose Tools") {
		t.Fatalf("no VICE: %d %q", code, out)
	}
}

func TestTestMessagesAreText(t *testing.T) {
	src := "* = $0801\nstart rts\n; @test \"nolabel\" call nope\n; @test \"oops\" cal start\n"
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": src})
	code, out := execBoth(t, Env{}, "test", root)
	if code != ExitFailed {
		t.Fatalf("code %d", code)
	}
	for _, want := range []string{`the label nope is not in the program`, "6502 test: cal is not known; use a="} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "t65_") {
		t.Errorf("an internal code reached the output:\n%s", out)
	}
	// The language of the settings counts.
	pl := Env{LoadSettings: func() (settings.Settings, error) {
		var set settings.Settings
		set.UI.Language = "pl"
		return set, nil
	}}
	_, out = execBoth(t, pl, "test", root)
	if strings.Contains(out, "t65_") || strings.Contains(out, "is not in the program") {
		t.Errorf("Polish settings, English or raw output:\n%s", out)
	}
}

func TestHelpIsOnStdoutWithExitZero(t *testing.T) {
	for _, args := range [][]string{
		{"help", "--help"}, {"help", "-h"}, {"build", "--help"}, {"test", "-h"}, {"run", "--help"},
		{"help", "build"}, {"help", "mcp"}, {"help", "lsp"}, {"help", "dap"},
	} {
		code, out, errOut := exec(t, Env{}, args...)
		if code != ExitOK || out == "" || errOut != "" {
			t.Errorf("%v: %d out %q err %q", args, code, out, errOut)
		}
	}
	for _, name := range []string{"mcp", "lsp", "dap"} {
		_, out, _ := exec(t, Env{}, "help", name)
		if strings.TrimSpace(out) != ServerUsage(name) {
			t.Errorf("help %s differs from ServerUsage", name)
		}
		if !strings.Contains(ServerUsage(name), "-h") {
			t.Errorf("usage of %s does not mention -h", name)
		}
	}
	if !strings.Contains(ServerUsage("lsp"), "--stdio") {
		t.Error("usage of lsp lacks --stdio")
	}
}

func TestErrorsGoToStderrResultsToStdout(t *testing.T) {
	code, out, errOut := exec(t, Env{}, "build", filepath.Join(t.TempDir(), "nonexistent"))
	if code != ExitUsage || out != "" || !strings.Contains(errOut, "does not exist") {
		t.Errorf("missing folder: %d %q %q", code, out, errOut)
	}
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": goodSrc})
	code, out, errOut = exec(t, Env{}, "test", root)
	if code != ExitFailed || strings.Contains(out, "error:") || !strings.Contains(errOut, "error:") || !strings.Contains(out, "6502 tests:") {
		t.Errorf("test: %d %q %q", code, out, errOut)
	}
	// -json stays on stdout, and errors in it are not escaped.
	code, out, errOut = exec(t, Env{}, "build", "-json", filepath.Join(t.TempDir(), "nonexistent"))
	if code != ExitUsage || errOut != "" || !json.Valid([]byte(out)) {
		t.Errorf("json: %d %q %q", code, out, errOut)
	}
}

func TestJSONIsNotHTMLEscaped(t *testing.T) {
	var so bytes.Buffer
	c := &cmd{env: Env{Stdout: &so}}
	c.printJSON(map[string]string{"error": "File > Trust Project Folder & <go>"})
	if got := so.String(); got != "{\"error\":\"File > Trust Project Folder & <go>\"}\n" {
		t.Errorf("%q", got)
	}
}

func TestMiddleEllipsis(t *testing.T) {
	if got := MiddleEllipsis("/short/path", 160); got != "/short/path" {
		t.Errorf("%q", got)
	}
	long := "/Users/someone/very/long/" + strings.Repeat("deep/", 40) + "myproject"
	got := MiddleEllipsis(long, 80)
	if len(got) > 80 || !strings.Contains(got, "...") || !strings.HasSuffix(got, "/myproject") || !strings.HasPrefix(got, "/Users") {
		t.Errorf("%q", got)
	}
}

func TestTestOutputIsPolishWithPolishSettings(t *testing.T) {
	pl := Env{LoadSettings: func() (settings.Settings, error) {
		var set settings.Settings
		set.UI.Language = "pl"
		return set, nil
	}}
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": goodSrc})
	_, out := execBoth(t, pl, "test", root)
	if !strings.Contains(out, "Testy 6502: zaliczone 1, niezaliczone 1") {
		t.Errorf("summary not Polish:\n%s", out)
	}
	none := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": "* = $0801\n rts\n"})
	_, out = execBoth(t, pl, "test", none)
	if !strings.Contains(out, "Nie znaleziono testów") {
		t.Errorf("no-tests line not Polish:\n%s", out)
	}
	for _, en := range []string{"No tests found", "6502 tests:", "passed", "failed (", "Cancelled", "cannot run"} {
		if strings.Contains(out, en) {
			t.Errorf("English text %q remains:\n%s", en, out)
		}
	}
	_, out = execBoth(t, pl, "test", root)
	for _, en := range []string{"6502 tests:", " passed (", "need ROMs", "expected"} {
		if strings.Contains(out, en) {
			t.Errorf("English text %q remains:\n%s", en, out)
		}
	}
}

// TestBuildOutputIsPolishWithPolishSettings checks that build speaks the
// language of the settings like test does. The settings are injected and HOME
// points to an empty folder, so the real configuration is never read.
func TestBuildOutputIsPolishWithPolishSettings(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	pl := Env{LoadSettings: func() (settings.Settings, error) {
		var set settings.Settings
		set.UI.Language = "pl"
		return set, nil
	}}
	englishOnly := []string{"built ", "build failed", "up to date", "does not exist", "There is no", "Open PageZero", "errors:", "warning", "has no target", "Stopped"}
	check := func(what, out string, want string) {
		t.Helper()
		if !strings.Contains(out, want) {
			t.Errorf("%s: lacks %q:\n%s", what, want, out)
		}
		for _, en := range englishOnly {
			if strings.Contains(out, en) {
				t.Errorf("%s: English text %q remains:\n%s", what, en, out)
			}
		}
	}
	ok := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": passSrc})
	_, out := execBoth(t, pl, "build", ok)
	check("built", out, "zbudowano build/main.prg")
	_, out = execBoth(t, pl, "build", ok)
	check("up to date", out, "bez zmian")
	bad := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": "* = $0801\n lda #$zz\n"})
	_, out = execBoth(t, pl, "build", bad)
	check("failed", out, "budowanie nie powiodło się, błędy: 2, ostrzeżenia: 0")
	_, out = execBoth(t, pl, "build", filepath.Join(t.TempDir(), "none"))
	check("no folder", out, "nie istnieje")
	_, out = execBoth(t, pl, "build", t.TempDir())
	check("no project", out, "nie ma pliku pagezero.toml")
	_, out = execBoth(t, pl, "build", "-target", "zzz", ok)
	check("no target", out, "nie ma celu")
	// The same project in English still speaks English.
	_, out = execBoth(t, Env{}, "build", bad)
	if !strings.Contains(out, "build failed, errors: 2, warnings: 0") {
		t.Errorf("English settings:\n%s", out)
	}
}

func TestPolishCounts(t *testing.T) {
	c := &cmd{}
	c.tr = c.translator(&loaded{set: func() settings.Settings { s := settings.Default(); s.UI.Language = "pl"; return s }()})
	for n, want := range map[int]string{1: "1 bajt", 2: "2 bajty", 5: "5 bajtów", 12: "12 bajtów", 22: "22 bajty"} {
		if got := c.count("byte", n); got != want {
			t.Errorf("%d: %q want %q", n, got, want)
		}
	}
	if got := c.count("warning", 3); got != "ostrzeżenia: 3" {
		t.Error(got)
	}
	// A keyed tool message is worded in Polish.
	if got := c.keyedText("bld_spindle_no_tool", "spindle"); !strings.Contains(got, "Nie znaleziono Spindle") {
		t.Errorf("keyed text %q", got)
	}
	if got := c.keyedText("no_such_key_x", "v"); got != "" {
		t.Errorf("unknown key gave %q", got)
	}
}

func TestDistanceAndTypoHint(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{{"build", "build", 0}, {"bild", "build", 1}, {"biuld", "build", 1}, {"tset", "test", 1}, {"", "run", 3}, {"rn", "run", 1}, {"abc", "xyz", 3}} {
		if got := Distance(c.a, c.b); got != c.want {
			t.Errorf("Distance(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	for word, want := range map[string]string{"bild": "build", "tset": "test", "hlep": "help", "ru": "run", "myproject": "", "main.asm": "", "a/build": "", "": ""} {
		if got := NearCommand(word); got != want {
			t.Errorf("NearCommand(%q) = %q, want %q", word, got, want)
		}
	}
	t.Setenv("LC_ALL", "en_US.UTF-8")
	dir := t.TempDir()
	t.Chdir(dir)
	if h := TypoHint("bild"); h != `"bild" is not a command. Did you mean "build"? Opening it as a file.` {
		t.Errorf("hint %q", h)
	}
	if err := os.Mkdir("bild", 0o755); err != nil { // a folder of that name: no hint
		t.Fatal(err)
	}
	if h := TypoHint("bild"); h != "" {
		t.Errorf("hint for an existing folder: %q", h)
	}
	t.Setenv("LC_ALL", "pl_PL.UTF-8")
	if h := TypoHint("tset"); !strings.Contains(h, "nie jest poleceniem") || strings.Contains(h, "Did you") {
		t.Errorf("pl hint %q", h)
	}
}
