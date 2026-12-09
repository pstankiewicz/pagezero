package prgtrace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"pagezero/internal/machine"
	"pagezero/internal/vice"
	"pagezero/internal/zpasm"
)

type memSource map[string]string

func (m memSource) ReadFile(name string) ([]byte, error) {
	if s, ok := m[name]; ok {
		return []byte(s), nil
	}
	return nil, os.ErrNotExist
}

func TestRunRefusesBadSeconds(t *testing.T) {
	for _, n := range []int{0, -1, MaxSeconds + 1} {
		if _, err := Run(context.Background(), "x.prg", Config{Exe: "/nonexistent", Seconds: n}); err == nil {
			t.Errorf("%d seconds accepted", n)
		}
	}
}

// The branch is always taken, so the inc of $fb never runs; the loop does.
const traceSource = `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
start   lda #0
        beq skip
        nop
        inc $fb
skip    inc $fc
        jmp skip
`

// TestRealTrace runs a program of our own in a real VICE and checks which
// addresses ran.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/prgtrace/ -run Real -v
func TestRealTrace(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, _ = filepath.Abs(exe)
	r := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "main.asm", Files: memSource{"main.asm": traceSource}})
	if !r.OK() {
		t.Fatal(r.Diagnostics)
	}
	path := filepath.Join(t.TempDir(), "t.prg")
	if err := os.WriteFile(path, r.PRG(), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Run(context.Background(), path, Config{Exe: exe, Machine: machine.C64, Seconds: 3, SoundDevice: "dummy"})
	if err != nil {
		t.Fatal(err)
	}
	ran := map[uint16]bool{}
	for _, a := range got {
		ran[a] = true
	}
	// $080d lda, $080f beq, $0814 inc $fc (skip), $0816 jmp.
	for _, a := range []uint16{0x080d, 0x080f, 0x0814, 0x0816} {
		if !ran[a] {
			t.Errorf("$%04x did not show as executed (got %d addresses)", a, len(got))
		}
	}
	for _, a := range []uint16{0x0811, 0x0812} {
		if ran[a] {
			t.Errorf("$%04x ran, but the branch skips it", a)
		}
	}
}
