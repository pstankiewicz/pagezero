package sbasic

import (
	"bytes"
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
	"pagezero/internal/syntax"
)

func compileDialect(t *testing.T, src string, d *basic.Dialect) (Result, []byte) {
	t.Helper()
	res, diags := Compile([]byte(src), Options{Path: "main.sbas", Dialect: d})
	if HasErrors(diags) {
		t.Fatalf("%v", diags)
	}
	prg, _, tdiags := basic.Tokenize([]byte(res.Text), basic.Options{Dialect: res.Dialect})
	if prg == nil || basic.HasErrors(tdiags) {
		t.Fatalf("%s\n%v", res.Text, tdiags)
	}
	return res, prg
}

func TestSimonsWordsInStructuredBASIC(t *testing.T) {
	src := "hires 0,1\nplot 160,100,1\nstart:\n  on error goto handler\n  colour 1,2\n  goto start\nhandler:\n  end proc\n"
	res, prg := compileDialect(t, src, basic.Simons)
	if res.Dialect != basic.Simons {
		t.Fatalf("dialect %v", res.Dialect)
	}
	// "hires" and "plot" are single tokens ($64 $01, $64 $02); "on error" is $64 $43
	for _, want := range [][]byte{{0x64, 0x01}, {0x64, 0x02}, {0x64, 0x43}, {0x64, 0x1a}, {0x64, 0x34}} {
		if !bytes.Contains(prg, want) {
			t.Errorf("no % x in % x\n%s", want, prg, res.Text)
		}
	}
	if !strings.Contains(res.Text, "on error goto") || !strings.Contains(res.Text, "end proc") {
		t.Errorf("listing:\n%s", res.Text)
	}
}

func TestDirectiveInStructuredBASIC(t *testing.T) {
	src := "' a program\n#dialect tsb\ncls\nd!poke 53280,0\nmob off 1\n"
	res, prg := compileDialect(t, src, nil)
	if res.Dialect != basic.TSB {
		t.Fatalf("dialect %v", res.Dialect)
	}
	for _, want := range [][]byte{{0x64, 0x3c}, {0x64, 0x54, 0x97}} { // CLS, D! then POKE
		if !bytes.Contains(prg, want) {
			t.Errorf("no % x in % x\n%s", want, prg, res.Text)
		}
	}
	if strings.Contains(res.Text, "#dialect") {
		t.Errorf("the directive is in the listing: %s", res.Text)
	}
	// An unknown name is an error, a late one a warning.
	_, diags := Compile([]byte("#dialect pascal\nprint 1\n"), Options{Path: "m.sbas"})
	if len(diags) != 1 || diags[0].Code != CodeDialect || diags[0].Severity != Error || diags[0].Line != 1 {
		t.Errorf("unknown: %v", diags)
	}
	_, diags = Compile([]byte("print 1\n#dialect simons\n"), Options{Path: "m.sbas"})
	if len(diags) != 1 || diags[0].Code != CodeDialect || diags[0].Severity != Warning {
		t.Errorf("late: %v", diags)
	}
}

func TestV2StaysV2(t *testing.T) {
	// Without a dialect "hires" is a variable, as before.
	res, _ := Compile([]byte("hires = 1\nprint hires\n"), Options{Path: "m.sbas"})
	if !strings.Contains(res.Text, "hi=1") || res.Dialect != basic.V2 {
		t.Errorf("%q %v", res.Text, res.Dialect)
	}
}

// Words that structured BASIC owns are not dialect words in .sbas.
func TestStructuredWordsWinOverDialectWords(t *testing.T) {
	src := "do\n  x = x + 1\nloop until x > 3\nprint x\n"
	res, diags := Compile([]byte(src), Options{Path: "m.sbas", Dialect: basic.TSB})
	if HasErrors(diags) {
		t.Fatalf("%v", diags)
	}
	if strings.Contains(res.Text, "loop") || strings.Contains(res.Text, " do") {
		t.Errorf("not lowered:\n%s", res.Text)
	}
	if DialectWordUsable("loop") || DialectWordUsable("end loop") || !DialectWordUsable("hires") || !DialectWordUsable("on error") {
		t.Error("DialectWordUsable")
	}
}

func TestVariableNamesAvoidDialectWords(t *testing.T) {
	// A long variable name is shortened to two letters, and never to a keyword.
	src := "docount = 1\nprint docount\n"
	res, diags := Compile([]byte(src), Options{Path: "m.sbas", Dialect: basic.TSB})
	if HasErrors(diags) {
		t.Fatal(diags)
	}
	if short := res.BasicName("docount"); short == "do" {
		t.Errorf("variable named %q", short)
	}
}

func TestDialectLineLengthCountsTwoByteTokens(t *testing.T) {
	// A dialect word is two bytes tokenized but its spelled length when listed.
	tl, listed := measure(basic.Simons, "hires 0,1")
	if tl != len("hires 0,1")-len("hires")+2 || listed != len("hires 0,1") {
		t.Errorf("tokenized %d listed %d", tl, listed)
	}
	tl, listed = measure(nil, "hires 0,1")
	if tl != len("hires 0,1") || listed != len("hires 0,1") {
		t.Errorf("V2: %d %d", tl, listed)
	}
}

func TestDialectLexerAndScan(t *testing.T) {
	toks := ScanLineDialect("on error goto handler", basic.Simons)
	if len(toks) == 0 || toks[0].Kind != TokKeyword || toks[0].Text != "on error" || toks[0].End != len("on error") {
		t.Errorf("%+v", toks)
	}
	if toks := ScanLine("on error goto handler"); toks[0].Text != "on" {
		t.Errorf("V2: %+v", toks)
	}
	lx := Lexer{}
	_, st := lx.Lex([]byte("#dialect simons"), 0, nil)
	if st == 0 {
		t.Fatal("the directive does not set the state")
	}
	out, st2 := lx.Lex([]byte("hires 0,1"), st, nil)
	if st2 != st || len(out) == 0 || out[0].Kind != syntax.Keyword || out[0].End != 5 {
		t.Errorf("hires after the directive: %+v", out)
	}
	// the dialect survives an asm block
	_, st = lx.Lex([]byte("asm"), st, nil)
	_, st = lx.Lex([]byte("end asm"), st, nil)
	out, _ = lx.Lex([]byte("hires 0,1"), st, nil)
	if len(out) == 0 || out[0].Kind != syntax.Keyword || out[0].End != 5 {
		t.Errorf("after asm: %+v", out)
	}
}
