package fold

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

type lines []string

func (l lines) Lines() int { return len(l) }
func (l lines) Line(i int, dst []byte) []byte {
	return append(dst, l[i]...)
}

func src(s string) lines { return lines(strings.Split(s, "\n")) }

func TestRegions(t *testing.T) {
	for _, tc := range []struct {
		name string
		lang string
		text string
		want []Region
	}{
		{"indent", "text", "a\n  b\n  c\nd\n  e", []Region{{0, 2}, {3, 4}}},
		{"indent nested and blank lines", "text", "a\n  b\n    c\n\n    d\n  e\nf", []Region{{0, 5}, {1, 4}}},
		{"indent tab vs spaces", "text", "a\n\tb\n        c", []Region{{0, 2}}},
		{"no region", "text", "a\nb\nc", nil},
		{"basic has none", "basic", "10 print 1\n   20 goto 10", nil},
		{"asm labels", "asm", "start:\n  lda #0\n  rts\nnext:\n  nop\n", []Region{{0, 2}, {3, 4}}},
		{"asm label routine spans its local labels", "asm", "main:\n  ldx #3\n.loop\n  dex\n  bne .loop\n  rts\nnext:\n  nop\n", []Region{{0, 5}, {2, 5}, {6, 7}}},
		{"asm labels without a body fold nothing", "asm", "a:\nb:\n", nil},
		{"asm label in a proc ends at the closer", "asm", ".proc p\nx:\n  nop\n.endproc\n", []Region{{0, 2}, {1, 2}}},
		{"asm comment lines do not break", "asm", "loop:\n  lda #0\n; note\n  rts", []Region{{0, 3}}},
		{"acme zones", "asm", "!zone a\nx lda #0\n  rts\n\n!zone b\ny nop\n  rts", []Region{{0, 2}, {1, 2}, {4, 6}, {5, 6}}},
		{"proc", "asm", ".proc main\nlda #0\nrts\n.endproc\nnop", []Region{{0, 2}}},
		{"label proc 64tass", "asm", "main .proc\nlda #0\n.pend\nnop", []Region{{0, 1}}},
		{"block and macro", "asm", ".block\nnop\n.bend\n.macro m\nnop\nnop\n.endm", []Region{{0, 1}, {3, 5}}},
		{"nested procs", "asm", ".proc a\n.proc b\nnop\n.endproc\nnop\n.endproc", []Region{{0, 4}, {1, 2}}},
		{"unclosed proc", "asm", ".proc a\nnop\nnop", nil},
		{"closer without opener", "asm", "nop\n.endproc\nnop", nil},
		{"ca65 if else", "asm", ".if X\nnop\n.else\nnop\nnop\n.endif", []Region{{0, 1}, {2, 4}}},
		{"acme if braces", "asm", "!if A = 1 {\n  nop\n  nop\n} else {\n  rts\n}", []Region{{0, 2}, {3, 4}}},
		{"acme macro braces", "asm", "!macro m {\nnop\n}\n", []Region{{0, 1}}},
		{"c braces", "", "void f() {\n  if (a) {\n    b();\n  }\n}\n", []Region{{0, 3}, {1, 2}}},
		{"brace in comment", "", "x ; {\ny\n}", nil},
		{"empty brace block", "", "{\n}", nil},
		{"sbasic if", "sbasic", "if a then\n  b = 1\nelse\n  b = 2\nend if\nc = 3", []Region{{0, 1}, {2, 3}}},
		{"sbasic single-line if", "sbasic", "if a then b = 1\nc = 2", nil},
		{"sbasic loops", "sbasic", "do\n  x = 1\nloop until x\nwhile a\n  b\nwend", []Region{{0, 1}, {3, 4}}},
		{"sbasic for", "sbasic", "for i = 1 to 3\n  print i\nnext i\nfor j = 1 to 2 : print j : next", []Region{{0, 1}}},
		{"sbasic sub and asm", "sbasic", "SUB draw(a)\n  print a\nEND SUB\nasm $c000\n  60\nend asm", []Region{{0, 1}, {3, 4}}},
		{"sbasic label and comments", "sbasic", "main:\n  ' note\n  do\n    x\n  loop\n", []Region{{0, 4}, {2, 3}}},
		{"sbasic nested if in do", "sbasic", "do\n  if a then\n    b\n  end if\nloop", []Region{{0, 3}, {1, 2}}},
		{"sbasic proc and function", "sbasic", "proc p(a)\n  print a\nend proc\nfunction f(x)\n  return x\nEND FUNCTION\nproc = 1", []Region{{0, 1}, {3, 4}}},
		{"sbasic repeat select while", "sbasic", "repeat\n  select case x\n    case 1\n      y\n  end select\nuntil x\nwhile a\n  b\nend while", []Region{{0, 4}, {1, 3}, {2, 3}, {6, 7}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rules := RulesFor(tc.lang)
			got := Regions(src(tc.text), rules)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Regions = %v, want %v", got, tc.want)
			}
			// RegionAt agrees with Regions for every line.
			byStart := map[int]Region{}
			for _, r := range got {
				if _, ok := byStart[r.Start]; !ok {
					byStart[r.Start] = r
				}
			}
			s := src(tc.text)
			for i := range s {
				r, ok := RegionAt(s, rules, i)
				w, wok := byStart[i]
				if ok != wok || ok && r != w {
					t.Errorf("RegionAt(%d) = %v,%v; Regions has %v,%v", i, r, ok, w, wok)
				}
			}
		})
	}
}

func TestFoldable(t *testing.T) {
	s := src("main:\n  lda #0\n\n; c\n  rts\nend:\nnop\n.proc x")
	rules := RulesFor("asm")
	want := []bool{true, false, false, false, false, true, false, true}
	for i, w := range want {
		if got := Foldable(s, rules, i); got != w {
			t.Errorf("Foldable(%d) = %v, want %v", i, got, w)
		}
	}
}

// TestRegionAtMatchesRegionsRandom compares the two entry points on random
// structured text, for every rule set.
func TestRegionAtMatchesRegionsRandom(t *testing.T) {
	frag := []string{"", "x", "  y", "    z", "\tw", "{", "}", "x {", "} else {", "; c",
		".proc p", ".endproc", "!zone a", ".if a", ".else", ".endif", "do", "loop", "if a then", "end if",
		"else", "for i = 1 to 2", "next", "sub f", "end sub", "asm", "end asm", "while a", "wend", "l:"}
	rng := rand.New(rand.NewSource(1))
	for iter := 0; iter < 300; iter++ {
		n := 1 + rng.Intn(40)
		s := make(lines, n)
		for i := range s {
			s[i] = frag[rng.Intn(len(frag))]
		}
		for _, lang := range []string{"asm", "sbasic", "text", ""} {
			rules := RulesFor(lang)
			all := Regions(s, rules)
			first := map[int]Region{}
			for _, r := range all {
				if r.End <= r.Start || r.End >= n {
					t.Fatalf("bad region %v in %q", r, strings.Join(s, "|"))
				}
				if _, ok := first[r.Start]; !ok {
					first[r.Start] = r
				}
			}
			for i := range s {
				r, ok := RegionAt(s, rules, i)
				w, wok := first[i]
				if ok != wok || ok && r != w {
					t.Fatalf("%s: RegionAt(%d) = %v,%v, Regions %v,%v in %q", lang, i, r, ok, w, wok, strings.Join(s, "|"))
				}
			}
		}
	}
}

// TestLinear makes sure a staircase of ever deeper indentation, which a
// naive scan per line turns quadratic, stays cheap.
func TestStaircaseLinear(t *testing.T) {
	const n = 20000
	s := make(lines, n)
	for i := range s {
		s[i] = fmt.Sprintf("%s%d", strings.Repeat(" ", i%200), i)
	}
	if got := Regions(s, Indent); len(got) == 0 {
		t.Fatal("no regions")
	}
}

func BenchmarkRegions(b *testing.B) {
	var sb strings.Builder
	for i := 0; i < 30000; i++ {
		sb.WriteString("label:\n  lda #0\n  sta $d020\n")
	}
	s := src(sb.String())
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Regions(s, RulesFor("asm"))
	}
}
