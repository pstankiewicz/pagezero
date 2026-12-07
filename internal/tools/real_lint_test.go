package tools

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// The lint of a real assembler's build: the program and the address map that
// the build read from the tool's own files. Opt-in, like the round trips:
//
//	PAGEZERO_REAL_TOOLS=1 PAGEZERO_JAVA=... PAGEZERO_KICKASS_JAR=... PAGEZERO_DASM=... \
//	  go test ./internal/tools -run RealLint -v

const realLintBody = "loop    lda $2010,x\n        sta $d020\n        dex\n        bne loop\n        jsr tiny\n        nop\n        rts\ntiny    inc $d021\n        rts\nunused  nop\n"

func realLint(t *testing.T, assembler, src string, progs toolchain.Programs) {
	t.Helper()
	if os.Getenv("PAGEZERO_REAL_TOOLS") != "1" {
		t.Skip("set PAGEZERO_REAL_TOOLS=1 to run the lint against the real assemblers")
	}
	dir := t.TempDir()
	toml := "name = \"t\"\nmachine = \"c64\"\n[[targets]]\nname = \"main\"\nassembler = \"" + assembler + "\"\nsources = [\"main.asm\"]\n"
	if err := os.WriteFile(filepath.Join(dir, "pagezero.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.asm"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := project.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	res, err := build.Build(context.Background(), p, "main", build.Options{Programs: &progs, Trusted: true})
	if err != nil || !res.OK || res.Debug == nil {
		t.Fatalf("build: %v ok=%v debug=%v diags=%v", err, res != nil && res.OK, res != nil && res.Debug != nil, res.Diagnostics)
	}
	prg, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(src, "\n")
	isInstr := func(_ string, line int) bool {
		return line >= 1 && line <= len(lines) && LineStartsInstruction(lines[line-1])
	}
	got := codes(LintBinary(prg, res.Debug, isInstr))
	// the indexed load in the loop, and the short routine called inside
	// nothing hot (so no inline hint); the JSR is not followed by RTS
	if len(got[LintIndexPage]) != 1 {
		t.Fatalf("%s: findings %v", assembler, got)
	}
	var lineNo int
	for i, l := range lines {
		if strings.Contains(l, "lda $2010,x") {
			lineNo = i + 1
		}
	}
	if got[LintIndexPage][0] != lineNo {
		t.Fatalf("%s: hint on line %d, the load is on line %d", assembler, got[LintIndexPage][0], lineNo)
	}
	unused := UnusedLabels([]string{"main.asm"}, func(string) (string, bool) { return src, true })
	if len(unused) != 1 || unused[0].Args[0] != "unused" {
		t.Fatalf("%s: unused %v", assembler, unused)
	}
}

func TestRealLintACME(t *testing.T) {
	exe, err := exec.LookPath("acme")
	if err != nil {
		t.Skip("no acme")
	}
	realLint(t, "acme", "* = $1000\n"+realLintBody, toolchain.Programs{Acme: exe})
}

func TestRealLint64tass(t *testing.T) {
	exe, err := exec.LookPath("64tass")
	if err != nil {
		t.Skip("no 64tass")
	}
	realLint(t, "64tass", "* = $1000\n"+realLintBody, toolchain.Programs{Tass64: exe})
}

func TestRealLintKickAss(t *testing.T) {
	jar := os.Getenv("PAGEZERO_KICKASS_JAR")
	java := os.Getenv("PAGEZERO_JAVA")
	if java == "" {
		java, _ = exec.LookPath("java")
	}
	if jar == "" || java == "" || exec.Command(java, "-version").Run() != nil {
		t.Skip("set PAGEZERO_KICKASS_JAR and have a working java (or PAGEZERO_JAVA)")
	}
	body := strings.NewReplacer("loop ", "loop: ", "tiny ", "tiny: ", "unused ", "unused: ").Replace(realLintBody)
	realLint(t, "kickass", "*=$1000\n"+body, toolchain.Programs{Java: java, KickAssJar: jar})
}

func TestRealLintDASM(t *testing.T) {
	exe := os.Getenv("PAGEZERO_DASM")
	if exe == "" {
		exe, _ = exec.LookPath("dasm")
	}
	if exe == "" {
		t.Skip("no dasm (set PAGEZERO_DASM)")
	}
	realLint(t, "dasm", "        processor 6502\n        org $1000\n"+realLintBody, toolchain.Programs{Dasm: exe})
}
