package cli

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/asmtest"
	"pagezero/internal/build"
	"pagezero/internal/gutter"
	"pagezero/internal/ide"
	"pagezero/internal/project"
)

// TestRow is one test of the JSON document of pagezero test -json.
type TestRow struct {
	Name string `json:"name"`
	File string `json:"file,omitempty"`
	Line int    `json:"line,omitempty"`
	Col  int    `json:"col,omitempty"`
	// Status is "pass", "fail", "error" (the routine did not return) or
	// "needs-rom" (it called into a ROM that is not available).
	Status  string `json:"status"`
	Cycles  uint64 `json:"cycles"`
	Message string `json:"message"`
}

// TestDoc is the JSON document of pagezero test -json.
type TestDoc struct {
	Command string `json:"command"` // "test"
	OK      bool   `json:"ok"`
	Project string `json:"project,omitempty"`
	// Target is the target the tests ran for, empty when every target did.
	Target   string `json:"target,omitempty"`
	Passed   int    `json:"passed"`
	Failed   int    `json:"failed"`
	NeedsROM int    `json:"needs_rom"`
	// Errors counts the problems of severity error: directives that could
	// not be read and errors of the build.
	Errors   int       `json:"errors"`
	Error    string    `json:"error,omitempty"`
	Tests    []TestRow `json:"tests"`
	Problems []Problem `json:"problems"`
}

// asmExts are the files a 6502 test program starts from (the IDE's list).
var asmExts = map[string]bool{".asm": true, ".s": true, ".a": true, ".inc": true}

// firstAsmSource is the project-relative source of a target the tests start
// from, "" when the target has no assembler source.
func firstAsmSource(t *project.Target) string {
	for _, src := range t.Sources {
		if asmExts[strings.ToLower(filepath.Ext(src))] {
			return src
		}
	}
	return ""
}

// maxTestPRG bounds the program file read for a test run.
const maxTestPRG = 0x10002

// test is the command pagezero test.
func (c *cmd) test(args []string) int {
	o, code, ok := c.parse("test", args)
	if !ok {
		return code
	}
	l, probs := c.open(o)
	if l == nil {
		return c.projectFailed("test", o, probs)
	}
	c.tr = c.translator(l)
	doc, rows, exit := c.runTests(l, o.target, o.pattern)
	if o.json {
		c.printJSON(doc)
		return exit
	}
	c.printProblems(rows)
	switch {
	case doc.Error != "":
		c.err("%s\n", doc.Error)
	case len(doc.Tests) == 0 && doc.Errors == 0:
		c.out("%s\n", c.tr.T("cli_test_none"))
	default:
		c.out("%s\n", c.tr.TF("cli_test_done", map[string]any{"Pass": doc.Passed, "Fail": doc.Failed, "ROM": doc.NeedsROM}))
	}
	return exit
}

// runTests runs the 6502 tests of one target (every target when target is
// empty) whose names contain pattern, and returns the JSON document, every
// row in the order of the text output, and the exit code.
func (c *cmd) runTests(l *loaded, target, pattern string) (doc TestDoc, rows []Problem, exit int) {
	var names []string
	if target != "" {
		names = []string{l.target}
	} else {
		for _, t := range l.p.Targets {
			names = append(names, t.Name)
		}
	}
	doc = TestDoc{Command: "test", Project: l.p.Root, Target: target, Tests: []TestRow{}}
	exit = ExitOK
	seen := map[testKey]bool{}
	var roms func() ([]byte, []byte, []byte, error)
	if l.p.IsC64() {
		roms = func() ([]byte, []byte, []byte, error) { return ide.C64ROMsOf(l.set) }
	}
	pattern = strings.ToLower(pattern)
	if c.tr == nil {
		c.tr = c.translator(l)
	}
	tr := c.tr
	for _, name := range names {
		t, found := l.p.Target(name)
		if !found {
			continue
		}
		src := firstAsmSource(t)
		if src == "" {
			continue
		}
		prog, files, bp, fail, failCode := c.testProgram(l, name, src)
		rows = append(rows, bp...)
		if fail != "" {
			doc.Error, exit = fail, failCode
			break
		}
		if prog == nil {
			continue
		}
		read := readerOf(l.p)
		tests, perrs := asmtest.Collect(files, read)
		tests = c.newTests(tests, seen, pattern)
		perrs = newParseErrors(perrs, seen)
		results := asmtest.Execute(c.env.Ctx, *prog, tests, roms)
		trows := asmtest.Problems(results, perrs, false)
		for i := range trows {
			if txt, ok := asmtest.Message(tr, trows[i]); ok {
				trows[i].Message = txt
			}
		}
		ps := problemsOf(trows)
		for i, r := range results {
			p := ps[len(perrs)+i]
			doc.Tests = append(doc.Tests, TestRow{Name: r.Test.Name, File: r.Test.File, Line: r.Test.Line, Col: r.Test.Col,
				Status: statusName(r.Status), Cycles: r.Cycles, Message: p.Message})
		}
		for _, p := range ps[:len(perrs)] {
			doc.Problems = append(doc.Problems, p)
		}
		rows = append(rows, ps...)
		pass, fail2, rom := asmtest.Tally(results)
		doc.Passed += pass
		doc.Failed += fail2
		doc.NeedsROM += rom
		if c.env.Ctx.Err() != nil {
			break
		}
	}
	for _, p := range rows {
		if p.Tool != "6502 test" {
			doc.Problems = append(doc.Problems, p)
		}
	}
	doc.Errors, _ = count(doc.Problems)
	if c.env.Ctx.Err() != nil {
		doc.Error = c.tr.T("cli_test_cancelled")
		exit = ExitSignal
	} else if doc.Failed > 0 || doc.Errors > 0 {
		if exit == ExitOK {
			exit = ExitFailed
		}
	}
	doc.OK = exit == ExitOK
	doc.Problems = capProblems(doc.Problems)
	return doc, rows, exit
}

// testKey names a test, or a directive that could not be read, by its place.
type testKey struct {
	file string
	line int
}

// newTests keeps the tests that match the pattern and were not run for an
// earlier target (targets may share sources).
func (c *cmd) newTests(tests []asmtest.Test, seen map[testKey]bool, pattern string) []asmtest.Test {
	out := tests[:0:0]
	for _, t := range tests {
		k := testKey{t.File, t.Line}
		if seen[k] {
			continue
		}
		seen[k] = true
		if pattern != "" && !strings.Contains(strings.ToLower(t.Name), pattern) {
			continue
		}
		out = append(out, t)
	}
	return out
}

// newParseErrors drops the directive errors already reported for an earlier
// target.
func newParseErrors(errs []asmtest.ParseError, seen map[testKey]bool) []asmtest.ParseError {
	out := errs[:0:0]
	for _, e := range errs {
		k := testKey{"err:" + e.File, e.Line}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, e)
	}
	return out
}

func statusName(s asmtest.Status) string {
	switch s {
	case asmtest.Pass:
		return "pass"
	case asmtest.Fail:
		return "fail"
	case asmtest.NeedsROM:
		return "needs-rom"
	}
	return "error"
}

// readerOf reads a source of the project for the test parser.
func readerOf(p *project.Project) func(string) (string, bool) {
	src := build.ProjectSource(p)
	return func(name string) (string, bool) {
		b, err := src.ReadFile(name)
		if err != nil || len(b) > 1<<20 {
			return "", false
		}
		return string(b), true
	}
}

// testProgram makes the program the tests of a target run on, the way the
// IDE's Run 6502 Tests does: the built-in assembler reads the sources. A
// source it cannot read (KickAssembler, ca65, DASM, or an error) falls back to
// a build of the target, whose program file and debug information are used.
// fail is a message when the tests cannot run at all; prog is nil when the
// target has nothing to test (not a PRG of assembler).
func (c *cmd) testProgram(l *loaded, target, src string) (prog *asmtest.Program, files []string, probs []Problem, fail string, code int) {
	if r := gutter.Assemble(gutter.Job{Project: l.p, Doc: src}); r != nil && r.OK() {
		p := asmtest.FromZPAsm(r)
		return &p, r.Files, nil, "", ExitOK
	}
	tl := *l
	tl.target = target
	out := c.buildTarget(&tl, false)
	if out.failure != "" {
		return nil, nil, nil, out.failure, out.code
	}
	res := out.res
	if !res.OK {
		return nil, nil, out.problems, c.tr.TF("cli_test_build_failed", map[string]any{"Target": quote(target)}), ExitFailed
	}
	if res.Language != project.LangASM || !strings.EqualFold(filepath.Ext(res.Output), ".prg") {
		return nil, nil, nil, "", ExitOK
	}
	prg, err := readCapped(res.Output, maxTestPRG)
	if err != nil {
		return nil, nil, nil, c.tr.TF("cli_test_read_failed", map[string]any{"File": quote(rel(l.p, res.Output)), "Err": oneLine(err.Error(), 300)}), ExitFailed
	}
	p, err := asmtest.FromPRG(prg, res.Debug)
	if err != nil {
		return nil, nil, nil, c.tr.TF("cli_test_bad_prg", map[string]any{"File": quote(rel(l.p, res.Output))}), ExitFailed
	}
	files = []string{src}
	if res.Debug != nil {
		files = append(files, res.Debug.Files()...)
	}
	return &p, files, out.problems, "", ExitOK
}

// readCapped reads a file of at most max bytes; a longer one is an error.
func readCapped(path string, max int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(max)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > max {
		return nil, errors.New("the file is too big")
	}
	return b, nil
}
