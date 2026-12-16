package fold

import (
	"fmt"
	"strings"
	"testing"
)

// chain renders the scope chain of a line as "a > b".
func chainOf(list []Scope, line int) string {
	var names []string
	for _, i := range ScopeChain(list, line, nil) {
		names = append(names, list[i].Name)
	}
	return strings.Join(names, " > ")
}

func TestScopeChains(t *testing.T) {
	for _, tc := range []struct {
		name, lang, text string
		line             int
		want             string
	}{
		{"asm global label", "asm", "start:\n  lda #0\n.loop\n  dex\n  rts\nnext:\n  nop\n", 3, "start"},
		{"asm second label", "asm", "start:\n  lda #0\n  rts\nnext:\n  nop\n", 4, "next"},
		{"asm local label is no scope", "asm", "main:\n  nop\n.loop\n  dex\n  bne .loop\n  rts\n", 3, "main"},
		{"asm cheap label is no scope", "asm", "main:\n  nop\n@l\n  dex\n  rts\n", 3, "main"},
		{"asm before first label", "asm", "  nop\nstart:\n  rts\n", 0, ""},
		{"asm proc in label", "asm", ".proc p\nx:\n  nop\n.endproc\n", 2, "p > x"},
		{"64tass proc", "asm", "main .proc\nlda #0\n.pend\nnop", 1, "main"},
		{"macro", "asm", ".macro mymac a\nnop\nnop\n.endm\n", 2, "mymac"},
		{"acme zone", "asm", "!zone init\n  lda #0\n  rts\n", 2, "init"},
		{"acme macro braces", "asm", "!macro m {\nnop\n}\n", 1, "m"},
		{"nested procs", "asm", ".proc a\n.proc b\nnop\n.endproc\nnop\n.endproc", 2, "a > b"},
		{"sbasic proc", "sbasic", "proc draw\n  if a then\n    b = 1\n  end if\nend proc\n", 2, "draw"},
		{"sbasic function", "sbasic", "function sq(x)\n  return x\nend function\n", 1, "sq"},
		{"sbasic sub", "sbasic", "sub foo\n  a = 1\nend sub\nb = 2\n", 3, ""},
		{"basic numbered has none", "basic", "10 print 1\n20 goto 10\n", 1, ""},
		{"comal proc", "comal", "PROC hello\n  PRINT 1\nENDPROC hello\n", 1, "hello"},
		{"comal func in proc", "comal", "PROC a\n  TRAP\n    x\n  ENDTRAP\nENDPROC a\n", 2, "a"},
		{"pascal procedure", "pascal", "procedure Foo(x: integer);\nbegin\n  x := 1;\nend;\n", 2, "Foo"},
		{"rascal procedure", "rascal", "procedure Foo;\nbegin\n  x := 1;\nend;\n", 2, "Foo"},
		{"forth word", "forth", ": square dup * ;\n: cube\n  dup square *\n;\n", 2, "cube"},
		{"logo to", "logo", "to square :n\n  fd :n\nend\n", 1, "square"},
		{"c function", "", "int main(void) {\n  if (a) {\n    b();\n  }\n}\n", 2, "main"},
		{"c function allman", "", "static int f(int a)\n{\n  return a;\n}\n", 2, "f"},
		{"c struct", "", "struct Foo {\n  int a;\n};\n", 1, "Foo"},
		{"c if is no scope", "", "void f() {\n  if (a) {\n    b();\n  }\n}\n", 2, "f"},
		{"prog8 block and sub", "", "main {\n  sub start() {\n    a()\n  }\n}\n", 2, "main > start"},
		{"c method", "", "void Foo::bar(int x) {\n  y();\n}\n", 1, "Foo::bar"},
		{"asm brace if is no scope", "asm", "!if A = 1 {\n  nop\n}\n", 1, ""},
	} {
		list := Scopes(src(tc.text), RulesFor(tc.lang))
		if got := chainOf(list, tc.line); got != tc.want {
			t.Errorf("%s: chain at %d = %q, want %q (scopes %+v)", tc.name, tc.line, got, tc.want, list)
		}
	}
}

func TestScopesHeaders(t *testing.T) {
	list := Scopes(src("static int f(int a)\n{\n  return a;\n}\n"), RulesFor(""))
	if len(list) != 1 || list[0].Start != 0 || list[0].End != 2 {
		t.Fatalf("allman scope header must be the signature line: %+v", list)
	}
}

func TestScopesLinearAndCapped(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 5000; i++ {
		fmt.Fprintf(&b, "label%d:\n  lda #%d\n  rts\n", i, i%256)
	}
	l := src(b.String())
	list := Scopes(l, RulesFor("asm"))
	if len(list) != 5000 {
		t.Fatalf("scopes = %d, want 5000", len(list))
	}
	if got := chainOf(list, 3*4000+1); got != "label4000" {
		t.Fatalf("chain = %q", got)
	}
	if Scopes(make(lines, MaxScopeLines+1), RulesFor("asm")) != nil {
		t.Fatal("a text over the cap has scopes")
	}
}

func TestScopeNames(t *testing.T) {
	long := "a" + strings.Repeat("é", 100)
	list := Scopes(src(long+":\n nop\n"), RulesFor("asm"))
	if len(list) != 1 || len(list[0].Name) > maxName || strings.ContainsRune(list[0].Name, '\uFFFD') {
		t.Fatalf("name not cut at a character: %+v", list)
	}
}

func BenchmarkScopes(b *testing.B) {
	var sb strings.Builder
	for i := 0; i < 4000; i++ {
		fmt.Fprintf(&sb, "label%d:\n  lda #%d\n  sta $d020\n  rts\n", i, i%256)
	}
	l := src(sb.String())
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Scopes(l, RulesFor("asm"))
	}
}
