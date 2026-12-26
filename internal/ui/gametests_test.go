package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/gametest"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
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
	probs, pass, fail := runGameTestJob(context.Background(), gametest.Env{}, root, prg, []string{"tests/bad.gametest.toml"}, 100, 1<<20, func(err error) string { return err.Error() }, gameBuilt{})
	if pass != 0 || fail != 1 || len(probs) != 1 || probs[0].Key != "gt_err" || probs[0].Severity != toolchain.Error {
		t.Fatalf("%d %d %+v", pass, fail, probs)
	}
	probs, _, fail = runGameTestJob(context.Background(), gametest.Env{}, root, filepath.Join(root, "none.prg"), nil, 100, 1<<20, func(err error) string { return err.Error() }, gameBuilt{})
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

// Record Game Test says why it does not record: no project, a build that
// fails (it builds first, as Run does).
func TestRecordGameRefusals(t *testing.T) {
	h := newHarness(t, "", nil)
	if !h.s.cmdEnabled(ide.CmdGameTestRecord) {
		t.Fatal("Record Game Test is disabled: choosing it would say nothing")
	}
	h.s.runCommand(ide.CmdGameTestRecord)
	if h.s.status != h.s.tr.T("gt_no_project") {
		t.Fatalf("no project: status %q", h.s.status)
	}

	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nsources = [\"src/game.bas\"]\n",
		"src/game.bas":  "10 print \"{nope}\"\n",
	})
	h = newHarness(t, root, nil)
	h.s.runCommand(ide.CmdGameTestRecord)
	if !h.s.gt.recBuild {
		t.Fatalf("no build started; status %q", h.s.status)
	}
	h.s.runCommand(ide.CmdGameTestRecord)
	if h.s.status != h.s.tr.T("gt_rec_building") && h.s.gt.recBuild {
		t.Fatalf("second press while building: status %q", h.s.status)
	}
	h.waitFor("the build", func() bool { return !h.s.gt.recBuild })
	if h.s.gt.rec != nil || !strings.HasPrefix(h.s.status, "Record Game Test: the build did not succeed") || !strings.Contains(h.s.status, "Build failed") {
		t.Fatalf("status %q, recording %v", h.s.status, h.s.gt.rec != nil)
	}
}

// A game test file that cannot be read shows the reason in the UI language,
// not the English text of the operating system.
func TestGameTestErrorRowIsTranslated(t *testing.T) {
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	st := &state{tr: pl}
	probs, _, fail := runGameTestJob(context.Background(), gametest.Env{}, t.TempDir(), filepath.Join(t.TempDir(), "none.prg"), nil, 100, 1<<20, st.osErrText, gameBuilt{})
	if fail != 1 || len(probs) != 1 {
		t.Fatalf("%d %+v", fail, probs)
	}
	if got := probs[0].ArgList(); len(got) < 2 || strings.Contains(got[1], "no such file") || got[1] != pl.T("err_edit_missing") {
		t.Fatalf("%q", got)
	}
}

func TestGameTestJobTargetAndLabels(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "tests"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(root, "tests", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("other.gametest.toml", "target = \"demo\"\n[[assert]]\nframe = 1\nscreen = \"x\"\n")
	write("label.gametest.toml", "[[assert]]\nframe = 1\nmem = \"nolabel\"\nge = 1\n")
	prg := filepath.Join(root, "p.prg")
	if err := os.WriteFile(prg, []byte{1, 8, 0, 0}, 0o600); err != nil {
		t.Fatal(err)
	}
	probs, _, fail := runGameTestJob(context.Background(), gametest.Env{}, root, prg,
		[]string{"tests/label.gametest.toml", "tests/other.gametest.toml"}, 100, 1<<20,
		func(err error) string { return err.Error() }, gameBuilt{target: "main"})
	if fail != 2 || len(probs) != 2 {
		t.Fatalf("%d %+v", fail, probs)
	}
	if !strings.Contains(probs[0].Message, "unknown label") || probs[1].Key != "gt_target" {
		t.Errorf("%+v", probs)
	}
}
