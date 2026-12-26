package asmtest

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debuginfo"
	"pagezero/internal/vicerom"
	"pagezero/internal/zpasm"
)

// build assembles an ACME source with the built-in assembler and parses its
// tests.
func build(t *testing.T, src string) (Program, []Test) {
	t.Helper()
	r := zpasm.Assemble(zpasm.Options{Entry: "main.asm", Files: zpasm.MapSource{"main.asm": src}})
	if !r.OK() {
		t.Fatalf("assembly: %v", r.Diagnostics)
	}
	tests, errs := Parse("main.asm", src)
	if len(errs) != 0 {
		t.Fatalf("parse: %+v", errs)
	}
	return FromZPAsm(r), tests
}

func runAll(t *testing.T, src string, roms *ROMs) []Result {
	t.Helper()
	p, tests := build(t, src)
	return Run(context.Background(), p, roms, tests)
}

const adder = `* = $c000
; @test "adds" call add16 mem[$fb]=$ff,$01 mem[$fd]=$01,$02 expect mem[$fb]=$00,$04 c=0 a=$04 cycles=32
; @test "adds wrong" call add16 mem[$fb]=$01,$00 mem[$fd]=$01,$00 expect mem[$fb]=$03,$00 a=$01 x=$00 c=1 cycles<10
; @test "carry in from setup is cleared" call add16 c=1 mem[$fb]=1,0 mem[$fd]=1,0 expect mem[$fb]=2
add16	clc
	lda $fb
	adc $fd
	sta $fb
	lda $fc
	adc $fe
	sta $fc
	rts
`

func TestRunPassFailAndCycles(t *testing.T) {
	res := runAll(t, adder, nil)
	if len(res) != 3 {
		t.Fatalf("%d results", len(res))
	}
	// clc 2, lda zp 3, adc zp 3, sta zp 3, twice, rts 6: 2+3*3*2+6 = 26
	if r := res[0]; r.Status != Fail || r.Cycles != 26 || len(r.Mismatches) != 1 || r.Mismatches[0].What != "cycles" ||
		r.Mismatches[0].Got != "26" || r.Mismatches[0].Want != "= 32" {
		t.Fatalf("adds: %+v", r)
	}
	r := res[1]
	if r.Status != Fail {
		t.Fatalf("adds wrong: %+v", r)
	}
	want := []Mismatch{
		{"mem[$00FB]", "$02", "$03", ""},
		{"A", "$00", "$01", ""},
		{"C", "0", "1", ""},
		{"cycles", "26", "< 10", ""},
	}
	if len(r.Mismatches) != len(want) {
		t.Fatalf("mismatches %+v", r.Mismatches)
	}
	for i, m := range want {
		if r.Mismatches[i] != m {
			t.Errorf("mismatch %d: %+v, want %+v", i, r.Mismatches[i], m)
		}
	}
	if res[2].Status != Pass {
		t.Fatalf("carry: %+v", res[2])
	}
}

func TestRunEachTestStartsFresh(t *testing.T) {
	src := `* = $c000
; @test "first" call bump expect mem[counter]=1
; @test "second" call bump expect mem[counter]=1 sp=$ff
bump	inc counter
	rts
counter	!byte 0
`
	for _, r := range runAll(t, src, nil) {
		if r.Status != Pass {
			t.Fatalf("%s: %+v", r.Test.Name, r)
		}
	}
}

func TestRunEndlessLoopStops(t *testing.T) {
	src := `* = $1000
; @test "spins" call spin limit=5000
; @test "spins long" call spin
spin	jmp spin
`
	res := runAll(t, src, nil)
	r := res[0]
	if r.Status != Error || r.Code != CodeLimit || r.Args[0] != "5000" || r.Args[1] != "$1000" || r.Cycles < 5000 || r.Cycles > 5003 {
		t.Fatalf("limit: %+v", r)
	}
	if r := res[1]; r.Code != CodeLimit || r.Args[0] != "1000000" {
		t.Fatalf("default limit: %+v", r)
	}
}

func TestRunCancel(t *testing.T) {
	p, tests := build(t, "* = $1000\n; @test \"spins\" call spin limit=100000000\nspin jmp spin\n")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r := Run(ctx, p, nil, tests)[0]; r.Code != CodeCanceled {
		t.Fatalf("%+v", r)
	}
}

func TestRunIllegalOpcodes(t *testing.T) {
	src := `* = $1000
; @test "lax works" call t_lax mem[$fb]=$5a expect a=$5a x=$5a
; @test "jam" call t_jam
; @test "brk" call t_brk
t_lax	!byte $a7, $fb ; LAX $fb, undocumented
	rts
t_jam	nop
	!byte $02
t_brk	nop
	brk
`
	res := runAll(t, src, nil)
	if res[0].Status != Pass {
		t.Fatalf("lax: %+v", res[0])
	}
	if r := res[1]; r.Status != Error || r.Code != CodeJam || r.Args[0] != "$02" || r.Args[1] != "$1004" {
		t.Fatalf("jam: %+v", r)
	}
	if r := res[2]; r.Status != Error || r.Code != CodeBRK || r.Args[0] != "$1006" {
		t.Fatalf("brk: %+v", r)
	}
}

func TestRunEmptyMemoryAndBadReturn(t *testing.T) {
	src := `* = $1000
; @test "jumps away" call away
; @test "pushes and returns" call push
away	jmp $4000
push	pha
	rts
`
	res := runAll(t, src, nil)
	if r := res[0]; r.Code != CodeEmpty || r.Args[0] != "$4000" {
		t.Fatalf("away: %+v", r)
	}
	// RTS takes A (0) and the low byte of the sentinel: $FE01. An RTS into
	// the KERNAL area is a broken return, not a call of the ROM.
	if r := res[1]; r.Status != Error || r.Code != CodeEmpty || r.Args[0] != "$FE01" {
		t.Fatalf("push: %+v", r)
	}
}

func TestRunNeedsROMWithoutROMs(t *testing.T) {
	src := `* = $c000
; @test "prints" call hello
; @test "basic" call fp
hello	lda #"A"
	jmp $ffd2
fp	jmp $bdcd
`
	res := runAll(t, src, nil)
	if r := res[0]; r.Status != NeedsROM || r.Code != CodeROM || r.Args[0] != "$FFD2" || r.Args[1] != "KERNAL" {
		t.Fatalf("kernal: %+v", r)
	}
	if r := res[1]; r.Status != NeedsROM || r.Args[1] != "BASIC" {
		t.Fatalf("basic: %+v", r)
	}
}

// fakeROMs are synthetic images (PageZero never has real ones in tests):
// every byte of the KERNAL and BASIC is RTS, so every routine returns at once.
func fakeROMs() *ROMs {
	k := make([]byte, 0x2000)
	b := make([]byte, 0x2000)
	for i := range k {
		k[i], b[i] = 0x60, 0x60
	}
	return &ROMs{Basic: b, Kernal: k}
}

func TestRunWithROMs(t *testing.T) {
	src := `* = $c000
; @test "prints" call hello expect a=$41
; @test "banked out" call banked expect a=$60
; @test "ram under rom" call under expect a=$12 mem[$e000]=$60
; @test "io is memory" call io expect mem[$d020]=$05 a=$05
hello	lda #$41
	jmp $ffd2
banked	lda #$35
	sta $01
	lda $e000
	ldx #$37
	stx $01
	rts
under	lda #$12
	sta $e000
	lda #$35
	sta $01
	lda $e000
	ldx #$37
	stx $01
	rts
io	lda #5
	sta $d020
	lda $d020
	rts
`
	res := runAll(t, src, fakeROMs())
	for _, r := range res[:1] {
		if r.Status != Pass {
			t.Fatalf("%s: %+v", r.Test.Name, r)
		}
	}
	// the RAM below the KERNAL is empty here
	if r := res[1]; r.Status != Fail || r.Mismatches[0].Got != "$00" {
		t.Fatalf("banked: %+v", r)
	}
	for _, r := range res[2:] {
		if r.Status != Pass {
			t.Fatalf("%s: %+v", r.Test.Name, r)
		}
	}
}

// ROMs that do not start like a C64's (here: the reset routines never
// return) are left out, and the tests run as without ROMs.
func TestRunBadROMsAreDropped(t *testing.T) {
	roms := fakeROMs()
	// $FDA3: JMP $FDA3
	roms.Kernal[0x1DA3], roms.Kernal[0x1DA4], roms.Kernal[0x1DA5] = 0x4C, 0xA3, 0xFD
	res := runAll(t, "* = $c000\n; @test \"x\" call x\nx jmp $ffd2\n", roms)
	if res[0].Status != NeedsROM {
		t.Fatalf("%+v", res[0])
	}
}

func TestRunLabels(t *testing.T) {
	src := `* = $c000
ptr = $fb
; @test "pointer" call get mem[ptr]=<table,>table y=1 expect a=$22
; @test "missing" call nothere
; @test "wide" call get a=table
; @test "low ok" call get mem[ptr]=<table+1,>table+1 expect a=$22
; @test "flags" call get mem[ptr]=<table,>table y=0 expect z=0 n=0 p=$24
; @test "address" call $c000 mem[$fb]=$00,$c0 expect a=$b1
get	lda (ptr),y
	rts
table	!byte $11, $22, $33
`
	res := runAll(t, src, nil)
	if res[0].Status != Pass {
		t.Fatalf("pointer: %+v", res[0])
	}
	if r := res[1]; r.Status != Error || r.Code != CodeLabel || r.Args[0] != "nothere" {
		t.Fatalf("missing: %+v", r)
	}
	if r := res[2]; r.Status != Error || r.Code != CodeRange || r.Args[0] != "table" {
		t.Fatalf("wide: %+v", r)
	}
	if res[3].Status != Pass || res[4].Status != Pass {
		t.Fatalf("low %+v flags %+v", res[3], res[4])
	}
	if res[5].Status != Pass {
		t.Fatalf("address: %+v", res[5])
	}
}

func TestRunAmbiguousLabel(t *testing.T) {
	p := Program{Load: 0x1000, Data: []byte{0x60}, Lookup: func(string) []int64 { return []int64{1, 2} }}
	tests, _ := Parse("a", "; @test \"t\" call twice\n")
	if r := Run(context.Background(), p, nil, tests)[0]; r.Code != CodeAmbiguous {
		t.Fatalf("%+v", r)
	}
	// a program with no labels at all
	p.Lookup = nil
	if r := Run(context.Background(), p, nil, tests)[0]; r.Code != CodeLabel {
		t.Fatalf("%+v", r)
	}
}

func TestRunDecimalAndStack(t *testing.T) {
	src := `* = $1000
; @test "bcd" call add d=1 a=$19 expect a=$20 d=1
; @test "stack" call deep sp=$80 expect sp=$80 x=$7c
add	clc
	adc #1
	rts
deep	jsr inner
	rts
inner	tsx
	rts
`
	for _, r := range runAll(t, src, nil) {
		if r.Status != Pass {
			t.Fatalf("%s: %+v", r.Test.Name, r)
		}
	}
}

func TestFromPRGWithLabels(t *testing.T) {
	// lda #$07 ; rts at $c000, labels from a VICE label file
	prg := []byte{0x00, 0xc0, 0xa9, 0x07, 0x60}
	b := debuginfo.NewBuilder(debuginfo.Resolver{})
	b.ParseVICELabels([]byte("al C:c000 .seven\r\nal C:c001 .val\n"))
	p, err := FromPRG(prg, b.Info())
	if err != nil {
		t.Fatal(err)
	}
	tests, _ := Parse("a", "; @test \"seven\" call seven expect a=7 cycles=8\n")
	if r := Run(context.Background(), p, nil, tests)[0]; r.Status != Pass {
		t.Fatalf("%+v", r)
	}
	for _, bad := range [][]byte{nil, {0, 0}, make([]byte, 0x10003), append([]byte{0xff, 0xff}, 1, 2)} {
		if _, err := FromPRG(bad, nil); err == nil {
			t.Errorf("accepted %d bytes", len(bad))
		}
	}
}

// With the ROMs of the local VICE (opt-in), the KERNAL is set up as after a
// reset and CHROUT prints to the screen.
func TestRunOnTheRealROMs(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") == "" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run with the ROMs of the local VICE")
	}
	exe, err := exec.LookPath("x64sc")
	if err != nil {
		t.Skip("VICE (x64sc) is not installed")
	}
	var roms ROMs
	if roms.Basic, err = vicerom.Find(exe, vicerom.Basic); err != nil {
		t.Skip(err)
	}
	if roms.Kernal, err = vicerom.Find(exe, vicerom.Kernal); err != nil {
		t.Skip(err)
	}
	roms.Chargen, _ = vicerom.Find(exe, vicerom.Chargen)
	src := `* = $c000
; @test "chrout" call hello expect mem[$0400]=$08,$09 mem[$d3]=2
hello	lda #"H"
	jsr $ffd2
	lda #"I"
	jmp $ffd2
`
	res := runAll(t, src, &roms)
	if r := res[0]; r.Status != Pass {
		t.Fatalf("%+v", r)
	}
	if !strings.HasPrefix(res[0].Test.Name, "chrout") {
		t.Fatal(res[0].Test.Name)
	}
}

func TestRunCancelLatencyAndBudget(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("* = $1000\n")
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&sb, "; @test \"s%d\" call spin limit=100000000\n", i)
	}
	sb.WriteString("spin jmp spin\n")
	p, tests := build(t, sb.String())
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	res := Run(ctx, p, nil, tests)
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Fatalf("cancel took %v", d)
	}
	if res[len(res)-1].Code != CodeCanceled {
		t.Fatalf("last: %+v", res[len(res)-1])
	}
	old := totalBudget
	defer func() { totalBudget = old }()
	totalBudget = 250_000
	sb.Reset()
	sb.WriteString("* = $1000\n")
	for i := 0; i < 5; i++ {
		sb.WriteString("; @test \"b\" call spin limit=100000\n")
	}
	sb.WriteString("spin jmp spin\n")
	p, tests = build(t, sb.String())
	res = Run(context.Background(), p, nil, tests)
	if r := res[len(res)-1]; r.Code != CodeBudget {
		t.Fatalf("last: %+v", r)
	}
	if r := res[0]; r.Code != CodeLimit {
		t.Fatalf("first: %+v", r)
	}
}

// A routine in RAM below a ROM that is switched on fails at once and names
// the ROM; a start value for $01 switches the ROM off.
func TestRunRoutineUnderROM(t *testing.T) {
	src := `* = $a000
; @test "under basic" call work expect a=$07
; @test "banked out" call work mem[$01]=$35 expect a=$07
work	lda #7
	rts
`
	res := runAll(t, src, fakeROMs())
	if r := res[0]; r.Status != Error || r.Code != CodeUnderROM || r.Args[0] != "$A000" || r.Args[1] != "BASIC" {
		t.Fatalf("under basic: %+v", r)
	}
	if r := res[1]; r.Status != Pass {
		t.Fatalf("banked out: %+v", r)
	}
	// without ROMs everything is RAM and nothing is under a ROM
	if r := runAll(t, src, nil)[0]; r.Status != Pass {
		t.Fatalf("no roms: %+v", r)
	}
}

// ram[...] reads and writes the RAM underneath whatever $01 banks in; mem[...]
// goes through the banking like the CPU; a failed mem check whose RAM would
// have matched carries a hint.
func TestRunRAMUnderROM(t *testing.T) {
	roms := fakeROMs()
	roms.Chargen = make([]byte, 0x1000)
	for i := range roms.Chargen {
		roms.Chargen[i] = 0xEE
	}
	src := `* = $c000
; @test "basic ram" call wb expect ram[$b800]=$12 mem[$b800]=$60
; @test "basic mem fails" call wb expect mem[$b800]=$12
; @test "basic mem banked out" call wb mem[$01]=$36 expect mem[$b800]=$12
; @test "kernal ram" call wk expect ram[$e000]=$34 mem[$e000]=$60
; @test "kernal mem fails" call wk expect mem[$e000]=$34
; @test "io ram" call wi expect ram[$d400]=$56 mem[$d400]=$00
; @test "io mem fails" call wi expect mem[$d400]=$56
; @test "char ram" call idle ram[$d100]=$78 mem[$01]=$33 expect ram[$d100]=$78 mem[$d100]=$EE
; @test "char mem fails" call idle ram[$d100]=$78 mem[$01]=$33 expect mem[$d100]=$78
; @test "ram setup under basic" call idle ram[$b000]=$99 expect ram[$b000]=$99 mem[$b000]=$60
; @test "ram setup list and label" call idle ram[ptr]=$01,$02 expect ram[ptr]=$01,$02 ram[ptr+1]=$02
; @test "ram setup ignores banking" call idle ram[$a000]=$77 mem[$01]=$36 expect mem[$a000]=$77
; @test "plain mem unchanged" call idle mem[$02]=$05 expect mem[$02]=$05 ram[$02]=$05
; @test "wrong value not hinted" call wb expect mem[$b800]=$13
wb	lda #$12
	sta $b800
	rts
wk	lda #$34
	sta $e000
	rts
wi	lda #$34
	sta $01
	lda #$56
	sta $d400
	lda #$37
	sta $01
	rts
idle	rts
ptr	= $c800
`
	res := runAll(t, src, roms)
	for _, i := range []int{0, 2, 3, 5, 7, 9, 10, 11, 12} {
		if res[i].Status != Pass {
			t.Errorf("%s: %+v", res[i].Test.Name, res[i])
		}
	}
	for _, c := range []struct {
		i    int
		what string
		got  string
		hint string
	}{
		{1, "mem[$B800]", "$60", HintROM},
		{4, "mem[$E000]", "$60", HintROM},
		{6, "mem[$D400]", "$00", HintIO},
		{8, "mem[$D100]", "$EE", HintROM},
		{13, "mem[$B800]", "$60", ""},
	} {
		r := res[c.i]
		if r.Status != Fail || len(r.Mismatches) != 1 || r.Mismatches[0].What != c.what || r.Mismatches[0].Got != c.got || r.Mismatches[0].Hint != c.hint {
			t.Errorf("%s: %+v", r.Test.Name, r)
		}
	}
	// the hint is in the problem row
	rows := Problems(res[1:2], nil, true)
	if len(rows) != 1 || !strings.Contains(rows[0].Message, "reads the ROM; use ram[...] for the RAM underneath") {
		t.Errorf("row: %+v", rows)
	}
	if rows := Problems(res[13:14], nil, true); strings.Contains(rows[0].Message, "ram[") {
		t.Errorf("hint without a cause: %+v", rows)
	}
	// without ROMs mem and ram are the same memory and nothing is hinted
	nr := runAll(t, src, nil)
	for _, i := range []int{1, 2, 4, 6} {
		if nr[i].Status != Pass {
			t.Errorf("no roms %s: %+v", nr[i].Test.Name, nr[i])
		}
	}
}
