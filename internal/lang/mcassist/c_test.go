package mcassist

import (
	"strings"
	"testing"
	"time"
)

func cLines(src, code string) []int { return codesOf(C([]byte(src)), code) }

func TestCVolatile(t *testing.T) {
	cases := []struct {
		name, src string
		want      int
	}{
		{"cast to vic", "void f(void){ *(unsigned char*)0xD020 = 1; }\n", 1},
		{"define", "#define BORDER (*(unsigned char *)0xD020)\n", 1},
		{"volatile", "#define BORDER (*(volatile unsigned char *)0xD020)\n", 0},
		{"ram pointer", "unsigned char *p = (unsigned char*)0xC000;\n", 0},
		{"screen", "unsigned char *p = (unsigned char*)0x0400;\n", 0},
		{"sid pointer", "unsigned char *s = (unsigned char *)0xD400;\n", 1},
		{"plain number", "int x = 0xD020;\n", 0},
		{"comment", "// (unsigned char*)0xD020\n", 0},
	}
	for _, c := range cases {
		if got := len(cLines(c.src, CodeCVolatile)); got != c.want {
			t.Errorf("%s: %d findings, want %d", c.name, got, c.want)
		}
	}
	src := "*(unsigned char*)0xD020 = 1;\n"
	fs := C([]byte(src))
	if got := apply(src, fs[0].Fixes[0]); got != "*(volatile unsigned char*)0xD020 = 1;\n" {
		t.Fatal(got)
	}
}

func TestCWrite(t *testing.T) {
	cases := []struct {
		name, src string
		want      int
	}{
		{"collision register", "void f(void){ *(volatile unsigned char*)0xD01E = 0; }\n", 1},
		{"poke", "POKE(0xD41B, 1);\n", 1},
		{"border", "*(volatile unsigned char*)0xD020 = 0;\n", 0},
		{"comparison", "if (*(volatile unsigned char*)0xD01E == 0) {}\n", 0},
	}
	for _, c := range cases {
		if got := len(cLines(c.src, CodeCWrite)); got != c.want {
			t.Errorf("%s: %d findings, want %d", c.name, got, c.want)
		}
	}
}

func TestCLocal(t *testing.T) {
	cases := []struct {
		name, src string
		want      int
	}{
		{"big char array", "void f(void) {\n  char buf[512];\n}\n", 1},
		{"int array", "void f(void) {\n  int t[200];\n}\n", 1},
		{"small", "void f(void) {\n  char buf[100];\n}\n", 0},
		{"static", "void f(void) {\n  static char buf[512];\n}\n", 0},
		{"global", "char buf[512];\n", 0},
		{"in a block", "void f(void) {\n  if (1) {\n    unsigned char b[300];\n  }\n}\n", 1},
		{"struct member", "struct s {\n  char b[512];\n};\n", 0},
		{"two dimensions", "void f(void) {\n  char m[16][16];\n}\n", 1},
	}
	for _, c := range cases {
		if got := len(cLines(c.src, CodeCLocal)); got != c.want {
			t.Errorf("%s: %d findings, want %d", c.name, got, c.want)
		}
	}
	src := "void f(void) {\n  char buf[512];\n}\n"
	fs := C([]byte(src))
	if got := apply(src, fs[0].Fixes[0]); !strings.Contains(got, "  static char buf[512];") {
		t.Fatal(got)
	}
}

func TestCLoop(t *testing.T) {
	cases := []struct {
		name, src string
		want      int
	}{
		{"int", "void f(void){ for (int i = 0; i < 40; i++) {} }\n", 1},
		{"unsigned int", "void f(void){ for (unsigned int i = 0; i < 200; ++i) {} }\n", 1},
		{"le", "void f(void){ for (int i = 0; i <= 254; i++) {} }\n", 1},
		{"le 255 would not end", "void f(void){ for (int i = 0; i <= 255; i++) {} }\n", 0},
		{"over 255", "void f(void){ for (int i = 0; i < 1000; i++) {} }\n", 0},
		{"already a byte", "void f(void){ for (unsigned char i = 0; i < 40; i++) {} }\n", 0},
		{"variable bound", "void f(int n){ for (int i = 0; i < n; i++) {} }\n", 0},
	}
	for _, c := range cases {
		if got := len(cLines(c.src, CodeCLoop)); got != c.want {
			t.Errorf("%s: %d findings, want %d", c.name, got, c.want)
		}
	}
	src := "for (int i = 0; i < 40; i++) {}\n"
	fs := C([]byte(src))
	if got := apply(src, fs[0].Fixes[0]); got != "for (unsigned char i = 0; i < 40; i++) {}\n" {
		t.Fatal(got)
	}
}

func TestCLinear(t *testing.T) {
	took := func(n int) time.Duration {
		src := []byte(strings.Repeat("void f(void) { char b[300]; *(unsigned char*)0xD020 = 1; for (int i = 0; i < 9; i++) {} }\n", n))
		best := time.Duration(1 << 62)
		for range 2 {
			s := time.Now()
			C(src)
			best = min(best, time.Since(s))
		}
		return best
	}
	small, big := took(1500), took(6000)
	if big > 10*small+50*time.Millisecond {
		t.Fatalf("1500 took %v, 6000 took %v", small, big)
	}
}
