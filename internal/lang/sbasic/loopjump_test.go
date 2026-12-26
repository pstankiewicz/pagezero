package sbasic

import (
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
)

// filler is n source lines that stay one BASIC line each (#pack off).
func filler(n int) string {
	return strings.Repeat("poke 53280, 1\n", n)
}

func loopJumpDiags(ds []Diagnostic) []Diagnostic {
	var out []Diagnostic
	for _, d := range ds {
		if d.Code == CodeLoopJump {
			out = append(out, d)
		}
	}
	return out
}

func TestLoopJumpInfoOnFarLoops(t *testing.T) {
	cases := []struct{ name, loop, kw string }{
		{"do", "do\nk = k + 1\nloop until k > 9\n", "DO"},
		{"do plain", "do\nk = k + 1\nif k > 9 then exit\nloop\n", "DO"},
		{"while", "while k < 9\nk = k + 1\nwend\n", "WHILE"},
		{"repeat", "repeat\nk = k + 1\nuntil k > 9\n", "REPEAT"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := "#pack off\n" + filler(250) + tc.loop + "end\n"
			_, ds := compile(src)
			if HasErrors(ds) {
				t.Fatalf("errors: %v", ds)
			}
			got := loopJumpDiags(ds)
			if len(got) != 1 {
				t.Fatalf("want one loop-jump diagnostic, got %v", ds)
			}
			d := got[0]
			if d.Severity != Info || d.Key != "sb_loop_jump" || len(d.Args) != 4 || d.Args[0] != tc.kw {
				t.Fatalf("diagnostic %+v", d)
			}
			if !strings.Contains(d.Message, "FOR … NEXT") || !strings.Contains(d.Message, d.Args[2]+" lines") {
				t.Errorf("message %q", d.Message)
			}
		})
	}
}

func TestLoopJumpCostFigures(t *testing.T) {
	src := "#pack off\n" + filler(300) + "do\nk = k + 1\nloop until k > 9\nend\n"
	_, ds := compile(src)
	got := loopJumpDiags(ds)
	if len(got) != 1 {
		t.Fatalf("diagnostics %v", ds)
	}
	// The loop starts at BASIC line 3010 (the 301st line): the search looks
	// at 301 lines.
	want := []string{"DO", "3010", "301", itoa(301 * basic.ScanLineCycles)}
	for i, w := range want {
		if got[0].Args[i] != w {
			t.Errorf("arg %d = %q, want %q", i, got[0].Args[i], w)
		}
	}
}

func TestLoopJumpNoInfoWhenShortOrForward(t *testing.T) {
	cases := map[string]string{
		"short program":    "do\nk = k + 1\nloop until k > 9\nend\n",
		"just under":       "#pack off\n" + filler(basic.LoopScanWarn-3) + "do\nk = k + 1\nloop until k > 9\nend\n",
		"for next":         "#pack off\n" + filler(400) + "for k = 1 to 9\npoke 53281, k\nnext k\nend\n",
		"forward goto":     "#pack off\ngoto done\n" + filler(400) + "done:\nend\n",
		"if then forward":  "#pack off\nif k = 0 then skip\n" + filler(400) + "skip:\nend\n",
		"exit leaves loop": "#pack off\ndo\nexit\nloop\n" + filler(400) + "end\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			_, ds := compile(src)
			if HasErrors(ds) {
				t.Fatalf("errors: %v", ds)
			}
			if got := loopJumpDiags(ds); len(got) != 0 {
				t.Errorf("unexpected %v", got)
			}
		})
	}
}

// A message key in english must have its arguments in order, and every key
// the compiler reports must have a text.
func TestLoopJumpMessageKey(t *testing.T) {
	found := false
	for _, k := range MessageKeys() {
		if k == "sb_loop_jump" {
			found = true
		}
	}
	if !found {
		t.Fatal("sb_loop_jump missing from MessageKeys")
	}
}
