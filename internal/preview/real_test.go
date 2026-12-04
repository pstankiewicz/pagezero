package preview

import (
	"context"
	"os"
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
	ts.Prog8 = func() (toolchain.Prog8Tools, string) { return toolchain.Prog8Tools{Prog8c: p8c, Tass64: tass}, "" }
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
