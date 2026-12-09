package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/gametest"
	"pagezero/internal/i18n"
	"pagezero/internal/toolchain"
)

func TestGameTestFilesAndWrite(t *testing.T) {
	root := t.TempDir()
	if got := gameTestFiles(root); len(got) != 0 {
		t.Fatalf("%v", got)
	}
	tst := &gametest.Test{Frames: 3}
	for i, want := range []string{"tests/play.gametest.toml", "tests/play-2.gametest.toml", "tests/play-3.gametest.toml"} {
		got, err := writeRecordedTest(root, tst)
		if err != nil || got != want {
			t.Fatalf("%d: %q %v", i, got, err)
		}
	}
	files := gameTestFiles(root)
	if len(files) != 3 || files[0] != "tests/play-2.gametest.toml" {
		t.Fatalf("%v", files)
	}
	if err := os.WriteFile(filepath.Join(root, "tests", "x.toml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if len(gameTestFiles(root)) != 3 {
		t.Error("a file without the suffix was listed")
	}
	// the written file parses back
	b, _ := os.ReadFile(filepath.Join(root, "tests", "play.gametest.toml"))
	if p, err := gametest.Parse(b); err != nil || p.Frames != 3 {
		t.Fatalf("%v %v", p, err)
	}
}

func TestSafeProjectPath(t *testing.T) {
	root := t.TempDir()
	if p, err := safeProjectPath(root, "tests/a.vsf"); err != nil || !strings.HasPrefix(p, root) {
		t.Fatalf("%q %v", p, err)
	}
	for _, bad := range []string{"", "../x", "a/../../x", "/etc/passwd", `C:\x`, `..\x`} {
		if _, err := safeProjectPath(root, bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// A test file that does not parse, and a missing program, give error rows
// without VICE.
func TestRunGameTestJobErrors(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "tests"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tests", "bad.gametest.toml"), []byte("bogus = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	prg := filepath.Join(root, "p.prg")
	if err := os.WriteFile(prg, []byte{1, 8, 0}, 0o600); err != nil {
		t.Fatal(err)
	}
	probs, pass, fail := runGameTestJob(context.Background(), gametest.Env{}, root, prg, []string{"tests/bad.gametest.toml"}, 100, 1<<20)
	if pass != 0 || fail != 1 || len(probs) != 1 || probs[0].Key != "gt_err" || probs[0].Severity != toolchain.Error {
		t.Fatalf("%d %d %+v", pass, fail, probs)
	}
	probs, _, fail = runGameTestJob(context.Background(), gametest.Env{}, root, filepath.Join(root, "none.prg"), nil, 100, 1<<20)
	if fail != 1 || len(probs) != 1 {
		t.Fatalf("%d %+v", fail, probs)
	}
}

// The rows are translated in both languages.
func TestGameTestMessages(t *testing.T) {
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	en, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range []*i18n.Localizer{en, pl} {
		s := &state{tr: tr}
		p := gameProblem("f", toolchain.Error, "gt_fail", "walk", "25", "mem $0002", "$0f", "$10")
		txt, ok := s.gameTestMessage(p)
		if !ok || !strings.Contains(txt, "25") || !strings.Contains(txt, "$0f") || !strings.Contains(txt, "$10") || strings.Contains(txt, "{{") {
			t.Errorf("fail row: %q", txt)
		}
		p = gameProblem("f", toolchain.Info, "gt_pass", "walk", "30", "2", "1s")
		if txt, ok := s.gameTestMessage(p); !ok || !strings.Contains(txt, "walk") {
			t.Errorf("pass row: %q", txt)
		}
		p = gameProblem("f", toolchain.Error, "gt_err", "walk", "boom")
		if txt, ok := s.gameTestMessage(p); !ok || !strings.Contains(txt, "boom") {
			t.Errorf("err row: %q", txt)
		}
	}
	s := &state{tr: en}
	if _, ok := s.gameTestMessage(gameProblem("f", toolchain.Info, "t65_pass")); ok {
		t.Error("foreign key translated")
	}
}
