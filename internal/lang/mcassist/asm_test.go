package mcassist

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

// codesOf lists the findings of one code as "line" (1-based).
func codesOf(fs []Finding, code string) []int {
	var out []int
	for _, f := range fs {
		if f.Code == code {
			out = append(out, f.Line+1)
		}
	}
	return out
}

type asmCase struct {
	name string
	src  string
	d    Dialect
	full bool
	code string
	want []int // 1-based lines of the findings of the code; nil: none
}

func runAsmCases(t *testing.T, cases []asmCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fs := Asm([]byte(c.src), AsmOptions{Dialect: c.d, Complete: c.full})
			got := codesOf(fs, c.code)
			if len(got) != len(c.want) {
				t.Fatalf("%s: lines %v, want %v\n%v", c.code, got, c.want, fs)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("%s: lines %v, want %v", c.code, got, c.want)
				}
			}
		})
	}
}

// pad is n lines of a 3 byte instruction.
func pad(n int) string { return strings.Repeat("  sta $d020\n", n) }

func TestAsmBranchRange(t *testing.T) {
	runAsmCases(t, []asmCase{
		{"forward too far", "  bne far\n" + pad(50) + "far: rts\n", ACME, false, CodeBranchRange, []int{1}},
		{"forward near", "  bne near\n" + pad(5) + "near: rts\n", ACME, false, CodeBranchRange, nil},
		{"backward too far", "top: nop\n" + pad(50) + "  beq top\n", Tass64, false, CodeBranchRange, []int{52}},
		{"backward near", "top: nop\n" + pad(10) + "  beq top\n", Tass64, false, CodeBranchRange, nil},
		{"exactly 127", "  bne far\n" + pad(42) + "  .byte 1\nfar: rts\n", Tass64, false, CodeBranchRange, nil},
		{"unknown stretch is silent", "  bne far\n  +some_macro\n  +some_macro\nfar: rts\n", ACME, false, CodeBranchRange, nil},
		{"origin in between is silent", "  bne far\n" + pad(50) + "*=$c000\nfar: rts\n", ACME, false, CodeBranchRange, nil},
		{"fill counts", "  bne far\n  !fill 200\nfar: rts\n", ACME, false, CodeBranchRange, []int{1}},
		{"in a macro body", "!macro m {\n  bne far\n" + pad(50) + "far: rts\n}\n", ACME, false, CodeBranchRange, nil},
		{"anonymous label", "  bne +\n" + pad(50) + "+ rts\n", ACME, false, CodeBranchRange, []int{1}},
		{"local label", "main:\n  bne @far\n" + pad(50) + "@far: rts\n", CA65, false, CodeBranchRange, []int{2}},
		{"label twice is silent", "  bne far\n" + pad(50) + "far: rts\nfar: rts\n", ACME, false, CodeBranchRange, nil},
	})
}

func TestAsmBranchFix(t *testing.T) {
	src := "start:\n\tbne far\n" + pad(50) + "far: rts\n"
	fs := Asm([]byte(src), AsmOptions{Dialect: ACME})
	if len(fs) == 0 || fs[0].Code != CodeBranchRange || len(fs[0].Fixes) != 1 {
		t.Fatalf("findings %v", fs)
	}
	got := apply(src, fs[0].Fixes[0])
	if !strings.Contains(got, "\tbeq *+5\n\tjmp far\n") {
		t.Fatalf("fix gave %q", got[:40])
	}
	// upper case and CRLF are kept
	src = "START:\r\n  BNE FAR\r\n" + strings.ReplaceAll(pad(50), "\n", "\r\n") + "FAR: RTS\r\n"
	fs = Asm([]byte(src), AsmOptions{Dialect: ACME})
	got = apply(src, fs[0].Fixes[0])
	if !strings.Contains(got, "  BEQ *+5\r\n  JMP FAR\r\n") {
		t.Fatalf("fix gave %q", got[:50])
	}
}

// apply makes the edits of a fix on a source.
func apply(src string, fx Fix) string {
	for i := len(fx.Edits) - 1; i >= 0; i-- {
		e := fx.Edits[i]
		src = src[:e.Start] + e.Text + src[e.End:]
	}
	return src
}

func TestAsmImmediate(t *testing.T) {
	runAsmCases(t, []asmCase{
		{"16 bit", "  lda #$1234\n", ACME, false, CodeImm16, []int{1}},
		{"constant", "SCREEN = $0400\n  ldx #SCREEN\n", Tass64, false, CodeImm16, []int{2}},
		{"low byte is fine", "  lda #<$1234\n  ldx #>$1234\n", ACME, false, CodeImm16, nil},
		{"a byte", "  lda #$ff\n  ldx #255\n  ldy #-1\n", ACME, false, CodeImm16, nil},
		{"unknown label", "  lda #label\n", ACME, false, CodeImm16, nil},
		{"decimal 256", "  cpx #256\n", CA65, false, CodeImm16, []int{1}},
		{"in a comment", "  lda #1 ; was #$1234\n", ACME, false, CodeImm16, nil},
	})
	src := "  lda #$1234\n"
	fs := Asm([]byte(src), AsmOptions{})
	if len(fs) != 1 || len(fs[0].Fixes) != 2 {
		t.Fatalf("%v", fs)
	}
	if got := apply(src, fs[0].Fixes[0]); got != "  lda #<$1234\n" {
		t.Fatal(got)
	}
	if got := apply(src, fs[0].Fixes[1]); got != "  lda #>$1234\n" {
		t.Fatal(got)
	}
}

func TestAsmMissingHash(t *testing.T) {
	runAsmCases(t, []asmCase{
		{"decimal", "  lda 5\n", ACME, false, CodeMissingHash, []int{1}},
		{"binary", "  ldx %1010\n", ACME, false, CodeMissingHash, []int{1}},
		{"char", "  cmp 'a'\n", Tass64, false, CodeMissingHash, []int{1}},
		{"immediate", "  lda #5\n", ACME, false, CodeMissingHash, nil},
		{"hex address", "  lda $20\n  lda $d020\n", ACME, false, CodeMissingHash, nil},
		{"big decimal address", "  lda 53280\n", ACME, false, CodeMissingHash, nil},
		{"label", "  lda five\n", ACME, false, CodeMissingHash, nil},
		{"a store", "  sta 5\n", ACME, false, CodeMissingHash, nil},
		{"indexed", "  lda 5,x\n", ACME, false, CodeMissingHash, nil},
	})
	src := "  lda 5\n"
	fs := Asm([]byte(src), AsmOptions{})
	if got := apply(src, fs[0].Fixes[0]); got != "  lda #5\n" {
		t.Fatal(got)
	}
}

func TestAsmZeroPage(t *testing.T) {
	runAsmCases(t, []asmCase{
		{"pointer at ff", "  lda ($ff),y\n", ACME, false, CodeZPPointerFF, []int{1}},
		{"pointer at fb", "  lda ($fb),y\n", ACME, false, CodeZPPointerFF, nil},
		{"indexed indirect at ff is fine", "  lda ($ff,x)\n", ACME, false, CodeZPPointerFF, nil},
		{"pointer above ff", "  lda ($1000),y\n", ACME, false, CodeZPPointerBig, []int{1}},
		{"pointer name", "ptr = $fb\n  lda (ptr),y\n", ACME, false, CodeZPPointerBig, nil},
		{"jmp indirect page end", "  jmp ($10ff)\n", ACME, false, CodeJmpIndirect, []int{1}},
		{"jmp indirect fine", "  jmp ($1000)\n  jmp ($0314)\n", ACME, false, CodeJmpIndirect, nil},
		{"abs for zp acme", "  lda $0020\n", ACME, false, CodeAbsForZP, []int{1}},
		{"abs for zp indexed", "  lda $0020,x\n", Tass64, false, CodeAbsForZP, []int{1}},
		{"abs for zp kickass is silent", "  lda $0020\n", KickAss, false, CodeAbsForZP, nil},
		{"abs needed", "  lda $2000\n  jsr $0020\n", ACME, false, CodeAbsForZP, nil},
		{"zp already", "  lda $20\n", ACME, false, CodeAbsForZP, nil},
	})
	src := "  lda $00FB,x\n"
	fs := Asm([]byte(src), AsmOptions{Dialect: ACME})
	if got := apply(src, fs[0].Fixes[0]); got != "  lda $FB,x\n" {
		t.Fatal(got)
	}
}

func TestAsmWrites(t *testing.T) {
	runAsmCases(t, []asmCase{
		{"collision register", "  sta $d01e\n", ACME, false, CodeWriteReadOnly, []int{1}},
		{"sid osc3", "  stx $d41b\n", ACME, false, CodeWriteReadOnly, []int{1}},
		{"border is fine", "  sta $d020\n", ACME, false, CodeWriteReadOnly, nil},
		{"read is fine", "  lda $d01e\n", ACME, false, CodeWriteReadOnly, nil},
		{"constant", "COLL = $d01f\n  sta COLL\n", ACME, false, CodeWriteReadOnly, []int{2}},
		{"inc of ro", "  inc $d41c\n", ACME, false, CodeWriteReadOnly, []int{1}},
		{"unused vic", "  sta $d030\n", ACME, false, CodeWriteUnused, []int{1}},
		{"unused sid", "  sta $d41d\n", ACME, false, CodeWriteUnused, []int{1}},
		{"under basic", "  sta $a000\n", ACME, false, CodeWriteROM, []int{1}},
		{"under kernal", "  sta $e000\n", ACME, false, CodeWriteROM, []int{1}},
		{"plain ram", "  sta $c000\n  sta $0400\n", ACME, false, CodeWriteROM, nil},
		{"file switches rom itself", "  lda #$34\n  sta $01\n  sta $a000\n", ACME, false, CodeWriteROM, nil},
		{"indexed is silent", "  sta $d01e,x\n", ACME, false, CodeWriteReadOnly, nil},
	})
}

func TestAsmSubroutines(t *testing.T) {
	runAsmCases(t, []asmCase{
		{"no rts at end", "  jsr sub\n  rts\nsub: lda #1\n  sta $d020\n", ACME, false, CodeNoRTS, []int{4}},
		{"runs into data", "  jsr sub\n  rts\nsub: lda #1\n  sta $d020\ntable: !byte 1,2\n", ACME, false, CodeNoRTS, []int{4}},
		{"runs into the next sub", "  jsr a\n  jsr b\n  rts\na: lda #1\nb: lda #2\n  rts\n", ACME, false, CodeNoRTS, []int{4}},
		{"has rts", "  jsr sub\n  rts\nsub: lda #1\n  rts\n", ACME, false, CodeNoRTS, nil},
		{"fallthrough tag", "  jsr a\n  jsr b\n  rts\na: lda #1 ; @FallThrough\nb: lda #2\n  rts\n", ACME, false, CodeNoRTS, nil},
		{"falls through words", "  jsr a\n  jsr b\n  rts\na: lda #1 ; falls through\nb: lda #2\n  rts\n", ACME, false, CodeNoRTS, nil},
		{"fall through line below", "  jsr a\n  jsr b\n  rts\na: lda #1\n  ; fall through to b\nb: lda #2\n  rts\n", ACME, false, CodeNoRTS, nil},
		{"other comment still warns", "  jsr a\n  jsr b\n  rts\na: lda #1 ; sets a\nb: lda #2\n  rts\n", ACME, false, CodeNoRTS, []int{4}},
		{"ends with jmp", "  jsr sub\n  rts\nsub: lda #1\n  jmp other\nother: rts\n", ACME, false, CodeNoRTS, nil},
		{"branch past an early rts", "  jsr sub\n  rts\nsub: lda #1\n  beq out\n  rts\nout: nop\n  rts\n", ACME, false, CodeNoRTS, nil},
		{"macro in the body is silent", "  jsr sub\n  rts\nsub: lda #1\n  +mac\n", ACME, false, CodeNoRTS, nil},
		{"not called", "  rts\nsub: lda #1\n", ACME, false, CodeNoRTS, nil},
		{"push without pull", "  jsr sub\n  rts\nsub: pha\n  lda #1\n  rts\n", ACME, false, CodeStack, []int{5}},
		{"balanced", "  jsr sub\n  rts\nsub: pha\n  lda #1\n  pla\n  rts\n", ACME, false, CodeStack, nil},
		{"rts trick", "  jsr sub\n  rts\nsub: lda #>x\n  pha\n  lda #<x\n  pha\n  rts\nx: rts\n", ACME, false, CodeStack, nil},
		{"branch may skip the pull", "  jsr sub\n  rts\nsub: pha\n  bne x\n  pla\nx: rts\n", ACME, false, CodeStack, nil},
	})
	src := "  jsr sub\n  rts\nsub: lda #1\n  sta $d020\n"
	fs := Asm([]byte(src), AsmOptions{Dialect: ACME})
	got := apply(src, fs[0].Fixes[0])
	if got != "  jsr sub\n  rts\nsub: lda #1\n  sta $d020\n  rts\n" {
		t.Fatalf("%q", got)
	}
}

func TestAsmUnreachable(t *testing.T) {
	runAsmCases(t, []asmCase{
		{"after rts", "  rts\n  lda #1\n", ACME, false, CodeUnreachable, []int{2}},
		{"after jmp once", "  jmp x\n  lda #1\n  lda #2\nx: rts\n", ACME, false, CodeUnreachable, []int{2}},
		{"label ends it", "  rts\nx: lda #1\n", ACME, false, CodeUnreachable, nil},
		{"data after jmp is fine", "  jmp x\n  !byte 1\nx: rts\n", ACME, false, CodeUnreachable, nil},
		{"anonymous label", "  rts\n+ lda #1\n", ACME, false, CodeUnreachable, nil},
		{"origin ends it", "  rts\n*=$c000\n  lda #1\n", ACME, false, CodeUnreachable, nil},
		{"macro call ends it", "  rts\n  +mac\n  lda #1\n", ACME, false, CodeUnreachable, nil},
		{"branch is no end", "  bne x\n  lda #1\nx: rts\n", ACME, false, CodeUnreachable, nil},
		{"inside a macro", "!macro m {\n  rts\n  lda #1\n}\n", ACME, false, CodeUnreachable, nil},
		{"star jumps over jmp", "start lda #1\n  bne *+5\n  jmp start\n  rts\n", ACME, false, CodeUnreachable, nil},
		{"star hex and blanks", "  bne * + $05\n  jmp x\n  rts\nx: rts\n", ACME, false, CodeUnreachable, nil},
		{"star backward", "  nop\n  jmp x\n  bne *-3\n  rts\nx: rts\n", ACME, false, CodeUnreachable, []int{3}},
		{"jump table", "  jmp a\n  jmp b\n  jmp c\na: rts\nb: rts\nc: rts\n", ACME, false, CodeUnreachable, nil},
		{"jmp then code still flagged", "  jmp a\n  jmp b\n  lda #1\na: rts\nb: rts\n", ACME, false, CodeUnreachable, []int{3}},
		{"star mid line stays quiet", "  bne *+4\n  jmp x\n  rts\nx: rts\n", ACME, false, CodeUnreachable, nil},
	})
}

func TestAsmLabels(t *testing.T) {
	runAsmCases(t, []asmCase{
		{"defined twice", "main: nop\nmain: nop\n", ACME, false, CodeDupLabel, []int{2}},
		{"once", "main: nop\nother: nop\n", ACME, false, CodeDupLabel, nil},
		{"locals may repeat", "a: nop\n.x nop\nb: nop\n.x nop\n", ACME, false, CodeDupLabel, nil},
		{"conditional may repeat", "!if A {\nmain: nop\n} else {\nmain: nop\n}\n", ACME, false, CodeDupLabel, nil},
		{"undefined", "  jsr nowhere\n", ACME, true, CodeUndefLabel, []int{1}},
		{"defined later", "  jsr there\nthere: rts\n", ACME, true, CodeUndefLabel, nil},
		{"constant", "VIC = $d000\n  sta VIC+1\n", ACME, true, CodeUndefLabel, nil},
		{"not a whole program", "  jsr nowhere\n", ACME, false, CodeUndefLabel, nil},
		{"register and numbers", "  lda tab,x\n  asl a\n  lda #$10\ntab: !byte 1\n", ACME, true, CodeUndefLabel, nil},
		{"include makes it silent", "!source \"x.asm\"\n  jsr nowhere\n", ACME, true, CodeUndefLabel, nil},
		{"macro call makes it silent", "  +mac\n  jsr nowhere\n", ACME, true, CodeUndefLabel, nil},
		{"local label is not checked", "  bne .skip\n", ACME, true, CodeUndefLabel, nil},
	})
	fs := Asm([]byte("start: rts\n  jsr strt\n"), AsmOptions{Complete: true})
	var f *Finding
	for i := range fs {
		if fs[i].Code == CodeUndefLabel {
			f = &fs[i]
		}
	}
	if f == nil || len(f.Fixes) != 1 || f.Fixes[0].Edits[0].Text != "start" {
		t.Fatalf("%v", fs)
	}
}

const irqSetup = "  sei\n  lda #<irq\n  sta $0314\n  lda #>irq\n  sta $0315\n  lda #$01\n  sta $d01a\n  cli\n  rts\n"

func TestAsmHandlers(t *testing.T) {
	runAsmCases(t, []asmCase{
		{"no vic ack", irqSetup + "irq: inc $d020\n  jmp $ea31\n", ACME, false, CodeIRQAckVIC, []int{10}},
		{"vic ack", irqSetup + "irq: inc $d020\n  asl $d019\n  jmp $ea31\n", ACME, false, CodeIRQAckVIC, nil},
		{"vic ack by sta", irqSetup + "irq: lda #$ff\n  sta $d019\n  jmp $ea81\n", ACME, false, CodeIRQAckVIC, nil},
		{"ack in a subroutine", irqSetup + "irq: jsr ack\n  jmp $ea31\nack: asl $d019\n  rts\n", ACME, false, CodeIRQAckVIC, nil},
		{"unknown call is silent", irqSetup + "irq: jsr elsewhere\n  jmp $ea31\n", ACME, false, CodeIRQAckVIC, nil},
		{"no vic irq enabled", "  lda #<irq\n  sta $0314\n  rts\nirq: inc $d020\n  jmp $ea31\n", ACME, false, CodeIRQAckVIC, nil},
		{"rti after the kernal", irqSetup + "irq: asl $d019\n  rti\n", ACME, false, CodeIRQRTI, []int{11}},
		{"ea81 is right", irqSetup + "irq: asl $d019\n  jmp $ea81\n", ACME, false, CodeIRQRTI, nil},
		{"direct vector without save", "  lda #<irq\n  sta $fffe\n  lda #>irq\n  sta $ffff\n  rts\nirq: lda #1\n  sta $d020\n  lda $dc0d\n  rti\n", ACME, false, CodeIRQSave, []int{6}},
		{"direct vector saved", "  lda #<irq\n  sta $fffe\n  lda #>irq\n  sta $ffff\n  rts\nirq: pha\n  lda #1\n  sta $d020\n  lda $dc0d\n  pla\n  rti\n", ACME, false, CodeIRQSave, nil},
		{"direct saves all three", "  lda #<irq\n  sta $fffe\n  rts\nirq: pha\n  txa\n  pha\n  tya\n  pha\n  ldx #1\n  ldy #2\n  lda $dc0d\n  pla\n  tay\n  pla\n  tax\n  pla\n  rti\n", ACME, false, CodeIRQSave, nil},
		{"direct without cia ack", "  lda #<irq\n  sta $fffe\n  rts\nirq: pha\n  inc $d020\n  pla\n  rti\n", ACME, false, CodeIRQAckCIA, []int{4}},
		{"direct with cia ack", "  lda #<irq\n  sta $fffe\n  rts\nirq: pha\n  lda $dc0d\n  pla\n  rti\n", ACME, false, CodeIRQAckCIA, nil},
		{"lone rti needs no ack", "  lda #<irq\n  sta $fffe\n  rts\nirq: rti\n", ACME, false, CodeIRQAckCIA, nil},
		{"nmi handler is not checked", "  lda #<nmi\n  sta $fffa\n  rts\nnmi: pha\n  inc $d020\n  pla\n  rti\n", ACME, false, CodeIRQAckCIA, nil},
		{"cia disabled by the file", "  lda #$7f\n  sta $dc0d\n  lda #<irq\n  sta $fffe\n  rts\nirq: pha\n  inc $d020\n  pla\n  rti\n", ACME, false, CodeIRQAckCIA, nil},
	})
	src := irqSetup + "irq: inc $d020\n  jmp $ea31\n"
	fs := Asm([]byte(src), AsmOptions{})
	var fx Fix
	for _, f := range fs {
		if f.Code == CodeIRQAckVIC {
			fx = f.Fixes[0]
		}
	}
	if got := apply(src, fx); !strings.HasSuffix(got, "irq: inc $d020\n  asl $d019\n  jmp $ea31\n") {
		t.Fatalf("%q", got)
	}
	src = irqSetup + "irq: asl $d019\n  rti\n"
	fs = Asm([]byte(src), AsmOptions{})
	for _, f := range fs {
		if f.Code == CodeIRQRTI {
			fx = f.Fixes[0]
		}
	}
	if got := apply(src, fx); !strings.HasSuffix(got, "irq: asl $d019\n  jmp $ea81\n") {
		t.Fatalf("%q", got)
	}
}

func TestAsmSMC(t *testing.T) {
	runAsmCases(t, []asmCase{
		{"operand byte is fine", "  lda #0\n  sta patch+1\npatch: lda #5\n", ACME, false, CodeSMC, nil},
		{"abs operand bytes", "patch: lda $1000\n  sta patch+1\n  sta patch+2\n", ACME, false, CodeSMC, nil},
		{"the opcode", "patch: lda #5\n  sta patch\n", ACME, false, CodeSMC, nil},
		{"past the instruction", "patch: lda #5\n  sta patch+2\n", ACME, false, CodeSMC, []int{2}},
		{"past an abs instruction", "patch: lda $1000\n  sta patch+3\n", ACME, false, CodeSMC, []int{2}},
		{"data is not code", "tab: !byte 1,2,3\n  sta tab+2\n", ACME, false, CodeSMC, nil},
	})
}

func TestAsmIllegal(t *testing.T) {
	runAsmCases(t, []asmCase{
		{"acme default", "*=$c000\n  slo $10\n", ACME, true, CodeIllegal, []int{2}},
		{"acme 6510", "!cpu 6510\n*=$c000\n  slo $10\n", ACME, true, CodeIllegal, nil},
		{"64tass default", "  lax $10\n", Tass64, true, CodeIllegal, []int{1}},
		{"64tass 6502i", ".cpu \"6502i\"\n  lax $10\n", Tass64, true, CodeIllegal, nil},
		{"ca65 default", "  dcp $10\n", CA65, true, CodeIllegal, []int{1}},
		{"ca65 6502x", ".setcpu \"6502X\"\n  dcp $10\n", CA65, true, CodeIllegal, nil},
		{"kickass default allows", "  dcp $10\n", KickAss, true, CodeIllegal, nil},
		{"kickass no illegals", ".cpu _6502NoIllegals\n  dcp $10\n", KickAss, true, CodeIllegal, []int{2}},
		{"zpasm accepts all", "  dcp $10\n", Generic, true, CodeIllegal, nil},
		{"not a whole program", "  slo $10\n", ACME, false, CodeIllegal, nil},
		{"documented opcodes", "  lda $10\n  nop\n  sbc #1\n", ACME, true, CodeIllegal, nil},
	})
	src := "  slo $10\r\n"
	fs := Asm([]byte(src), AsmOptions{Dialect: ACME, Complete: true})
	if got := apply(src, fs[0].Fixes[0]); got != "!cpu 6510\r\n  slo $10\r\n" {
		t.Fatalf("%q", got)
	}
}

func TestAsmSegments(t *testing.T) {
	runAsmCases(t, []asmCase{
		{"under basic", "*=$a000\n  rts\n", ACME, false, CodeSegment, []int{1}},
		{"in io", "*=$d000\n  rts\n", ACME, false, CodeSegment, []int{1}},
		{"under kernal", ".pc = $e000\n  rts\n", KickAss, false, CodeSegment, []int{1}},
		{"org", "  .org $d800\n  rts\n", CA65, false, CodeSegment, []int{1}},
		{"plain ram", "*=$c000\n  rts\n*=$0801\n  rts\n", ACME, false, CodeSegment, nil},
		{"crosses into basic", "*=$9ff0\n" + pad(10) + "  rts\n", ACME, false, CodeSegment, []int{1}},
		{"crosses into io", "*=$cff0\n" + pad(10) + "  rts\n", ACME, false, CodeSegment, []int{1}},
		{"stays below", "*=$9000\n" + pad(10) + "  rts\n", ACME, false, CodeSegment, nil},
	})
}

func TestAsmDetect(t *testing.T) {
	cases := []struct {
		src  string
		want Dialect
	}{
		{"!to \"a.prg\"\n*=$0801\n!byte 1\n", ACME},
		{".cpu \"6502i\"\n.proc x\n.pend\n", Tass64},
		{".segment \"CODE\"\n.proc main\n.endproc\n", CA65},
		{"BasicUpstart2(main)\n.pc = $0810\n", KickAss},
		{"  processor 6502\n  org $1000\n", DASM},
		{"  lda #1\n  rts\n", Generic},
	}
	for _, c := range cases {
		if got := Detect([]byte(c.src)); got != c.want {
			t.Errorf("%q: %v, want %v", c.src, got, c.want)
		}
	}
}

func TestAsmDialectOf(t *testing.T) {
	for in, want := range map[string]Dialect{"acme": ACME, "zpasm-acme": ACME, "64tass": Tass64, "kickass": KickAss, "ca65": CA65, "dasm": DASM, "zpasm": Generic, "auto": Generic} {
		if got := DialectOf(in); got != want {
			t.Errorf("%s: %v", in, got)
		}
	}
}

func TestAsmTooBig(t *testing.T) {
	src := []byte("  lda #$1234\n" + strings.Repeat(";\n", MaxBytes))
	if fs := Asm(src, AsmOptions{}); fs != nil {
		t.Fatal("findings for a source over the limit")
	}
	if fs := Asm(nil, AsmOptions{}); fs != nil {
		t.Fatal("findings for nothing")
	}
}

func TestAsmFindingsCapped(t *testing.T) {
	src := strings.Repeat("  lda #$1234\n", MaxFindings*2)
	if fs := Asm([]byte(src), AsmOptions{}); len(fs) != MaxFindings {
		t.Fatalf("%d findings", len(fs))
	}
}

func asmProgram(n int) []byte {
	var b strings.Builder
	b.WriteString("*=$c000\n")
	for i := 0; i < n; i++ {
		k := strconv.Itoa(i)
		b.WriteString("sub" + k + ": lda #$1234\n  bne sub" + strconv.Itoa((i*7)%n) + "\n  jsr sub" + strconv.Itoa((i*3)%n) +
			"\n  sta $d01e\n  lda 5\n  pha\n  jmp sub" + strconv.Itoa((i+1)%n) + "\n  nop\n  sta sub" + k + "+1\n  rts\n")
	}
	b.WriteString("irq: inc $d020\n  rti\n")
	return []byte(b.String())
}

// TestAsmLinear: the time of 8000 subroutines against 2000 is about four
// times as long when the checks are linear and sixteen when not. A ratio,
// so that a slow machine or the race detector does not fail it.
func TestAsmLinear(t *testing.T) {
	took := func(n int) time.Duration {
		src := asmProgram(n)
		best := time.Duration(1 << 62)
		for range 2 {
			start := time.Now()
			Asm(src, AsmOptions{Dialect: ACME, Complete: true})
			best = min(best, time.Since(start))
		}
		return best
	}
	small, big := took(2000), took(8000)
	if big > 10*small+50*time.Millisecond {
		t.Fatalf("2000 subroutines took %v, 8000 took %v", small, big)
	}
}

// TestAsmLinearLocals: many local labels and anonymous branches in one
// scope are found by index, not by a scan.
func TestAsmLinearLocals(t *testing.T) {
	took := func(n int) time.Duration {
		var b strings.Builder
		b.WriteString("main:\n")
		for i := 0; i < n; i++ {
			k := strconv.Itoa(i)
			b.WriteString("@l" + k + ": nop\n  bne @l" + k + "\n  beq +\n")
		}
		src := []byte(b.String())
		best := time.Duration(1 << 62)
		for range 2 {
			start := time.Now()
			Asm(src, AsmOptions{Dialect: CA65})
			best = min(best, time.Since(start))
		}
		return best
	}
	small, big := took(2000), took(8000)
	if big > 10*small+50*time.Millisecond {
		t.Fatalf("2000 took %v, 8000 took %v", small, big)
	}
}

func TestMessagesHaveEnglish(t *testing.T) {
	for _, k := range Keys() {
		if MessageText(k) == "" {
			t.Errorf("%s has no text", k)
		}
	}
	// every key a finding uses exists
	for _, f := range Asm(asmProgram(5), AsmOptions{Dialect: ACME, Complete: true}) {
		if f.Message == "" || strings.Contains(f.Message, "%!") {
			t.Errorf("%s: bad message %q", f.Code, f.Message)
		}
		if f.Why == "" {
			t.Errorf("%s: no reason", f.Code)
		}
		for _, fx := range f.Fixes {
			if fx.Title == "" || strings.Contains(fx.Title, "%!") {
				t.Errorf("%s: bad fix title %q", f.Code, fx.Title)
			}
		}
	}
}

func TestAsmNoOrigin(t *testing.T) {
	prog := "        inc lo\n        bne skip\n        inc hi\nskip rts\nlo !byte 0\nhi !byte 0\n"
	runAsmCases(t, []asmCase{
		{"none", prog, ACME, true, CodeNoOrigin, []int{1}},
		{"generic", prog, Generic, true, CodeNoOrigin, []int{1}},
		{"not complete", prog, ACME, false, CodeNoOrigin, nil},
		{"with origin", "* = $c000\n" + prog, ACME, true, CodeNoOrigin, nil},
		{"comment first", "; hi\n\n lda #1\n rts\n", ACME, true, CodeNoOrigin, []int{3}},
		{"only constants", "x = 5\n", ACME, true, CodeNoOrigin, nil},
		{"label first", "start lda #1\n rts\n", ACME, true, CodeNoOrigin, []int{1}},
		{"ca65", prog, CA65, true, CodeNoOrigin, nil},
		{"include", "!source \"a.asm\"\n nop\n", ACME, true, CodeNoOrigin, nil},
	})
	for d, want := range map[Dialect]string{ACME: "*= $c000", Tass64: "* = $c000", KickAss: "* = $c000"} {
		fs := Asm([]byte(prog), AsmOptions{Dialect: d, Complete: true})
		var f *Finding
		for i := range fs {
			if fs[i].Code == CodeNoOrigin {
				f = &fs[i]
			}
		}
		if f == nil || len(f.Fixes) != 1 || len(f.Fixes[0].Edits) != 1 {
			t.Fatalf("%v: no fix: %v", d, fs)
		}
		if e := f.Fixes[0].Edits[0]; e.Start != 0 || e.End != 0 || e.Text != want+"\n" {
			t.Errorf("%v: edit %+v", d, e)
		}
	}
}

func starBranches(n int) []byte {
	return []byte(strings.Repeat("  bne *+2\n", n))
}

// R73-P4: the *+n scan must stay linear; 40000 lines took 463 ms when it
// started from the first line for every branch.
func BenchmarkAsmStarBranches(b *testing.B) {
	src := starBranches(40000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Asm(src, AsmOptions{Dialect: ACME})
	}
}

// Four times the lines may take about four times as long; a quadratic scan
// takes sixteen. The bound is loose (best of three, 10x) so a busy machine
// does not fail it.
func TestAsmStarBranchesScaleLinearly(t *testing.T) {
	best := func(n int) time.Duration {
		src := starBranches(n)
		d := time.Hour
		for i := 0; i < 3; i++ {
			t0 := time.Now()
			Asm(src, AsmOptions{Dialect: ACME})
			if e := time.Since(t0); e < d {
				d = e
			}
		}
		return d
	}
	small, large := best(10000), best(40000)
	if small > 0 && large > 10*small && large > 100*time.Millisecond {
		t.Errorf("40000 lines took %v, 10000 took %v: not linear", large, small)
	}
}
