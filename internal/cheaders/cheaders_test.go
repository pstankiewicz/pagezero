package cheaders

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The header texts are ported from tests/c64_asm/test_cheaders.py of the C64
// Studio plugin (MIT).
const machineH = `#ifndef _MACHINE_H
#define _MACHINE_H

/* Colours */
#define COLOR_BLACK   0x00
#define COLOR_BLUE    0x06            /* the default border */
#define COLOR_NAVY    COLOR_BLUE
#define SCREEN_RAM    ((unsigned char*)0x0400)
#define CHIP          (*(struct __chip*)0xD000)
#define TWICE(x)      ((x) * 2)

#include <_chip.h>

#endif
`

const chipH = `struct __chip {
    union {
        struct {
            unsigned char   a_x;            /* A, X position */
            unsigned char   a_y;            /* A, Y position */
        };
        struct {
            unsigned char   x;              /* X position */
            unsigned char   y;              /* Y position */
        } pos[2];
    };
    unsigned char           ctrl;           /* Control register */
    unsigned int            timer;          /* A 16-bit timer */
    unsigned char           colors[4];      /* Colours */
    unsigned char*          ptr;            /* A pointer */
    unsigned char           last;           /* The last one */
};
`

const ioH = `void __fastcall__ say (const char* s);
/* Print a string
** at the cursor.
*/

unsigned char __fastcall__ pick (unsigned char a,
                                 unsigned char b);
/* Choose one */

/* A heading, not a comment for wait() */
void wait (void);

int printf (const char* format, ...);

typedef void (*handler) (void);
void (*callback) (void);
#define say(s) _say(s)
`

type hdr struct{ name, text string }

func indexOf(hs ...hdr) *Index {
	x := NewIndex()
	sizes := map[string]int{}
	for _, h := range hs {
		ParseHeader(h.text, h.name, x, sizes)
	}
	return x
}

func TestPrototypesAndTheirComments(t *testing.T) {
	x := indexOf(hdr{"io.h", ioH})
	say, ok := x.Lookup("say")
	if !ok || say.Kind != KindFunction { // the prototype wins over the macro
		t.Fatalf("say: %+v", say)
	}
	if say.Signature != "void __fastcall__ say (const char* s);" {
		t.Errorf("signature %q", say.Signature)
	}
	if say.Doc != "Print a string at the cursor." || say.Header != "io.h" {
		t.Errorf("doc %q header %q", say.Doc, say.Header)
	}
	pick, ok := x.Lookup("pick")
	if !ok || !strings.HasPrefix(pick.Signature, "unsigned char __fastcall__ pick (") || pick.Doc != "Choose one" {
		t.Errorf("pick: %+v", pick)
	}
	if wait, ok := x.Lookup("wait"); !ok || wait.Doc != "" { // a comment above is a heading
		t.Errorf("wait: %+v", wait)
	}
	if _, ok := x.Lookup("printf"); !ok {
		t.Error("printf missing")
	}
	for _, n := range []string{"handler", "callback"} {
		if _, ok := x.Lookup(n); ok {
			t.Errorf("%s indexed", n)
		}
	}
}

func TestMacrosAndValues(t *testing.T) {
	x := indexOf(hdr{"machine.h", machineH}, hdr{"_chip.h", chipH})
	blue, ok := x.Lookup("COLOR_BLUE")
	if !ok || !blue.HasValue || blue.Value != 6 || blue.Doc != "the default border" {
		t.Errorf("COLOR_BLUE: %+v", blue)
	}
	if e, _ := x.Lookup("COLOR_BLACK"); !e.HasValue || e.Value != 0 {
		t.Errorf("COLOR_BLACK: %+v", e)
	}
	if e, _ := x.Lookup("SCREEN_RAM"); !e.HasValue || e.Value != 0x0400 {
		t.Errorf("SCREEN_RAM: %+v", e)
	}
	if e, _ := x.Lookup("TWICE"); e.Signature != "#define TWICE(x) ((x) * 2)" || e.HasValue {
		t.Errorf("TWICE: %+v", e)
	}
	if _, ok := x.Lookup("_MACHINE_H"); ok {
		t.Error("include guard indexed")
	}
	if want := map[string]Base{"CHIP": {"__chip", 0xD000}}; !reflect.DeepEqual(x.Bases, want) {
		t.Errorf("bases %v", x.Bases)
	}
}

func TestStructLayout(t *testing.T) {
	x := indexOf(hdr{"machine.h", machineH}, hdr{"_chip.h", chipH})
	fields := x.Structs["__chip"]
	got := map[string]int{}
	for k, f := range fields {
		got[k] = f.Offset
	}
	want := map[string]int{
		"a_x": 0, "a_y": 1, "pos": 0, "pos.x": 0, "pos.y": 1,
		"ctrl": 4, "timer": 5, "colors": 7, "ptr": 11, "last": 13,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("offsets %v", got)
	}
	if fields["ctrl"].Doc != "Control register" {
		t.Errorf("doc %q", fields["ctrl"].Doc)
	}
	addr, doc, st, ok := x.FieldAt("CHIP", "last")
	if !ok || addr != 0xD00D || doc != "The last one" || st != "struct __chip" {
		t.Errorf("FieldAt: %x %q %q %v", addr, doc, st, ok)
	}
	if _, _, _, ok := x.FieldAt("CHIP", "nope"); ok {
		t.Error("unknown field")
	}
	if _, _, _, ok := x.FieldAt("NOPE", "x"); ok {
		t.Error("unknown base")
	}
	ms := x.Members("CHIP", "c")
	if len(ms) != 2 || ms[0].Name != "ctrl" || ms[0].Addr != 0xD004 || ms[1].Name != "colors" {
		t.Errorf("members %+v", ms)
	}
}

func TestCompletionAndMarkdown(t *testing.T) {
	x := indexOf(hdr{"io.h", ioH}, hdr{"machine.h", machineH})
	var names []string
	for _, e := range x.Complete("co") {
		names = append(names, e.Name)
	}
	if !reflect.DeepEqual(names, []string{"COLOR_BLACK", "COLOR_BLUE", "COLOR_NAVY"}) {
		t.Errorf("complete: %v", names)
	}
	say, _ := x.Lookup("say")
	md := Markdown(say)
	if !strings.HasPrefix(md, "```c\nvoid __fastcall__ say") || !strings.Contains(md, "*io.h* (cc65)") {
		t.Errorf("markdown %q", md)
	}
	if tx := Text(say); !strings.HasSuffix(tx, "io.h (cc65)") || strings.Contains(tx, "`") {
		t.Errorf("text %q", tx)
	}
}

func TestBuildReadsTheC64HeadersOnly(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	oldC, oldL, oldM := C64Headers, LibraryHeaders, MaxHeaderSize
	defer func() { C64Headers, LibraryHeaders, MaxHeaderSize = oldC, oldL, oldM }()
	C64Headers, LibraryHeaders, MaxHeaderSize = []string{"machine.h", "_chip.h"}, []string{"io.h", "missing.h", "big.h"}, 2000
	write("machine.h", machineH)
	write("_chip.h", chipH)
	write("io.h", ioH)
	write("big.h", "void huge (void);\n"+strings.Repeat(" ", 3000))
	write("other.h", "#define COLOR_BLUE 99\n") // another machine's
	x := Build(dir)
	if x.Headers != 3 {
		t.Errorf("headers = %d", x.Headers)
	}
	if e, _ := x.Lookup("COLOR_BLUE"); e.Value != 6 {
		t.Errorf("COLOR_BLUE = %d", e.Value)
	}
	if e, _ := x.Lookup("COLOR_NAVY"); !e.HasValue || e.Value != 6 { // through COLOR_BLUE
		t.Errorf("COLOR_NAVY: %+v", e)
	}
	if _, ok := x.Lookup("huge"); ok {
		t.Error("a header over the limit was read")
	}
	if _, _, _, ok := x.FieldAt("CHIP", "ctrl"); !ok {
		t.Error("CHIP.ctrl missing")
	}
}

func TestTheRealHeaders(t *testing.T) {
	var include string
	for _, c := range []string{"/opt/homebrew/share/cc65/include", "/usr/share/cc65/include", "/usr/local/share/cc65/include"} {
		if _, err := os.Stat(filepath.Join(c, "c64.h")); err == nil {
			include = c
			break
		}
	}
	if home := os.Getenv("CC65_HOME"); include == "" && home != "" {
		include = filepath.Join(home, "include")
	}
	if _, err := os.Stat(filepath.Join(include, "c64.h")); err != nil {
		t.Skip("cc65's headers are not installed")
	}
	x := Build(include)
	if e, ok := x.Lookup("cputs"); !ok || e.Header != "conio.h" || !strings.Contains(e.Signature, "cputs") || e.Doc == "" {
		t.Errorf("cputs: %+v", e)
	}
	if e, _ := x.Lookup("COLOR_BLUE"); e.Value != 6 { // the C64's, not Atari's
		t.Errorf("COLOR_BLUE = %d", e.Value)
	}
	for _, c := range []struct {
		base, field string
		addr        int64
	}{{"VIC", "bordercolor", 0xD020}, {"SID", "amp", 0xD418}, {"CIA2", "pra", 0xDD00}} {
		if a, _, _, ok := x.FieldAt(c.base, c.field); !ok || a != c.addr {
			t.Errorf("%s.%s = %x, %v", c.base, c.field, a, ok)
		}
	}
	for _, n := range []string{"joy_read", "PEEK"} {
		if _, ok := x.Lookup(n); !ok {
			t.Errorf("%s missing", n)
		}
	}
}

func TestArrayCountsWithNonASCIIOrHugeDigits(t *testing.T) {
	if n, c, ok := count("spr[8]"); !ok || n != "spr" || c != 8 {
		t.Errorf("spr[8]: %q %d %v", n, c, ok)
	}
	if _, _, ok := count("spr[²]"); ok {
		t.Error("a superscript digit was taken")
	}
	if _, _, ok := count("spr[" + strings.Repeat("9", 5000) + "]"); ok {
		t.Error("huge digits were taken")
	}
	if _, _, ok := count("spr[N]"); ok {
		t.Error("a symbolic dimension was taken")
	}
}

func TestCRLFAndOddInput(t *testing.T) {
	x := indexOf(hdr{"io.h", strings.ReplaceAll(ioH, "\n", "\r\n")}, hdr{"m.h", strings.ReplaceAll(machineH, "\n", "\r\n")})
	if e, _ := x.Lookup("say"); e.Doc != "Print a string at the cursor." {
		t.Errorf("CRLF doc %q", e.Doc)
	}
	if e, _ := x.Lookup("COLOR_BLUE"); e.Value != 6 || e.Doc != "the default border" {
		t.Errorf("CRLF macro %+v", e)
	}
	for _, s := range []string{"", "/*", "//", "\"", "#define", "#define X(", "struct a {", "struct a { unsigned char b[", "void f(", "}}}{{{", "#define A \\"} {
		indexOf(hdr{"x.h", s})
	}
}

// Hostile headers are read in linear time.
func TestPathologicalIsFast(t *testing.T) {
	const n = 200000
	cases := map[string]string{
		"braces":      strings.Repeat("{", n) + strings.Repeat("}", n),
		"structs":     strings.Repeat("struct a { ", n/10),
		"nested":      strings.Repeat("struct a { struct b { ", n/20),
		"parens":      strings.Repeat("(", n),
		"comments":    strings.Repeat("/* x */ void f(void);\n", n/20),
		"defines":     strings.Repeat("#define A (((((", n/20),
		"brackets":    "struct a { char x" + strings.Repeat("[", n) + "; };",
		"spaces":      "#define A" + strings.Repeat(" ", n),
		"continuedPP": strings.Repeat("#define A \\\n", n/10),
	}
	for name, text := range cases {
		start := time.Now()
		indexOf(hdr{"x.h", text})
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("%s took %s", name, d)
		}
	}
}
