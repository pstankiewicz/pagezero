package asm

// Cases ported from tests/c64_asm/test_ca65.py (reading ca65, go to label)
// and test_plugin.py (colours, cycles and their tooltip) of the c64_asm plugin
// of C64 Studio for Untitled 3000 (MIT License, Copyright (c) 2026 Marcin
// Staniszczak and contributors). Line numbers are the plugin's, 0-based.

import (
	"strings"
	"testing"
	"time"

	"pagezero/internal/m6502"
)

const ca65Src = `; a ca65 program
        .importzp ptr1
BORDER  = $d020

.segment "CODE"
.proc main
        ldx #0
@loop:  stx BORDER
        inx
        bne @loop
:       inc $d021
        lda (ptr1),y
        jmp :-
.endproc

.proc other
@loop:  dex
        bne @loop
        beq :+
        nop
:       rts
.endproc
`

// test_ca65_lines
func TestParityCA65Lines(t *testing.T) {
	p := Parse(ca65Src)
	if len(p.Symbols) != 1 || p.Symbols["BORDER"] != 0xD020 {
		t.Errorf("symbols %v", p.Symbols)
	}
	if p.Defined["main"] != 5 || p.Defined["@loop"] != 7 || p.Defined["other"] != 15 {
		t.Errorf("defined %v", p.Defined)
	}
	l := p.Lines
	if l[5].Directive == nil || l[5].Label == nil || *l[5].Label != (Part{6, 10, "main"}) {
		t.Errorf("line 5: %+v", l[5])
	}
	if l[13].Directive == nil || l[13].Label != nil { // .endproc
		t.Errorf("line 13: %+v", l[13])
	}
	if !l[10].Unnamed || l[10].Mnemonic == nil || l[10].Tokens[0] != (Tok{0, 1, "label"}) {
		t.Errorf("line 10: %+v", l[10])
	}
	if !l[11].ZeroPage || l[11].Mode != m6502.IndirectY { // (ptr1),y: .importzp
		t.Errorf("line 11: %+v", l[11])
	}
	if c, ok := LineCycles(&l[12], p.Symbols); !ok || c != (Cycles{3, 3, 3, "", NoteNone}) { // jmp :-
		t.Errorf("jmp :-  %+v %v", c, ok)
	}
	if c, ok := LineCycles(&l[9], p.Symbols); !ok || c.Low != 2 { // bne @loop
		t.Errorf("bne @loop %+v %v", c, ok)
	}
}

// test_zero_page_and_address_size
func TestParityZeroPageAndAddressSize(t *testing.T) {
	src := ".zeropage\nzpv: .res 2\n.code\n  lda zpv\n  lda z:$1234\n  lda a:$12\n" +
		".segment \"BSS\"\nbig: .res 2\n.code\n  lda big\n  lda #.lobyte($1234)\n"
	p := Parse(src)
	var got []m6502.Mode
	for _, l := range p.Lines {
		if l.Mnemonic != nil {
			got = append(got, l.Mode)
		}
	}
	want := []m6502.Mode{m6502.ZeroPage, m6502.ZeroPage, m6502.Absolute, m6502.Absolute, m6502.Immediate}
	if len(got) != len(want) {
		t.Fatalf("modes %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("mode %d = %v, want %v", i, got[i], want[i])
		}
	}
	if v, ok := Value(".hibyte($1234)", nil); !ok || v != 0x12 {
		t.Errorf(".hibyte = %v %v", v, ok)
	}
	if v, ok := Value(".lobyte($1234)", nil); !ok || v != 0x34 {
		t.Errorf(".lobyte = %v %v", v, ok)
	}
}

// test_label_line
func TestParityLabelLine(t *testing.T) {
	p := Parse(ca65Src)
	for _, c := range []struct {
		name string
		at   int
		want int // -1: none
	}{
		{"@loop", 9, 7},   // in main
		{"@loop", 17, 16}, // in other: its own @loop
		{":-", 12, 10},
		{":+", 18, 20},
		{":--", 12, -1},
		{"main", 20, 5},
		{"BORDER", 7, 2},
		{"nothing", 7, -1},
	} {
		got, ok := LabelLine(p, c.name, c.at)
		if !ok {
			got = -1
		}
		if got != c.want {
			t.Errorf("LabelLine(%q, %d) = %d, want %d", c.name, c.at, got, c.want)
		}
	}
}

// test_go_to_label_in_a_crlf_file: the lines of CRLF and CR text are the
// editor's, and a form feed or U+2028 does not break a line.
func TestParityLabelLineInCRLFText(t *testing.T) {
	for _, eol := range []string{"\r\n", "\r"} {
		text := strings.ReplaceAll(ca65Src, "; a ca65 program", "; a ca65 program \f page   two")
		text = strings.ReplaceAll(text, "\n", eol)
		p := Parse(text)
		if got, ok := LabelLine(p, "@loop", 9); !ok || got != 7 {
			t.Errorf("eol %q: @loop -> %d %v", eol, got, ok)
		}
		if got, ok := LabelLine(p, "BORDER", 8); !ok || got != 2 {
			t.Errorf("eol %q: BORDER -> %d %v", eol, got, ok)
		}
		if len(p.Lines) != 23 {
			t.Errorf("eol %q: %d lines", eol, len(p.Lines))
		}
	}
}

const asmSrc = "BORDER = $d020\nstart:  lda #$00\n        sta BORDER\nloop    lda ($fb),y\n        bne loop\n"

// test_colours_cycles_and_context: the mnemonics, labels, the gutter text of
// each line and the tooltip of an indexed read.
func TestParityColoursAndCycles(t *testing.T) {
	p := Parse(asmSrc)
	var mn, lab []string
	for i, l := range strings.Split(asmSrc, "\n") {
		if i >= len(p.Lines) {
			break
		}
		for _, tk := range p.Lines[i].Tokens {
			switch tk.Class {
			case "mnemonic":
				mn = append(mn, strings.ToLower(l[tk.Start:tk.End]))
			case "label":
				lab = append(lab, l[tk.Start:tk.End])
			}
		}
	}
	if strings.Join(mn, ",") != "lda,sta,lda,bne" || strings.Join(lab, ",") != "BORDER,start,loop" {
		t.Errorf("mnemonics %v labels %v", mn, lab)
	}
	want := map[int]string{1: "2", 2: "4", 3: "5+", 4: "2+"}
	for n, text := range want {
		c, ok := LineCycles(&p.Lines[n], p.Symbols)
		if !ok || c.Text() != text {
			t.Errorf("line %d: %+v %v, want %q", n, c, ok, text)
		}
	}
	c, _ := LineCycles(&p.Lines[3], p.Symbols)
	if tip := c.Tooltip(&p.Lines[3]); !strings.Contains(tip, "5-6 cycles, 2 bytes") || !strings.HasPrefix(tip, "LDA (nn),Y:") {
		t.Errorf("tooltip %q", tip)
	}
	c, _ = LineCycles(&p.Lines[4], p.Symbols)
	if tip := c.Tooltip(&p.Lines[4]); !strings.Contains(tip, "2-4 cycles, 2 bytes") {
		t.Errorf("branch tooltip %q", tip)
	}
}

// test_a_ca65_file_is_decorated: the cycles and the labels of a ca65 file.
func TestParityCA65Decorated(t *testing.T) {
	p := Parse(ca65Src)
	var labels []string
	rows := SplitLines(ca65Src)
	for i := range p.Lines {
		for _, tk := range p.Lines[i].Tokens {
			if tk.Class == "label" && len(labels) < 4 {
				labels = append(labels, rows[i][tk.Start:tk.End])
			}
		}
	}
	if strings.Join(labels, ",") != "BORDER,main,@loop,:" {
		t.Errorf("labels %v", labels)
	}
	if c, _ := LineCycles(&p.Lines[11], p.Symbols); c.Text() != "5+" {
		t.Errorf("line 11 %q", c.Text())
	}
	if c, _ := LineCycles(&p.Lines[12], p.Symbols); c.Text() != "3" {
		t.Errorf("line 12 %q", c.Text())
	}
}

func TestValue(t *testing.T) {
	sym := map[string]int{"A": 10, "B": 3}
	for _, c := range []struct {
		expr string
		want int
		ok   bool
	}{
		{"$ff", 255, true}, {"0x10", 16, true}, {"%1010", 10, true}, {"42", 42, true}, {"'a'", 97, true},
		{"A+B*2", 16, true}, {"<$1234", 0x34, true}, {">$1234", 0x12, true}, {"(A+B)*2", 26, true},
		{"A-B-1", 6, true}, {"7/2", 3, true}, {"A/0", 0, false}, {"nothing", 0, false}, {"", 0, false},
		{"$", 0, false}, {"1+", 0, false},
	} {
		v, ok := Value(c.expr, sym)
		if ok != c.ok || ok && v != c.want {
			t.Errorf("Value(%q) = %d, %v; want %d, %v", c.expr, v, ok, c.want, c.ok)
		}
	}
}

func TestAddressingModes(t *testing.T) {
	for _, c := range []struct {
		m, op string
		want  m6502.Mode
		ok    bool
	}{
		{"lda", "#1", m6502.Immediate, true}, {"lda", "$10", m6502.ZeroPage, true},
		{"lda", "$1000", m6502.Absolute, true}, {"lda", "$10,x", m6502.ZeroPageX, true},
		{"lda", "$1000,y", m6502.AbsoluteY, true}, {"lda", "($10,x)", m6502.IndirectX, true},
		{"lda", "($10),y", m6502.IndirectY, true}, {"jmp", "($fffc)", m6502.Indirect, true},
		{"asl", "", m6502.Accumulator, true}, {"asl", "a", m6502.Accumulator, true},
		{"rts", "", m6502.Implied, true}, {"bne", "loop", m6502.Relative, true},
		{"sta", "#1", 0, false}, {"ldx", "$10,y", m6502.ZeroPageY, true}, {"lda", "unknown", m6502.Absolute, true},
	} {
		got, ok := AddressingMode(c.m, c.op, nil, false)
		if ok != c.ok || ok && got != c.want {
			t.Errorf("%s %s = %v, %v; want %v, %v", c.m, c.op, got, ok, c.want, c.ok)
		}
	}
}

// test_long_runs_of_spaces_parse_in_linear_time, and the same for the other
// shapes that were quadratic in a regex reader.
func TestParseIsLinear(t *testing.T) {
	for _, line := range []string{
		"lda " + strings.Repeat(" ", 200000),
		"x" + strings.Repeat(" ", 200000) + "= 1",
		strings.Repeat("a", 200000) + ":",
		"lda " + strings.Repeat("(", 100000),
		"lda " + strings.Repeat("1+", 100000),
		".byte " + strings.Repeat("\"", 100000),
		strings.Repeat(":", 100000),
	} {
		start := time.Now()
		Parse(line)
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("%.20q: %v", line, d)
		}
	}
}

func TestInstrTable(t *testing.T) {
	if len(Mnemonics()) != 56 {
		t.Errorf("%d mnemonics, want 56", len(Mnemonics()))
	}
	lda, _ := Lookup("LDA")
	if lda.Title != "Load accumulator" || lda.Flags.String() != "NZ" || len(lda.Modes) != 8 {
		t.Errorf("LDA: %+v", lda)
	}
	for _, n := range Mnemonics() {
		if in, _ := Lookup(n); in.Title == "" || len(in.Modes) == 0 {
			t.Errorf("%s has no title or modes", n)
		}
	}
}
