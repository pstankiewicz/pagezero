package ui

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/asmtest"
	"pagezero/internal/editor/view"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/problems"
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
		asmtest.CodeAmbiguous, asmtest.CodeRange, asmtest.CodeCanceled, asmtest.CodeBudget} {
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

// A "; @test" line shows a run icon in the gutter; a click on it runs that
// one test, and the icon then shows pass or fail while the other rows stay.
func TestGutterRunSingleTest(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"t\"\n[[targets]]\nname = \"main\"\nsources = [\"main.asm\"]\n",
		"main.asm":      asmTestSource,
	})
	deps := ide.DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) { return settings.Default(), nil }
	h := newHarnessOpts(t, Options{Path: root, Deps: &deps})
	s := h.s
	s.asmt.roms = func() ([]byte, []byte, []byte, error) { return nil, nil, nil, errors.New("no VICE") }
	h.waitFor("project", func() bool { return s.wsLoaded && s.doc.Path != "" })
	if !isAsm(s.cur) {
		t.Skip("document is not seen as assembler")
	}
	od := s.cur
	if got := s.markFor(od, 0); got != view.MarkNone {
		t.Fatalf("line 1 mark %v", got)
	}
	for _, l := range []int{1, 2, 3, 4} {
		if got := s.markFor(od, l); got != view.MarkTest {
			t.Fatalf("line %d mark %v before a run", l+1, got)
		}
	}
	s.runTestAt(od, 2) // "adds wrong"
	h.waitFor("one test", func() bool { return !s.asmt.running && len(s.asmt.probs) > 0 })
	if len(s.asmt.probs) != 1 || s.asmt.fail != 1 || s.asmt.pass != 0 {
		t.Fatalf("probs %d, counts %d %d", len(s.asmt.probs), s.asmt.pass, s.asmt.fail)
	}
	if got := s.markFor(od, 2); got != view.MarkTestFail {
		t.Fatalf("failed test mark %v", got)
	}
	if got := s.markFor(od, 1); got != view.MarkTest {
		t.Fatalf("other test mark %v", got)
	}
	s.runTestAt(od, 1) // "adds"
	h.waitFor("second test", func() bool { return !s.asmt.running && len(s.asmt.probs) == 2 })
	if s.markFor(od, 1) != view.MarkTestPass || s.markFor(od, 2) != view.MarkTestFail {
		t.Fatalf("marks %v %v", s.markFor(od, 1), s.markFor(od, 2))
	}
	// a second run of the same test replaces its row
	s.runTestAt(od, 2)
	h.waitFor("again", func() bool { return !s.asmt.running })
	if len(s.asmt.probs) != 2 {
		t.Fatalf("rows after a rerun: %d", len(s.asmt.probs))
	}
	s.clearAsmTests()
	if s.markFor(od, 1) != view.MarkTest {
		t.Fatalf("mark after Clear %v", s.markFor(od, 1))
	}
}

// A result icon belongs to the text that ran: after an edit the run triangle
// is back, and "Run all tests" works while another kind of file is shown.
func TestAsmTestMarksGoStaleAndRunAllFromAnyFile(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"t\"\n[[targets]]\nname = \"main\"\nsources = [\"main.asm\"]\n",
		"main.asm":      asmTestSource,
		"notes.txt":     "hello\n",
	})
	deps := ide.DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) { return settings.Default(), nil }
	h := newHarnessOpts(t, Options{Path: root, Deps: &deps})
	s := h.s
	s.asmt.roms = func() ([]byte, []byte, []byte, error) { return nil, nil, nil, errors.New("no VICE") }
	h.waitFor("project", func() bool { return s.wsLoaded && s.doc.Path != "" })
	if !isAsm(s.cur) {
		t.Skip("document is not seen as assembler")
	}
	asm := s.cur
	od, err := s.openFile(filepath.Join(root, "notes.txt"))
	if err != nil {
		t.Fatal(err)
	}
	s.show(od)
	h.frame()
	if !s.cmdEnabled(ide.CmdAsmTestRun) {
		t.Fatal("Run all tests is off while a text file is shown")
	}
	s.runCommand(ide.CmdAsmTestRun)
	h.waitFor("the tests", func() bool { return !s.asmt.running && len(s.asmt.probs) > 0 })
	if s.asmt.pass != 1 {
		t.Fatalf("pass %d, status %q", s.asmt.pass, s.status)
	}
	if m := s.testMarkAt(asm, 1); m != view.MarkTestPass {
		t.Fatalf("mark %v, want pass", m)
	}
	asm.doc.Buf.Edit(0, 0, []byte("; a new first line\n"), 0)
	if m := s.testMarkAt(asm, 1); m == view.MarkTestPass || m == view.MarkTestFail {
		t.Fatalf("mark %v after an edit above, want the run triangle", m)
	}
}

// A single-test run in one file must not bring the old result icons of
// another, edited file back.
func TestSingleTestRunKeepsOtherFilesStale(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"t\"\n[[targets]]\nname = \"main\"\nsources = [\"main.asm\"]\n",
		"main.asm":      asmTestSource,
		"b.asm":         asmTestSource,
	})
	deps := ide.DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) { return settings.Default(), nil }
	h := newHarnessOpts(t, Options{Path: root, Deps: &deps})
	s := h.s
	h.waitFor("project", func() bool { return s.wsLoaded && s.doc.Path != "" })
	a := s.cur
	if !isAsm(a) {
		t.Skip("document is not seen as assembler")
	}
	b, err := s.openFile(filepath.Join(root, "b.asm"))
	if err != nil {
		t.Fatal(err)
	}
	relA, relB := s.relPath(a), s.relPath(b)
	row := func(f string) problems.Problem {
		return problems.Problem{Tool: "6502 test", Key: "t65_pass", File: f, Line: 2}
	}
	s.asmt.probs = []problems.Problem{row(relA), row(relB)}
	s.setTestMarks(nil)
	if s.testMarkAt(a, 1) != view.MarkTestPass || s.testMarkAt(b, 1) != view.MarkTestPass {
		t.Fatalf("marks after a full run: %v %v", s.testMarkAt(a, 1), s.testMarkAt(b, 1))
	}
	a.doc.Buf.Edit(0, 0, []byte("; a new first line\n"), 0)
	one := &testLine{relB, 2}
	s.asmt.probs = mergeTestProbs(s.asmt.probs, []problems.Problem{row(relB)}, *one)
	s.setTestMarks(one)
	if m := s.testMarkAt(a, 2); m != view.MarkTest {
		t.Fatalf("edited file shows %v after a single run elsewhere, want the triangle", m)
	}
	if m := s.testMarkAt(b, 1); m != view.MarkTestPass {
		t.Fatalf("file of the run shows %v, want pass", m)
	}
}
