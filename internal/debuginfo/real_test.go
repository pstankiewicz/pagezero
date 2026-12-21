package debuginfo

// The tests here run the real tools when they are installed (ACME, 64tass,
// cl65/ld65) and check the loaders against what they write now, not only
// against the files in testdata/real. They are skipped when a tool is
// missing. DASM is in real_dasm_test.go (opt-in, PAGEZERO_DASM); KickAssembler is in internal/build/real_java_test.go.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// workdir copies the named test sources into a fresh folder.
func workdir(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		data, err := os.ReadFile(filepath.Join("testdata", "real", n))
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(dir, n)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runTool(t *testing.T, dir, prog string, args ...string) {
	t.Helper()
	path, err := exec.LookPath(prog)
	if err != nil {
		t.Skipf("%s is not installed", prog)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.WaitDelay = 5 * time.Second
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", prog, err, out)
	}
}

func resolverFor(t *testing.T, dir string) Resolver {
	t.Helper()
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return Resolver{Root: root, Dir: root, FoldCase: true}
}

// sourceLine returns line n (1-based) of a file in dir.
func sourceLine(t *testing.T, dir, rel string, n int) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	if n < 1 || n > len(lines) {
		t.Fatalf("%s has no line %d", rel, n)
	}
	return lines[n-1]
}

// Every label is at the start of the source line the address map gives for it.
func checkLabelsMatchLines(t *testing.T, dir string, in *Info, labels ...string) {
	t.Helper()
	for _, name := range labels {
		s, ok := in.Lookup(name)
		if !ok {
			t.Errorf("label %s not found", name)
			continue
		}
		l, ok := in.LineAt(s.Addr)
		if !ok {
			t.Errorf("label %s at %04X has no line", name, s.Addr)
			continue
		}
		if text := sourceLine(t, dir, l.File, l.Line); !strings.HasPrefix(text, name) {
			t.Errorf("label %s at %04X maps to %s:%d %q", name, s.Addr, l.File, l.Line, text)
		}
	}
}

func TestRealACME(t *testing.T) {
	dir := workdir(t, "multi.asm", "inc/lib.asm")
	// "Output file already chosen" is a warning: the source has its own !to
	runTool(t, dir, "acme", "--format", "cbm", "--outfile", "m.prg", "--vicelabels", "m.vs", "--report", "m.lst", "multi.asm")
	b := NewBuilder(resolverFor(t, dir))
	for f, name := range map[Format]string{ACMEReport: "m.lst", VICELabels: "m.vs"} {
		if err := b.LoadFile(f, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	in := b.Info()
	checkLabelsMatchLines(t, dir, in, "start", "loop", "sub", "data")
	if got := in.AddrsOf("inc/lib.asm", 1); len(got) != 1 || got[0].Start != 0x0816 {
		t.Errorf("lib line 1: %v", got)
	}
	if len(in.Warnings) != 0 {
		t.Errorf("warnings: %v", in.Warnings)
	}
}

func TestRealTass64(t *testing.T) {
	dir := workdir(t, "tass.asm", "inc/t.asm")
	runTool(t, dir, "64tass", "--cbm-prg", "-a", "-o", "t.prg", "--vice-labels", "-l", "t.vs", "-L", "t.lst", "--line-numbers", "tass.asm")
	b := NewBuilder(resolverFor(t, dir))
	for f, name := range map[Format]string{Tass64Listing: "t.lst", VICELabels: "t.vs"} {
		if err := b.LoadFile(f, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	in := b.Info()
	checkLabelsMatchLines(t, dir, in, "start", "sub2", "tbl", "here")
	if l, ok := in.LineAt(0x0818); !ok || !l.Data { // inside the .byte table
		t.Errorf("0818: %+v %v", l, ok)
	}
	if len(in.Warnings) != 0 {
		t.Errorf("warnings: %v", in.Warnings)
	}
}

func TestRealCA65(t *testing.T) {
	dir := workdir(t, "main.c", "x.s")
	runTool(t, dir, "cl65", "-t", "c64", "-g", "-Wl", "--dbgfile,m.dbg", "-Wl", "-Ln,m.lbl", "-o", "m.prg", "main.c", "x.s")
	r := resolverFor(t, dir)
	r.Skip = []string{"main.s"} // cl65's generated assembly
	r.Exists = func(rel string) bool {
		st, err := os.Stat(filepath.Join(r.Root, filepath.FromSlash(rel)))
		return err == nil && st.Mode().IsRegular()
	}
	b := NewBuilder(r)
	if err := b.LoadFile(Ld65DbgFile, filepath.Join(dir, "m.dbg")); err != nil {
		t.Fatal(err)
	}
	if err := b.LoadFile(VICELabels, filepath.Join(dir, "m.lbl")); err != nil {
		t.Fatal(err)
	}
	in := b.Info()
	for _, line := range []int{6, 7, 13, 14, 16} {
		rs := in.AddrsOf("main.c", line)
		if len(rs) == 0 {
			t.Errorf("main.c:%d has no code", line)
			continue
		}
		if l, ok := in.LineAt(uint16(rs[0].Start)); !ok || l.File != "main.c" || l.Line != line {
			t.Errorf("main.c:%d starts at %04X which maps to %+v", line, rs[0].Start, l)
		}
	}
	names := map[string]bool{}
	for _, f := range in.Functions {
		names[f.Name] = true
	}
	if !names["bump"] || !names["main"] || len(names) != 2 {
		t.Errorf("functions %v", in.Functions)
	}
	vars := map[string]int{}
	for _, v := range in.Variables {
		vars[v.Name] = v.Size
	}
	if len(vars) != 2 || vars["counter"] != 1 || vars["total"] != 2 {
		t.Errorf("variables %v", in.Variables)
	}
	if f, ok := in.FunctionAt(uint16(in.AddrsOf("main.c", 14)[0].Start)); !ok || f.Name != "main" {
		t.Errorf("FunctionAt line 14: %v", f)
	}
	if s, ok := in.Lookup("BSOUT"); !ok || s.Addr != 0xFFD2 { // from the -Ln file
		t.Errorf("BSOUT: %v %v", s, ok)
	}
}
