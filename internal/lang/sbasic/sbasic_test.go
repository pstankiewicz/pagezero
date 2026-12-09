// The table tests below are ported from tests/c64_asm/test_sbasic.py of the
// C64 Studio plugin, used under the MIT License, Copyright (c) 2026 Marcin
// Staniszczak and contributors. See THIRD_PARTY_NOTICES.md at the repository
// root.

package sbasic

import (
	"reflect"
	"strings"
	"testing"
)

// listing compiles text and returns the numbered lines; it fails on errors.
func listing(t *testing.T, text string, opts ...func(*Options)) []string {
	t.Helper()
	res, ds := compile(text, opts...)
	if HasErrors(ds) {
		t.Fatalf("errors: %v", ds)
	}
	return strings.Split(strings.TrimSuffix(res.Text, "\n"), "\n")
}

func compile(text string, opts ...func(*Options)) (Result, []Diagnostic) {
	var o Options
	for _, f := range opts {
		f(&o)
	}
	return Compile([]byte(text), o)
}

// problems lists "line: message" of every diagnostic (line 1-based).
func problems(text string, opts ...func(*Options)) []string {
	_, ds := compile(text, opts...)
	var out []string
	for _, d := range ds {
		out = append(out, itoa(d.Line)+": "+d.Message)
	}
	return out
}

func eqLines(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestLabelsAndEveryJump(t *testing.T) {
	text := "start:\n  print 1\nagain:\n  goto start\n  gosub subr\n  if a then again\n" +
		"  on k goto start, again, subr\n  on k gosub subr\n  go to start\n  run start\n" +
		"subr:\n  return\n"
	eqLines(t, listing(t, text), []string{
		"10 print 1",
		"20 goto 10",
		"30 gosub 60:if a then 20",
		"40 on k goto 10,20,60:on k gosub 60:go to 10",
		"50 run 10",
		"60 return",
	})
}

func TestJumpsExact(t *testing.T) {
	text := "top:\nprint 1\ngoto top\nif a then top\non k gosub top, subr\nsubr:\nreturn\n"
	eqLines(t, listing(t, text), []string{
		"10 print 1:goto 10",
		"20 if a then 10",
		"30 on k gosub 10,40",
		"40 return",
	})
	res, _ := compile(text)
	if want := map[string]int{"top": 10, "subr": 40}; !reflect.DeepEqual(res.Labels, want) {
		t.Errorf("labels %v", res.Labels)
	}
	if res.LabelPos["subr"].Line != 6 || res.LabelPos["top"].Line != 1 {
		t.Errorf("label positions %v", res.LabelPos)
	}
	var refs []string
	for _, r := range res.Refs {
		refs = append(refs, r.Label)
	}
	if !reflect.DeepEqual(refs, []string{"top", "top", "top", "subr"}) {
		t.Errorf("refs %v", refs)
	}
}

func TestProblemTable(t *testing.T) {
	for _, c := range []struct {
		name, src, want string // want: prefix of the first problem "line: message"
	}{
		{"unknown label", "goto nowhere\n", "1: there is no label nowhere"},
		{"line number", "goto 100\n", "1: no line numbers in structured BASIC"},
		{"restore number", "restore 5\n", "1: no line numbers in structured BASIC"},
		{"restore unknown", "restore x\n", "1: there is no label x"},
		{"loop alone", "loop\n", "1: LOOP without DO / WHILE"},
		{"if unclosed", "if a then\nprint\n", "1: IF without its end (END IF)"},
		{"label as value", "x = top\ntop:\nend\n", "1: top is a label, not a value"},
		{"do wend", "do\nwend\n", "2: WHILE ends with WEND, DO with LOOP"},
		{"exit outside", "exit do\n", "1: EXIT outside"},
		{"else alone", "else\n", "1: ELSE without IF"},
		{"end if alone", "end if\n", "1: END IF without IF"},
		{"end sub alone", "end sub\n", "1: END SUB without SUB"},
		{"for unclosed", "for i = 1 to 3\nprint i\n", "1: FOR without its end"},
		{"sub unclosed", "sub f()\nprint 1\n", "1: SUB without its end (END SUB)"},
		{"nested sub", "sub f()\nsub g()\nend sub\nend sub\n", "2: a SUB cannot be inside"},
		{"const", "const x = y\n", "1: const NAME = a number or a string"},
		{"const twice", "const x = 1\nconst x = 2\n", "2: const x again"},
		{"hex too big", "poke 1, $10000\n", "1: $10000 is over 65535"},
		{"stray byte", "print 1 \x01\n", "1: '\x01' cannot be used here"},
		{"word in statement", "print do\n", "1: DO cannot be used inside"},
		{"label suffix", "a$:\nend\n", "1: a label cannot end with $"},
		{"call arity", "sub f(a)\nend sub\ncall f(1, 2)\n", "3: f takes 1 arguments, not 2"},
		{"call unknown", "call g(1)\n", "1: there is no sub, proc or function g"},
		{"asm unclosed", "asm\n60\n", "1: ASM without its END ASM"},
		{"asm assembly", "asm\nlda #0\nend asm\n", "1: asm holds assembly"},
		{"asm empty", "asm\nend asm\n", "1: the asm block is empty"},
		{"include no fs", "include \"a.sbas\"\n", "1: include is not available"},
		{"include quotes", "include a.sbas\n", "1: include \"file\" needs"},
	} {
		got := problems(c.src)
		if len(got) == 0 || !strings.HasPrefix(got[0], c.want) {
			t.Errorf("%s: got %q, want prefix %q", c.name, got, c.want)
		}
	}
}

func TestDuplicateLabel(t *testing.T) {
	got := problems("a:\na:\nprint\n")
	found := false
	for _, p := range got {
		found = found || p == "2: label a again (first on line 1)"
	}
	if !found {
		t.Errorf("got %q", got)
	}
}

func TestNames(t *testing.T) {
	text := "score = 1\nscreen = 2\nplayer_name$ = \"x\"\ntotal = score + screen\n" +
		"for i = 1 to 2\nnext i\n"
	lines := listing(t, text)
	res, _ := compile(text)
	if res.Names["i"] != "i" {
		t.Errorf("short names stay: %v", res.Names)
	}
	seen := map[string]bool{}
	for _, n := range []string{"score", "screen", "player_name", "total"} {
		code := res.Names[n]
		if seen[code] || twoLetterKeywords[code] || systemNames[code] {
			t.Errorf("bad or repeated code %q for %s", code, n)
		}
		seen[code] = true
	}
	if res.Names["score"] != "sc" || res.Names["screen"] != "sr" {
		t.Errorf("names %v", res.Names)
	}
	if res.BasicName("player_name$") != res.Names["player_name"]+"$" {
		t.Error("BasicName")
	}
	if long, ok := res.SourceName("sc"); !ok || long != "score" {
		t.Errorf("SourceName %q %v", long, ok)
	}
	if !strings.HasPrefix(lines[0], "10 sc=1:sr=2:") {
		t.Errorf("line %q", lines[0])
	}
	eqLines(t, listing(t, "Score = 1\nPRINT SCORE\n"), []string{"10 sc=1:print sc"})
	if r, _ := compile("fort = 1\nprint fort\n"); !strings.Contains(r.Names["fort"], "fo") {
		t.Errorf("fort -> %q", r.Names["fort"])
	}
}

func TestManyNamesStayUnique(t *testing.T) {
	names := make([]string, 300)
	for k := range names {
		names[k] = "value" + itoa(k)
	}
	m, failed := mapNames(names, nil)
	if len(failed) != 0 {
		t.Fatal("failed")
	}
	seen := map[string]bool{}
	for _, c := range m {
		if seen[c] || len(c) > 2 || !isLetter(c[0]) {
			t.Fatalf("bad code %q", c)
		}
		seen[c] = true
	}
	if len(seen) != 300 {
		t.Fatal(len(seen))
	}
}

func TestTooManyNames(t *testing.T) {
	var sb strings.Builder
	for k := 0; k < 1000; k++ {
		sb.WriteString("longname" + itoa(k) + " = 1\n")
	}
	found := false
	for _, p := range problems(sb.String()) {
		found = found || strings.Contains(p, "too many variables")
	}
	if !found {
		t.Error("no problem for 1000 names")
	}
}

func TestSystemNamesKept(t *testing.T) {
	eqLines(t, listing(t, "t = ti\nprint ti$, st\ntime = 1\n"), []string{"10 t=ti:print ti$,st:tm=1"})
}

func TestConstantsHexAndBinary(t *testing.T) {
	text := "const BORDER = $d020\nconst NAME = \"c64\"\nconst DOWN = -1\n" +
		"poke BORDER, %101\nprint NAME; DOWN\n"
	eqLines(t, listing(t, text), []string{`10 poke 53280,5:print"c64";-1`})
}

func TestCommentsRemAndContinuation(t *testing.T) {
	text := "' a comment\nprint 1 ' after\nrem kept\nprint \"it's\" + \\\n  \"x\"\n"
	eqLines(t, listing(t, text), []string{"10 print 1:rem kept", `20 print"it's"+"x"`})
	eqLines(t, listing(t, text, func(o *Options) { o.StripRem = true }),
		[]string{`10 print 1:print"it's"+"x"`})
	// a name that starts with REM is a name
	eqLines(t, listing(t, "remove = 1\nprint remove\n"), []string{"10 re=1:print re"})
}

func TestDataIsKeptAsWritten(t *testing.T) {
	eqLines(t, listing(t, "data 1, 2, \"a:b\", Hello\nread x\n"), []string{`10 data 1, 2, "a:b", Hello:read x`})
}

func TestPackingRules(t *testing.T) {
	text := "a = 1\nb = 2\nif a then b = 3\nc = 4\ngoto skip\nd = 5\nskip:\ne = 6\nreturn\nf = 7\n"
	eqLines(t, listing(t, text), []string{
		"10 a=1:b=2:if a then b=3",
		"20 c=4:goto 40",
		"30 d=5",
		"40 e=6:return",
		"50 f=7",
	})
	got := listing(t, text, func(o *Options) { o.NoPack = true })[:3]
	eqLines(t, got, []string{"10 a=1", "20 b=2", "30 if a then b=3"})
}

func TestPackingStaysWithin80Characters(t *testing.T) {
	text := strings.Repeat("print \""+strings.Repeat("x", 20)+"\"\n", 10)
	lines := listing(t, text)
	if len(lines) <= 2 {
		t.Fatal("not split")
	}
	for _, l := range lines {
		if len(l) > 80 {
			t.Errorf("line over 80: %q", l)
		}
	}
}

func TestStartAndStep(t *testing.T) {
	eqLines(t, listing(t, "a:\nprint\ngoto a\n", func(o *Options) { o.Start, o.Step = 100, 5 }),
		[]string{"100 print:goto 100"})
	l := listing(t, "print 1\nif a then\nprint 2\nend if\n", func(o *Options) { o.Start, o.Step = 1000, 1 })
	if !strings.HasPrefix(l[0], "1000") {
		t.Error(l[0])
	}
}

func TestTooManyLines(t *testing.T) {
	text := ""
	for k := 0; k < 70; k++ {
		text += "x" + itoa(k) + ":\nprint " + itoa(k) + "\n"
	}
	found := false
	for _, p := range problems(text, func(o *Options) { o.Start, o.Step = 63000, 100 }) {
		found = found || strings.Contains(p, "over 63999")
	}
	if !found {
		t.Error("no overflow error")
	}
}

func TestBlockIfElse(t *testing.T) {
	text := "if a > 1 then\n  print 1\nelseif a = 1 then\n  print 2\nelse\n  print 3\nend if\nprint 4\n"
	eqLines(t, listing(t, text), []string{
		"10 if(a>1)=0 then 30",
		"20 print 1:goto 60",
		"30 if(a=1)=0 then 50",
		"40 print 2:goto 60",
		"50 print 3",
		"60 print 4",
	})
}

func TestNoJumpAfterABranchThatLeaves(t *testing.T) {
	eqLines(t, listing(t, "if a then\n  goto top\nelse\n  print 1\nend if\ntop:\nend\n"),
		[]string{"10 if(a)=0 then 30", "20 goto 40", "30 print 1", "40 end"})
	l := listing(t, "if a then\n  if b then goto top\nelse\n  print 1\nend if\ntop:\nend\n")
	if l[1] != "20 if b then goto 50" || l[2] != "30 goto 50" {
		t.Error(l)
	}
}

func TestBlockIfWithoutElse(t *testing.T) {
	eqLines(t, listing(t, "if x then\n  print 1\nendif\nprint 2\n"),
		[]string{"10 if(x)=0 then 30", "20 print 1", "30 print 2"})
}

func TestLoops(t *testing.T) {
	eqLines(t, listing(t, "i = 0\ndo while i < 3\n  i = i + 1\nloop\nprint i\n"),
		[]string{"10 i=0", "20 if(i<3)=0 then 40", "30 i=i+1:goto 20", "40 print i"})
	eqLines(t, listing(t, "do\n  n = n + 1\nloop until n >= 6\n"), []string{"10 n=n+1:if(n>=6)=0 then 10"})
	eqLines(t, listing(t, "do until k$ <> \"\"\n  get k$\nloop\n"),
		[]string{`10 if k$<>""then 30`, "20 get k$:goto 10", "30 end"})
	eqLines(t, listing(t, "while n > 0\n  n = n - 1\n  if n = 2 then exit while\nwend\n"),
		[]string{"10 if(n>0)=0 then 40", "20 n=n-1:if n=2 then goto 40", "30 goto 10", "40 end"})
	eqLines(t, listing(t, "do\n  exit do\nloop while 1\nprint\n"),
		[]string{"10 goto 30", "20 if 1 then 10", "30 print"})
}

func TestForBlock(t *testing.T) {
	eqLines(t, listing(t, "for i = 1 to 3\n  print i\nend for\nprint 9\n"),
		[]string{"10 for i=1 to 3:print i:next i:print 9"})
	eqLines(t, listing(t, "for i = 1 to 9\n  if i = 3 then exit for\n  print i\nnext i\nprint 9\n"),
		[]string{"10 for i=1 to 9:if i=3 then goto 30", "20 print i:next i", "30 print 9"})
}

func TestSourceMap(t *testing.T) {
	text := "' head\nstart:\n  a = 1\n  b = 2\n\n  if a then\n    print a\n  end if\n  goto start\n"
	res, ds := compile(text)
	if HasErrors(ds) {
		t.Fatal(ds)
	}
	eqLines(t, strings.Split(strings.TrimSpace(res.Text), "\n"),
		[]string{"10 a=1:b=2:if(a)=0 then 30", "20 print a", "30 goto 10"})
	if p, ok := res.SourceOf(20); !ok || p.Line != 7 {
		t.Errorf("SourceOf(20) = %v %v", p, ok)
	}
	if _, ok := res.SourceOf(99); ok {
		t.Error("SourceOf(99)")
	}
	for src, want := range map[int]int{3: 10, 4: 10, 6: 10, 7: 20, 9: 30, 1: 10, 2: 10, 5: 10, 8: 30} {
		if n, ok := res.BasicLine("", src); !ok || n != want {
			t.Errorf("BasicLine(%d) = %d %v, want %d", src, n, ok, want)
		}
	}
	if _, ok := res.BasicLine("", 100); ok {
		t.Error("line past the end")
	}
	gl := res.Lines[0]
	var lines []int
	for _, p := range gl.Parts {
		lines = append(lines, p.Line)
	}
	if !reflect.DeepEqual(lines, []int{3, 4, 6}) {
		t.Errorf("parts %v", lines)
	}
	if got := gl.Text[gl.Parts[1].Start:gl.Parts[1].End]; got != "b=2" {
		t.Errorf("part text %q", got)
	}
}

func TestLongLines(t *testing.T) {
	_, ds := compile("print \"" + strings.Repeat("x", 100) + "\"\n")
	if len(ds) != 1 || ds[0].Code != CodeScreen || ds[0].Line != 1 || ds[0].Severity != Info {
		t.Errorf("%v", ds)
	}
	_, ds = compile("print \"" + strings.Repeat("x", 260) + "\"\n")
	if len(ds) != 1 || ds[0].Code != CodeLong || ds[0].Severity != Warning {
		t.Errorf("%v", ds)
	}
}

func TestUsedBeforeAssigned(t *testing.T) {
	text := "print score\nscore = 1\ninput name$\nprint name$\nfor i = 1 to 2: next i\ndim a(3)\nprint a(1)\n"
	if got := problems(text); !reflect.DeepEqual(got, []string{"1: score is used before it gets a value (it starts as 0)"}) {
		t.Errorf("%q", got)
	}
	if got := problems("def fn sq(x) = x * x\nprint fn sq(2)\n"); len(got) != 0 {
		t.Errorf("%q", got)
	}
}

func TestCRLFAndBOM(t *testing.T) {
	a := listing(t, "\xef\xbb\xbfa:\r\n print 1\r\n goto a\r\n")
	eqLines(t, a, []string{"10 print 1:goto 10"})
	eqLines(t, listing(t, "print 1\rprint 2\n"), []string{"10 print 1:print 2"})
}

func TestSub(t *testing.T) {
	text := "sub plot(x, y, c$)\n  print x; y; c$\nend sub\ncall plot(1, 2, \"a\")\nend\n"
	eqLines(t, listing(t, text), []string{
		"10 goto 30",
		"20 print x;y;c$:return",
		"30 x=1:y=2:c$=\"a\":gosub 20:end",
	})
	// a swapped call must go through temporaries
	text = "sub sw(a, b)\n  print a; b\nend sub\ncall sw(b, a)\n"
	l := listing(t, text)
	if len(l) != 3 || !strings.Contains(l[2], ":a=") || strings.Count(l[2], "=") != 4 {
		t.Errorf("%v", l)
	}
	// a sub right after a terminal statement needs no jump over it
	l = listing(t, "end\nsub f()\n  print 1\nend sub\ncall f()\n")
	if l[0] != "10 end" || !strings.HasPrefix(l[1], "20 print 1") {
		t.Errorf("%v", l)
	}
	l = listing(t, "sub f()\n  if a then exit sub\n  print 1\nend sub\ncall f()\n")
	if !strings.Contains(l[1], "if a then return") {
		t.Errorf("%v", l)
	}
}

func TestRestoreLabel(t *testing.T) {
	text := "read a\nrestore tbl\nread b\nend\ntbl:\ndata 5,6\n"
	l := listing(t, text)
	// DATA is at line 20 after "10 read a:poke 65,X:poke 66,8:read b:end" -> a text length decides
	if len(l) != 2 || !strings.HasPrefix(l[0], "10 read a:poke 65,") || !strings.HasSuffix(l[0], ":read b:end") {
		t.Fatalf("%v", l)
	}
	// 2-byte link + 2-byte number + text + 0 for line 10; the address is stored minus one
	body := strings.TrimPrefix(l[0], "10 ")
	tl, _ := measure(nil, body)
	want := 0x0801 + 5 + tl - 1
	lo, hi := want&0xFF, want>>8
	if !strings.Contains(l[0], "poke 65,"+itoa(lo)+":poke 66,"+itoa(hi)+":") {
		t.Errorf("address %d/%d not in %q", lo, hi, l[0])
	}
}

func TestAsmBlock(t *testing.T) {
	text := "print 1\nasm $c000\n  a9 00 ; lda #0\n  $8d, $20, $d0\n  60\nend asm\nprint 2\n"
	l := listing(t, text)
	if len(l) != 4 {
		t.Fatalf("%v", l)
	}
	if !strings.Contains(l[1], "sys 49152") || !strings.Contains(l[1], "for ") || l[2] != "30 data 169,0,141,32,208,96" {
		t.Errorf("%v", l)
	}
	if l[3] != "40 print 2" {
		t.Errorf("%v", l)
	}
	// the assembler hook
	asmText := "asm $c800\nlda #1\nrts\nend asm\n"
	res, ds := Compile([]byte(asmText), Options{Assemble: func(src []byte, origin int) ([]byte, error) {
		if origin != 0xC800 || !strings.Contains(string(src), "lda #1") {
			t.Errorf("origin %x src %q", origin, src)
		}
		return []byte{0xa9, 1, 0x60}, nil
	}})
	if HasErrors(ds) || !strings.Contains(res.Text, "data 169,1,96") || !strings.Contains(res.Text, "sys 51200") {
		t.Errorf("%v\n%s", ds, res.Text)
	}
	// two blocks follow each other in memory
	res, _ = compile("asm\n60\nend asm\nasm\n60\nend asm\n")
	if !strings.Contains(res.Text, "sys 49152") || !strings.Contains(res.Text, "sys 49153") {
		t.Errorf("%s", res.Text)
	}
}

func TestInclude(t *testing.T) {
	fs := MapFS{
		"src/lib/util.sbas": "util:\n  print \"u\"\n  return\n",
		"src/deep.sbas":     "include \"lib/util.sbas\"\n",
		"src/a.sbas":        "include \"b.sbas\"\n",
		"src/b.sbas":        "include \"a.sbas\"\n",
	}
	res, ds := Compile([]byte("gosub util\ninclude \"lib/util.sbas\"\n"), Options{Path: `src\main.sbas`, FS: fs})
	if HasErrors(ds) {
		t.Fatal(ds)
	}
	eqLines(t, strings.Split(strings.TrimSpace(res.Text), "\n"), []string{`10 gosub 20`, `20 print"u":return`})
	if p, _ := res.SourceOf(20); p.File != "src/lib/util.sbas" || p.Line != 2 {
		t.Errorf("%v", p)
	}
	if !reflect.DeepEqual(res.Files, []string{"src/main.sbas", "src/lib/util.sbas"}) {
		t.Errorf("%v", res.Files)
	}
	if n, ok := res.BasicLine("src/lib/util.sbas", 3); !ok || n != 20 {
		t.Errorf("BasicLine %d %v", n, ok)
	}
	// nested relative paths and a Windows-style absolute path
	_, ds = Compile([]byte("include \"deep.sbas\"\n"), Options{Path: "src/main.sbas", FS: fs})
	if HasErrors(ds) {
		t.Error(ds)
	}
	_, ds = Compile([]byte("include \"C:\\proj\\lib.sbas\"\n"), Options{Path: "src/main.sbas",
		FS: MapFS{"C:/proj/lib.sbas": "print 1\n"}})
	if HasErrors(ds) {
		t.Error(ds)
	}
	// cycle, depth, missing file, errors name the including file
	_, ds = Compile([]byte("include \"a.sbas\"\n"), Options{Path: "src/main.sbas", FS: fs})
	if len(ds) != 1 || !strings.Contains(ds[0].Message, "include cycle") || ds[0].File != "src/b.sbas" {
		t.Errorf("%v", ds)
	}
	_, ds = Compile([]byte("include \"nope.sbas\"\n"), Options{Path: "m.sbas", FS: fs})
	if len(ds) != 1 || !strings.Contains(ds[0].Message, "cannot read") {
		t.Errorf("%v", ds)
	}
	chain := MapFS{}
	for k := 0; k < 30; k++ {
		chain["f"+itoa(k)+".sbas"] = "include \"f" + itoa(k+1) + ".sbas\"\n"
	}
	_, ds = Compile([]byte("include \"f0.sbas\"\n"), Options{Path: "m.sbas", FS: chain})
	if len(ds) != 1 || !strings.Contains(ds[0].Message, "nested deeper") {
		t.Errorf("%v", ds)
	}
}

func TestNormalizePath(t *testing.T) {
	for in, want := range map[string]string{
		`a\b\..\c.sbas`: "a/c.sbas",
		`C:\x\.\y.sbas`: "C:/x/y.sbas",
		"/a//b/":        "/a/b",
		"../x":          "../x",
		"a/../../x":     "../x",
		`\\srv\share\f`: "//srv/share/f",
		"":              "",
		`c:rel\f`:       "c:rel/f",
		"/..":           "/",
		"./a":           "a",
	} {
		if got := NormalizePath(in); got != want {
			t.Errorf("NormalizePath(%q) = %q, want %q", in, got, want)
		}
	}
}
