package ui

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"pagezero/internal/asmtest"
	"pagezero/internal/editor/view"
	"pagezero/internal/gfx/source"
	"pagezero/internal/gutter"
	"pagezero/internal/ide"
	"pagezero/internal/problems"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
	"pagezero/internal/zpasm"
)

// The 6502 unit tests (package asmtest): "Run 6502 Tests" finds the
// "; @test" directives in the sources of the shown program, runs them on the
// built-in CPU core in the background and lists one row per test in the
// Problems panel (passed: info, failed: error, needs the ROMs: warning). A
// click on a row goes to the directive.

// asmTestState is the state of the test runner.
type asmTestState struct {
	probs   []problems.Problem // the last results
	running bool
	cancel  context.CancelFunc
	// roms reads the ROM images (the controller's C64ROMs; tests replace it)
	roms func() (basic, kernal, chargen []byte, err error)
	// last counts of the last run, for the status line
	pass, fail, rom int
	// marks is the state of each test line after a run, for the gutter
	// icons; it is rebuilt from probs.
	marks map[testLine]view.Mark
	// markVer is the buffer version of each open document when the marks
	// were made: a document that changed since shows the run triangle again
	// (a result belongs to the text that ran, and the lines may have moved).
	markVer map[string]uint64
	// line is a scratch buffer for reading a line of a document
	line []byte
}

// testLine names a test: the project-relative file ("" outside a project)
// and the 1-based line of its directive.
type testLine struct {
	file string
	line int
}

// maxTestPRG bounds the program file read for a test run (a PRG is at most
// 64 KB and its load address).
const maxTestPRG = 0x10002

func (s *state) registerAsmTestCommands() {
	s.disp.On(ide.CmdAsmTestRun, func() {
		s.runAsmTests()
		s.runGameTests()
	})
	s.registerGameTestCommands()
	s.disp.On(ide.CmdAsmTestClear, s.clearAsmTests)
}

// runAsmTests runs the tests of the program of the shown assembler file.
//
// The program is assembled with the built-in assembler, unsaved buffers
// included, the way the performance check does. A project whose sources the
// built-in assembler cannot read (KickAssembler, ca65, DASM) is tested on its
// last build: the program file the real assembler wrote and the labels read
// from its label, listing or debug file.
func (s *state) runAsmTests() {
	od := s.asmTestDoc()
	if od == nil {
		if s.asmt.running {
			s.status = s.tr.T("t65_running")
		} else if p := s.ws.Project; p == nil || len(gameTestFiles(p.Root)) == 0 {
			// With game tests the command is not about assembler files.
			s.status = s.tr.T("t65_not_asm")
		}
		return
	}
	s.runAsmTestsOf(od, nil)
}

// asmTestDoc is the assembler document "Run all tests" starts from: the
// shown file, else an open assembler file of the project, else the first
// assembler source of the build target (opened). nil when there is none.
func (s *state) asmTestDoc() *openDoc {
	if t := s.fgroup().cur(); t != nil && isAsm(t.od) {
		return t.od
	}
	for _, od := range s.docs {
		if isAsm(od) && s.relPath(od) != "" {
			return od
		}
	}
	p := s.ws.Project
	if !s.wsLoaded || p == nil {
		return nil
	}
	name := s.buildTarget()
	for _, t := range p.Targets {
		if t.Name != name {
			continue
		}
		for _, src := range t.Sources {
			switch strings.ToLower(filepath.Ext(src)) {
			case ".asm", ".s", ".a", ".inc":
				od, err := s.openFile(filepath.Join(p.Root, filepath.FromSlash(src)))
				if err == nil && isAsm(od) {
					return od
				}
			}
		}
	}
	return nil
}

// testMarkAt is the gutter icon of a 0-based line of a document: the run
// triangle on a "; @test" line of an assembler file (green after a pass, red
// after a failure), nothing on other lines.
func (s *state) testMarkAt(od *openDoc, line int) view.Mark {
	if !isAsm(od) || line < 0 || line >= od.doc.Buf.Lines() {
		return view.MarkNone
	}
	s.asmt.line = od.doc.Buf.Line(line, s.asmt.line[:0])
	if !bytes.Contains(s.asmt.line, []byte("@test")) || !asmtest.IsDirective(string(s.asmt.line)) {
		return view.MarkNone
	}
	rel := s.relPath(od)
	if m, ok := s.asmt.marks[testLine{rel, line + 1}]; ok {
		if v, seen := s.asmt.markVer[rel]; !seen || v == od.doc.Buf.Version() {
			return m
		}
	}
	return view.MarkTest
}

// runTestAt runs the one test whose directive is on a 0-based line.
func (s *state) runTestAt(od *openDoc, line int) {
	s.runAsmTestsOf(od, &testLine{s.relPath(od), line + 1})
}

// setTestMarks rebuilds the gutter icons from the rows of the last run. A
// full run (only nil) produced the rows of every document, so every open
// assembler document is stamped with its current version. A single-test run
// produced the rows of one test only: just that document is stamped, the
// others keep their old stamp, so a document edited since the full run keeps
// showing the run triangle instead of results for lines that may have moved.
func (s *state) setTestMarks(only *testLine) {
	old := s.asmt.markVer
	s.asmt.marks = nil
	s.asmt.markVer = make(map[string]uint64)
	for _, od := range s.docs {
		rel := s.relPath(od)
		if rel == "" || !isAsm(od) {
			continue
		}
		ver := od.doc.Buf.Version()
		if only != nil && rel != only.file {
			if v, seen := old[rel]; seen {
				ver = v
			}
		}
		s.asmt.markVer[rel] = ver
	}
	for _, p := range s.asmt.probs {
		if p.Tool != "6502 test" || strings.HasPrefix(p.Key, "t65_err_") {
			continue
		}
		if s.asmt.marks == nil {
			s.asmt.marks = make(map[testLine]view.Mark)
		}
		m := view.MarkTestFail
		if p.Key == "t65_pass" {
			m = view.MarkTestPass
		}
		s.asmt.marks[testLine{p.File, p.Line}] = m
	}
	if only != nil {
		// The other rows of the document of the run belong to an older text
		// when it changed since the last stamp: keep only the fresh one.
		if v, seen := old[only.file]; seen {
			for _, od := range s.docs {
				if s.relPath(od) == only.file && isAsm(od) && od.doc.Buf.Version() != v {
					for k := range s.asmt.marks {
						if k.file == only.file && k.line != only.line {
							delete(s.asmt.marks, k)
						}
					}
				}
			}
		}
	}
}

// mergeTestProbs puts the rows of a single-test run in place of the rows of
// the same test in the last results.
func mergeTestProbs(old, fresh []problems.Problem, only testLine) []problems.Problem {
	out := make([]problems.Problem, 0, len(old)+len(fresh))
	for _, p := range old {
		if p.File == only.file && p.Line == only.line {
			continue
		}
		out = append(out, p)
	}
	return append(out, fresh...)
}

// runAsmTestsOf runs the tests of the program of an assembler document: all
// of them, or only the one on the line only names.
func (s *state) runAsmTestsOf(od *openDoc, only *testLine) {
	if s.asmt.running {
		s.status = s.tr.T("t65_running")
		return
	}
	rel := s.relPath(od)
	var (
		r     *zpasm.Result
		read  func(string) (string, bool)
		lone  string
		entry = "test.asm"
	)
	if rel != "" {
		buf, big := s.gutBuffers()
		r = gutter.Assemble(gutter.Job{Project: s.ws.Project, Doc: rel, Buffers: buf, TooBig: big})
		read = s.lintReader(buf)
	} else {
		lone = string(od.doc.Buf.Bytes())
		d := zpasm.ACME
		if source.DialectFor(od.doc.Path, lone) == source.Tass64 {
			d = zpasm.Tass64
		}
		r = zpasm.Assemble(zpasm.Options{Dialect: d, Entry: entry, Files: zpasm.MapSource{entry: lone}})
		read = func(string) (string, bool) { return lone, true }
	}
	// load makes the program in the background; it may read the disk
	var load func() (asmtest.Program, []string, bool)
	switch {
	case r != nil && r.OK():
		prog, files := asmtest.FromZPAsm(r), r.Files
		load = func() (asmtest.Program, []string, bool) { return prog, files, true }
	case rel != "" && s.ws.Project != nil:
		res := s.ctl.Status().Result
		// a disk or cartridge image is no program to load
		if res == nil || !res.OK || res.Output == "" || res.Language != project.LangASM ||
			!strings.EqualFold(filepath.Ext(res.Output), ".prg") {
			s.status = s.tr.T("t65_build_first")
			return
		}
		out, info := res.Output, res.Debug
		files := []string{rel}
		if info != nil {
			files = append(files, info.Files()...)
		}
		load = func() (asmtest.Program, []string, bool) {
			prg, err := readCapped(out, maxTestPRG)
			if err != nil {
				return asmtest.Program{}, nil, false
			}
			p, err := asmtest.FromPRG(prg, info)
			return p, files, err == nil
		}
	default:
		s.status = s.tr.T("t65_errors")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.asmt.running, s.asmt.cancel = true, cancel
	s.status = s.tr.T("t65_running")
	roms := s.asmt.roms
	if roms == nil && s.machineProfile().IsC64() {
		// The C64's BASIC and KERNAL; another machine's tests run without
		// ROMs (a ROM call is reported, not run in the wrong ROM).
		roms = s.ctl.C64ROMs
	}
	s.bg(func() func() {
		probs, pass, fail, rom, ok := runAsmTestJob(ctx, load, read, roms, lone != "", only)
		return func() {
			cancel()
			s.asmt.running, s.asmt.cancel = false, nil
			if !ok {
				s.status = s.tr.T("t65_build_first")
				return
			}
			ran := len(probs)
			if only != nil {
				probs = mergeTestProbs(s.asmt.probs, probs, *only)
			}
			s.asmt.probs = probs
			s.asmt.pass, s.asmt.fail, s.asmt.rom = pass, fail, rom
			s.setTestMarks(only)
			if fail > 0 {
				s.tut.testFails++
			} else if pass > 0 {
				s.tut.testPasses++
			}
			s.lspRefreshDiags()
			if ran == 0 {
				s.status = s.tr.T("t65_none")
				return
			}
			if only == nil || fail+rom > 0 {
				s.panel.visible = true
			}
			s.status = s.tr.TF("t65_done", map[string]any{"Pass": pass, "Fail": fail, "ROM": rom})
		}
	})
}

// runAsmTestJob is the background part of a run: it reads the tests, the
// ROMs when a test may need them, runs the tests and makes the rows of the
// Problems panel. ok is false when the program could not be read.
func runAsmTestJob(ctx context.Context, load func() (asmtest.Program, []string, bool), read func(string) (string, bool),
	roms func() ([]byte, []byte, []byte, error), lone bool, only *testLine) (probs []problems.Problem, pass, fail, rom int, ok bool) {
	prog, files, ok := load()
	if !ok {
		return nil, 0, 0, 0, false
	}
	tests, errs := asmtest.Collect(files, read)
	if only != nil {
		// one test: the others and the parse errors of the file stay as
		// they were
		var one []asmtest.Test
		for _, t := range tests {
			f := t.File
			if lone {
				f = ""
			}
			if f == only.file && t.Line == only.line {
				one = append(one, t)
			}
		}
		tests, errs = one, nil
	}
	var rs *asmtest.ROMs
	if len(tests) > 0 && roms != nil {
		if b, k, c, err := roms(); err == nil {
			rs = &asmtest.ROMs{Basic: b, Kernal: k, Chargen: c}
		}
	}
	results := asmtest.Run(ctx, prog, rs, tests)
	probs = asmTestProblems(results, errs, lone)
	for _, r := range results {
		switch r.Status {
		case asmtest.Pass:
			pass++
		case asmtest.NeedsROM:
			rom++
		default:
			fail++
		}
	}
	return probs, pass, fail, rom, true
}

// maxMismatches bounds the differences one row lists.
const maxMismatches = 8

// asmTestProblems makes the rows of the Problems panel. Message is the
// English text (for logs and tests); the panel shows the translation of Key
// with the values packed in Arg. A file outside a project has no path.
func asmTestProblems(results []asmtest.Result, errs []asmtest.ParseError, lone bool) []problems.Problem {
	out := make([]problems.Problem, 0, len(results)+len(errs))
	file := func(f string) string {
		if lone {
			return ""
		}
		return f
	}
	for _, e := range errs {
		out = append(out, problems.Problem{File: file(e.File), Line: e.Line, Col: e.Col, Severity: toolchain.Error,
			Tool: "6502 test", Key: e.Code, Arg: e.Arg, Message: "6502 test: " + e.Code + " " + e.Arg})
	}
	for _, r := range results {
		t := r.Test
		cyc := strconv.FormatUint(r.Cycles, 10)
		p := problems.Problem{File: file(t.File), Line: t.Line, Col: t.Col, Tool: "6502 test"}
		var args []string
		switch r.Status {
		case asmtest.Pass:
			p.Severity, p.Key = toolchain.Info, "t65_pass"
			args = []string{t.Name, cyc}
			p.Message = "Test \"" + t.Name + "\" passed in " + cyc + " cycles."
		case asmtest.Fail:
			p.Severity, p.Key = toolchain.Error, "t65_fail"
			args = []string{t.Name, cyc}
			var det []string
			for i, m := range r.Mismatches {
				if i == maxMismatches {
					break
				}
				args = append(args, m.What, m.Got, m.Want)
				det = append(det, m.What+" = "+m.Got+", expected "+m.Want)
			}
			p.Message = "Test \"" + t.Name + "\" failed after " + cyc + " cycles: " + strings.Join(det, "; ")
		case asmtest.NeedsROM:
			p.Severity, p.Key = toolchain.Warning, r.Code
			args = append([]string{t.Name}, r.Args...)
			p.Message = "Test \"" + t.Name + "\" needs the " + strings.Join(r.Args[1:], "") + " ROM."
		default:
			p.Severity, p.Key = toolchain.Error, r.Code
			args = append([]string{t.Name}, r.Args...)
			p.Message = "Test \"" + t.Name + "\": " + r.Code + " " + strings.Join(r.Args, " ")
		}
		p.Arg = toolchain.PackArgs(args)
		out = append(out, p)
	}
	return out
}

// asmTestMessage translates a row of the test runner; ok is false for other
// rows. Each ID is written out so the locale check can see it is used.
func (s *state) asmTestMessage(p problems.Problem) (string, bool) {
	if !strings.HasPrefix(p.Key, "t65_") {
		return "", false
	}
	a := p.ArgList()
	arg := func(i int) string {
		if i < len(a) {
			return a[i]
		}
		return ""
	}
	d := map[string]any{"Name": arg(0), "Value": p.Arg}
	switch p.Key {
	case asmtest.ErrName:
		return s.tr.T("t65_err_name"), true
	case asmtest.ErrCall:
		return s.tr.T("t65_err_call"), true
	case asmtest.ErrItem:
		return s.tr.TF("t65_err_item", d), true
	case asmtest.ErrValue:
		return s.tr.TF("t65_err_value", d), true
	case asmtest.ErrLong:
		return s.tr.TF("t65_err_long", d), true
	case asmtest.ErrMany:
		return s.tr.TF("t65_err_many", d), true
	case asmtest.ErrBytes:
		return s.tr.TF("t65_err_bytes", d), true
	case asmtest.ErrTwice:
		return s.tr.TF("t65_err_twice", d), true
	case asmtest.ErrPlace:
		return s.tr.TF("t65_err_place", d), true
	case asmtest.ErrTooMany:
		return s.tr.TF("t65_err_items", d), true
	case asmtest.ErrNoItems:
		return s.tr.T("t65_err_noitems"), true
	case "t65_pass":
		d["Cycles"] = arg(1)
		return s.tr.TF("t65_pass", d), true
	case "t65_fail":
		d["Cycles"] = arg(1)
		var det []string
		for i := 2; i+2 < len(a); i += 3 {
			what := a[i]
			if what == "cycles" {
				what = s.tr.T("t65_what_cycles")
			}
			det = append(det, s.tr.TF("t65_mismatch", map[string]any{"What": what, "Got": a[i+1], "Want": a[i+2]}))
		}
		d["Details"] = strings.Join(det, "; ")
		return s.tr.TF("t65_fail", d), true
	case asmtest.CodeLimit:
		d["Limit"], d["PC"] = arg(1), arg(2)
		return s.tr.TF("t65_limit", d), true
	case asmtest.CodeJam:
		d["Opcode"], d["PC"] = arg(1), arg(2)
		return s.tr.TF("t65_jam", d), true
	case asmtest.CodeBRK:
		d["PC"] = arg(1)
		return s.tr.TF("t65_brk", d), true
	case asmtest.CodeEmpty:
		d["PC"] = arg(1)
		return s.tr.TF("t65_empty", d), true
	case asmtest.CodeROM:
		d["PC"], d["ROM"] = arg(1), arg(2)
		return s.tr.TF("t65_rom", d), true
	case asmtest.CodeLabel:
		d["Label"] = arg(1)
		return s.tr.TF("t65_label", d), true
	case asmtest.CodeAmbiguous:
		d["Label"] = arg(1)
		return s.tr.TF("t65_ambiguous", d), true
	case asmtest.CodeRange:
		d["Text"], d["Num"] = arg(1), arg(2)
		return s.tr.TF("t65_range", d), true
	case asmtest.CodeCanceled:
		return s.tr.TF("t65_canceled", d), true
	}
	return "", false
}

func (s *state) clearAsmTests() {
	if s.asmt.cancel != nil {
		s.asmt.cancel()
	}
	s.asmt.probs = nil
	s.asmt.marks = nil
	if s.gt.cancel != nil {
		s.gt.cancel()
	}
	s.gt.probs = nil
	s.lspRefreshDiags()
}

// readCapped reads a file of at most max bytes.
func readCapped(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, asmtest.ErrPRG
	}
	return b, nil
}
