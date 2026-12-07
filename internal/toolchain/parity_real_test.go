package toolchain

// Opt-in tests with the real ACME and 64tass (PAGEZERO_REAL_TOOLS=1, and the
// program on the PATH), ported from tests/c64_asm/test_real_tools.py of the
// c64_asm plugin of C64 Studio for Untitled 3000 (MIT License, Copyright (c)
// 2026 Marcin Staniszczak and contributors).

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	parityACMEOK = "!to \"border.prg\", cbm\n*= $0801\n" +
		"!byte $0c,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00\n" +
		"BORDER = $d020\nstart   inc BORDER\n        jmp start\n"
	parityTassOK = "        * = $0801\n        .word (+), 2005\n        .null $9e, format(\"%d\", start)\n" +
		"+       .word 0\nstart   inc $d020\n        jmp start\n"
)

func needReal(t *testing.T, kind Kind) (Programs, Adapter) {
	t.Helper()
	if os.Getenv("PAGEZERO_REAL_TOOLS") != "1" {
		t.Skip("set PAGEZERO_REAL_TOOLS=1 to run the tests with the real assemblers")
	}
	p := realPrograms(t)
	if checkPrograms(kind, p) != nil {
		t.Skipf("%s is not installed", kind)
	}
	a, _ := ByKind(kind)
	return p, a
}

func realBuild(t *testing.T, kind Kind, root, name, text string) (Plan, Result, []Diagnostic) {
	t.Helper()
	p, a := needReal(t, kind)
	src := filepath.Join(root, name)
	if err := os.WriteFile(src, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	req := Request{Root: root, Sources: []string{src}, Output: filepath.Join(root, "build", strings.TrimSuffix(name, ".asm")+".prg"), DebugInfo: true, FoldCase: foldCase()}
	plan, err := a.Plan(req, p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), plan, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return plan, res, Diagnostics(a, res, NewMapper(root, root, foldCase()))
}

// test_acme
func TestRealParityACME(t *testing.T) {
	root := t.TempDir()
	plan, res, ds := realBuild(t, ACME, root, "border.asm", parityACMEOK)
	if !res.OK {
		t.Fatalf("%s", res.Output())
	}
	prg, err := os.ReadFile(plan.Artifacts.PRG)
	if err != nil || len(prg) < 2 || prg[0] != 1 || prg[1] != 8 {
		t.Fatalf("prg %x %v", prg, err)
	}
	labels, err := os.ReadFile(plan.Artifacts.Labels)
	if err != nil || !strings.Contains(string(labels), ".start") {
		t.Errorf("labels: %v\n%s", err, labels)
	}
	if len(ds) != 0 {
		t.Errorf("diagnostics on a good file: %v", ds)
	}
	_, res, ds = realBuild(t, ACME, root, "bad.asm", "*= $0801\nstart   sta BORDR\n")
	if res.OK || len(ds) != 1 || ds[0].Line != 2 || ds[0].Severity != Error || ds[0].Message != "Value not defined (BORDR)." {
		t.Errorf("bad file: ok=%v %v", res.OK, ds)
	}
}

// test_64tass
func TestRealParityTass64(t *testing.T) {
	root := t.TempDir()
	plan, res, _ := realBuild(t, Tass64, root, "tass.asm", parityTassOK)
	if !res.OK {
		t.Fatalf("%s", res.Output())
	}
	prg, err := os.ReadFile(plan.Artifacts.PRG)
	if err != nil || len(prg) < 2 || prg[0] != 1 || prg[1] != 8 {
		t.Fatalf("prg %x %v", prg, err)
	}
	labels, err := os.ReadFile(plan.Artifacts.Labels)
	if err != nil || !strings.Contains(string(labels), ".start") {
		t.Errorf("labels: %v\n%s", err, labels)
	}
	_, res, ds := realBuild(t, Tass64, root, "bad.asm", "* = $0801\nstart lda #1\n  sta nope\n")
	if res.OK || len(ds) != 1 || ds[0].Line != 3 || ds[0].Col != 7 || ds[0].Message != "not defined symbol 'nope'" {
		t.Errorf("bad file: ok=%v %v", res.OK, ds)
	}
}

// test_acme_symbol_list_directive_writes_nothing_outside: a source's own
// !sl "../escape.txt" must not write outside the project, because the command
// line names the symbol list first.
func TestRealParityACMESymbolListDirective(t *testing.T) {
	outer := t.TempDir()
	root := filepath.Join(outer, "proj")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	plan, res, ds := realBuild(t, ACME, root, "sl.asm", parityACMEOK+"!sl \"../escape.txt\"\n")
	if !res.OK {
		t.Fatalf("%s", res.Output())
	}
	if _, err := os.Stat(filepath.Join(outer, "escape.txt")); err == nil {
		t.Error("the source's !sl wrote a file outside the project")
	}
	if _, err := os.Stat(plan.Artifacts.Symbols); err != nil {
		t.Errorf("the symbol list we asked for is missing: %v", err)
	}
	if len(ds) != 0 {
		t.Errorf("ACME's note about the second symbol list leaked: %v", ds)
	}
}
