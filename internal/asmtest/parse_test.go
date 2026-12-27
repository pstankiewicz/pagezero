package asmtest

import (
	"strings"
	"testing"
)

func TestParseFullDirective(t *testing.T) {
	src := "* = $c000\n" +
		"; @test \"adds two bytes\" call add16 a=$10 x=%101 y=7 sp=$f0 c=1 mem[$fb]=$01,$02 limit=5000 expect a=$30 c=0 mem[$fd]=$03 cycles<=40\n" +
		"add16 rts\n"
	tests, errs := Parse("main.asm", src)
	if len(errs) != 0 || len(tests) != 1 {
		t.Fatalf("tests %v errs %v", tests, errs)
	}
	tt := tests[0]
	if tt.File != "main.asm" || tt.Line != 2 || tt.Col != 3 || tt.Name != "adds two bytes" {
		t.Fatalf("place %+v", tt)
	}
	if tt.Call.Label != "add16" || tt.Limit != 5000 {
		t.Fatalf("call %+v limit %d", tt.Call, tt.Limit)
	}
	if len(tt.Setup) != 6 || len(tt.Expect) != 4 {
		t.Fatalf("setup %d expect %d", len(tt.Setup), len(tt.Expect))
	}
	if it := tt.Setup[1]; it.Name != "x" || it.Values[0].Num != 5 {
		t.Fatalf("x %+v", it)
	}
	if it := tt.Setup[5]; it.Kind != KindMem || it.Addr.Num != 0xfb || len(it.Values) != 2 || it.Values[1].Num != 2 {
		t.Fatalf("mem %+v", it)
	}
	if it := tt.Expect[3]; it.Kind != KindCycles || it.Cmp != CmpLe || it.Cycles != 40 {
		t.Fatalf("cycles %+v", it)
	}
}

func TestParseLeadersCRLFAndSpaces(t *testing.T) {
	src := "  ;;; @test \"one\" call $1000\r\n" +
		"\t// @test \"two\" call foo+2 expect a = <buf  x= >buf+1 cycles <= 12 ; a comment\r\n" +
		";@test \"three\" CALL Foo EXPECT A=1 MEM[ $fb ] = 1, 2\r\n"
	tests, errs := Parse("a.s", src)
	if len(errs) != 0 || len(tests) != 3 {
		t.Fatalf("tests %+v errs %+v", tests, errs)
	}
	if tests[0].Call.Num != 0x1000 || tests[0].Name != "one" {
		t.Fatalf("one %+v", tests[0])
	}
	two := tests[1]
	if two.Call.Label != "foo" || two.Call.Num != 2 || len(two.Expect) != 3 {
		t.Fatalf("two %+v", two)
	}
	if v := two.Expect[0].Values[0]; v.Part != Low || v.Label != "buf" {
		t.Fatalf("lo %+v", v)
	}
	if v := two.Expect[1].Values[0]; v.Part != High || v.Num != 1 {
		t.Fatalf("hi %+v", v)
	}
	if it := two.Expect[2]; it.Cycles != 12 || it.Cmp != CmpLe {
		t.Fatalf("cycles %+v", it)
	}
	three := tests[2]
	if three.Call.Label != "Foo" || len(three.Expect) != 2 || len(three.Expect[1].Values) != 2 {
		t.Fatalf("three %+v", three)
	}
}

func TestParseIgnoresWhatIsNoDirective(t *testing.T) {
	src := "; @tests are below\n" +
		" lda #1 ; @test \"after code\" call x\n" +
		"; see @test \"x\" call y\n" +
		"@test \"no comment\" call x\n" +
		"; @testing\n"
	tests, errs := Parse("a.asm", src)
	if len(tests) != 0 || len(errs) != 0 {
		t.Fatalf("tests %+v errs %+v", tests, errs)
	}
}

func TestParseMalformed(t *testing.T) {
	for _, c := range []struct {
		line, code string
	}{
		{`; @test`, ErrName},
		{`; @test call x`, ErrName},
		{`; @test "open call x`, ErrName},
		{`; @test "" call x`, ErrName},
		{`; @test "` + strings.Repeat("n", MaxName+1) + `" call x`, ErrName},
		{`; @test "t" expect a=1`, ErrCall},
		{`; @test "t" a=1`, ErrCall},
		{`; @test "t" call`, ErrCall},
		{`; @test "t" call x call y`, ErrTwice},
		{`; @test "t" call x expect a=1 expect x=1`, ErrTwice},
		{`; @test "t" call x expect`, ErrNoItems},
		{`; @test "t" call x q=1`, ErrItem},
		{`; @test "t" call x a`, ErrItem},
		{`; @test "t" call x mem[$fb]`, ErrItem},
		{`; @test "t" call x a=$100`, ErrValue},
		{`; @test "t" call x a=$zz`, ErrValue},
		{`; @test "t" call x a=99999999999999999999`, ErrValue},
		{`; @test "t" call x c=2`, ErrValue},
		{`; @test "t" call x c=lbl`, ErrValue},
		{`; @test "t" call $10000`, ErrValue},
		{`; @test "t" call <x`, ErrValue},
		{`; @test "t" call x mem[$10000]=1`, ErrValue},
		{`; @test "t" call x mem[$fb]=1,`, ErrValue},
		{`; @test "t" call x mem[$fb]=`, ErrValue},
		{`; @test "t" call x mem[$fb]=1,,2`, ErrValue},
		{`; @test "t" call x mem[$fb]=` + strings.Repeat("1,", MaxBytes) + `1`, ErrBytes},
		{`; @test "t" call x cycles<=4`, ErrPlace},
		{`; @test "t" call x expect limit=4`, ErrPlace},
		{`; @test "t" call x limit=0`, ErrValue},
		{`; @test "t" call x limit=200000000`, ErrValue},
		{`; @test "t" call x expect cycles~4`, ErrItem},
		{`; @test "t" call x expect cycles<=x`, ErrValue},
		{`; @test "t" call x` + strings.Repeat(" a=1", MaxItems+1), ErrTooMany},
		{`; @test "t" call x a=b-c`, ErrValue},
		{`; @test "t" call x a=lbl!`, ErrValue},
	} {
		tests, errs := Parse("m.asm", c.line+"\r\n")
		if len(tests) != 0 || len(errs) != 1 || errs[0].Code != c.code {
			t.Errorf("%q: tests %d errs %+v, want %s", c.line, len(tests), errs, c.code)
			continue
		}
		if errs[0].Line != 1 || errs[0].Col != 3 || errs[0].File != "m.asm" {
			t.Errorf("%q: place %+v", c.line, errs[0])
		}
		if len(errs[0].Arg) > 50 {
			t.Errorf("%q: arg not clipped: %q", c.line, errs[0].Arg)
		}
	}
}

func TestParseLimits(t *testing.T) {
	long := "; @test \"t\" call x" + strings.Repeat(" ", MaxLine) + "\n; @test \"ok\" call y\n"
	tests, errs := Parse("a", long)
	if len(tests) != 1 || len(errs) != 1 || errs[0].Code != ErrLong || errs[0].Line != 1 {
		t.Fatalf("long: tests %d errs %+v", len(tests), errs)
	}
	var b strings.Builder
	for range MaxTests + 5 {
		b.WriteString("; @test \"t\" call x\n")
	}
	tests, errs = Parse("a", b.String())
	if len(tests) != MaxTests || len(errs) != 1 || errs[0].Code != ErrMany || errs[0].Line != MaxTests+1 {
		t.Fatalf("many: tests %d errs %+v", len(tests), errs)
	}
	// a file over MaxFileSize is read up to the limit
	big := strings.Repeat("x\n", MaxFileSize/2) + "; @test \"late\" call x\n"
	if tests, _ := Parse("a", big); len(tests) != 0 {
		t.Fatal("read past MaxFileSize")
	}
}

// A long line of blanks and glue characters, and a huge file of near
// directives, stay cheap: the scanner is linear.
func TestParseIsLinear(t *testing.T) {
	line := "; @test \"t\" call x mem[$fb]=" + strings.Repeat("1, ", 700)[:MaxLine-40] + "\n"
	src := strings.Repeat(line, 1500)
	tests, errs := Parse("a", src)
	if len(tests)+len(errs) != 1500 {
		t.Fatalf("got %d+%d", len(tests), len(errs))
	}
	if toks := tokens(strings.Repeat("= ", 1<<16)); len(toks) != 1 {
		t.Fatalf("tokens %d", len(toks))
	}
}

func TestCollectAcrossFiles(t *testing.T) {
	files := map[string]string{
		"a.asm": strings.Repeat("; @test \"a\" call x\n", MaxTests-1),
		"b.asm": "; @test \"b1\" call x\n; @test \"b2\" call y\n",
		"c.asm": "; @test \"c\" call x\n",
	}
	read := func(f string) (string, bool) { s, ok := files[f]; return s, ok }
	tests, errs := Collect([]string{"a.asm", "a.asm", "missing.asm", "b.asm", "c.asm"}, read)
	if len(tests) != MaxTests || tests[MaxTests-1].Name != "b1" {
		t.Fatalf("tests %d", len(tests))
	}
	if len(errs) != 1 || errs[0].Code != ErrMany || errs[0].File != "b.asm" || errs[0].Line != 2 {
		t.Fatalf("errs %+v", errs)
	}
}

func TestParseValue(t *testing.T) {
	for _, c := range []struct {
		in   string
		ok   bool
		want Value
	}{
		{"$ff", true, Value{Num: 255}},
		{"0x10", true, Value{Num: 16}},
		{"%1010", true, Value{Num: 10}},
		{"-1", true, Value{Num: -1}},
		{"lbl", true, Value{Label: "lbl"}},
		{"@cheap", true, Value{Label: "@cheap"}},
		{".local", true, Value{Label: ".local"}},
		{"scope::name", true, Value{Label: "scope::name"}},
		{"lbl-3", true, Value{Label: "lbl", Num: -3}},
		{"<lbl+$10", true, Value{Label: "lbl", Num: 16, Part: Low}},
		{">$1234", true, Value{Num: 0x1234, Part: High}},
		{"", false, Value{}},
		{"<", false, Value{}},
		{"$", false, Value{}},
		{"1x", false, Value{}},
		{"lbl+", false, Value{}},
		{"lbl+x", false, Value{}},
		{strings.Repeat("a", 65), false, Value{}},
	} {
		v, ok := parseValue(c.in)
		if ok != c.ok {
			t.Errorf("%q: ok %v", c.in, ok)
			continue
		}
		if ok && (v.Num != c.want.Num || v.Label != c.want.Label || v.Part != c.want.Part) {
			t.Errorf("%q: %+v", c.in, v)
		}
	}
}

// ram[...] reads like mem[...], in setup and in expect, and is marked.
func TestParseRAMItems(t *testing.T) {
	tests, errs := Parse("a.asm", `; @test "t" call x ram[$b800]=$12,<buf mem[$fb]=1 expect RAM[ $b800 ] = 1, 2 mem[$fb]=1`+"\n")
	if len(errs) != 0 || len(tests) != 1 {
		t.Fatalf("%+v %+v", tests, errs)
	}
	s, e := tests[0].Setup, tests[0].Expect
	if len(s) != 2 || len(e) != 2 || !s[0].RAM || s[1].RAM || !e[0].RAM || e[1].RAM ||
		s[0].Kind != KindMem || len(s[0].Values) != 2 || len(e[0].Values) != 2 || e[0].Addr.Num != 0xB800 {
		t.Fatalf("items %+v %+v", s, e)
	}
	for _, src := range []string{`ram[$fb]`, `ram[$10000]=1`, `ram[$fb]=`, `ram[$fb]=1,`, `ram[$fb]=256`} {
		if _, errs := Parse("a.asm", `; @test "t" call x `+src+"\n"); len(errs) != 1 {
			t.Errorf("%s: %+v", src, errs)
		}
	}
}
