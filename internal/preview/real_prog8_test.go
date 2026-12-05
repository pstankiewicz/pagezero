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

// TestRealProg8 needs PAGEZERO_PREVIEW_TOOLS=1, PAGEZERO_PROG8C (the jar; or
// prog8c on the PATH), Java (JAVA_HOME or the PATH) and 64tass. Verified with
// prog8c 12.3.5.
func TestRealProg8(t *testing.T) {
	ts := realTools(t)
	tass, err := settings.Resolve("", "64tass")
	if err != nil {
		t.Skip("64tass not installed")
	}
	p8c := os.Getenv("PAGEZERO_PROG8C")
	if p8c == "" {
		if p8c, err = settings.Resolve("", "prog8c"); err != nil {
			t.Skip("set PAGEZERO_PROG8C to the prog8c jar")
		}
	}
	tools := toolchain.Prog8Tools{Prog8c: p8c, Tass64: tass, Jar: strings.HasSuffix(p8c, ".jar")}
	if tools.Jar {
		java := "java"
		if h := os.Getenv("JAVA_HOME"); h != "" {
			java = filepath.Join(h, "bin", "java")
		}
		if tools.Java, err = settings.Resolve(java, "java"); err != nil {
			t.Skip("java not found")
		}
	}
	ts.Prog8 = func() (toolchain.Prog8Tools, *toolchain.Diagnostic) { return tools, nil }
	src := "%import textio\n%zeropage basicsafe\nmain {\n    sub start() {\n        @($d020) = 5\n        txt.print(\"hi\")\n    }\n}\n"
	l, err := Prog8{Tools: ts}.Build(context.Background(), Request{Entry: "src/main.p8", Files: files{"src/main.p8": src}})
	if err != nil {
		t.Fatal(err)
	}
	if l.Errors > 0 || len(l.Rows) == 0 {
		t.Fatalf("errors %d rows %d: %v", l.Errors, len(l.Rows), l.Diags)
	}
	rows := l.RowsOfLine("src/main.p8", 5)
	if len(rows) == 0 {
		t.Fatalf("line 5 has no rows: %+v", l.Rows)
	}
	var text []string
	for _, sp := range rows {
		for _, r := range l.Rows[sp.From:sp.To] {
			text = append(text, r.Text)
			t.Logf("%04x %-14s cy=%d", r.Addr, r.Text, r.Cycles)
		}
	}
	if got := strings.Join(text, "|"); !strings.Contains(got, "LDA #$05") || !strings.Contains(got, "STA $d020") {
		t.Errorf("rows of line 5: %q", got)
	}
	// A broken buffer gives the compiler's error.
	bad := "main {\n    sub start() {\n        goto nowhere\n    }\n}\n"
	l, err = Prog8{Tools: ts}.Build(context.Background(), Request{Entry: "src/main.p8", Files: files{"src/main.p8": bad}})
	if err != nil {
		t.Fatal(err)
	}
	if l.Errors == 0 {
		t.Fatalf("no error: %v", l.Diags)
	}
	t.Logf("diags: %+v", l.Diags)
}
