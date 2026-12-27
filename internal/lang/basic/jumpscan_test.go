package basic

import (
	"reflect"
	"testing"
)

func TestJumpTargets(t *testing.T) {
	body := func(src string) []byte {
		prg, _, _ := Tokenize([]byte("10 "+src+"\n"), Options{})
		return prg[2+4 : len(prg)-3] // load address, link and number; the zero and the end link
	}
	cases := []struct {
		src  string
		want []int
	}{
		{"goto 100", []int{100}},
		{"if a=1 then 200", []int{200}},
		{"if a=1 then goto 200", []int{200}},
		{"on a gosub 10, 20 ,30", []int{10, 20, 30}},
		{"go to 55", []int{55}},
		{"print \"goto 5\"", nil},
		{"rem goto 5", nil},
		{"data goto,5:goto 7", []int{7}},
		{"if a then print 5", nil},
		{"goto", nil},
	}
	for _, tc := range cases {
		got := JumpTargets(body(tc.src))
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: %v, want %v", tc.src, got, tc.want)
		}
	}
}

func TestBackJumpLines(t *testing.T) {
	if BackJumpLines(0) != 1 || BackJumpLines(199) != 200 {
		t.Error("lines")
	}
	if ScanCycles(200) != 200*ScanLineCycles {
		t.Error("cycles")
	}
}
