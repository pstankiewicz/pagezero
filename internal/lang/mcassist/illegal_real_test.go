package mcassist

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestIllegalOpcodeDefaultsMatchTheAssemblers runs the real assemblers over a
// program with an undocumented opcode, with and without the directive that
// allows it, and checks that the assistant reports exactly what the tool
// refuses. It runs only when asked:
//
//	PAGEZERO_ASM_TOOLS=1 [PAGEZERO_DASM=/path/dasm] [PAGEZERO_JAVA=/path/java \
//	PAGEZERO_KICKASS_JAR=/path/KickAss.jar] go test ./internal/lang/mcassist -run IllegalOpcodeDefaults -v
//
// acme, 64tass and ca65 are taken from PATH. Verified on 2026-12-07 with
// the Homebrew ACME, 64tass 1.60, ca65, a DASM built from source and the
// KickAss.jar of the F3 tests: ACME, 64tass and ca65 refuse LAX unless the CPU is switched, DASM and KickAssembler take it
// (KickAssembler refuses it after .cpu _6502NoIllegals).
func TestIllegalOpcodeDefaultsMatchTheAssemblers(t *testing.T) {
	if os.Getenv("PAGEZERO_ASM_TOOLS") != "1" {
		t.Skip("set PAGEZERO_ASM_TOOLS=1 to run this test with the real assemblers")
	}
	type tool struct {
		name    string
		dialect Dialect
		file    string
		prog    func(dir, file string) *exec.Cmd
		plain   string // no directive
		allowed string // the directive that allows the opcode, or forbids it for KickAss
		refused bool   // the tool refuses `plain`
		flipped bool   // the directive refuses the opcode instead
	}
	const body = " lax $10\n rts\n"
	java := os.Getenv("PAGEZERO_JAVA")
	if java == "" {
		java, _ = exec.LookPath("java")
	}
	jar := os.Getenv("PAGEZERO_KICKASS_JAR")
	tools := []tool{
		{name: "acme", dialect: ACME, file: "a.asm", plain: "*=$0801\n" + body, allowed: "!cpu 6510\n*=$0801\n" + body, refused: true,
			prog: func(d, f string) *exec.Cmd {
				return exec.Command("acme", "-f", "cbm", "-o", filepath.Join(d, "o.prg"), f)
			}},
		{name: "64tass", dialect: Tass64, file: "a.asm", plain: "* = $0801\n" + body, allowed: ".cpu \"6502i\"\n* = $0801\n" + body, refused: true,
			prog: func(d, f string) *exec.Cmd { return exec.Command("64tass", "-a", f, "-o", filepath.Join(d, "o.prg")) }},
		{name: "ca65", dialect: CA65, file: "a.s", plain: ".org $0801\n" + body, allowed: ".setcpu \"6502X\"\n.org $0801\n" + body, refused: true,
			prog: func(d, f string) *exec.Cmd { return exec.Command("ca65", f, "-o", filepath.Join(d, "o.o")) }},
	}
	if dasm := os.Getenv("PAGEZERO_DASM"); dasm != "" {
		tools = append(tools, tool{name: "dasm", dialect: DASM, file: "a.asm", plain: "\tprocessor 6502\n\torg $0801\n\tlax $10\n\trts\n",
			allowed: "\tprocessor 6502\n\torg $0801\n\tlax $10\n\trts\n",
			prog:    func(d, f string) *exec.Cmd { return exec.Command(dasm, f, "-f3", "-o"+filepath.Join(d, "o.prg")) }})
	}
	if java != "" && jar != "" {
		tools = append(tools, tool{name: "kickass", dialect: KickAss, file: "a.asm", plain: "*=$0801\n" + body,
			allowed: ".cpu _6502NoIllegals\n*=$0801\n" + body, flipped: true,
			prog: func(d, f string) *exec.Cmd {
				return exec.Command(java, "-jar", jar, f, "-o", filepath.Join(d, "o.prg"))
			}})
	}
	for _, tl := range tools {
		if tl.name != "dasm" && tl.name != "kickass" {
			if _, err := exec.LookPath(tl.name); err != nil {
				t.Logf("%s is not on PATH", tl.name)
				continue
			}
		}
		t.Run(tl.name, func(t *testing.T) {
			run := func(src string) (refused bool, found bool) {
				dir := t.TempDir()
				if err := os.WriteFile(filepath.Join(dir, tl.file), []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
				cmd := tl.prog(dir, tl.file)
				cmd.Dir = dir
				_, err := cmd.CombinedOutput()
				for _, f := range Asm([]byte(src), AsmOptions{Dialect: tl.dialect, Complete: true}) {
					if f.Code == CodeIllegal {
						found = true
					}
				}
				return err != nil, found
			}
			refused, found := run(tl.plain)
			if refused != found {
				t.Errorf("no directive: the tool refuses %v, the assistant reports %v", refused, found)
			}
			if refused != tl.refused {
				t.Errorf("no directive: the tool refuses %v, expected %v", refused, tl.refused)
			}
			if tl.name == "dasm" {
				return
			}
			refused, found = run(tl.allowed)
			if refused != found {
				t.Errorf("with directive: the tool refuses %v, the assistant reports %v", refused, found)
			}
			if refused != tl.flipped {
				t.Errorf("with directive: the tool refuses %v, expected %v", refused, tl.flipped)
			}
		})
	}
}
