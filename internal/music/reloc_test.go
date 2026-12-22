package music

import (
	"context"
	"errors"
	"os"
	"pagezero/internal/testenv"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"pagezero/internal/settings"
)

// TestMain lets the test binary act as a fake sidreloc: started with
// PZ_FAKE_RELOC set and the arguments of sidreloc ("-p 20 in out"), it
// writes the tune at the page. Anything else runs the tests.
func TestMain(m *testing.M) {
	if mode := os.Getenv("PZ_FAKE_RELOC"); mode != "" {
		args := os.Args[1:]
		if len(args) != 4 || args[0] != "-p" {
			os.Stderr.WriteString("usage: sidreloc -p page in out\n")
			os.Exit(2)
		}
		page, err := strconv.ParseUint(args[1], 16, 8)
		if err != nil {
			os.Exit(2)
		}
		if _, err := os.Stat(args[2]); err != nil {
			os.Exit(2)
		}
		switch mode {
		case "ok":
			spec := goodTune()
			spec.load = uint16(page) << 8
			spec.init, spec.play = spec.load, spec.load+4
			_ = os.WriteFile(args[3], spec.bytes(), 0o644)
		case "wrong":
			_ = os.WriteFile(args[3], goodTune().bytes(), 0o644) // still at $1000
		case "fail":
			os.Stderr.WriteString("cannot relocate this tune\n")
			os.Exit(1)
		case "warn":
			// A success with warnings: the tune writes outside its range (32)
			// and some pitches differ (64).
			spec := goodTune()
			spec.load = uint16(page) << 8
			spec.init, spec.play = spec.load, spec.load+4
			_ = os.WriteFile(args[3], spec.bytes(), 0o644)
			os.Stderr.WriteString("Warning: writes outside the loading range\n")
			os.Exit(96)
		case "nosolution":
			os.Stderr.WriteString("Relocation failed: No solution found.\n")
			os.Exit(8 + 32)
		}
		os.Exit(0)
	}
	testenv.Exit(m.Run())
}

func relocSetup(t *testing.T) (exe, in, out string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in = filepath.Join(dir, "a.sid")
	if err := os.WriteFile(in, goodTune().bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return exe, in, filepath.Join(dir, RelocName("a.sid", 0x20))
}

func TestRelocate(t *testing.T) {
	exe, in, out := relocSetup(t)
	t.Setenv("PZ_FAKE_RELOC", "ok")
	res, err := Relocate(context.Background(), exe, in, out, 0x20)
	if err != nil {
		t.Fatal(err)
	}
	if res.Info.Load != 0x2000 || filepath.Base(res.Out) != "a-2000.sid" {
		t.Errorf("%+v", res)
	}
	// The original is untouched, and a second run does not overwrite.
	orig, _ := Read(in)
	if orig.Load != 0x1000 {
		t.Error("the original changed")
	}
	if _, err := Relocate(context.Background(), exe, in, out, 0x20); err == nil {
		t.Error("an existing file was overwritten")
	}
}

// sidreloc exits with 32, 64 or 96 added to 0 when it succeeded with
// warnings (its manual): the file is good and its warnings are shown.
func TestRelocateWarningsAreNotFailures(t *testing.T) {
	exe, in, out := relocSetup(t)
	t.Setenv("PZ_FAKE_RELOC", "warn")
	res, err := Relocate(context.Background(), exe, in, out, 0x20)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Output, "outside the loading range") || res.Info.Load != 0x2000 {
		t.Errorf("%+v", res)
	}
	os.Remove(out)
	t.Setenv("PZ_FAKE_RELOC", "nosolution")
	_, err = Relocate(context.Background(), exe, in, out, 0x20)
	var rf *RelocFailed
	if !errors.As(err, &rf) || !strings.Contains(rf.Reason, "no solution") {
		t.Errorf("%v", err)
	}
}

func TestRelocateFailures(t *testing.T) {
	exe, in, out := relocSetup(t)
	for mode, want := range map[string]string{"wrong": "not at page", "fail": "failed"} {
		t.Setenv("PZ_FAKE_RELOC", mode)
		_, err := Relocate(context.Background(), exe, in, out, 0x20)
		var rf *RelocFailed
		if !errors.As(err, &rf) {
			t.Fatalf("%s: %v", mode, err)
		}
		if _, err := os.Stat(out); err == nil {
			t.Errorf("%s: a file was left", mode)
		}
		if mode == "fail" && rf.Output == "" {
			t.Error("the output of sidreloc is lost")
		}
		_ = want
	}
	entries, _ := os.ReadDir(filepath.Dir(in))
	if len(entries) != 1 {
		t.Errorf("temporary files left: %v", entries)
	}
	if _, err := Relocate(context.Background(), exe, in, out, 0x01); err == nil {
		t.Error("page 1 accepted")
	}
	if _, err := Relocate(context.Background(), "sidreloc", in, out, 0x20); err == nil {
		t.Error("a relative program was accepted")
	}
}

func TestSidrelocNotSet(t *testing.T) {
	s := settings.Default()
	s.Tools.Sidreloc = "/nonexistent/sidreloc"
	if _, err := Sidreloc(s); !errors.Is(err, ErrNoSidreloc) {
		t.Errorf("%v", err)
	}
}
