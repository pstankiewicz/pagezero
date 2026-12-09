package extools

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/settings"
)

func TestRunnerRunsArgvWithoutShell(t *testing.T) {
	var calls []string
	fake := func(ctx context.Context, path string, args []string, out io.Writer) error {
		calls = append(calls, path+" | "+strings.Join(args, " | "))
		fmt.Fprint(out, "==> Downloading\r==> 50%\r==> Pouring vice\nok\n")
		return nil
	}
	rn := Runner{Exec: fake, GOOS: "darwin", Resolve: func(n string) (string, error) { return "/opt/homebrew/bin/" + n, nil }}
	vice, _ := ByID("vice_c64")
	var log Log
	if err := rn.Run(context.Background(), vice.RecipesFor("darwin")[0], &log); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0] != "/opt/homebrew/bin/brew | install | vice" {
		t.Errorf("calls %q", calls)
	}
	lines, _ := log.Lines()
	if strings.Join(lines, "\n") != "$ brew install vice\n==> Pouring vice\nok" {
		t.Errorf("log %q", lines)
	}
}

func TestRunnerRefusesShownMethods(t *testing.T) {
	ran := false
	fake := func(context.Context, string, []string, io.Writer) error { ran = true; return nil }
	for _, r := range []Recipe{
		{Method: Apt, OS: "linux", Packages: []string{"vice"}},
		{Method: Dnf, OS: "linux", Packages: []string{"git"}},
		{Method: Scoop, OS: "windows", Packages: []string{"cc65"}},
		{Method: Download, OS: "linux"},
		{Method: Brew, OS: "darwin", Packages: []string{"vice"}}, // another OS
	} {
		rn := Runner{Exec: fake, GOOS: "linux", Resolve: func(n string) (string, error) { return "/usr/bin/" + n, nil }}
		if r.Method == Brew {
			rn.GOOS = "windows"
		}
		var log Log
		if err := rn.Run(context.Background(), r, &log); !errors.Is(err, ErrNotRunnable) {
			t.Errorf("%s: %v", r.Method, err)
		}
	}
	if ran {
		t.Error("ran a shown method")
	}
}

func TestRunnerStopsAtFailure(t *testing.T) {
	n := 0
	fake := func(context.Context, string, []string, io.Writer) error { n++; return errors.New("exit status 1") }
	rn := Runner{Exec: fake, GOOS: "windows", Resolve: func(n string) (string, error) { return `C:\x\` + n + ".exe", nil }}
	r := Recipe{Method: Winget, OS: "windows", Packages: []string{"A.B", "C.D"}}
	var log Log
	if err := rn.Run(context.Background(), r, &log); err == nil || n != 1 {
		t.Errorf("err %v after %d runs", err, n)
	}
	rn.Resolve = func(string) (string, error) { return "", settings.ErrNotFound }
	if err := rn.Run(context.Background(), r, &log); err == nil || !strings.Contains(err.Error(), "winget was not found") {
		t.Errorf("missing winget: %v", err)
	}
}

func TestLogCaps(t *testing.T) {
	var log Log
	notified := 0
	log.Notify = func() { notified++ }
	for i := 0; i < MaxLogLines+50; i++ {
		fmt.Fprintf(&log, "line %d\n", i)
	}
	log.Write([]byte(strings.Repeat("x", 5000) + "\x1b[1m\x00"))
	lines, _ := log.Lines()
	if len(lines) != MaxLogLines+1 || lines[0] != "line 50" {
		t.Errorf("%d lines, first %q", len(lines), lines[0])
	}
	if l := lines[len(lines)-1]; len(l) != MaxLogLineLen || strings.ContainsAny(l, "\x1b\x00") {
		t.Errorf("last line %d bytes", len(l))
	}
	if notified == 0 {
		t.Error("no notification")
	}
}

// helperExe writes a small script to stand for a tool (Unix only).
func helperExe(t *testing.T, name, out string, code int) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	os.WriteFile(p, []byte(fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' %q\nexit %d\n", out, code)), 0o755)
	return p
}

func TestCheckStates(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script tools")
	}
	s := settings.Default()
	vice, _ := ByID("vice_c64")
	java, _ := ByID("java")
	dasm, _ := ByID("dasm")
	ctx := context.Background()

	s.Vice["c64"] = helperExe(t, "x64sc", "x64sc (VICE 3.10)", 0)
	if st := Check(ctx, vice, Env{Settings: s}); st.Status != Found || st.Version != "3.10" || !st.Set {
		t.Errorf("vice: %+v", st)
	}
	s.Vice["c64"] = helperExe(t, "x64sc", "x64sc (VICE 3.6)", 0)
	if st := Check(ctx, vice, Env{Settings: s}); st.Status != Old {
		t.Errorf("old vice: %+v", st)
	}
	s.Vice["c64"] = "/no/such/x64sc"
	if st := Check(ctx, vice, Env{Settings: s}); st.Status != Broken || st.Path != "/no/such/x64sc" {
		t.Errorf("bad path: %+v", st)
	}
	s.Tools.Java = helperExe(t, "java", "Unable to locate a Java Runtime.", 1)
	if st := Check(ctx, java, Env{Settings: s}); st.Status != Broken {
		t.Errorf("java stub: %+v", st)
	}
	s.Tools.Java = helperExe(t, "java", `openjdk version "1.8.0_401"`, 0)
	if st := Check(ctx, java, Env{Settings: s}); st.Status != Old || st.Version != "1.8.0_401" {
		t.Errorf("java 8: %+v", st)
	}
	// DASM prints its banner and exits 1: still found.
	s.Tools.Dasm = helperExe(t, "dasm", "DASM 2.20.18", 1)
	if st := Check(ctx, dasm, Env{Settings: s}); st.Status != Found || st.Version != "2.20.18" {
		t.Errorf("dasm: %+v", st)
	}
	// A fake runner: the probe arguments are the table's.
	var gotArgs []string
	env := Env{Settings: s, Run: func(_ context.Context, p string, args []string) (string, error) {
		gotArgs = args
		return "", errors.New("killed")
	}}
	s.Vice["c64"] = helperExe(t, "x64sc", "", 0)
	env.Settings = s
	if st := Check(ctx, vice, env); st.Status != Broken || strings.Join(gotArgs, " ") != "--version" {
		t.Errorf("killed probe: %+v %v", st, gotArgs)
	}
}

func TestCheckFilesAndFolders(t *testing.T) {
	s := settings.Default()
	ctx := context.Background()
	comal, _ := ByID("comal80")
	if st := Check(ctx, comal, Env{Settings: s}); st.Status != Missing {
		t.Errorf("unset: %+v", st)
	}
	img := filepath.Join(t.TempDir(), "comal.crt")
	os.WriteFile(img, []byte("C64 CARTRIDGE"), 0o644)
	s.Images["comal80"] = img
	if st := Check(ctx, comal, Env{Settings: s}); st.Status != Found || st.Path != img {
		t.Errorf("image: %+v", st)
	}
	s.Images["comal80"] = "relative.crt"
	if st := Check(ctx, comal, Env{Settings: s}); st.Status != Broken {
		t.Errorf("relative: %+v", st)
	}
	hvsc, _ := ByID("hvsc")
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "C64Music", "DOCUMENTS"), 0o755)
	s.SID.HVSCPath = root
	if st := Check(ctx, hvsc, Env{Settings: s}); st.Status != Found {
		t.Errorf("hvsc parent: %+v", st)
	}
	s.SID.HVSCPath = t.TempDir()
	if st := Check(ctx, hvsc, Env{Settings: s}); st.Status != Broken {
		t.Errorf("empty hvsc: %+v", st)
	}
	// prog8c set to its jar is checked as a file, never run.
	jar := filepath.Join(t.TempDir(), "prog8c-14.0-all.jar")
	os.WriteFile(jar, []byte("PK"), 0o644)
	s.Tools.Prog8c = jar
	prog8, _ := ByID("prog8c")
	ran := false
	env := Env{Settings: s, Run: func(context.Context, string, []string) (string, error) { ran = true; return "", nil }}
	if st := Check(ctx, prog8, env); st.Status != Found || ran {
		t.Errorf("prog8 jar: %+v ran=%v", st, ran)
	}
}

func TestSearchAfterFindsKegOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix layout")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	bin := filepath.Join(home, "opt", "llvm", "bin")
	os.MkdirAll(bin, 0o755)
	os.WriteFile(filepath.Join(bin, "clangd"), []byte("#!/bin/sh\necho 'clangd version 23.1.7'\n"), 0o755)
	tl := Tool{ID: "x", Program: "pz-test-clangd-nowhere", Probe: Probe{Kind: ProbeFile},
		Recipes: []Recipe{{Method: Brew, OS: "darwin", Packages: []string{"llvm"}, SearchAfter: []string{"$HOME/opt/*/bin"}}}}
	tl.Program = "clangd"
	got, ok := searchAfter(tl, "darwin")
	if !ok || got != filepath.Join(bin, "clangd") {
		t.Errorf("searchAfter = %q %v", got, ok)
	}
	if ExpandSearch("%LOCALAPPDATA%/x") != nil && os.Getenv("LOCALAPPDATA") == "" {
		t.Error("unset variable expanded")
	}
	if ExpandSearch("relative/*") != nil {
		t.Error("relative pattern")
	}
}

func TestToolsDir(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	cfg := func() (string, error) { return "/Users/u/Library/Application Support", nil }
	home := func() (string, error) { return "/home/u", nil }
	for _, c := range []struct {
		goos string
		env  map[string]string
		want string
	}{
		{"darwin", nil, filepath.Join("/Users/u/Library/Application Support", "pagezero", "tools")},
		{"linux", nil, filepath.Join("/home/u", ".local", "share", "pagezero", "tools")},
		{"linux", map[string]string{"XDG_DATA_HOME": "/data"}, filepath.Join("/data", "pagezero", "tools")},
	} {
		got, err := toolsDir(c.goos, env(c.env), cfg, home)
		if err != nil || got != c.want {
			t.Errorf("%s: %q %v, want %q", c.goos, got, err, c.want)
		}
	}
	if _, err := toolsDir("windows", env(nil), cfg, home); err == nil {
		t.Error("windows without LOCALAPPDATA")
	}
}

func TestCheckURL(t *testing.T) {
	for _, u := range []string{"http://x.org", "file:///etc/passwd", "https://", "https://u:p@x.org/", "javascript:alert(1)", "https://x.org/a b"} {
		if CheckURL(u) == nil {
			t.Errorf("%q accepted", u)
		}
	}
	if CheckURL("https://vice-emu.sourceforge.io/") != nil {
		t.Error("good URL refused")
	}
}
