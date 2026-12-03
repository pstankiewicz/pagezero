package source

// The pathological-input cases are ported from the C64 Studio plugin for
// Untitled 3000 (tests/c64_asm/test_regex_speed.py and the pathological case
// of tests/c64_asm/test_gfx.py), which is licensed under the MIT License,
// Copyright (c) 2026 Marcin Staniszczak and contributors. The plugin tested
// that no regular expression is slow; PageZero has none, so the tests prove
// that the hand-written scanners are linear on the same inputs.

import (
	"strings"
	"testing"
	"time"
)

const (
	speedN     = 20000
	speedLimit = 1500 * time.Millisecond
)

var speedFillers = []string{"\n", " ", "\t", " \t\n", "\r\n", "a", "a ", "a\n", "1", "[", "a[", "(", "( ", `"`,
	`"\`, `\`, ".", "a.", "a .", ":", "*", "x(1) ", "a=", ",", "@", "$", "%", "0x", "lda ", " jmp ", "/*",
	" * ", "-", "+", "#", "!", "!byte ", ".byte $", "dc.b ", "data ", "{", "}", "';", "//", ";"}

var speedPrefixes = []string{"", "x", "x =", "* =", ".proc", ".segment ", `  .dbg line, "`, "; ** Source: ",
	"Error: ", "#define X ", "#include <", "struct s {", "unsigned char x", "a:1:2: error: ", "lda ",
	"!byte ", "  jeq ", "_f:", ".byte ", "dc.b ", "10 data ", "unsigned char x[] = {", "!binary \"", ".incbin ", "font:", "!byte 1,"}

func speedInputs() []string {
	var in []string
	for _, f := range speedFillers {
		in = append(in, strings.Repeat(f, speedN/len(f)))
	}
	for _, p := range speedPrefixes[1:] {
		for _, f := range []string{" ", "\t", "\n", "a", "x(1) ", ",", "/*", "1,"} {
			in = append(in, p+strings.Repeat(f, speedN/len(f)))
		}
	}
	for _, p := range speedPrefixes {
		for _, f := range []string{" ", "a", "\n", ","} {
			in = append(in, p+strings.Repeat(f, speedN/len(f)/2)+"x"+strings.Repeat(f, speedN/len(f)/2)+"!")
		}
	}
	return in
}

func touchAll(text string, pos int) {
	for _, d := range []Dialect{ACME, KickAss, DASM, C, BASIC} {
		if b, err := Find(text, pos, d); err == nil {
			for i := range b.Segments {
				// a rewrite of what was found must stay as quick as the scan
				_, _ = b.Segments[i].Rewrite(b.Segments[i].Values, RewriteOptions{})
				_, _ = b.Segments[i].Rewrite(append(append([]byte{}, b.Segments[i].Values...), 1, 2, 3), RewriteOptions{})
			}
		}
	}
	GuessDialect(text)
	DialectFor("a.asm", text)
	FindBinaryRefs(text)
	UniqueName(text, "charset")
}

func TestPathologicalInputsAreFast(t *testing.T) {
	for _, text := range speedInputs() {
		for _, pos := range []int{0, len(text) / 2, len(text)} {
			start := time.Now()
			touchAll(text, pos)
			if took := time.Since(start); took > speedLimit {
				t.Fatalf("%v on %.40q (caret %d)", took, text, pos)
			}
		}
	}
}

func TestBigPathologicalInputsAreLinear(t *testing.T) {
	const mb = 1 << 20
	big := map[string]string{
		"1 MB line of commas":      "!byte " + strings.Repeat(",", mb),
		"1 MB line of values":      "        !byte $01" + strings.Repeat(",$01", mb/4),
		"1 MB line of one word":    strings.Repeat("a", mb),
		"1 MB comment":             strings.Repeat(";", mb),
		"1 MB of line breaks":      strings.Repeat("\n", mb),
		"1 MB of blanks and lines": strings.Repeat(" \n", mb/2),
		"5000 data lines":          strings.Repeat("        !byte 1,2,3,4,5,6,7,8\n", 5000),
		"many labels":              strings.Repeat("a:\n", mb/3),
		"deeply nested comments":   "x[] = {" + strings.Repeat("/*", mb/2),
		"nested comments closed":   "unsigned char x[] = {" + strings.Repeat("/* ", mb/3) + strings.Repeat("*/", 3) + "1};",
		"unclosed braces":          strings.Repeat("{", mb),
		"C commas":                 "char x[] = {" + strings.Repeat("1,", 60000) + "}",
		"C array of 1 MB":          "char x[] = {" + strings.Repeat("0x01, ", mb/6) + "};",
		"C line comments":          "char x[] = {" + strings.Repeat("// c\n", mb/5) + "1};",
		"BASIC long line":          "10 data " + strings.Repeat("1,", mb/2),
		"BASIC many lines":         strings.Repeat("10 data 1,2,3\n", 60000),
		"binary refs":              strings.Repeat("!binary \"a\"\n", mb/12),
		"quotes":                   strings.Repeat("\"", mb),
		"declaration head":         strings.Repeat("a;", mb/2) + "x[] = {1};",
	}
	for name, text := range big {
		for _, pos := range []int{0, len(text) / 2, len(text)} {
			start := time.Now()
			touchAll(text, pos)
			// a quadratic scan of 1 MB takes minutes; 5 s leaves room for slow machines
			if took := time.Since(start); took > 5*time.Second {
				t.Fatalf("%s: %v (caret %d)", name, took, pos)
			}
		}
	}
}

func TestLongRunOfBlankLinesIsQuick(t *testing.T) {
	for _, blank := range []string{strings.Repeat("\n", speedN), strings.Repeat(" \n", speedN/2), strings.Repeat("\t\r\n", speedN/3)} {
		start := time.Now()
		for _, d := range []Dialect{ACME, C, BASIC} {
			if _, err := Find(blank, len(blank)/2, d); err == nil && d == C {
				t.Error("blank lines are no data")
			}
		}
		if GuessDialect(blank) != ACME || time.Since(start) > speedLimit {
			t.Fatal("slow or wrong")
		}
	}
}
