package mcp

import (
	"strings"
	"testing"
)

// basicImage builds the stored form of lines at base: link, number, body, 0
// and the closing 0 link.
func basicImage(base int, lines ...basicLine) []byte {
	var out []byte
	for _, l := range lines {
		next := base + len(out) + 4 + len(l.Body) + 1
		out = append(out, byte(next), byte(next>>8), byte(l.Num), byte(l.Num>>8))
		out = append(out, l.Body...)
		out = append(out, 0)
	}
	return append(out, 0, 0)
}

func TestParseBasicLines(t *testing.T) {
	img := basicImage(0x0801, basicLine{10, []byte{0x99, 0x22, 0x41, 0x22}}, basicLine{20, []byte{0x80}}, basicLine{63999, nil})
	got, err := parseBasicLines(img, 0x0801, 100)
	if err != nil || len(got) != 3 || got[0].Num != 10 || string(got[0].Body) != "\x99\"A\"" || got[2].Num != 63999 || len(got[2].Body) != 0 {
		t.Fatalf("%v %+v", err, got)
	}
	if got, err := parseBasicLines([]byte{0, 0}, 0x0801, 10); err != nil || len(got) != 0 {
		t.Fatalf("empty %v %v", got, err)
	}
	bad := map[string][]byte{
		"no end":        img[:len(img)-2],
		"empty":         nil,
		"cut":           img[:6],
		"link back":     {0x01, 0x08, 10, 0, 0x80, 0, 0, 0},
		"link self":     {0x05, 0x08, 10, 0, 0x80, 0, 0, 0},
		"link outside":  {0xFF, 0xFF, 10, 0, 0x80, 0, 0, 0},
		"zero mismatch": {0x08, 0x08, 10, 0, 0x80, 0x80, 0x80, 0, 0, 0},
		"zero in body":  {0x0A, 0x08, 10, 0, 0x80, 0, 0x80, 0, 0, 0},
		"order":         append(basicImage(0x0801, basicLine{20, []byte{0x80}})[:7], 0x0c, 0x08, 10, 0, 0x80, 0, 0, 0),
	}
	for name, b := range bad {
		if _, err := parseBasicLines(b, 0x0801, 100); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := parseBasicLines(img, 0x0801, 2); err == nil || !strings.Contains(err.Error(), "more than 2") {
		t.Errorf("max: %v", err)
	}
}

func TestParseTypeText(t *testing.T) {
	got, err := parseTypeText("10 print \"a\"\r\n\n  20 goto 10\n30 end\nVariables:\nfoo = ab\n", 10)
	if err != nil || len(got) != 3 || got[1].Num != 20 || got[1].Text != "20 goto 10" || got[0].Text != "10 print \"a\"" {
		t.Fatalf("%v %+v", err, got)
	}
	for _, bad := range []string{"print 1", "64000 end", "1234567 end", "10 a\nb"} {
		if _, err := parseTypeText(bad, 10); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, err := parseTypeText("1 a\n2 b\n3 c", 2); err == nil {
		t.Error("max lines")
	}
}

func TestParseLineSet(t *testing.T) {
	s, err := parseLineSet("10, 20-30,100-")
	if err != nil {
		t.Fatal(err)
	}
	for n, want := range map[int]bool{10: true, 11: false, 20: true, 30: true, 31: false, 99: false, 100: true, 63999: true} {
		if s.has(n) != want {
			t.Errorf("has(%d) = %v", n, !want)
		}
	}
	for _, bad := range []string{"", ",", "a", "5-2", "10-x", "70000", "-5"} {
		if _, err := parseLineSet(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestCompareTypeIn(t *testing.T) {
	want := []basicLine{{10, []byte{1, 2}}, {20, []byte{3}}, {30, []byte{4}}, {40, []byte{5}}}
	got := []basicLine{{10, []byte{1, 2}}, {20, []byte{9}}, {40, []byte{5}}, {50, []byte{7}}}
	r := compareTypeIn([]int{10, 20, 30, 40}, want, got)
	if r.Matched != 2 || r.NMismatch != 1 || len(r.Mismatches) != 1 || r.Mismatches[0].Line != 20 ||
		r.Mismatches[0].Expected != "03" || r.Mismatches[0].Got != "09" ||
		len(r.Missing) != 1 || r.Missing[0] != 30 || len(r.Extra) != 1 || r.Extra[0] != 50 {
		t.Fatalf("%+v", r)
	}
	long := make([]byte, 300)
	r = compareTypeIn([]int{10}, []basicLine{{10, long}}, []basicLine{{10, nil}})
	if !r.Mismatches[0].Truncated || len(r.Mismatches[0].Expected) != 2*typeInHexBytes {
		t.Fatalf("cap %+v", r.Mismatches[0])
	}
	var many []basicLine
	var nums []int
	for i := 1; i <= 300; i++ {
		many = append(many, basicLine{i, []byte{1}})
		nums = append(nums, i)
	}
	r = compareTypeIn(nums, many, nil)
	if len(r.Missing) != 300 || len(capInts(r.Missing)) != typeInMaxRows {
		t.Fatalf("missing cap")
	}
}
