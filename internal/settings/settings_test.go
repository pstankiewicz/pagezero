package settings

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLoadMissingGivesDefaults(t *testing.T) {
	s, unknown, err := Load(filepath.Join(t.TempDir(), "none.toml"))
	if err != nil || len(unknown) != 0 {
		t.Fatalf("err=%v unknown=%v", err, unknown)
	}
	if !reflect.DeepEqual(s, Default()) {
		t.Fatalf("got %+v", s)
	}
}

func TestParseUnknownKeys(t *testing.T) {
	src := "[ui]\nlanguage = \"pl\"\ncolour = 1\n[tools]\nacme = \"/x/acme\"\n64tass = \"t\"\nnope = \"z\"\n[vice]\nc64 = \"/v/x64sc\"\n"
	s, unknown, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if s.UI.Language != "pl" || s.Tools.Acme != "/x/acme" || s.Tools.Tass64 != "t" || s.Vice["c64"] != "/v/x64sc" {
		t.Fatalf("got %+v", s)
	}
	want := []string{"ui.colour", "tools.nope"}
	if !reflect.DeepEqual(unknown, want) {
		t.Fatalf("unknown = %v, want %v", unknown, want)
	}
}

func TestParseRejects(t *testing.T) {
	for _, src := range []string{
		"[ui]\nlanguage = \"p l\"\n",
		"[tools]\nacme = \"a\\u0000b\"\n",
		"[tools\n",
		"[ui]\nlanguage = 5\n",
	} {
		if _, _, err := Parse([]byte(src)); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
}

func TestLoadTooBig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.toml")
	if err := os.WriteFile(p, []byte("# "+strings.Repeat("x", MaxFileSize)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(p); err == nil {
		t.Fatal("accepted huge file")
	}
}

func TestSaveRoundTripAtomic(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sub", "pagezero")
	p := filepath.Join(dir, "settings.toml")
	s := Default()
	s.UI.Language = "pl"
	s.Tools.Acme = "/opt/acme"
	s.Tools.Tass64 = "64tass"
	s.Vice["c64"] = "/opt/x64sc"
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	got, unknown, err := Load(p)
	if err != nil || len(unknown) != 0 {
		t.Fatalf("err=%v unknown=%v", err, unknown)
	}
	if !reflect.DeepEqual(got, s) {
		t.Fatalf("got %+v want %+v", got, s)
	}
	// Overwrite and make sure no temporary files remain.
	s.UI.Language = "de"
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("leftover files: %v", entries)
	}
	bad := Default()
	bad.UI.Language = "x y"
	if err := bad.Save(p); err == nil {
		t.Fatal("saved invalid settings")
	}
}

func TestResolve(t *testing.T) {
	dir := t.TempDir()
	name := "fake-tool"
	file := name
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	full := filepath.Join(dir, file)
	if err := os.WriteFile(full, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	got, err := Resolve("", name)
	if err != nil || got != full {
		t.Fatalf("PATH lookup: %q %v", got, err)
	}
	got, err = Resolve(full, "other")
	if err != nil || got != full {
		t.Fatalf("explicit: %q %v", got, err)
	}
	if runtime.GOOS != "windows" {
		nox := filepath.Join(dir, "plain")
		os.WriteFile(nox, []byte("x"), 0o644)
		if _, err := Resolve(nox, "x"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("non-executable accepted: %v", err)
		}
	}
	for _, bad := range []string{"./tool", "sub/tool", "../tool"} {
		if _, err := Resolve(bad, "x"); !errors.Is(err, ErrNotFound) {
			t.Errorf("relative %q accepted: %v", bad, err)
		}
	}
	if _, err := Resolve("", "missing-tool"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	if _, err := Resolve("", ""); err == nil {
		t.Fatal("empty accepted")
	}
}

func TestResolveNeverCurrentDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("exec.LookPath semantics differ")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "here-tool"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("PATH", ".")
	if _, err := Resolve("", "here-tool"); err == nil {
		t.Fatal("found a program through a relative PATH entry")
	}
}

func TestVice(t *testing.T) {
	s := Default()
	s.Vice["c64"] = "/definitely/not/here/x64sc"
	if _, err := s.ViceProgram("c64", "x64sc"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestDebugHistoryLength(t *testing.T) {
	if s, _, err := Parse([]byte("")); err != nil || s.Debug.History() != 64 {
		t.Fatalf("default: %d, %v", s.Debug.History(), err)
	}
	if s, _, err := Parse([]byte("[debug]\nhistory_length = 200\n")); err != nil || s.Debug.History() != 200 {
		t.Fatalf("200: %d, %v", s.Debug.History(), err)
	}
	if s, _, err := Parse([]byte("[debug]\nhistory_length = 1024\n")); err != nil || s.Debug.History() != 1024 {
		t.Fatalf("1024: %d, %v", s.Debug.History(), err)
	}
	for _, src := range []string{"[debug]\nhistory_length = 1025\n", "[debug]\nhistory_length = -1\n", "[debug]\nhistory_length = \"x\"\n"} {
		if _, _, err := Parse([]byte(src)); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
}

func TestEmulatorVideo(t *testing.T) {
	s, _, err := Parse([]byte("[emulator]\nvideo = \"NTSC\"\nwarp_until_start = true\n"))
	if err != nil || !s.Emulator.NTSC() || !s.Emulator.WarpUntilStart {
		t.Fatalf("got %+v, %v", s.Emulator, err)
	}
	if s, _, err := Parse([]byte("")); err != nil || s.Emulator.NTSC() {
		t.Fatalf("default must be PAL: %+v, %v", s.Emulator, err)
	}
	if _, _, err := Parse([]byte("[emulator]\nvideo = \"secam\"\n")); err == nil {
		t.Fatal("accepted an unknown video standard")
	}
}

func TestEmulatorComfort(t *testing.T) {
	s, _, err := Parse([]byte(""))
	e := s.Emulator
	if err != nil || e.ConfirmOnExit || !e.Sound || !e.Reuse || !e.RememberWindow {
		t.Fatalf("defaults: %+v, %v", e, err)
	}
	s, unknown, err := Parse([]byte("[emulator]\nconfirm_on_exit = true\nsound = false\nreuse = false\nremember_window = false\n"))
	e = s.Emulator
	if err != nil || len(unknown) != 0 || !e.ConfirmOnExit || e.Sound || e.Reuse || e.RememberWindow {
		t.Fatalf("set: %+v, %v, %v", e, unknown, err)
	}
	// Setting one key leaves the defaults of the others.
	s, _, err = Parse([]byte("[emulator]\nsound = false\n"))
	if err != nil || s.Emulator.Sound || !s.Emulator.Reuse || !s.Emulator.RememberWindow {
		t.Fatalf("partial: %+v, %v", s.Emulator, err)
	}
	p := filepath.Join(t.TempDir(), "settings.toml")
	if err := SetEmulatorSound(p, false); err != nil {
		t.Fatal(err)
	}
	if s, _, err := Load(p); err != nil || s.Emulator.Sound {
		t.Fatalf("round trip: %+v, %v", s.Emulator, err)
	}
	if err := SetEmulatorSound(p, true); err != nil {
		t.Fatal(err)
	}
	if s, _, err := Load(p); err != nil || !s.Emulator.Sound {
		t.Fatalf("round trip: %+v, %v", s.Emulator, err)
	}
}

func TestDebugMeasureCalls(t *testing.T) {
	if s, _, err := Parse([]byte("")); err != nil || s.Debug.Calls() != 1 {
		t.Fatalf("default: %d, %v", s.Debug.Calls(), err)
	}
	if s, _, err := Parse([]byte("[debug]\nmeasure_calls = 50\n")); err != nil || s.Debug.Calls() != 50 {
		t.Fatalf("50: %d, %v", s.Debug.Calls(), err)
	}
	for _, src := range []string{"[debug]\nmeasure_calls = 1001\n", "[debug]\nmeasure_calls = -1\n"} {
		if _, _, err := Parse([]byte(src)); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
}

func TestLSPSettings(t *testing.T) {
	s, unknown, err := Parse([]byte("[tools]\nclangd = \"/usr/bin/clangd\"\n[lsp]\nidle_seconds = 5\nflags_in_project = true\n"))
	if err != nil || len(unknown) != 0 {
		t.Fatalf("err=%v unknown=%v", err, unknown)
	}
	if s.Tools.Clangd != "/usr/bin/clangd" || s.LSP.Idle() != 5*time.Second || !s.LSP.FlagsInProject || s.LSP.Disabled {
		t.Fatalf("%+v %+v", s.Tools, s.LSP)
	}
	if d := Default().LSP.Idle(); d != DefaultLSPIdleSeconds*time.Second {
		t.Fatalf("default idle %v", d)
	}
	for _, bad := range []string{"[lsp]\nidle_seconds = -1\n", "[lsp]\nidle_seconds = 999999\n", "[tools]\nclangd = \"a\\nb\"\n"} {
		if _, _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestEditorMinimap(t *testing.T) {
	s, unknown, err := Parse([]byte("[editor]\nminimap = true\n"))
	if err != nil || len(unknown) != 0 {
		t.Fatalf("Parse: %v, unknown %v", err, unknown)
	}
	if !s.Editor.Minimap {
		t.Fatal("editor.minimap not read")
	}
	if Default().Editor.Minimap {
		t.Fatal("the minimap is on by default")
	}
}

func TestProfilerTimelineCaptures(t *testing.T) {
	if s, _, err := Parse([]byte("")); err != nil || s.Profiler.Captures() != DefaultTimelineCaptures {
		t.Fatalf("default: %d, %v", s.Profiler.Captures(), err)
	}
	if s, _, err := Parse([]byte("[profiler]\ntimeline_captures = 9\n")); err != nil || s.Profiler.Captures() != 9 {
		t.Fatalf("9: %d, %v", s.Profiler.Captures(), err)
	}
	if s, _, err := Parse([]byte("[profiler]\ntimeline_captures = 0\n")); err != nil || s.Profiler.Captures() != DefaultTimelineCaptures {
		t.Fatalf("0: %d, %v", s.Profiler.Captures(), err)
	}
	for _, src := range []string{"[profiler]\ntimeline_captures = 17\n", "[profiler]\ntimeline_captures = -1\n"} {
		if _, _, err := Parse([]byte(src)); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
}

func TestGitPullSetting(t *testing.T) {
	for _, v := range []string{"", "ff-only", "rebase", "merge", "Rebase"} {
		if _, _, err := Parse([]byte("[git]\npull = \"" + v + "\"\n")); err != nil {
			t.Errorf("pull %q: %v", v, err)
		}
	}
	if _, _, err := Parse([]byte("[git]\npull = \"squash\"\n")); err == nil {
		t.Error("an unknown pull strategy was accepted")
	}
}

func TestEmulatorROMPaths(t *testing.T) {
	s, unknown, err := Parse([]byte("[emulator]\nkernal_rom = 'C:\\roms\\kernal.bin'\nbasic_rom = '/r/basic'\nchar_rom = 'chargen'\n"))
	if err != nil || len(unknown) != 0 {
		t.Fatal(err, unknown)
	}
	e := s.Emulator
	if e.KernalROM != `C:\roms\kernal.bin` || e.BasicROM != "/r/basic" || e.CharROM != "chargen" {
		t.Fatalf("%+v", e)
	}
	if _, _, err := Parse([]byte("[emulator]\nkernal_rom = \"a\\nb\"\n")); err == nil {
		t.Fatal("control character accepted")
	}
}

func TestGameTestFramesCap(t *testing.T) {
	for _, c := range []struct{ in, want int }{
		{0, 60000}, {-5, 60000}, {1000, 1000}, {216000, 216000}, {1000000, 216000},
	} {
		if got := (GameTest{MaxFrames: c.in}).Frames(); got != c.want {
			t.Errorf("Frames(%d) = %d, want %d", c.in, got, c.want)
		}
	}
	// A file written when the cap was 1000000 still loads, lowered.
	s, _, err := Parse([]byte("[gametest]\nmax_frames = 1000000\n"))
	if err != nil {
		t.Fatalf("old file: %v", err)
	}
	if s.GameTest.Frames() != MaxGameTestFrames {
		t.Errorf("Frames %d", s.GameTest.Frames())
	}
	if _, _, err := Parse([]byte("[gametest]\nmax_frames = -1\n")); err == nil {
		t.Error("negative accepted")
	}
}
