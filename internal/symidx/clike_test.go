package symidx

import (
	"strings"
	"testing"
)

func hasSym(in *Info, name string) bool {
	for _, s := range in.Syms {
		if s.Name == name {
			return true
		}
	}
	return false
}

// A header with the C++ guard keeps its declarations (audit 53, A53-B1).
func TestScanCExternCGuard(t *testing.T) {
	src := "#ifndef X_H\n#define X_H\n#ifdef __cplusplus\nextern \"C\" {\n#endif\nint foo(int a);\nvoid bar(void);\ntypedef struct { int a; } S;\n#ifdef __cplusplus\n}\n#endif\n#endif\nint tail(void);\n"
	in := Scan("x.h", []byte(src))
	check(t, in, []want{{"foo", KindFunc, 5}, {"bar", KindFunc, 6}, {"S", KindType, 7}, {"tail", KindFunc, 12}})
}

// A brace split by #ifdef/#else must not shift the depth.
func TestScanCIfdefElseBrace(t *testing.T) {
	src := "#ifdef A\nint f(int a) {\n#else\nint f(int b) {\n#endif\nreturn 1; }\nint g(void) { return 2; }\nint h(void) { return 3; }\n"
	in := Scan("x.c", []byte(src))
	check(t, in, []want{{"g", KindFunc, 6}, {"h", KindFunc, 7}})
}

func TestScanCIfElseDeclarations(t *testing.T) {
	src := "#if X\nint a(void);\n#else\nint b(void);\n#endif\nint c(void);\n"
	in := Scan("x.h", []byte(src))
	check(t, in, []want{{"a", KindFunc, 1}, {"b", KindFunc, 3}, {"c", KindFunc, 5}})
}

func TestScanCDeepIfAndUnbalanced(t *testing.T) {
	src := strings.Repeat("#if A\n", 100) + "int deep(void);\n" + strings.Repeat("#endif\n", 100) + "#endif\n#else\nint after(void);\n"
	in := Scan("x.h", []byte(src))
	check(t, in, []want{{"deep", KindFunc, 100}, {"after", KindFunc, 203}})
}

// A string that ends its line with a backslash still counts the line, and a
// // comment ending in a backslash goes on (audit 53, A53-P2).
func TestScanCBackslashLines(t *testing.T) {
	in := Scan("x.c", []byte("const char *s = \"abc\\\ndef\";\nint after(void) { return 0; }\n"))
	check(t, in, []want{{"after", KindFunc, 2}})
	in = Scan("y.c", []byte("// see c:\\dir\\\nint hidden(void) { return 0; }\nint shown(void) { return 0; }\n"))
	if hasSym(in, "hidden") {
		t.Errorf("hidden is in a comment: %+v", in.Syms)
	}
	check(t, in, []want{{"shown", KindFunc, 2}})
	in = Scan("z.h", []byte("// c:\\dir\\\r\nint hidden(void);\r\nint shown(void);\r\n"))
	if hasSym(in, "hidden") {
		t.Errorf("hidden (CRLF) is in a comment: %+v", in.Syms)
	}
	check(t, in, []want{{"shown", KindFunc, 2}})
}

func TestScanCDirectiveAfterComment(t *testing.T) {
	in := Scan("x.c", []byte("/* c */ #define X 1\n/* a\nb */ #define Y 2\n"))
	check(t, in, []want{{"X", KindConst, 0}, {"Y", KindConst, 2}})
}
