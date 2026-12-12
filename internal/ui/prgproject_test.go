package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/prgimport"
	"pagezero/internal/zpasm"
)

type prgMem map[string]string

func (m prgMem) ReadFile(n string) ([]byte, error) {
	if s, ok := m[n]; ok {
		return []byte(s), nil
	}
	return nil, os.ErrNotExist
}

const prgProjectSource = `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
        lda #2
        sta $d020
        jmp *
`

func TestOpenPRGAsProject(t *testing.T) {
	r := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "m.asm", Files: prgMem{"m.asm": prgProjectSource}})
	if !r.OK() {
		t.Fatal(r.Diagnostics)
	}
	dir := t.TempDir()
	prg := filepath.Join(dir, "My Game.prg")
	if err := os.WriteFile(prg, r.PRG(), 0o644); err != nil {
		t.Fatal(err)
	}
	// A folder that is not empty: the project goes to a new subfolder.
	parent := filepath.Join(dir, "out")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "keep.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, "", nil)
	s := h.s
	s.dlg.chooseFile = func() (string, error) { return prg, nil }
	s.dlg.chooseFolder = func() (string, error) { return parent, nil }
	s.runCommand(ide.CmdFilePrgToProject)
	h.waitFor("the assembler question", func() bool { return s.gfx.ask != nil && len(s.gfx.ask.buttons) == 3 && !s.dlg.busy })
	answer(t, h, "acme")
	if s.gfx.ask == nil || len(s.gfx.ask.buttons) != 6 {
		t.Fatalf("no machine question; status %q", s.status)
	}
	answer(t, h, "c64")
	if a := s.gfx.ask; a != nil && len(a.buttons) == 3 { // VICE is installed: the trace question
		answer(t, h, "no")
	}
	want := filepath.Join(parent, "My Game")
	h.waitFor("the new project", func() bool {
		return !s.prgp.busy && s.exp.root != nil && s.exp.root.path == want && s.exp.root.loaded
	})
	if !strings.Contains(s.status, "Imported") {
		t.Fatalf("status %q", s.status)
	}
	for _, f := range []string{"pagezero.toml", "src/main.asm", "README.md"} {
		if _, err := os.Stat(filepath.Join(want, filepath.FromSlash(f))); err != nil {
			t.Error(err)
		}
	}
	b, _ := os.ReadFile(filepath.Join(want, "pagezero.toml"))
	if !strings.Contains(string(b), `assembler = "acme"`) {
		t.Errorf("toml:\n%s", b)
	}
	if got, _ := os.ReadFile(filepath.Join(parent, "keep.txt")); string(got) != "x" {
		t.Error("an existing file was changed")
	}
}

func TestOpenPRGAsProjectRefusesShortFile(t *testing.T) {
	dir := t.TempDir()
	prg := filepath.Join(dir, "x.prg")
	if err := os.WriteFile(prg, []byte{1}, 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, "", nil)
	s := h.s
	s.prgProjectRun(prg, filepath.Join(dir, "p"), prgimport.Options{}, 0)
	h.waitFor("the result", func() bool { return !s.prgp.busy })
	if !strings.Contains(s.status, "shorter than a load address") {
		t.Fatalf("status %q", s.status)
	}
	if _, err := os.Stat(filepath.Join(dir, "p")); err == nil {
		t.Fatal("a folder was made for a file that cannot be imported")
	}
}
