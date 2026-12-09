package ui

import (
	"errors"
	"strings"
	"testing"

	"pagezero/internal/asmtest"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

const asmTestSource = "* = $c000\r\n" +
	"; @test \"adds\" call add a=$10 expect a=$11 cycles<=10\r\n" +
	"; @test \"adds wrong\" call add a=$10 expect a=$12\r\n" +
	"; @test \"prints\" call print\r\n" +
	"; @test broken call add\r\n" +
	"add\tclc\r\n" +
	"\tadc #1\r\n" +
	"\trts\r\n" +
	"print\tjmp $ffd2\r\n"

// The command runs the tests of the shown program in the background and
// lists one row per test (and per broken directive) in the Problems panel;
// a row goes to its directive; Clear removes the rows.
func TestRunAsmTestsCommand(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"t\"\n[[targets]]\nname = \"main\"\nsources = [\"main.asm\"]\n",
		"main.asm":      asmTestSource,
	})
	deps := ide.DefaultDeps()
	// no VICE: the KERNAL test needs the ROMs
	deps.LoadSettings = func() (settings.Settings, error) { return settings.Default(), nil }
	h := newHarnessOpts(t, Options{Path: root, Deps: &deps})
	s := h.s
	s.asmt.roms = func() ([]byte, []byte, []byte, error) { return nil, nil, nil, errors.New("no VICE") }
	h.waitFor("project", func() bool { return s.wsLoaded && s.doc.Path != "" })
	if !isAsm(s.cur) {
		t.Skip("document is not seen as assembler")
	}
	if !s.cmdEnabled(ide.CmdAsmTestRun) || s.cmdEnabled(ide.CmdAsmTestClear) {
		t.Fatal("enabled state before a run")
	}
	s.runCommand(ide.CmdAsmTestRun)
	h.waitFor("the tests", func() bool { return !s.asmt.running && len(s.asmt.probs) > 0 })
	if s.asmt.pass != 1 || s.asmt.fail != 1 || s.asmt.rom != 1 {
		t.Fatalf("counts %d %d %d, status %q", s.asmt.pass, s.asmt.fail, s.asmt.rom, s.status)
	}
	if !strings.Contains(s.status, "1 passed, 1 failed, 1 need the ROMs") || !s.panel.visible {
		t.Fatalf("status %q panel %v", s.status, s.panel.visible)
	}
	byLine := map[int]string{}
	failRow := -1
	for i := range s.probs.Len() {
		p := s.probs.At(i)
		if p.Tool != "6502 test" {
			continue
		}
		byLine[p.Line] = s.problemMessage(p)
		if p.Line == 3 {
			failRow = i
			if p.Severity != toolchain.Error {
				t.Errorf("fail severity %v", p.Severity)
			}
		}
	}
	for line, want := range map[int]string{
		2: `Test "adds" passed (10 cycles).`,
		3: `Test "adds wrong" failed (10 cycles): A = $11, expected $12`,
		4: `Test "prints" calls the KERNAL ROM at $FFD2`,
		5: `6502 test: write the name in quotes`,
	} {
		if !strings.HasPrefix(byLine[line], want) {
			t.Errorf("line %d: %q, want %q", line, byLine[line], want)
		}
	}
	// a click on the failed row puts the caret on its directive
	s.ed.SetCaret(s.ed.Buf.Len())
	s.panel.activated = failRow
	h.frame()
	if line, _ := s.ed.Caret(); line != 2 {
		t.Fatalf("caret line %d, want 2 (0-based)", line)
	}
	s.runCommand(ide.CmdAsmTestClear)
	h.frame()
	for i := range s.probs.Len() {
		if s.probs.At(i).Tool == "6502 test" {
			t.Fatal("not cleared")
		}
	}
}

func TestRunAsmTestsNeedsAnAssemblerFile(t *testing.T) {
	h := newHarness(t, "", nil)
	h.s.runCommand(ide.CmdAsmTestRun)
	if h.s.status != h.s.tr.T("t65_not_asm") {
		t.Fatalf("status %q", h.s.status)
	}
}

// Every message of the runner is translated in both languages, and a
// failed test's details are put together in the language of the window.
func TestAsmTestMessagesInPolish(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	test := &asmtest.Test{File: "a.asm", Line: 1, Col: 3, Name: "x"}
	results := []asmtest.Result{
		{Test: test, Status: asmtest.Pass, Cycles: 8},
		{Test: test, Status: asmtest.Fail, Cycles: 9, Mismatches: []asmtest.Mismatch{{What: "A", Got: "$01", Want: "$02"}, {What: "cycles", Got: "9", Want: "<= 4"}}},
	}
	for _, c := range []string{asmtest.CodeLimit, asmtest.CodeJam, asmtest.CodeBRK, asmtest.CodeEmpty, asmtest.CodeLabel,
		asmtest.CodeAmbiguous, asmtest.CodeRange, asmtest.CodeCanceled} {
		results = append(results, asmtest.Result{Test: test, Status: asmtest.Error, Code: c, Args: []string{"$1000", "$02"}})
	}
	results = append(results, asmtest.Result{Test: test, Status: asmtest.NeedsROM, Code: asmtest.CodeROM, Args: []string{"$FFD2", "KERNAL"}})
	var errs []asmtest.ParseError
	for _, c := range []string{asmtest.ErrName, asmtest.ErrCall, asmtest.ErrItem, asmtest.ErrValue, asmtest.ErrLong, asmtest.ErrMany,
		asmtest.ErrBytes, asmtest.ErrTwice, asmtest.ErrPlace, asmtest.ErrTooMany, asmtest.ErrNoItems} {
		errs = append(errs, asmtest.ParseError{File: "a.asm", Line: 2, Code: c, Arg: "q"})
	}
	ps := asmTestProblems(results, errs, false)
	if len(ps) != len(results)+len(errs) {
		t.Fatalf("%d rows", len(ps))
	}
	for _, tr := range []*i18n.Localizer{s.tr, pl} {
		s.tr = tr
		for _, p := range ps {
			txt, ok := s.asmTestMessage(p)
			if !ok || txt == "" || strings.Contains(txt, "t65_") || strings.Contains(txt, "<no value>") {
				t.Errorf("%s: %q", p.Key, txt)
			}
		}
	}
	if txt, _ := s.asmTestMessage(ps[len(errs)+1]); txt != `Test "x" niezaliczony (cykle: 9): A = $01, oczekiwano $02; cykle = 9, oczekiwano <= 4` {
		t.Errorf("polish fail: %q", txt)
	}
	if lone := asmTestProblems(results[:1], nil, true); lone[0].File != "" {
		t.Error("a file outside a project has a path")
	}
}
