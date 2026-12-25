package langedit

// Cases ported from tests/c64_asm/test_basic_plugin.py, test_ca65.py and
// test_plugin.py of the c64_asm plugin of C64 Studio for Untitled 3000 (MIT
// License, Copyright (c) 2026 Marcin Staniszczak and contributors): hovers,
// completion, go to definition and references of BASIC, structured BASIC and
// assembly. The plugin asks its providers with a view and a position; here
// they get a text buffer and a byte offset.

import (
	"strings"
	"testing"
	"time"

	"pagezero/internal/editor/buffer"
)

const bas = "10 print \"{clr}{red}hi\"\n20 poke 53280,0:sys 49152\n30 goto 10\n40 gosub 99\n"

const sbas = "const BORDER = $d020\nscore = 0\nmain:\n  score = score + 1\n  poke BORDER, 5\n" +
	"  if score < 3 then\n    goto main\n  end if\ndone:\n  goto done\n"

func buf(s string) *buffer.Buffer { return buffer.New([]byte(s)) }

func at(s, sub string, plus int) int {
	i := strings.Index(s, sub)
	if i < 0 {
		panic("no " + sub)
	}
	return i + plus
}

func hoverOf(t *testing.T, p Provider, b *buffer.Buffer, off int) string {
	t.Helper()
	h, ok := p.Hover(b, off)
	if !ok {
		t.Fatalf("no hover at %d", off)
	}
	return h.Markdown
}

func contains(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("%q does not contain %q", got, w)
		}
	}
}

// test_hovers
func TestParityHovers(t *testing.T) {
	b := buf(bas)
	labels := map[int][]string{}
	p := For("basic", Env{Labels: func(a int) []string { return labels[a] }})
	contains(t, hoverOf(t, p, b, at(bas, "poke", 0)), "**POKE**")
	contains(t, hoverOf(t, p, b, at(bas, "{clr}", 1)), "$93")
	contains(t, hoverOf(t, p, b, at(bas, "53280", 1)), "Border")
	contains(t, hoverOf(t, p, b, at(bas, "goto 10", 6)), "**line 10** (line 1")
	contains(t, hoverOf(t, p, b, 1), "1 reference")
	// SYS: the assembly label at that address
	labels[49152] = []string{"irq_setup"}
	contains(t, hoverOf(t, p, b, at(bas, "49152", 1)), "**irq_setup**")
	// not a memory argument: no hover
	if _, ok := p.Hover(b, at(bas, ",0", 1)); ok {
		t.Error("the value of POKE has a hover")
	}
	// a variable and a keyword written in capitals
	v := "10 abcd$=\"x\"\n20 PRINT \"y\"\n"
	pb := buf(v)
	pv := For("basic", Env{})
	contains(t, hoverOf(t, pv, pb, 3), "**ABCD$** · string variable", "**AB$**")
	contains(t, hoverOf(t, pv, pb, at(v, "PRINT", 0)), "**PRINT** · token $99")
}

// test_structured_hovers_and_navigation
func TestParityStructuredHoversAndNavigation(t *testing.T) {
	b := buf(sbas)
	p := For("sbasic", Env{})
	if got := hoverOf(t, p, b, at(sbas, "score =", 0)); got != "**score** → `SC` in BASIC V2" {
		t.Errorf("score: %q", got)
	}
	contains(t, hoverOf(t, p, b, at(sbas, "BORDER,", 0)), "const = `53280`")
	vc := "var const limit = 3 * 4\nx = limit\n"
	pv := For("sbasic", Env{})
	contains(t, hoverOf(t, pv, buf(vc), at(vc, "limit =", 0)), "var const = `12`")
	contains(t, hoverOf(t, pv, buf(vc), at(vc, "limit\n", 0)), "var const = `12`")
	contains(t, hoverOf(t, pv, buf(vc), at(vc, "var", 0)), "VAR")
	if got := hoverOf(t, p, b, at(sbas, "goto main", 6)); got != "**main** · label, BASIC line 20" {
		t.Errorf("main: %q", got)
	}
	contains(t, hoverOf(t, p, b, at(sbas, "end if", 0)), "structured BASIC")
	// go to the label, and the jumps to it
	loc, why := p.Definition(b, at(sbas, "goto main", 6))
	if why != ReasonNone || loc.Line != 2 {
		t.Errorf("definition: %+v %q", loc, why)
	}
	refs, what, why := p.References(b, at(sbas, "main:", 0))
	if why != ReasonNone || what != "main" || len(refs) != 1 || refs[0].Text != "goto main" || refs[0].Line != 6 {
		t.Errorf("references: %+v %q %q", refs, what, why)
	}
}

// test_hex_addresses_in_structured_basic
func TestParityHexAddressesInStructuredBasic(t *testing.T) {
	b := buf("poke $d020, 0\n")
	contains(t, hoverOf(t, For("sbasic", Env{}), b, 6), "Border")
}

// test_completion
func TestParityBasicCompletion(t *testing.T) {
	src := "10 print \"{re"
	b := buf(src)
	c, ok := For("basic", Env{}).Complete(b, len(src))
	if !ok {
		t.Fatal("no completion in a control code")
	}
	var red *Item
	for i := range c.Items {
		if c.Items[i].Label == "red" {
			red = &c.Items[i]
		}
	}
	if red == nil || red.Insert != "red}" || c.Anchor != len(src)-2 {
		t.Errorf("red %+v anchor %d", red, c.Anchor)
	}
	set := func(c Completion) map[string]bool {
		m := map[string]bool{}
		for _, it := range c.Items {
			m[it.Label] = true
		}
		return m
	}
	c, _ = For("basic", Env{}).Complete(buf("10 po"), 5)
	if m := set(c); !m["poke"] || !m["print"] || !m["goto"] || c.Anchor != 3 {
		t.Errorf("keywords: anchor %d, %v", c.Anchor, len(m))
	}
	text := sbas + "go"
	c, _ = For("sbasic", Env{}).Complete(buf(text), len(text))
	if m := set(c); !m["main"] || !m["done"] || !m["end if"] || !m["goto"] || !m["var const"] {
		t.Errorf("structured: %v", m)
	}
	// variables and line numbers of a numbered program
	text = bas + "50 goto 1"
	c, ok = For("basic", Env{}).Complete(buf(text), len(text))
	if !ok || !set(c)["10"] || !set(c)["40"] || c.Anchor != len(text)-1 {
		t.Errorf("line numbers: %v anchor %d", set(c), c.Anchor)
	}
	text = "10 abcd=1\n20 print ab"
	c, _ = For("basic", Env{}).Complete(buf(text), len(text))
	if !set(c)["abcd"] {
		t.Errorf("variables: %v", set(c))
	}
}

// test_definition_and_references
func TestParityDefinitionAndReferences(t *testing.T) {
	b := buf(bas)
	p := For("basic", Env{})
	loc, why := p.Definition(b, at(bas, "goto 10", 6))
	if why != ReasonNone || loc.Line != 0 {
		t.Errorf("goto 10: %+v %q", loc, why)
	}
	if _, why := p.Definition(b, at(bas, "gosub 99", 7)); why != ReasonNoTarget {
		t.Errorf("gosub 99: %q", why)
	}
	refs, what, why := p.References(b, 1)
	if why != ReasonNone || len(refs) != 1 || refs[0].Text != "30 goto 10" || !strings.Contains(what, "10") {
		t.Errorf("references: %+v %q %q", refs, what, why)
	}
	if _, _, why := p.References(b, at(bas, "poke", 0)); why != ReasonNoUses {
		t.Errorf("poke: %q", why)
	}
}

// test_definition_checks_a_stale_line_is_still_in_the_file
func TestParityStaleLine(t *testing.T) {
	b := buf(bas)
	p := newBasic(Env{}, false)
	if _, why := p.Definition(b, at(bas, "goto 10", 6)); why != ReasonNone {
		t.Fatal(why)
	}
	p.prog.Numbered[10] = b.Lines() + 5
	if _, why := p.Definition(b, at(bas, "goto 10", 6)); why != ReasonNoTarget {
		t.Errorf("stale .bas line: %q", why)
	}
	s := buf(sbas)
	ps := newBasic(Env{}, true)
	if _, why := ps.Definition(s, at(sbas, "goto main", 6)); why != ReasonNone {
		t.Fatal(why)
	}
	pos := ps.res.LabelPos["main"]
	pos.Line = s.Lines() + 1
	ps.res.LabelPos["main"] = pos
	if _, why := ps.Definition(s, at(sbas, "goto main", 6)); why != ReasonNoTarget {
		t.Errorf("stale .sbas line: %q", why)
	}
}

// test_a_very_long_caret_line_is_not_crunched
func TestParityVeryLongCaretLine(t *testing.T) {
	long := "30 goto 10:rem " + strings.Repeat("x", MaxLineChars)
	src := bas + long + "\n"
	b := buf(src)
	p := For("basic", Env{})
	off := at(src, "goto 10:rem", 6)
	if _, ok := p.Hover(b, off); ok {
		t.Error("hover on a long line")
	}
	if _, why := p.Definition(b, off); why != ReasonLongLine {
		t.Errorf("definition: %q", why)
	}
	if _, _, why := p.References(b, off); why != ReasonLongLine {
		t.Errorf("references: %q", why)
	}
	if _, why := p.Definition(b, at(src, "goto 10", 6)); why != ReasonNone {
		t.Errorf("the short line before: %q", why)
	}
}

// test_a_huge_file_has_no_hover_definition_references_or_renumbering
func TestParityHugeFile(t *testing.T) {
	var sb strings.Builder
	for n := 10; n < 60000; n++ {
		sb.WriteString(itoa(n) + " goto 10\n")
	}
	src := sb.String()
	if len(src) <= MaxLiveChars {
		t.Fatal("not big enough")
	}
	b := buf(src)
	for _, id := range []string{"basic", "sbasic", "asm"} {
		p := For(id, Env{})
		off := at(src, "goto 10", 6)
		if _, ok := p.Hover(b, 1); ok {
			t.Errorf("%s: hover", id)
		}
		if _, ok := p.Hover(b, off); ok {
			t.Errorf("%s: hover on a target", id)
		}
		if _, why := p.Definition(b, off); why != ReasonTooBig {
			t.Errorf("%s: definition %q", id, why)
		}
		if _, _, why := p.References(b, off); why != ReasonTooBig {
			t.Errorf("%s: references %q", id, why)
		}
		if _, ok := p.Complete(b, off); ok && id != "basic" && id != "sbasic" {
			t.Errorf("%s: completion", id)
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d [12]byte
	i := len(d)
	for ; n > 0; n /= 10 {
		i--
		d[i] = byte('0' + n%10)
	}
	return string(d[i:])
}

// A hover on a big (but allowed) file costs one analysis, then is cached.
func TestAnalysisIsCachedAndFast(t *testing.T) {
	var sb strings.Builder
	for n := 10; sb.Len() < MaxLiveChars-100; n += 10 {
		sb.WriteString(itoa(n) + " print \"x\":goto 10\n")
	}
	src := sb.String()
	b := buf(src)
	for _, id := range []string{"basic", "asm"} {
		p := For(id, Env{})
		start := time.Now()
		p.Hover(b, 1)
		first := time.Since(start)
		start = time.Now()
		for i := 0; i < 50; i++ {
			p.Hover(b, 1+i%2)
		}
		if again := time.Since(start) / 50; again > 2*time.Millisecond {
			t.Errorf("%s: a hover on an unchanged text takes %v", id, again)
		}
		t.Logf("%s: first hover on %d K: %v", id, len(src)/1000, first)
		if first > 3*time.Second {
			t.Errorf("%s: first hover %v", id, first)
		}
	}
}

// ---- assembly ----

const asmSrc = "BORDER = $d020\nstart:  lda #$00\n        sta BORDER\nloop    lda ($fb),y\n        bne loop\n"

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

// test_hover (test_plugin.py)
func TestParityAsmHover(t *testing.T) {
	b := buf(asmSrc)
	p := For("asm", Env{Suffix: ".asm"})
	md := hoverOf(t, p, b, at(asmSrc, "lda", 0))
	contains(t, md, "**LDA** — Load accumulator", "| **imm** |", "Flags changed: N Z")
	md = hoverOf(t, p, b, at(asmSrc, "$d020", 2))
	contains(t, md, "$D020 · 53280", "Border")
	md = hoverOf(t, p, b, at(asmSrc, "BORDER\n", 1))
	contains(t, md, "**BORDER** = $D020", "Defined on line 1")
	md = hoverOf(t, p, b, at(asmSrc, "loop\n", 1))
	if !strings.HasPrefix(md, "**loop** · label, line 4") {
		t.Errorf("loop: %q", md)
	}
	// a comment has no hover
	c := buf("  lda #1 ; lda here\n")
	if _, ok := For("asm", Env{Suffix: ".asm"}).Hover(c, at("  lda #1 ; lda here\n", "; lda", 3)); ok {
		t.Error("hover in a comment")
	}
	// the table is drawn as aligned columns, the used mode marked
	h, _ := p.Hover(b, at(asmSrc, "lda", 0))
	var rows []string
	for _, l := range h.Lines() {
		rows = append(rows, l.Text)
	}
	text := strings.Join(rows, "\n")
	contains(t, text, "Mode", "> imm   LDA #nn")
}

// test_completion (test_plugin.py)
func TestParityAsmCompletion(t *testing.T) {
	src := "!to \"x\"\nBORDER = 1\nloop\n    !b\n"
	p := For("asm", Env{Suffix: ".asm"})
	off := at(src, "!b", 2)
	c, ok := p.Complete(buf(src), off)
	if !ok {
		t.Fatal("no completion")
	}
	m := map[string]Item{}
	for _, it := range c.Items {
		m[it.Label] = it
	}
	for _, want := range []string{"lda", "!byte", "BORDER", "loop"} {
		if _, ok := m[want]; !ok {
			t.Errorf("%q is not offered", want)
		}
	}
	if c.Anchor != off-2 || !strings.Contains(c.Keep, "!") {
		t.Errorf("anchor %d keep %q", c.Anchor, c.Keep)
	}
	if it, ok := m["VIC_EXTCOL"]; !ok || it.Insert != "$D020" {
		t.Errorf("register: %+v", it)
	}
	// the directives follow the dialect
	c, _ = For("asm", Env{Suffix: ".s"}).Complete(buf(".segment \"CODE\"\n  rt"), 20)
	got := map[string]bool{}
	for _, it := range c.Items {
		got[it.Label] = true
	}
	if !got[".endproc"] || got["!byte"] {
		t.Errorf("ca65 directives: .endproc %v !byte %v", got[".endproc"], got["!byte"])
	}
}

// test_hover_and_go_to_label (test_ca65.py)
func TestParityCA65HoverAndGoToLabel(t *testing.T) {
	b := buf(ca65Src)
	p := For("asm", Env{Suffix: ".s"})
	use := at(ca65Src, "bne @loop", 5)
	md := hoverOf(t, p, b, use)
	contains(t, md, "line 8")
	for _, c := range []struct {
		name string
		off  int
		line int
		col  int
	}{
		{"@loop", use, 7, 0},
		{":-", at(ca65Src, "jmp :-", 5), 10, 0},
		{":+", at(ca65Src, "beq :+", 5), 20, 0},
		{"BORDER", at(ca65Src, "stx BORDER", 5), 2, 0},
	} {
		loc, why := p.Definition(b, c.off)
		if why != ReasonNone || loc.Line != c.line || loc.Col != c.col {
			t.Errorf("%s: %+v %q, want line %d", c.name, loc, why, c.line)
		}
	}
	if _, why := p.Definition(b, at(ca65Src, "; a ca65", 3)); why != ReasonNoTarget {
		t.Errorf("a comment: %q", why)
	}
}

// test_go_to_label_in_a_crlf_file
func TestParityGoToLabelInCRLFFile(t *testing.T) {
	for _, eol := range []string{"\r\n", "\r"} {
		text := strings.ReplaceAll(ca65Src, "; a ca65 program", "; a ca65 program \f page   two")
		text = strings.ReplaceAll(text, "\n", eol)
		var b *buffer.Buffer
		if eol == "\r" {
			// the editor keeps a lone CR as text of the line: it has no line of its own
			b = buf(strings.ReplaceAll(ca65Src, "\n", "\r\n"))
		} else {
			b = buf(text)
		}
		src := string(b.Bytes())
		p := For("asm", Env{Suffix: ".s"})
		loc, why := p.Definition(b, at(src, "bne @loop", 5))
		if why != ReasonNone || loc.Line != 7 {
			t.Errorf("eol %q: @loop -> %+v %q", eol, loc, why)
		}
		loc, _ = p.Definition(b, at(src, "stx BORDER", 5))
		if loc.Line != 2 {
			t.Errorf("eol %q: BORDER -> %+v", eol, loc)
		}
		md := hoverOf(t, p, b, at(src, "bne @loop", 5))
		contains(t, md, "line 8")
	}
}

// test_gnu_and_plain_s_files
func TestParityGNUAndPlainSFiles(t *testing.T) {
	gnu := "    .section .text\n    .globl main\nmain:\n    mov %eax, %ebx\n    ret\n"
	b := buf(gnu)
	cFolder := false
	p := For("asm", Env{Suffix: ".s", CFolder: func() bool { return cFolder }})
	if _, ok := p.Hover(b, 3); ok {
		t.Error("hover in a GNU file")
	}
	if _, ok := p.Complete(b, 3); ok {
		t.Error("completion in a GNU file")
	}
	if _, why := p.Definition(b, at(gnu, "main", 1)); why != ReasonOff {
		t.Errorf("definition in a GNU file: %q", why)
	}
	plain := buf("    lda #1\n    rts\n")
	pp := For("asm", Env{Suffix: ".s", CFolder: func() bool { return cFolder }})
	if _, ok := pp.Hover(plain, 6); ok {
		t.Error("a plain .s file with no C files is not 6502 code")
	}
	cFolder = true // now the folder has C files: its 6502 .s files are ca65's
	pp = For("asm", Env{Suffix: ".s", CFolder: func() bool { return cFolder }})
	contains(t, hoverOf(t, pp, plain, 6), "**LDA**")
	if _, ok := p.Hover(b, 3); ok {
		t.Error("the GNU file still is not 6502")
	}
}

// Hover, completion and go to label read a file once per edit and take no
// more than a few milliseconds on a big one.
func TestAsmIsFast(t *testing.T) {
	var sb strings.Builder
	for i := 0; sb.Len() < 100_000; i++ {
		sb.WriteString("lbl" + itoa(i) + ":  lda #$00\n        sta $d020,x\n        bne lbl" + itoa(i) + "\n")
	}
	b := buf(sb.String())
	p := For("asm", Env{Suffix: ".asm"})
	start := time.Now()
	p.Complete(b, 4)
	t.Logf("first completion on 100 K: %v", time.Since(start))
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Errorf("first completion %v", d)
	}
}
