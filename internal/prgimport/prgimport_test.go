package prgimport

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/lang/basic"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
	"pagezero/internal/zpasm"
)

// memSource is a set of files for the built-in assembler.
type memSource map[string]string

func (m memSource) ReadFile(name string) ([]byte, error) {
	if s, ok := m[name]; ok {
		return []byte(s), nil
	}
	return nil, os.ErrNotExist
}

// asmPRG assembles an ACME source with the built-in assembler.
func asmPRG(t testing.TB, src string) []byte {
	t.Helper()
	r := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "main.asm", Files: memSource{"main.asm": src}})
	if !r.OK() {
		t.Fatalf("assembling the test program: %v", r.Diagnostics)
	}
	return r.PRG()
}

// codeSource is a small program of our own: a BASIC stub, code with a loop, a
// subroutine, a branch, a table read through absolute,X, text, a fill and a
// vector set up with #<label and #>label.
const codeSource = `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
start   sei
        lda #<irq
        sta $0314
        lda #>irq
        sta $0315
        cli
        ldx #0
loop    lda msg,x
        beq done
        jsr $ffd2
        inx
        bne loop
done    lda #$02
        sta $d020
        lda #$01
        sta $d021
        jsr sub
        jmp *
sub     inc $d020
        rts
irq     inc $d021
        jmp $ea31
msg     !text "HELLO, WORLD"
        !byte 0
table   !byte $01,$02,$03,$04,$05,$06,$07,$08,$09
        !fill 20, $aa
        !word $1234, $beef
`

// round trips every assembler on PATH.
func tools(t *testing.T) []string {
	t.Helper()
	out := []string{Builtin}
	for _, n := range []string{ACME, Tass64} {
		if _, err := exec.LookPath(n); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// importInto converts a program and builds the project in a new folder.
func importInto(t *testing.T, prg []byte, o Options) (*Report, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "proj")
	rep, err := Import(context.Background(), prg, dir, o, build.Options{Settings: settings.Default(), Programs: programs(), Compilers: builtin.Compilers()})
	if err != nil {
		t.Fatal(err)
	}
	return rep, dir
}

func programs() *toolchain.Programs {
	p := build.ResolvePrograms(settings.Default())
	return &p
}

func TestRoundTripAllAssemblers(t *testing.T) {
	prg := asmPRG(t, codeSource)
	for _, asm := range tools(t) {
		t.Run(asm, func(t *testing.T) {
			rep, dir := importInto(t, prg, Options{Name: "demo", Source: "demo.prg", Assembler: asm})
			if !rep.Verdict.Same {
				main, _ := os.ReadFile(filepath.Join(dir, "src", "main.asm"))
				t.Fatalf("verdict %+v\n%s", rep.Verdict, main)
			}
			if rep.Project.Kind != KindAsm || !rep.Project.HasEntry || rep.Project.Entry != 0x080d {
				t.Fatalf("project %+v", rep.Project)
			}
		})
	}
}

func TestGoldenSource(t *testing.T) {
	prg := asmPRG(t, codeSource)
	p, err := Convert(prg, Options{Name: "demo", Source: "demo.prg"})
	if err != nil {
		t.Fatal(err)
	}
	main := string(fileOf(t, p, MainAsm))
	for _, want := range []string{
		"* = $0801", "; BASIC:", "sys2061", "!source \"equates.asm\"",
		"start\n        sei\n        lda #<loc_083a", "jsr CHROUT", "sta EXTCOL", "sta BGCOL0",
		"sub_0836", "loc_081b", "data_0840,x", "!fill 20, $aa", "jmp $ea31",
		"!text \"2061\"",
	} {
		if !strings.Contains(main, want) {
			t.Errorf("source lacks %q:\n%s", want, main)
		}
	}
	eq := string(fileOf(t, p, EquatesAsm))
	for _, want := range []string{"CHROUT", "= $FFD2", "EXTCOL", "= $D020", "BGCOL0", "CINV"} {
		if !strings.Contains(eq, want) {
			t.Errorf("equates lack %q:\n%s", want, eq)
		}
	}
	toml := string(fileOf(t, p, "pagezero.toml"))
	for _, want := range []string{`machine = "c64"`, `language = "asm"`, `assembler = "zpasm"`, `sources = ["src/main.asm"]`} {
		if !strings.Contains(toml, want) {
			t.Errorf("toml lacks %q:\n%s", want, toml)
		}
	}
}

func fileOf(t testing.TB, p *Project, path string) []byte {
	t.Helper()
	for _, f := range p.Files {
		if f.Path == path {
			return f.Data
		}
	}
	t.Fatalf("no file %s in %v", path, func() []string {
		var n []string
		for _, f := range p.Files {
			n = append(n, f.Path)
		}
		return n
	}())
	return nil
}

func TestBasicProject(t *testing.T) {
	src := "10 print \"hello\"\n20 for i=1 to 3:print i;:next\n30 goto 20\n"
	prg, _, d := basic.Tokenize([]byte(src), basic.Options{})
	if len(d) > 0 && prg == nil {
		t.Fatal(d)
	}
	rep, dir := importInto(t, prg, Options{Name: "hello", Source: "hello.prg"})
	if rep.Project.Kind != KindBasic || !rep.Project.Exact || !rep.Verdict.Same {
		t.Fatalf("%+v %+v", rep.Project, rep.Verdict)
	}
	bas, err := os.ReadFile(filepath.Join(dir, "src", "main.bas"))
	if err != nil || !strings.Contains(string(bas), "print") {
		t.Fatalf("%v\n%s", err, bas)
	}
	// CRLF line ends in the .bas file give the same program.
	crlf := strings.ReplaceAll(string(bas), "\n", "\r\n")
	back, _, _ := basic.Tokenize([]byte(crlf), basic.Options{})
	if string(back) != string(prg) {
		t.Fatal("the CRLF listing does not tokenize to the original")
	}
}

func TestFileStructure(t *testing.T) {
	prg := asmPRG(t, codeSource)
	rep, dir := importInto(t, prg, Options{Name: "demo", Source: "demo.prg"})
	for _, f := range []string{"pagezero.toml", "src/main.asm", "src/equates.asm", "README.md", ".gitignore"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	readme, _ := os.ReadFile(filepath.Join(dir, "README.md"))
	if !strings.Contains(string(readme), fmt.Sprintf("%08X", rep.Project.CRC)) {
		t.Errorf("README lacks the CRC:\n%s", readme)
	}
	// The original program is not copied into the project.
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.EqualFold(filepath.Ext(p), ".prg") && !strings.Contains(p, string(filepath.Separator)+"build"+string(filepath.Separator)) {
			t.Errorf("a .prg outside build/: %s", p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
