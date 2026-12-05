package music

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/settings"
)

// TestHelperProcess is the fake tracker and exporter: the test binary itself,
// started with PZ_HELPER set (the usual way of testing code that starts
// programs). The arguments after "--" are the song and the output.
func TestHelperProcess(t *testing.T) {
	mode := os.Getenv("PZ_HELPER")
	if mode == "" {
		return
	}
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}
	switch mode {
	case "exporter":
		if len(args) != 2 {
			os.Exit(4)
		}
		if _, err := os.Stat(args[0]); err != nil {
			os.Exit(5)
		}
		if err := os.WriteFile(args[1], goodTune().bytes(), 0o644); err != nil {
			os.Exit(6)
		}
	case "garbage":
		_ = os.WriteFile(args[1], []byte("this is not a tune"), 0o644)
	case "nothing":
	case "fail":
		os.Stderr.WriteString("boom\n")
		os.Exit(3)
	case "tracker":
		// Saves the song it is given, as a tracker does.
		if len(args) == 1 {
			_ = os.WriteFile(args[0], []byte("saved by the tracker"), 0o644)
		}
	}
	os.Exit(0)
}

func helperSettings(t *testing.T, mode string, args ...string) settings.Settings {
	t.Helper()
	t.Setenv("PZ_HELPER", mode)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	s := settings.Default()
	s.Trackers[settings.TrackerGoatTracker] = settings.Tracker{
		Program: exe, Exporter: exe,
		ExportArgs: append([]string{"-test.run=TestHelperProcess", "--"}, args...),
	}
	return s
}

func TestExportWritesAValidTune(t *testing.T) {
	dir := t.TempDir()
	song := filepath.Join(dir, "a.sng")
	out := filepath.Join(dir, "a.sid")
	if err := os.WriteFile(song, []byte("song"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := helperSettings(t, "exporter", "{song}", "{out}")
	if _, err := Export(context.Background(), s, settings.TrackerGoatTracker, song, out); err != nil {
		t.Fatal(err)
	}
	in, err := Read(out)
	if err != nil || in.Load != 0x1000 {
		t.Fatalf("%v %+v", err, in)
	}
	// No temporary file is left.
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".export-") {
			t.Errorf("left over: %s", e.Name())
		}
	}
}

func TestExportFailuresLeaveTheTuneAlone(t *testing.T) {
	dir := t.TempDir()
	song := filepath.Join(dir, "a.sng")
	out := filepath.Join(dir, "a.sid")
	_ = os.WriteFile(song, []byte("song"), 0o644)
	_ = os.WriteFile(out, []byte("the old tune"), 0o644)
	for _, mode := range []string{"garbage", "nothing", "fail"} {
		s := helperSettings(t, mode, "{song}", "{out}")
		_, err := Export(context.Background(), s, settings.TrackerGoatTracker, song, out)
		var ee *ExportError
		if !errors.As(err, &ee) {
			t.Errorf("%s: %v", mode, err)
		}
		if b, _ := os.ReadFile(out); string(b) != "the old tune" {
			t.Errorf("%s: the old tune was changed", mode)
		}
	}
	s := helperSettings(t, "fail", "{song}", "{out}")
	_, err := Export(context.Background(), s, settings.TrackerGoatTracker, song, out)
	var ee *ExportError
	if errors.As(err, &ee) && !strings.Contains(ee.Output, "boom") {
		t.Errorf("the output of the program is lost: %q", ee.Output)
	}
	// A missing song.
	if _, err := Export(context.Background(), s, settings.TrackerGoatTracker, filepath.Join(dir, "none.sng"), out); err == nil {
		t.Error("a missing song was exported")
	}
}

// gt2reloc 2.77 crashes on a path of 60 bytes or more, so the exporter gets
// paths relative to the song's folder.
func TestShortPath(t *testing.T) {
	dir := filepath.Join(string(filepath.Separator), "very", "long", "project", "folder", "music")
	cases := []struct{ path, want string }{
		{filepath.Join(dir, "a.sng"), "a.sng"},
		{filepath.Join(dir, ".export-1.sid"), ".export-1.sid"},
		{filepath.Join(dir, "-x.sng"), "." + string(filepath.Separator) + "-x.sng"},
		{filepath.Join(dir, "..", "out", "a.sid"), filepath.Join("..", "out", "a.sid")},
	}
	for _, c := range cases {
		if got := shortPath(dir, c.path); got != c.want {
			t.Errorf("shortPath(%q) = %q, want %q", c.path, got, c.want)
		}
	}
}

func TestNotConfigured(t *testing.T) {
	s := settings.Default()
	var ns *NotSetError
	if _, err := ProgramFor(s, settings.TrackerSIDWizard, "program"); !errors.As(err, &ns) || ns.Program != "program" {
		t.Errorf("%v", err)
	}
	if _, err := Export(context.Background(), s, settings.TrackerGoatTracker, "/x/a.sng", "/x/a.sid"); !errors.As(err, &ns) || ns.Program != "exporter" {
		t.Errorf("%v", err)
	}
	// An exporter without arguments for a tracker that has no default.
	exe, _ := os.Executable()
	s.Trackers[settings.TrackerSIDWizard] = settings.Tracker{Exporter: exe}
	if _, err := Export(context.Background(), s, settings.TrackerSIDWizard, "/x/a.swm", "/x/a.sid"); !errors.Is(err, ErrNoExportArgs) {
		t.Errorf("%v", err)
	}
	// A relative program path is refused, as everywhere.
	s.Trackers[settings.TrackerCheeseCutter] = settings.Tracker{Program: "tools/ccutter"}
	if _, err := ProgramFor(s, settings.TrackerCheeseCutter, "program"); err == nil {
		t.Error("a relative path was accepted")
	}
	if _, ok := TrackerByID("evil"); ok {
		t.Error("unknown tracker found")
	}
}

func TestStartAndWatch(t *testing.T) {
	dir := t.TempDir()
	song := filepath.Join(dir, "a.sng")
	tune := filepath.Join(dir, "a.sid")
	_ = os.WriteFile(song, []byte("v1"), 0o644)
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(song, old, old)
	s := helperSettings(t, "tracker")
	// The tracker is started with only the song; the helper needs the flags,
	// so go through the settings' exporter arguments for them.
	exe, _ := ProgramFor(s, settings.TrackerGoatTracker, "program")
	t.Setenv("PZ_HELPER", "tracker")
	sess, err := startWithArgs(exe, song, tune, "-test.run=TestHelperProcess", "--")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-sess.Done:
	case <-time.After(20 * time.Second):
		t.Fatal("the tracker did not end")
	}
	if sess.Running() {
		t.Error("still running")
	}
	if !sess.SongChanged() {
		t.Error("the save was not seen")
	}
	if sess.TuneChanged(tune) {
		t.Error("no tune was written")
	}
	sess.Mark(tune)
	if sess.SongChanged() {
		t.Error("changed after Mark")
	}
	// Relative paths are refused.
	if _, err := Start("tracker", song, tune); err == nil {
		t.Error("relative program accepted")
	}
}

// startWithArgs is Start with extra leading arguments, for the helper
// process.
func startWithArgs(exe, song, tune string, lead ...string) (*Session, error) {
	return startArgs(exe, song, tune, lead)
}
