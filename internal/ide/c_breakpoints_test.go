package ide

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/project"
	"pagezero/internal/settings"
)

// Breakpoints on the lines of a C file resolve to addresses through the debug
// information of a cc65 build, in the same way as on assembly lines: a line
// with code is resolved, a declaration or a blank line is not, and an address
// maps back to the C line.
func TestCBreakpointsResolveThroughDebugInfo(t *testing.T) {
	for _, n := range []string{"cc65", "ca65", "ld65"} {
		if _, err := exec.LookPath(n); err != nil {
			t.Skipf("%s is not on PATH", n)
		}
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		project.FileName: "[[targets]]\nlanguage = \"c\"\ncompiler = \"cc65\"\nsources = [\"src/main.c\", \"src/spin.s\"]\n",
		"src/main.c":     cSource,
		"src/spin.s":     cSpin,
	} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prj, err := project.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	res, err := build.Build(context.Background(), prj, "main", build.Options{Settings: settings.Default()})
	if err != nil || !res.OK {
		t.Fatalf("build: %v %+v", err, res)
	}
	lineOf := func(text string) int {
		for i, l := range strings.Split(cSource, "\n") {
			if strings.Contains(l, text) {
				return i + 1
			}
		}
		t.Fatalf("no line with %q", text)
		return 0
	}
	code, decl := lineOf("counter += n;"), lineOf("unsigned char counter;")

	bps := &Breakpoints{}
	bps.Toggle("src/main.c", code)
	bps.Toggle("src/main.c", decl)
	bps.Toggle("src/main.c", 3) // a blank line
	bps.Resolve(NewLines(res.Debug))
	for line, want := range map[int]bool{code: true, decl: false, 3: false} {
		bp, ok := bps.Get("src/main.c", line)
		if !ok || bp.Resolved != want {
			t.Errorf("line %d: %+v (found %v), want resolved=%v", line, bp, ok, want)
		}
	}

	lines := NewLines(res.Debug)
	addrs := lines.AddrsOf("src/main.c", code)
	if len(addrs) == 0 {
		t.Fatal("no address for the line")
	}
	for _, a := range addrs {
		if f, l, ok := lines.LineAt(a); !ok || f != "src/main.c" || l != code {
			t.Errorf("%04X maps to %s:%d (%v), want src/main.c:%d", a, f, l, ok, code)
		}
	}
	// the assembly file's lines work too
	if got := lines.AddrsOf("src/spin.s", 4); len(got) == 0 {
		t.Error("src/spin.s:4 has no address")
	}
}
