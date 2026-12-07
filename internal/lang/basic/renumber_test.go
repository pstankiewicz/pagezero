package basic

import (
	"strings"
	"testing"
)

func TestRenumber(t *testing.T) {
	cases := []struct {
		name        string
		src         string
		start, step int
		want        string
	}{
		{"basic", "1 print\n2 goto 1\n", 10, 10, "10 print\n20 goto 10\n"},
		{"gosub and then", "5 gosub 20\n10 if a then 20\n20 return\n", 100, 5,
			"100 gosub 110\n105 if a then 110\n110 return\n"},
		{"on goto list", "1 on x goto 3,2, 1\n2 end\n3 end\n", 10, 10,
			"10 on x goto 30,20, 10\n20 end\n30 end\n"},
		{"on gosub", "1 on y gosub 2,2\n2 return\n", 10, 10, "10 on y gosub 20,20\n20 return\n"},
		{"go to", "1 go to 2\n2 go tO 1\n", 10, 10, "10 go to 20\n20 go tO 10\n"},
		{"run and list", "1 run 2\n2 list 1-2\n3 list -3\n", 10, 10, "10 run 20\n20 list 10-20\n30 list -30\n"},
		{"no space", "1 goto2\n2 goto1\n", 10, 10, "10 goto20\n20 goto10\n"},
		{"strings rem data untouched", "1 print \"goto 2\":rem goto 2\n2 data goto 1:goto 1\n", 10, 10,
			"10 print \"goto 2\":rem goto 2\n20 data goto 1:goto 10\n"},
		{"quote left open", "1 print \"goto 2\n2 goto 1\n", 10, 10, "10 print \"goto 2\n20 goto 10\n"},
		{"keyword inside a name", "1 fortune=1:goto 2\n2 end\n", 10, 10, "10 fortune=1:goto 20\n20 end\n"},
		{"abbreviation", "1 gO 2\n2 end\n", 10, 10, "10 gO 20\n20 end\n"}, // gO is GOTO, as in the ROM
		{"missing target stays", "1 goto 99\n", 10, 10, "10 goto 99\n"},
		{"spacing and case kept", "  1   PRINT  x :  goto   2  \n2 end\n", 100, 1, "  100   PRINT  x :  goto   101  \n101 end\n"},
		{"CRLF kept", "1 goto 2\r\n2 end\r\n", 10, 10, "10 goto 20\r\n20 end\r\n"},
		{"mixed ends and no final", "1 goto 2\r2 end", 10, 10, "10 goto 20\r20 end"},
		{"comments and blank lines kept", "; note goto 1\n\n1 end\n", 10, 10, "; note goto 1\n\n10 end\n"},
		{"widths change", "9 goto 10\n10 goto 9\n", 1000, 1, "1000 goto 1001\n1001 goto 1000\n"},
		{"bare number line", "1\n2 goto 1\n", 10, 10, "10\n20 goto 10\n"},
		{"start zero", "5 goto 5\n", 0, 1, "0 goto 0\n"},
	}
	for _, c := range cases {
		got, err := Renumber([]byte(c.src), c.start, c.step)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if string(got) != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

func TestRenumberErrors(t *testing.T) {
	cases := []struct {
		name        string
		src         string
		start, step int
		want        string
	}{
		{"zero step", "1 end\n", 10, 0, "step"},
		{"negative start", "1 end\n", -1, 10, "start"},
		{"no number", "1 end\nprint\n", 10, 10, "line 2 has no line number"},
		{"duplicate", "1 end\n1 end\n", 10, 10, "repeats"},
		{"order", "2 end\n1 end\n", 10, 10, "does not go up"},
		{"too high", "1 end\n2 end\n3 end\n", 63998, 1, "go past"},
		{"number too high", "64000 end\n", 10, 10, "above"},
		{"sign", "-5 end\n", 10, 10, "above"},
		{"plus sign", "+5 end\n", 10, 10, "sign"},
	}
	for _, c := range cases {
		got, err := Renumber([]byte(c.src), c.start, c.step)
		if err == nil || got != nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %q, %v; want an error with %q", c.name, got, err, c.want)
		}
	}
}

func TestRenumberReport(t *testing.T) {
	out, diags, err := RenumberReport([]byte("1 goto 7\n2 on a goto 2,8\n"), 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "10 goto 7\n20 on a goto 20,8\n" {
		t.Errorf("got %q", out)
	}
	if len(diags) != 2 || diags[0].Line != 0 || diags[0].Col != 7 || diags[0].End != 8 || diags[1].Line != 1 || diags[1].Col != 14 {
		t.Errorf("got %v", diags)
	}
}

// Renumbering twice with the same numbers changes nothing, and the program
// that comes out tokenizes to the same bytes apart from the numbers.
func TestRenumberKeepsProgram(t *testing.T) {
	src := []byte(mustRead(t, "testdata/statements.bas"))
	a, err := Renumber(src, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Renumber(a, 10, 10)
	if err != nil || string(a) != string(b) {
		t.Errorf("not idempotent: %v", err)
	}
	c, err := Renumber(src, 1000, 7)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Renumber(c, 10, 10)
	if err != nil || string(back) != string(a) {
		t.Errorf("round trip differs: %v", err)
	}
}
