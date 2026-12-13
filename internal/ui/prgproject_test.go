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
	h.waitFor("the options dialog", func() bool { return s.modal != nil && len(s.modal.opts) >= 2 && !s.dlg.busy })
	if s.gfx.ask != nil {
		t.Fatal("the options came as a sequence of questions")
	}
	opts := s.modal.opts
	opts[0].sel = 1     // ACME
	opts[1].sel = 1     // C64
	if len(opts) == 3 { // VICE is installed: the trace row, 10 s by default
		if opts[2].sel != 1 {
			t.Errorf("trace default %d", opts[2].sel)
		}
		opts[2].sel = 0
	}
	s.answerModal(0)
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

func TestOpenPRGOptionsRemembered(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	if s.sess == nil {
		t.Skip("no session in the harness")
	}
	dir := t.TempDir()
	prg := filepath.Join(dir, "g.prg")
	_ = os.WriteFile(prg, []byte{1, 8, 0x60}, 0o644)
	s.prgProjectOptions(prg, filepath.Join(dir, "out"))
	m := s.modal
	if m == nil || len(m.opts) < 2 || m.opts[0].sel != 0 || m.opts[1].sel != 0 {
		t.Fatalf("defaults: %+v", m)
	}
	m.opts[0].sel, m.opts[1].sel = 2, 3 // 64tass, Plus/4
	if len(m.opts) == 3 {
		m.opts[2].sel = 0
	}
	s.answerModal(0)
	h.waitFor("the import", func() bool { return !s.prgp.busy })
	if s.sess.PRGAssembler != prgimport.Tass64 || s.sess.PRGMachine != "plus4" {
		t.Fatalf("session: %q %q", s.sess.PRGAssembler, s.sess.PRGMachine)
	}
	s.prgProjectOptions(prg, filepath.Join(dir, "out2"))
	if o := s.modal.opts; o[0].sel != 2 || o[1].sel != 3 {
		t.Fatalf("not remembered: %d %d", o[0].sel, o[1].sel)
	}
	if n := len(s.modal.btns); n != 2 {
		t.Fatalf("buttons: %d", n)
	}
}
