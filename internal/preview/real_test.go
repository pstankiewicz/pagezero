package preview

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// The tests here run the real compilers. They are off unless
// PAGEZERO_PREVIEW_TOOLS=1 is set, and each is skipped when its tool is not
// installed. Nothing is assumed about the versions.

const realC = `#include <stdint.h>

static uint8_t sum(uint8_t n) {
    uint8_t s = 0, i;
    for (i = 0; i < n; ++i) {
        s += i;
    }
    return s;
}

int main(void) {
    *(volatile uint8_t *)0xd020 = sum(10);
    return 0;
}
`

func realTools(t *testing.T) ToolSource {
	t.Helper()
	if os.Getenv("PAGEZERO_PREVIEW_TOOLS") != "1" {
		t.Skip("set PAGEZERO_PREVIEW_TOOLS=1 to run the real tools")
	}
	find := func(name string) string {
		p, err := settings.Resolve("", name)
		if err != nil {
			return ""
		}
		return p
	}
	p := toolchain.Programs{
		CC65: find("cc65"), Ca65: find("ca65"), Ld65: find("ld65"),
		Oscar64: find("oscar64"), LLVMMOS: find("mos-c64-clang"), Tass64: find("64tass"),
	}
	p.CC65Home = toolchain.FindCC65Home("", p.Ca65)
	return ToolSource{Programs: func() toolchain.Programs { return p }}
}

func TestRealCC65(t *testing.T)    { realC1(t, toolchain.CC65) }
func TestRealOscar64(t *testing.T) { realC1(t, toolchain.Oscar64) }
func TestRealLLVMMOS(t *testing.T) { realC1(t, toolchain.LLVMMOS) }

func realC1(t *testing.T, kind toolchain.Kind) {
	ts := realTools(t)
	if err := toolchain.CheckCompiler(kind, ts.Programs()); err != nil {
		t.Skip(err)
	}
	req := Request{Entry: "src/main.c", Files: files{"src/main.c": realC}}
	l, err := C{Tools: ts}.BuildWith(context.Background(), req, kind)
	if err != nil {
		t.Fatal(err)
	}
	if l.Errors > 0 {
		t.Fatalf("errors: %v", l.Diags)
	}
	for _, r := range l.Rows {
		t.Logf("%d %04x %-12s cy=%d", r.Line, r.Addr, r.Text, r.Cycles)
	}
	t.Logf("funcs %+v diags %v", l.Funcs, l.Diags)
	if len(l.Rows) == 0 {
		t.Fatal("no rows")
	}
	if len(l.RowsOfLine("src/main.c", 6)) == 0 {
		t.Error("line 6 has no rows")
	}
	if len(l.Funcs) < 2 {
		t.Errorf("functions: %+v", l.Funcs)
	}
}

func TestRealProg8(t *testing.T) {
	ts := realTools(t)
	tass, err1 := settings.Resolve("", "64tass")
	p8c, err2 := settings.Resolve("", "prog8c")
	if err1 != nil || err2 != nil {
		t.Skip("prog8c or 64tass not installed")
	}
	ts.Prog8 = func() (toolchain.Prog8Tools, *toolchain.Diagnostic) {
		return toolchain.Prog8Tools{Prog8c: p8c, Tass64: tass}, nil
	}
	src := "%import textio\n%zeropage basicsafe\nmain {\n    sub start() {\n        txt.print(\"hi\")\n    }\n}\n"
	l, err := Prog8{Tools: ts}.Build(context.Background(), Request{Entry: "main.p8", Files: files{"main.p8": src}})
	if err != nil {
		t.Fatal(err)
	}
	if l.Errors > 0 || len(l.Rows) == 0 {
		t.Fatalf("errors %d rows %d: %v", l.Errors, len(l.Rows), l.Diags)
	}
	if len(l.RowsOfLine("main.p8", 5)) == 0 {
		t.Error("line 5 has no rows")
	}
}

// Ported from the plugin's test_real_ca65.py: the pane compiles the buffer
// with the real cc65, and shows its errors.

const realPaneC = `#include <c64.h>
#include "local.h"

int main(void)
{
    unsigned char i;
    for (i = 0; i < LIMIT; ++i) {
        VIC.bordercolor = i;
    }
    return 0;
}
`

func TestRealCC65PaneCompilesTheBuffer(t *testing.T) {
	ts := realTools(t)
	if err := toolchain.CheckCompiler(toolchain.CC65, ts.Programs()); err != nil {
		t.Skip(err)
	}
	for _, opt := range []string{"none", "default", "speed"} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "local.h"), []byte("#define LIMIT 10\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		req := Request{Entry: "main.c", Files: files{"main.c": realPaneC},
			Options: map[string]string{"root": root, "include": ".", "optimize": opt}}
		l, err := C{Tools: ts}.BuildWith(context.Background(), req, toolchain.CC65)
		if err != nil || l.Errors > 0 {
			t.Fatalf("%s: %v %v", opt, err, l.Diags)
		}
		var border int
		for _, r := range l.Rows {
			if r.Kind == KindInstr && strings.Contains(strings.ToUpper(r.Text), "$D020") {
				border++
				if r.Line != 8 {
					t.Errorf("%s: %q is on line %d", opt, r.Text, r.Line)
				}
			}
		}
		if border == 0 {
			t.Errorf("%s: no write to $D020: %v", opt, instrTexts(l))
		}
		if len(l.Funcs) == 0 || l.Funcs[0].Bytes < 5 {
			t.Errorf("%s: functions %+v", opt, l.Funcs)
		}
		for _, r := range l.Rows {
			if r.Kind == KindInstr && (r.Cycles == 0 || r.Size == 0) {
				t.Errorf("%s: row without a cost: %+v", opt, r)
			}
		}
		if ents, _ := os.ReadDir(root); len(ents) != 1 {
			t.Errorf("%s: the project folder was written to: %v", opt, ents)
		}
	}
}

func TestRealCC65PaneShowsErrors(t *testing.T) {
	ts := realTools(t)
	if err := toolchain.CheckCompiler(toolchain.CC65, ts.Programs()); err != nil {
		t.Skip(err)
	}
	src := "int main(void)\n{\n    return nope;\n}\n"
	l, err := C{Tools: ts}.BuildWith(context.Background(), Request{Entry: "main.c", Files: files{"main.c": src}}, toolchain.CC65)
	if err != nil || l.Errors == 0 || len(l.Rows) != 0 {
		t.Fatalf("%v %+v", err, l)
	}
	if !strings.HasPrefix(l.Diags[0], "main.c:3: ") || strings.Contains(l.Diags[0], os.TempDir()) {
		t.Errorf("diag %q", l.Diags[0])
	}
}

// test_runtime_routines with the real cc65: an unoptimised function with
// arguments calls the runtime library, and the rows say which routine.
func TestRealCC65RuntimeRoutines(t *testing.T) {
	ts := realTools(t)
	if err := toolchain.CheckCompiler(toolchain.CC65, ts.Programs()); err != nil {
		t.Skip(err)
	}
	src := "int add(int a, int b)\n{\n    return a + b;\n}\n\nint main(void)\n{\n    return add(1, 2);\n}\n"
	req := Request{Entry: "main.c", Files: files{"main.c": src}, Options: map[string]string{"optimize": "none"}}
	l, err := C{Tools: ts}.BuildWith(context.Background(), req, toolchain.CC65)
	if err != nil || l.Errors > 0 {
		t.Fatalf("%v %v", err, l)
	}
	var runtime []string
	for _, r := range l.Rows {
		if r.Runtime == "" {
			continue
		}
		runtime = append(runtime, r.Runtime)
		if !strings.HasSuffix(r.Text, " "+r.Runtime) {
			t.Errorf("row %q names routine %q", r.Text, r.Runtime)
		}
	}
	if len(runtime) == 0 {
		t.Fatalf("no call into the runtime library: %v", instrTexts(l))
	}
	var withHelp bool
	for _, n := range runtime {
		if _, ok := RuntimeHelp(n); ok {
			withHelp = true
		}
	}
	if !withHelp {
		t.Errorf("no help for any of %v", runtime)
	}
	if l.Tool != "cc65" || l.Optimize != "none" {
		t.Errorf("tool %q optimize %q", l.Tool, l.Optimize)
	}
}
