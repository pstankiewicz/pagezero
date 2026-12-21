package debuginfo

// An opt-in test against a real DASM. Set PAGEZERO_DASM to the dasm program
// (or have "dasm" in PATH); without either the test is skipped. It assembles
// a synthetic source with an include, a macro, a line of more than four bytes
// and a long run of data, and checks the loader's addresses and symbols
// against what the PRG file and the assembler's own symbol file say.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

const dasmMain = `	processor 6502
	org $1000
	include "lib.asm"
	MAC border
	lda #{1}
	sta $d020
	ENDM
start	lda #0
	sta $d021
	border 5
	jsr util
tbl	.byte 1,2,3,4,5,6,7,8,9,10
	.word $c000,$d000,$e000
	.byte "hello world"
loop	inc $d020
	jmp loop
`

const dasmLib = `util	ldx #3
.l	dex
	bne .l
	rts
`

func dasmProgram(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("PAGEZERO_DASM"); p != "" {
		return p
	}
	p, err := exec.LookPath("dasm")
	if err != nil {
		t.Skip("set PAGEZERO_DASM to a dasm program to run this test")
	}
	return p
}

func TestRealDASMListing(t *testing.T) {
	prog := dasmProgram(t)
	dir := t.TempDir()
	for name, text := range map[string]string{"main.asm": dasmMain, "lib.asm": dasmLib} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, prog, "main.asm", "-f1", "-omain.prg", "-lmain.lst", "-smain.sym")
	cmd.WaitDelay = 5 * time.Second
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("dasm: %v\n%s", err, out)
	}
	prg, err := os.ReadFile(filepath.Join(dir, "main.prg"))
	if err != nil {
		t.Fatal(err)
	}
	if len(prg) < 3 || prg[0] != 0x00 || prg[1] != 0x10 {
		t.Fatalf("unexpected PRG start % x", prg[:min(4, len(prg))])
	}
	end := uint32(0x1000 + len(prg) - 2)

	b := NewBuilder(resolverFor(t, dir))
	if err := b.LoadFile(DASMListing, filepath.Join(dir, "main.lst")); err != nil {
		t.Fatal(err)
	}
	if err := b.LoadFile(DASMSymbols, filepath.Join(dir, "main.sym")); err != nil {
		t.Fatal(err)
	}
	in := b.Info()
	if len(in.Warnings) != 0 {
		t.Errorf("warnings: %v", in.Warnings)
	}

	// Every byte of the program belongs to a line, and nothing after it does.
	for a := uint32(0x1000); a < end; a++ {
		if _, ok := in.LineAt(uint16(a)); !ok {
			t.Fatalf("$%04X has no source line", a)
		}
	}
	if loc, ok := in.LineAt(uint16(end)); ok {
		t.Errorf("$%04X (after the program) belongs to %s:%d", end, loc.File, loc.Line)
	}

	// The labels of the symbol file are the lines they sit on.
	for name, want := range map[string]struct {
		file string
		line int
	}{"start": {"main.asm", 8}, "util": {"lib.asm", 1}, "tbl": {"main.asm", 12}, "loop": {"main.asm", 15}} {
		s, ok := in.Lookup(name)
		if !ok {
			t.Errorf("symbol %s is missing", name)
			continue
		}
		loc, ok := in.LineAt(s.Addr)
		if !ok || loc.File != want.file || loc.Line != want.line {
			t.Errorf("%s at $%04X: %+v %v, want %s:%d", name, s.Addr, loc, ok, want.file, want.line)
		}
	}
	// The macro call is one line of main.asm that produced the 5 bytes of the
	// macro body; the long data lines are whole.
	checks := []struct {
		line int
		size uint32
	}{{10, 5}, {12, 10}, {13, 6}, {14, 11}}
	for _, c := range checks {
		rs := in.AddrsOf("main.asm", c.line)
		var n uint32
		for _, r := range rs {
			n += r.End - r.Start
		}
		if n != c.size {
			t.Errorf("main.asm:%d produced %d bytes, want %d (%v)", c.line, n, c.size, rs)
		}
	}
	// The PRG bytes at the start of the table are the data of its line.
	s, _ := in.Lookup("tbl")
	if got := prg[2+int(s.Addr)-0x1000]; got != 1 {
		t.Errorf("first table byte %d", got)
	}
}
