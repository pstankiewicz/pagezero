package basic

// Cases ported from test_line_number_checks (the target check),
// test_same_variable_and_keywords_in_names, test_capitals_are_no_keywords and
// test_long_input_is_linear of tests/c64_asm/test_basic.py of the c64_asm
// plugin of C64 Studio for Untitled 3000 (MIT License, Copyright (c) 2026
// Marcin Staniszczak and contributors).

import (
	"strings"
	"testing"
	"time"
)

func lintCodes(src string) []string {
	var out []string
	for _, d := range Lint([]byte(src)) {
		out = append(out, d.Code)
	}
	return out
}

func TestLintTargets(t *testing.T) {
	got := Lint([]byte("10 goto 30\n20 gosub 10\n"))
	if len(got) != 1 || got[0].Code != CodeTarget || got[0].Line != 0 || got[0].Col != 8 || got[0].End != 10 {
		t.Fatalf("%v", got)
	}
	if got[0].Message != "there is no line 30" {
		t.Errorf("message %q", got[0].Message)
	}
	if c := lintCodes("10 print \"goto 5\":rem goto 6\n20 on k gosub 10,20\n"); len(c) != 0 {
		t.Errorf("targets in a string or a REM, or lines that exist: %v", c)
	}
	// the line a target names may come after the reference
	if c := lintCodes("10 goto 20\n20 end\n"); len(c) != 0 {
		t.Errorf("forward target: %v", c)
	}
	// CRLF and bare CR give the same lines
	if got := Lint([]byte("10 goto 30\r\n20 end\r\n")); len(got) != 1 || got[0].Line != 0 {
		t.Errorf("CRLF: %v", got)
	}
}

func TestLintSameVariable(t *testing.T) {
	var same []Diagnostic
	for _, d := range Lint([]byte("10 score=1:scale=2:sc$=\"\"\n")) {
		if d.Code == CodeSameVariable {
			same = append(same, d)
		}
	}
	if len(same) != 2 || !strings.Contains(same[0].Message, "same variable SC") {
		t.Fatalf("%v", same)
	}
	// SCORE reads as SC OR E, so the names that meet at SC are SC and SCALE
	if !strings.HasPrefix(same[0].Message, "SC and SCALE") && !strings.HasPrefix(same[0].Message, "SCALE and SC") {
		t.Errorf("message %q", same[0].Message)
	}
	// arrays are told apart from variables, a function name is no variable
	if c := lintCodes("10 a1=1:a(1)=2\n20 def fn ab(x)=x\n"); len(c) != 0 {
		t.Errorf("%v", c)
	}
}

func TestLintKeywordsInNames(t *testing.T) {
	if c := lintCodes("10 a=total\n"); len(c) != 1 || c[0] != CodeKeywordName {
		t.Errorf("a=total: %v", c)
	}
	text := "10 done=1:x=fort+1:fort=1\n20 fori=1to10:next:ifathen10:printa:printtab(5)\n"
	var words []string
	var first Diagnostic
	for _, d := range Lint([]byte(text)) {
		if d.Code == CodeKeywordName {
			if first.Message == "" {
				first = d
			}
			line := strings.Split(text, "\n")[d.Line]
			words = append(words, line[d.Col:d.End])
		}
	}
	if strings.Join(words, ",") != "done,fort,fort" {
		t.Errorf("words %v (all: %v)", words, Lint([]byte(text)))
	}
	if !strings.Contains(first.Message, "DONE reads as D ON E") {
		t.Errorf("message %q", first.Message)
	}
}

func TestLintCapitals(t *testing.T) {
	got := Lint([]byte("10 PRINT \"HELLO\"\n"))
	if len(got) != 1 || got[0].Code != CodeCapitals || got[0].Col != 3 || got[0].End != 8 {
		t.Errorf("%v", got)
	}
	if c := lintCodes("10 print \"HELLO\":rem PRINT\n"); len(c) != 0 {
		t.Errorf("capitals in a string or a REM: %v", c)
	}
}

func TestLintLongInputIsLinear(t *testing.T) {
	text := "10 " + strings.Repeat("a", 200000) + "\n20 \"" + strings.Repeat("{", 100000) + "\n" +
		"30 " + strings.Repeat("abc:", 50000) + "\n40 " + strings.Repeat("fort ", 40000) + "\n" +
		"50 " + strings.Repeat("goto 1,", 30000) + "\n"
	start := time.Now()
	Lint([]byte(text))
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %s", d)
	}
}
