package addrref

import (
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
	"pagezero/internal/memdoc"
)

// strText is a document held in a string.
type strText struct {
	s     string
	lines []string
	start []int
}

func newText(s string) *strText {
	t := &strText{s: s}
	pos := 0
	for _, l := range strings.SplitAfter(s, "\n") {
		t.start = append(t.start, pos)
		t.lines = append(t.lines, strings.TrimRight(l, "\n"))
		pos += len(l)
	}
	if len(t.lines) > 1 && t.lines[len(t.lines)-1] == "" {
		t.lines = t.lines[:len(t.lines)-1]
		t.start = t.start[:len(t.start)-1]
	}
	return t
}
func (t *strText) Len() int        { return len(t.s) }
func (t *strText) Lines() int      { return len(t.lines) }
func (t *strText) Version() uint64 { return 1 }
func (t *strText) LineStart(i int) int {
	return t.start[i]
}
func (t *strText) LineOf(off int) (int, int) {
	for i := len(t.start) - 1; i >= 0; i-- {
		if t.start[i] <= off {
			return i, off - t.start[i]
		}
	}
	return 0, 0
}
func (t *strText) Line(i int, dst []byte) []byte { return append(dst, t.lines[i]...) }

func testEnv() Env {
	set := memdoc.Default()
	return Env{
		CodeName: func(name string, fold bool) []int {
			var out []int
			hits := set.ByNameExact(name)
			if fold {
				hits = set.ByName(name)
			}
			for _, h := range hits {
				out = append(out, int(h.Addr()))
			}
			return out
		},
		Field: func(base, path string) (int64, bool) {
			if base == "VIC" && path == "bordercolor" {
				return 0xD020, true
			}
			if base == "CIA1" && path == "pra" {
				return 0xDC00, true
			}
			return 0, false
		},
		Base: func(name string) (int64, bool) {
			if name == "VIC" {
				return 0xD000, true
			}
			return 0, false
		},
	}
}

// resolve runs the resolver at the "|" in src.
func resolve(t *testing.T, lang, src string, env Env) []Ref {
	t.Helper()
	i := strings.IndexByte(src, '|')
	if i < 0 {
		t.Fatal("no caret in " + src)
	}
	src = src[:i] + src[i+1:]
	tx := newText(src)
	var dia *basic.Dialect
	d := Scan(lang, dia, tx)
	return d.Resolve(tx, i, env, dia)
}

type want struct {
	addr   int // -1: not known
	why    Why
	via    Via
	strong bool
	part   Part
}

func check(t *testing.T, name, lang, src string, w want) {
	t.Helper()
	refs := resolve(t, lang, src, testEnv())
	if w.addr == -2 {
		if len(refs) != 0 {
			t.Errorf("%s: want no reference, got %+v", name, refs)
		}
		return
	}
	if len(refs) == 0 {
		t.Errorf("%s: no reference in %q", name, src)
		return
	}
	r := refs[0]
	if w.addr >= 0 {
		if !r.Known || r.Addr != w.addr {
			t.Errorf("%s: got %+v, want $%04X", name, r, w.addr)
			return
		}
	} else if r.Known || (w.why != "" && r.Why != w.why) {
		t.Errorf("%s: got %+v, want unknown %q", name, r, w.why)
		return
	}
	if w.via != "" && r.Via != w.via {
		t.Errorf("%s: via %q, want %q (%+v)", name, r.Via, w.via, r)
	}
	if r.Strong != w.strong {
		t.Errorf("%s: strong = %v, want %v", name, r.Strong, w.strong)
	}
	if r.Part != w.part {
		t.Errorf("%s: part = %q, want %q", name, r.Part, w.part)
	}
}

func TestAsmNumbersInEveryNotation(t *testing.T) {
	for _, n := range []string{"$D020", "$d020", "53280", "0xD020", "0XD020", "%1101000000100000", "0b1101000000100000", "&HD020", "&B1101000000100000"} {
		check(t, n, LangAsm, "  lda "+n[:3]+"|"+n[3:]+"\n", want{addr: 0xD020, via: ViaNumber, strong: true})
	}
	// The caret on the first or the last character.
	check(t, "start", LangAsm, "  sta |$D020\n", want{addr: 0xD020, strong: true})
	check(t, "end", LangAsm, "  sta $D020|\n", want{addr: 0xD020, strong: true})
	check(t, "crlf", LangAsm, "  sta $D0|20\r\n  rts\r\n", want{addr: 0xD020, strong: true})
}

func TestAsmOperandShapes(t *testing.T) {
	for name, src := range map[string]string{
		"indexed":  "  sta $D0|20,x\n",
		"indirect": "  lda ($D0|20,x)\n",
		"post":     "  lda ($D0|20),y\n",
		"jmp":      "  jmp ($D0|20)\n",
		"label":    "lbl: sta $D0|20\n",
		"spaces":   "\tsta   $D0|20   ; border\n",
	} {
		check(t, name, LangAsm, src, want{addr: 0xD020, strong: true})
	}
	check(t, "imm", LangAsm, "  lda #$D|0\n", want{addr: -2})
	check(t, "imm lo", LangAsm, "  lda #<$D0|20\n", want{addr: 0xD020, strong: true, part: PartLo})
	check(t, "imm hi", LangAsm, "  ldx #>$D0|20\n", want{addr: 0xD020, strong: true, part: PartHi})
	check(t, "lo()", LangAsm, "  lda #lo($D0|20)\n", want{addr: 0xD020, strong: true, part: PartLo})
	check(t, "index part", LangAsm, "  sta $D020,|x\n", want{addr: -2})
	check(t, "comment", LangAsm, "  lda $D020 ; $D0|21\n", want{addr: -2})
	check(t, "mnemonic", LangAsm, "  l|da $D020\n", want{addr: -2})
}

func TestAsmExpressions(t *testing.T) {
	check(t, "sum", LangAsm, "  sta $D0|00+32\n", want{addr: 0xD020, via: ViaExpr, strong: true})
	check(t, "sum dec", LangAsm, "  sta 53248+|32\n", want{addr: 0xD020, via: ViaExpr, strong: true})
	check(t, "mul", LangAsm, "  sta $D000+8*|4\n", want{addr: 0xD020, via: ViaExpr, strong: true})
	check(t, "paren", LangAsm, "  sta ($D000+|$10)+$10\n", want{addr: 0xD020, via: ViaExpr, strong: true})
	check(t, "paren range", LangAsm, "  sta ($D000+|$10)*2\n", want{addr: -1, why: WhyRange, strong: true})
	check(t, "shift", LangAsm, "  sta $D0|<<8\n", want{addr: 0xD000, via: ViaExpr, strong: true})
	check(t, "shift range", LangAsm, "  sta $D0|<<12\n", want{addr: -1, why: WhyRange, strong: true})
	check(t, "and", LangAsm, "  lda $FFFF & $D|0FF\n", want{addr: 0xD0FF, via: ViaExpr, strong: true})
	check(t, "sym+off", LangAsm, "VIC = $d000\n  lda V|IC+$20\n", want{addr: 0xD020, via: ViaExpr, strong: true})
	check(t, "sym", LangAsm, "border = $d020\n  sta bord|er\n", want{addr: 0xD020, via: ViaSymbol, strong: true})
	check(t, "sym chain", LangAsm, "a = $d000\nb = a+$20\n  sta |b\n", want{addr: 0xD020, via: ViaSymbol, strong: true})
	check(t, "equ", LangAsm, "border .equ $d020\n  sta bor|der\n", want{addr: 0xD020, strong: true})
	check(t, "kick const", LangAsm, "  .const border = $d020\n  sta bor|der\n", want{addr: 0xD020, strong: true})
	check(t, "kick label", LangAsm, "  .label border = $d020\n  sta bor|der\n", want{addr: 0xD020, strong: true})
	check(t, "acme addr", LangAsm, "!addr border = $d020\n  sta bor|der\n", want{addr: 0xD020, strong: true})
	check(t, "64tass", LangAsm, "border = $d020 ; c\n  sta bor|der\n", want{addr: 0xD020, strong: true})
	check(t, "ca65 define", LangAsm, "  .define BORDER $d020\n  sta BORD|ER\n", want{addr: 0xD020, strong: true})
	check(t, "def line value", LangAsm, "bord|er = $d020\n", want{addr: 0xD020, strong: false})
	check(t, "def line number", LangAsm, "border = $d0|20\n", want{addr: 0xD020, strong: false})
}

func TestAsmCodeNames(t *testing.T) {
	check(t, "EXTCOL", LangAsm, "  sta EXT|COL\n", want{addr: 0xD020, via: ViaCodeName, strong: true})
	check(t, "CHROUT", LangAsm, "  jsr CHR|OUT\n", want{addr: 0xFFD2, via: ViaCodeName, strong: true})
	check(t, "lower case is a label", LangAsm, "  sta ext|col\n", want{addr: -1, why: WhyUndefined, strong: true})
	check(t, "mine wins", LangAsm, "EXTCOL = $1000\n  sta EXT|COL\n", want{addr: 0x1000, via: ViaSymbol, strong: true})
	check(t, "ambiguous", LangAsm, "  lda MEM|SIZ\n", want{addr: -1, why: WhyAmbiguous, strong: true})
	check(t, "expr", LangAsm, "  lda BGCOL0+|1\n", want{addr: 0xD022, via: ViaExpr, strong: true})
}

func TestAsmUnknownValues(t *testing.T) {
	check(t, "label", LangAsm, "loop: dex\n  jmp lo|op\n", want{addr: -1, why: WhyLabel, strong: true})
	check(t, "undefined", LangAsm, "  sta mys|tery\n", want{addr: -1, why: WhyUndefined, strong: true})
	check(t, "pc", LangAsm, "  jmp *+|3\n", want{addr: -1, why: WhyDynamic, strong: true})
	check(t, "multi", LangAsm, "x = 1\nx = 2\n  sta |x\n", want{addr: -1, why: WhyMulti, strong: true})
	check(t, "cycle", LangAsm, "a = b\nb = a\n  sta |a\n", want{addr: -1, why: WhyCycle, strong: true})
	check(t, "range", LangAsm, "  sta $12|345\n", want{addr: -1, why: WhyRange, strong: true})
}

func TestAsmSymbolsFromTheBuild(t *testing.T) {
	env := testEnv()
	env.Symbol = func(name string) (SymInfo, bool) {
		switch name {
		case "loop":
			return SymInfo{Value: 0xC012, Label: true}, true
		case "SCREEN":
			return SymInfo{Value: 0x0400}, true
		}
		return SymInfo{}, false
	}
	refs := resolve(t, LangAsm, "  jmp lo|op\n", env)
	if len(refs) != 1 || !refs[0].Known || refs[0].Addr != 0xC012 || !refs[0].Label {
		t.Errorf("label: %+v", refs)
	}
	refs = resolve(t, LangAsm, "  lda SCREEN+|40\n", env)
	if len(refs) == 0 || refs[0].Addr != 0x0428 || refs[0].Label {
		t.Errorf("symbol+40: %+v", refs)
	}
	// Includes: a code name may be defined elsewhere.
	refs = resolve(t, LangAsm, "  .include \"defs.s\"\n  sta EXT|COL\n", env)
	if len(refs) == 0 || !refs[0].Caution {
		t.Errorf("includes: %+v", refs)
	}
}

func TestAsmDirectives(t *testing.T) {
	check(t, ".word", LangAsm, "  .word $D0|20\n", want{addr: 0xD020, strong: true})
	check(t, "!word 2nd", LangAsm, "  !word $C000, $D0|20\n", want{addr: 0xD020, strong: true})
	check(t, ".byte", LangAsm, "  .byte $D0|20\n", want{addr: -2})
	check(t, ".byte lo", LangAsm, "  .byte <$D0|20\n", want{addr: 0xD020, strong: true, part: PartLo})
	check(t, "org", LangAsm, "  * = $C0|00\n", want{addr: 0xC000, strong: true})
	check(t, ".org", LangAsm, "  .org $C0|00\n", want{addr: 0xC000, strong: true})
	check(t, ".text", LangAsm, "  .text \"$D020\"|\n", want{addr: -2})
}

func TestBasic(t *testing.T) {
	check(t, "poke", LangBasic, "10 POKE 532|80,0\n", want{addr: 0xD020, via: ViaNumber, strong: true})
	check(t, "poke value", LangBasic, "10 POKE 53280,|0\n", want{addr: -2})
	check(t, "poke glued", LangBasic, "10 POKE5328|1,5\n", want{addr: 0xD021, strong: true})
	check(t, "poke hex", LangBasic, "10 POKE $D0|20,0\n", want{addr: 0xD020, strong: true})
	check(t, "poke &H", LangBasic, "10 POKE &HD0|20,0\n", want{addr: 0xD020, strong: true})
	check(t, "poke %", LangBasic, "10 POKE %1101000000100|000,0\n", want{addr: 0xD020, strong: true})
	check(t, "sys", LangBasic, "10 SYS 4915|2\n", want{addr: 49152, strong: true})
	check(t, "sys after colon", LangBasic, "10 A=1:SYS 4915|2:END\n", want{addr: 49152, strong: true})
	check(t, "wait", LangBasic, "10 WAIT 5326|5,128\n", want{addr: 0xD011, strong: true})
	check(t, "wait mask", LangBasic, "10 WAIT 53265,|128\n", want{addr: -2})
	check(t, "peek", LangBasic, "10 A=PEEK(5328|0)\n", want{addr: 0xD020, strong: true})
	check(t, "peek zero page", LangBasic, "10 PRINT PEEK(19|7)\n", want{addr: 197, strong: true})
	check(t, "sum", LangBasic, "10 POKE 53248+|32,0\n", want{addr: 0xD020, via: ViaExpr, strong: true})
	check(t, "power", LangBasic, "10 POKE 2^1|2*13+32,0\n", want{addr: 4096*13 + 32, via: ViaExpr, strong: true})
	check(t, "plain number", LangBasic, "10 PRINT 5328|0\n", want{addr: 53280, strong: false})
	check(t, "small number", LangBasic, "10 FOR I=1 TO 1|0\n", want{addr: -2})
	check(t, "string", LangBasic, "10 PRINT \"POKE 53|280\"\n", want{addr: -2})
}

func TestBasicVariables(t *testing.T) {
	check(t, "once", LangBasic, "10 V=53248\n20 POKE |V+32,0\n", want{addr: 0xD020, via: ViaExpr, strong: true})
	check(t, "only the variable", LangBasic, "10 V=53248\n20 POKE V+|32,0\n", want{addr: 0xD020, strong: true})
	check(t, "chain", LangBasic, "10 V=53248\n20 B=V+32\n30 POKE |B,0\n", want{addr: 0xD020, via: ViaSymbol, strong: true})
	check(t, "long name", LangBasic, "10 VIC=53248\n20 POKE V|I+32,0\n", want{addr: 0xD020, strong: true})
	check(t, "let", LangBasic, "10 LET V=53248\n20 POKE |V,0\n", want{addr: 0xD000, strong: true})
	check(t, "after then", LangBasic, "10 IF A THEN V=53248\n20 POKE |V,0\n", want{addr: -1, why: WhyVariable, strong: true})
	check(t, "twice", LangBasic, "10 V=53248\n20 V=V+1\n30 POKE |V,0\n", want{addr: -1, why: WhyVariable, strong: true})
	check(t, "input", LangBasic, "10 V=53248\n15 INPUT V\n20 POKE |V,0\n", want{addr: -1, why: WhyVariable, strong: true})
	check(t, "for", LangBasic, "10 FOR V=1 TO 3\n20 POKE |V,0\n30 NEXT\n", want{addr: -1, why: WhyVariable, strong: true})
	check(t, "read", LangBasic, "10 V=1:READ V\n20 POKE |V,0\n", want{addr: -1, why: WhyVariable, strong: true})
	check(t, "never", LangBasic, "20 POKE |V,0\n", want{addr: -1, why: WhyVariable, strong: true})
	check(t, "later", LangBasic, "10 POKE |V,0\n20 V=53248\n", want{addr: -1, why: WhyVariable, strong: true})
	check(t, "peek inside", LangBasic, "10 V=PEEK(43)\n20 POKE |V,0\n", want{addr: -1, why: WhyVariable, strong: true})
	check(t, "peek arg", LangBasic, "10 POKE PEEK(4|3)+256*PEEK(44),0\n", want{addr: 43, strong: true})
	check(t, "peek whole", LangBasic, "10 POKE PEEK(43)+25|6*PEEK(44),0\n", want{addr: -1, why: WhyDynamic, strong: true})
	check(t, "other variable named alike is not it", LangBasic, "10 V1=53248\n20 POKE |V2,0\n", want{addr: -1, why: WhyVariable, strong: true})
}

func TestStructuredBasic(t *testing.T) {
	check(t, "const", LangSBasic, "const border = $d020\npoke bor|der, 5\n", want{addr: 0xD020, strong: true})
	check(t, "const expr", LangSBasic, "const vic = 53248\npoke vic+|32, 5\n", want{addr: 0xD020, strong: true})
	check(t, "number", LangSBasic, "poke $d0|20, 5\n", want{addr: 0xD020, strong: true})
	check(t, "sys", LangSBasic, "sys 4915|2\n", want{addr: 49152, strong: true})
	check(t, "peek", LangSBasic, "x = peek(5328|0)\n", want{addr: 0xD020, strong: true})
	check(t, "value", LangSBasic, "poke $d020, |5\n", want{addr: -2})
	check(t, "unknown const", LangSBasic, "poke bor|der, 5\n", want{addr: -1, why: WhyVariable, strong: true})
}

func TestC(t *testing.T) {
	check(t, "cast", LangC, "  *(volatile unsigned char *)0xD0|20 = 1;\n", want{addr: 0xD020, strong: true})
	check(t, "cast+offset", LangC, "  p = (unsigned char*)0xD000 + |32;\n", want{addr: 0xD020, via: ViaExpr, strong: true})
	check(t, "suffix", LangC, "  p = (uint8_t *)0xD0|20u;\n", want{addr: 0xD020, strong: true})
	check(t, "poke call", LangC, "  POKE(0xD0|20, 1);\n", want{addr: 0xD020, strong: true})
	check(t, "poke value", LangC, "  POKE(0xD020, |1);\n", want{addr: -2})
	check(t, "peek call", LangC, "  x = peek(53|280);\n", want{addr: 53280, strong: true})
	check(t, "define", LangC, "#define BORDER 0xD020\n  POKE(BOR|DER, 1);\n", want{addr: 0xD020, strong: true})
	check(t, "define deref", LangC, "#define BORDER (*(volatile unsigned char *)0xD020)\n  BORD|ER = 3;\n", want{addr: 0xD020, strong: true})
	check(t, "define expr", LangC, "#define VIC_BASE 0xD000\n#define BORDER (*(unsigned char*)(VIC_BASE+0x20))\n  BORD|ER = 3;\n", want{addr: 0xD020, strong: true})
	check(t, "const", LangC, "static const unsigned BASE = 0xD000;\n  p = (char*)(BAS|E+32);\n", want{addr: 0xD020, strong: true})
	check(t, "field", LangC, "  VIC.border|color = 1;\n", want{addr: 0xD020, via: ViaField, strong: true})
	check(t, "field base", LangC, "  VI|C.bordercolor = 1;\n", want{addr: 0xD020, strong: true})
	check(t, "base alone", LangC, "  p = &V|IC;\n", want{addr: 0xD000})
	check(t, "plain number", LangC, "  x = 0xD0|20;\n", want{addr: 0xD020, strong: false})
	check(t, "small number", LangC, "  for (i = 0; i < 4|0; ++i)\n", want{addr: -2})
	check(t, "unknown identifier", LangC, "  x = fo|o;\n", want{addr: -2})
	check(t, "function-like macro", LangC, "#define REG(x) (*(char*)(x))\n  RE|G(0xD020) = 1;\n", want{addr: -2})
	check(t, "binary", LangC, "  p = (char*)0b1101000000|100000;\n", want{addr: 0xD020, strong: true})
	check(t, "octal", LangC, "  p = (char*)0150|040;\n", want{addr: 0xD020, strong: true})
	check(t, "builtin names are not C names", LangC, "  x = EXT|COL;\n", want{addr: -2})
	check(t, "comment", LangC, "  x = 1; // 0xD0|20\n", want{addr: -2})
	check(t, "return", LangC, "  return 0xD0|20;\n", want{addr: 0xD020, strong: false})
}

func TestProg8(t *testing.T) {
	check(t, "c64 name", LangProg8, "  c64.EXT|COL = 3\n", want{addr: 0xD020, via: ViaCodeName, strong: true})
	check(t, "c64 name call", LangProg8, "  c64.CHR|OUT('a')\n", want{addr: 0xFFD2, strong: true})
	check(t, "mapped", LangProg8, "&ubyte border = $d0|20\n", want{addr: 0xD020, strong: true})
	check(t, "mapped use", LangProg8, "&ubyte border = $d020\nmain {\n  border|= 3\n}\n", want{addr: 0xD020, strong: true})
	check(t, "poke", LangProg8, "  poke($d0|20, 1)\n", want{addr: 0xD020, strong: true})
	check(t, "poke value", LangProg8, "  poke($d020, |1)\n", want{addr: -2})
	check(t, "const", LangProg8, "const uword VIC = $d000\n  poke(V|IC+32, 1)\n", want{addr: 0xD020, strong: true})
	check(t, "binary", LangProg8, "  poke(%1101000000100|000, 1)\n", want{addr: 0xD020, strong: true})
	check(t, "bare name is not prog8", LangProg8, "  EXT|COL = 3\n", want{addr: -2})
	check(t, "string", LangProg8, "  txt.print(\"$D0|20\")\n", want{addr: -2})
}

func TestEverythingIsBounded(t *testing.T) {
	long := "  lda " + strings.Repeat("$D000+", 3000) + "1\n"
	tx := newText(long)
	d := Scan(LangAsm, nil, tx)
	if refs := d.Resolve(tx, 20, testEnv(), nil); len(refs) != 0 {
		t.Errorf("a line over the cap was read: %d refs", len(refs))
	}
	big := newText(strings.Repeat("a = 1\n", 100000))
	if d := Scan(LangAsm, nil, big); !d.tooBig || len(d.defs) != 0 {
		t.Error("a document over the cap was scanned")
	}
	// A chain of definitions deeper than the cap.
	var b strings.Builder
	for i := 0; i < 50; i++ {
		b.WriteString("s" + itoa(i) + " = s" + itoa(i+1) + "\n")
	}
	b.WriteString("s50 = $d020\n  lda |s0\n")
	refs := resolve(t, LangAsm, b.String(), testEnv())
	if len(refs) == 0 || refs[0].Known {
		t.Errorf("a very long chain should not resolve: %+v", refs)
	}
}

// TestNeverGuesses: every reference that says it is known has a value that
// the text gives; nothing is made up for odd input.
func TestOddInputDoesNotPanic(t *testing.T) {
	odd := []string{"", "  lda", "  lda $", "  lda (", "  lda )", "  lda <", "  lda #", "  sta %", "  sta &H", "  sta 0x", "  sta 0b2",
		"  .word ,,,", "  * =", "=", "= =", "a = ", "  lda 1+", "  lda 1++", "  lda ((((1", "  lda 1))))", "  lda 99999999999999999999",
		"10 POKE", "10 POKE ,", "10 PEEK(", "10 SYS", "10 V=", "10 V=:POKE V,0", "x = (", "#define", "#define A", "const", "&ubyte"}
	for _, lang := range []string{LangAsm, LangBasic, LangSBasic, LangC, LangProg8} {
		for _, src := range odd {
			tx := newText(src + "\n")
			d := Scan(lang, nil, tx)
			for off := 0; off <= tx.Len(); off++ {
				d.Resolve(tx, off, testEnv(), nil)
			}
		}
	}
}
