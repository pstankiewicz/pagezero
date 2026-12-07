package basic

import (
	"strings"
	"testing"
)

func portFindings(src string) []Diagnostic {
	var out []Diagnostic
	for _, d := range Lint([]byte(src)) {
		if d.Code == CodeDialectWord && strings.HasPrefix(d.Key, "bas_port") {
			out = append(out, d)
		}
	}
	return out
}

func TestPortWordsInV2(t *testing.T) {
	cases := []struct {
		src, word, machines, hint string
	}{
		{"10 scnclr\n", "SCNCLR", "BASIC 3.5 and 7.0", "cls"},
		{"10 color 0,1\n", "COLOR", "BASIC 3.5 and 7.0", "color"},
		{"10 do\n20 loop\n", "DO", "BASIC 3.5 and 7.0", "loop"},
		{"10 dopen#1,\"a\"\n", "DOPEN", "BASIC 7.0", "open"},
		{"10 a=joy(1)\n", "JOY", "BASIC 3.5 and 7.0", "joy"},
		{"10 a=xor(1,2)\n", "XOR", "BASIC 7.0", ""},
		{"10 print rlum(1)\n", "RLUM", "BASIC 3.5", ""},
		{"10 if a then else print 1\n", "ELSE", "BASIC 3.5 and 7.0", "else"},
	}
	for _, c := range cases {
		got := portFindings(c.src)
		if len(got) == 0 || got[0].Args[0] != c.word || got[0].Args[1] != c.machines {
			t.Errorf("%q: %v", c.src, got)
			continue
		}
		if c.hint != "" && (got[0].Key != "bas_port_hint" || got[0].Args[2] != c.hint || !strings.Contains(got[0].Message, portHintText[c.hint])) {
			t.Errorf("%q: hint %v", c.src, got[0])
		}
		if c.hint == "" && got[0].Key != "bas_port_word" {
			t.Errorf("%q: %v", c.src, got[0])
		}
	}
	// Not flagged: V2 words, plain variables spelled like a word, text, and
	// the words in a program of their own dialect.
	for _, src := range []string{
		"10 print \"color\"\n", "10 rem do loop\n", "10 data color\n", "10 box=5\n", "10 key=1:doit=2\n",
		"10 poke 53280,1\n", "10 dim box(3)\n",
	} {
		if got := portFindings(src); len(got) != 0 {
			t.Errorf("%q: %v", src, got)
		}
	}
	if got := Lint([]byte("#dialect basic7\n10 dopen#1,\"a\"\n")); len(got) != 0 {
		t.Errorf("own dialect: %v", got)
	}
}

func TestPortWordQuickFix(t *testing.T) {
	src := "10 scnclr\n"
	var fixed bool
	for _, f := range Assist([]byte(src), nil) {
		if f.Key == "bas_port_hint" && len(f.Fixes) == 1 {
			e := f.Fixes[0].Edits[0]
			fixed = src[:e.Start]+e.Text+src[e.End:] == "10 print chr$(147)\n"
		}
	}
	if !fixed {
		t.Error("no quick fix that writes PRINT CHR$(147)")
	}
}
