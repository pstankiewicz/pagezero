package toolchain

// Cases ported from tests/c64_asm/test_ca65.py of the c64_asm plugin of C64
// Studio for Untitled 3000 (MIT License, Copyright (c) 2026 Marcin
// Staniszczak and contributors): which ".s" files are 6502 code.

import (
	"strings"
	"testing"
	"time"
)

const sfileCA65 = "; a ca65 program\n        .importzp ptr1\nBORDER  = $d020\n\n.segment \"CODE\"\n.proc main\n  rts\n.endproc\n"

const sfileGNU = "    .section .text\n    .globl main\nmain:\n    mov %eax, %ebx\n    ret\n"

// test_which_s_files_are_6502, test_a_cheap_local_label_alone_does_not_pick_ca65
// (its .s part) and test_gnu_and_plain_s_files
func TestParitySFileIs6502(t *testing.T) {
	for _, c := range []struct {
		name, text, assembler string
		cFolder, want         bool
	}{
		{"ca65 source", sfileCA65, "auto", false, true},
		{"unknown, no C folder", "    lda #1\n    rts\n", "auto", false, false},
		{"6502 code next to C files", "    lda #1\n    rts\n", "auto", true, true},
		{"assembler is ca65", "    lda #1\n    rts\n", "ca65", false, true},
		{"GNU next to C files", sfileGNU, "auto", true, false},
		{"no 6502 instruction", "    ldr r0, =1\n    bx lr\n", "auto", true, false},
		{"ACME syntax", "  !byte 1\n", "auto", false, true},
		{"cheap local label", "@loop:  dex\n", "auto", false, true},
		{"GNU hides a local-label look-alike", "\t.text\n@note: x\n\tbx lr\n", "auto", true, false},
		{"GNU register in a 6502 looking file", "  lda #1\n  mov %rax, %rbx\n", "auto", true, false},
		{"% binary is no register", "  lda #%1010\n", "auto", true, true},
		{"unnamed label", ":  inc $d021\n", "auto", false, true},
		{"CRLF", "  lda #1\r\n  rts\r\n", "auto", true, true},
		{"empty", "", "auto", true, false},
	} {
		if got := SFileIs6502(c.text, c.assembler, c.cFolder); got != c.want {
			t.Errorf("%s: SFileIs6502 = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSFileIsLinear(t *testing.T) {
	for _, text := range []string{
		strings.Repeat("%", 30000), strings.Repeat(" ", 30000), strings.Repeat("a ", 15000),
		strings.Repeat("%e", 15000), strings.Repeat("\n", 30000),
	} {
		start := time.Now()
		SFileIs6502(text, "auto", true)
		if d := time.Since(start); d > time.Second {
			t.Errorf("%.10q took %v", text, d)
		}
	}
}
