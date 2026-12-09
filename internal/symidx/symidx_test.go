package symidx

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

type want struct {
	name string
	kind Kind
	line int
}

func check(t *testing.T, in *Info, ws []want) {
	t.Helper()
	if in == nil {
		t.Fatal("no info")
	}
	for _, w := range ws {
		found := false
		for _, s := range in.Syms {
			if s.Name == w.name && s.Kind == w.kind && s.Line == w.line {
				found = true
			}
		}
		if !found {
			t.Errorf("missing %s %q at line %d; have %+v", w.kind, w.name, w.line, in.Syms)
		}
	}
}

func TestScanAsm(t *testing.T) {
	src := "; header\r\nborder = $d020\r\n\t* = $0801\r\nstart\tlda #0\r\n\tsta border\r\nloop:\r\n@local nop\r\n.macro setcol(c) {\r\n}\r\n!macro two {\r\n}\r\n\t.include \"lib/util.asm\"\r\n\t!source \"..\\x.asm\"\r\nl2 .import symbol\r\n\t#import \"k.asm\"\r\n"
	in := Scan("main.asm", []byte(src))
	check(t, in, []want{
		{"border", KindConst, 1}, {"start", KindLabel, 3}, {"loop", KindLabel, 5},
		{"setcol", KindMacro, 7}, {"two", KindMacro, 9},
	})
	for _, s := range in.Syms {
		if s.Name == "@local" || s.Name == "local" {
			t.Errorf("local label listed: %+v", s)
		}
	}
	if got := strings.Join(in.Includes, "|"); got != `lib/util.asm|..\x.asm|k.asm` {
		t.Errorf("includes %q", got)
	}
}

func TestScanBasic(t *testing.T) {
	in := Scan("a.bas", []byte("10 rem title\r\n  20 print \"x\"\r\n30 goto 10\r\nnot a line\r\n0010 end\r\n"))
	check(t, in, []want{{"10", KindLine, 0}, {"20", KindLine, 1}, {"30", KindLine, 2}, {"10", KindLine, 4}})
	if in.Syms[0].Detail != "rem title" {
		t.Errorf("detail %q", in.Syms[0].Detail)
	}
}

func TestScanSBasic(t *testing.T) {
	in := Scan("a.sbas", []byte("include \"lib.sbas\"\nstart:\n  print 1\nsub Draw\nend sub\n"))
	check(t, in, []want{{"start", KindLabel, 1}, {"Draw", KindFunc, 3}})
	if len(in.Includes) != 1 || in.Includes[0] != "lib.sbas" {
		t.Errorf("includes %v", in.Includes)
	}
	in = Scan("b.sbas", []byte("proc Plot(x)\nend proc\nfunction pad$(s$)\nend function\nproc = 1\n"))
	check(t, in, []want{{"Plot", KindFunc, 0}, {"pad$", KindFunc, 2}})
}

const cSrc = `#include "defs.h"
#include <stdio.h>
#define MAXN 40
#define SQ(x) ((x)*(x))
/* int hidden(void) { } */
static int counter = 5;
unsigned char table[4] = { 1, 2, 3, 4 };
struct point { int x; int y; };
typedef struct { int a; } pair_t;
enum color { RED, GREEN };
void prototype(int a);
int add(int a, int b)
{
	if (a) { return "}" ; }
	return a + b;
}
void after(void) { char c = '}'; }
`

func TestScanC(t *testing.T) {
	in := Scan("main.c", []byte(cSrc))
	check(t, in, []want{
		{"MAXN", KindConst, 2}, {"SQ", KindMacro, 3}, {"counter", KindVar, 5}, {"table", KindVar, 6},
		{"point", KindType, 7}, {"pair_t", KindType, 8}, {"color", KindType, 9},
		{"add", KindFunc, 11}, {"after", KindFunc, 16},
	})
	for _, s := range in.Syms {
		if s.Name == "hidden" || s.Name == "prototype" {
			t.Errorf("unexpected %+v", s)
		}
	}
	if len(in.Includes) != 1 || in.Includes[0] != "defs.h" {
		t.Errorf("includes %v", in.Includes)
	}
	h := Scan("x.h", []byte("void prototype(int a);\nextern int g;\n"))
	check(t, h, []want{{"prototype", KindFunc, 0}, {"g", KindVar, 1}})
}

const p8Src = `%import textio
%import mylib
main {
    const ubyte WIDTH = 40
    ubyte counter
    uword[10] @shared buf
    sub start() {
        txt.print("x { y }")   ; sub fake() {
    }
    asmsub fast(ubyte a @A) {
        %asm {{
            sub nothing
        }}
    }
    romsub $ff80 = chrout(ubyte c @A)
}
other {
    inline sub tiny() { }
}
`

func TestScanProg8(t *testing.T) {
	in := Scan("a.p8", []byte(p8Src))
	check(t, in, []want{
		{"main", KindBlock, 2}, {"WIDTH", KindConst, 3}, {"counter", KindVar, 4}, {"buf", KindVar, 5},
		{"start", KindFunc, 6}, {"fast", KindFunc, 9}, {"chrout", KindFunc, 14}, {"other", KindBlock, 16}, {"tiny", KindFunc, 17},
	})
	for _, s := range in.Syms {
		if s.Name == "fake" || s.Name == "nothing" {
			t.Errorf("unexpected %+v", s)
		}
		if s.Name == "start" && s.Detail != "main" {
			t.Errorf("start detail %q", s.Detail)
		}
	}
	if got := strings.Join(in.Includes, ","); got != "textio,mylib" {
		t.Errorf("includes %q", got)
	}
}

func TestScanLimits(t *testing.T) {
	if Scan("x.txt", []byte("a")) != nil {
		t.Error("a text file was scanned")
	}
	if Scan("x.asm", make([]byte, MaxFileBytes+1)) != nil {
		t.Error("a huge file was scanned")
	}
	var b strings.Builder
	for i := 0; i < MaxSymbols+10; i++ {
		fmt.Fprintf(&b, "l%d\n", i)
	}
	in := Scan("x.asm", []byte(b.String()))
	if len(in.Syms) != MaxSymbols || !in.Truncated {
		t.Errorf("got %d symbols, truncated %v", len(in.Syms), in.Truncated)
	}
	// A very long line is skipped, not read.
	in = Scan("x.asm", []byte(strings.Repeat("a", MaxLine+1)+"\nok\n"))
	check(t, in, []want{{"ok", KindLabel, 1}})
}

func TestResolveInclude(t *testing.T) {
	files := map[string]bool{"src/lib/util.asm": true, "defs.h": true, "src/defs.h": true, "mylib.p8": true}
	has := func(rel string) (string, bool) { return rel, files[rel] }
	cases := []struct{ from, name, want string }{
		{"src/main.asm", "lib/util.asm", "src/lib/util.asm"},
		{"src/main.asm", `lib\util.asm`, "src/lib/util.asm"},
		{"src/main.c", "defs.h", "src/defs.h"},
		{"main.c", "defs.h", "defs.h"},
		{"src/main.p8", "mylib", "mylib.p8"},
		{"src/main.asm", "../defs.h", ""},
		{"src/main.asm", "/etc/passwd", ""},
		{"src/main.asm", `C:\x\defs.h`, ""},
		{"src/main.asm", "lib/../../defs.h", ""},
		{"src/main.asm", "", ""},
	}
	for _, c := range cases {
		got, ok := ResolveInclude(c.from, c.name, has)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s %q = %q, %v; want %q", c.from, c.name, got, ok, c.want)
		}
	}
}

func TestScanIsLinear(t *testing.T) {
	gen := map[string]func(n int) string{
		"x.asm": func(n int) string { return strings.Repeat("lab: lda #1 ; c\n!macro m {\n", n) },
		"x.c":   func(n int) string { return strings.Repeat("int f(int a) { if (a) { return 1; } }\n#define A 1\n", n) },
		"x.p8":  func(n int) string { return strings.Repeat("main {\n sub s() {\n }\n}\n", n) },
		"x.bas": func(n int) string { return strings.Repeat("10 print 1\n", n) },
	}
	for name, f := range gen {
		a, b := f(2000), f(32000)
		t0 := time.Now()
		Scan(name, []byte(a[:min(len(a), MaxFileBytes)]))
		small := time.Since(t0)
		t0 = time.Now()
		Scan(name, []byte(b[:min(len(b), MaxFileBytes)]))
		big := time.Since(t0)
		if big > 400*small+50*time.Millisecond {
			t.Errorf("%s: %v for the small input, %v for the big one", name, small, big)
		}
	}
}
