package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"pagezero/internal/extools"
	"pagezero/internal/settings"
)

func makeApp(t *testing.T, plist string, files ...string) string {
	t.Helper()
	app := filepath.Join(t.TempDir(), "Thing.app")
	macos := filepath.Join(app, "Contents", "MacOS")
	if err := os.MkdirAll(macos, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(macos, f), []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if plist != "" {
		doc := "<plist><dict><key>CFBundleName</key><string>n</string><key>CFBundleExecutable</key><string>" + plist + "</string></dict></plist>"
		if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return app
}

// A .app bundle stands for the program inside it (audit 49, C49-P2).
func TestToolPathAcceptsAppBundle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("executable bits")
	}
	acme, _ := extools.ByID("acme")
	// Info.plist names the program.
	app := makeApp(t, "runme", "runme", "other")
	got, key, _ := xtCheckPath(acme, app)
	if key != "" || got != filepath.Join(app, "Contents", "MacOS", "runme") {
		t.Errorf("plist: %q %q", got, key)
	}
	// No plist: the tool's own program name.
	app = makeApp(t, "", "other", acme.Program)
	if got, key, _ := xtCheckPath(acme, app); key != "" || filepath.Base(got) != acme.Program {
		t.Errorf("program name: %q %q", got, key)
	}
	// No plist, one program: that one.
	app = makeApp(t, "", "solo")
	if got, key, _ := xtCheckPath(acme, app); key != "" || filepath.Base(got) != "solo" {
		t.Errorf("single: %q %q", got, key)
	}
	// A plist name that climbs out of the bundle is ignored.
	app = makeApp(t, "../../../etc/passwd", "a", "b")
	if _, key, _ := xtCheckPath(acme, app); key != "xt_path_not_file" {
		t.Errorf("escape: %q", key)
	}
	// Two programs and no hint, or a plain folder: refused with the next step.
	app = makeApp(t, "", "a", "b")
	if _, key, _ := xtCheckPath(acme, app); key != "xt_path_not_file" {
		t.Errorf("ambiguous: %q", key)
	}
	if _, key, _ := xtCheckPath(acme, t.TempDir()); key != "xt_path_not_file" {
		t.Errorf("folder: %q", key)
	}
}

func TestToolPathHomeAndVariables(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("HOME")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	prog := filepath.Join(home, "bin", "acme")
	if err := os.MkdirAll(filepath.Dir(prog), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prog, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	acme, _ := extools.ByID("acme")
	if got, key, _ := xtCheckPath(acme, "~/bin/acme"); key != "" || got != prog {
		t.Errorf("~: %q %q", got, key)
	}
	for _, in := range []string{`%ProgramFiles%\VICE\x64sc.exe`, "$HOME/bin/acme"} {
		if _, key, _ := xtCheckPath(acme, in); key != "xt_path_vars" {
			t.Errorf("%q: %q", in, key)
		}
	}
}

// Locate with a bundle saves the program inside it; with a plain folder it
// says what to choose and saves nothing.
func TestToolLocateAppBundle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("executable bits")
	}
	s, cfgPath := testToolsState(t)
	s.openTools("acme")
	tl, _ := s.xt.selected()
	app := makeApp(t, "runme", "runme")
	pick := func(p string) {
		s.dlg.chooseFile = func() (string, error) { return p, nil }
		s.xtLocate(tl)
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			s.pollDialogs()
			s.settleBg()
			if !s.dlg.busy {
				break
			}
		}
	}
	pick(t.TempDir())
	if !strings.Contains(s.xt.note, "folder") {
		t.Errorf("note %q", s.xt.note)
	}
	pick(app)
	set, _, err := settings.Load(cfgPath)
	if want := filepath.Join(app, "Contents", "MacOS", "runme"); err != nil || set.Tools.Acme != want {
		t.Errorf("saved %q (%v), want %q", set.Tools.Acme, err, want)
	}
}
