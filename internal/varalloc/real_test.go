package varalloc

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/zpasm"
)

// The generated include files are checked with the real assemblers and
// compilers. They run only when asked, like the tile include tests:
//
//	PAGEZERO_ASM_TOOLS=1 go test ./internal/varalloc -run Real -v
//	PAGEZERO_C_TOOLS=1   go test ./internal/varalloc -run Real -v
//
// acme, 64tass, ca65, ld65 and cl65 are taken from PATH.

const realWant = "\xA5\x02\x8D\x00\xC0\xB1\x03\x8D\x81\xC0\xB6\x05"

var realBody = " lda va\n sta buf\n lda (p),y\n sta w+1\n ldx tab,y\n"

func realLayout(t *testing.T) *Layout {
	t.Helper()
	l, ds := load(t, sample)
	if len(ds) != 0 {
		t.Fatal(ds)
	}
	return l
}

func runIn(t *testing.T, dir, name string, args ...string) {
	t.Helper()
	path, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s is not installed", name)
	}
	c := exec.Command(path, args...)
	c.Dir = dir
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", name, err, out)
	}
}

func TestRealAssemblers(t *testing.T) {
	if os.Getenv("PAGEZERO_ASM_TOOLS") != "1" {
		t.Skip("set PAGEZERO_ASM_TOOLS=1 to run this test with the real assemblers")
	}
	l := realLayout(t)
	cases := []struct {
		dialect, src, main string
		run                func(t *testing.T, dir string)
		builtin            *zpasm.Dialect
	}{
		{"acme", "main.asm", "* = $2000\n!source \"vars.inc\"\n" + realBody, func(t *testing.T, d string) {
			runIn(t, d, "acme", "-f", "plain", "-o", "out.bin", "main.asm")
		}, ptr(zpasm.ACME)},
		{"64tass", "main.asm", "* = $2000\n.include \"vars.inc\"\n" + realBody, func(t *testing.T, d string) {
			runIn(t, d, "64tass", "-b", "-o", "out.bin", "main.asm")
		}, ptr(zpasm.Tass64)},
		{"ca65", "main.s", "    .segment \"CODE\"\n    .include \"vars.inc\"\n" + realBody, func(t *testing.T, d string) {
			runIn(t, d, "ca65", "-o", "main.o", "main.s")
			runIn(t, d, "ld65", "-t", "none", "-o", "out.bin", "main.o")
		}, nil},
	}
	for _, c := range cases {
		t.Run(c.dialect, func(t *testing.T) {
			dir := t.TempDir()
			inc := Generate(l, c.dialect)
			for n, s := range map[string]string{"vars.inc": string(inc), c.src: c.main} {
				if err := os.WriteFile(filepath.Join(dir, n), []byte(s), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			c.run(t, dir)
			got, err := os.ReadFile(filepath.Join(dir, "out.bin"))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != realWant {
				t.Errorf("real %s gives % X, want % X", c.dialect, got, realWant)
			}
			if c.builtin != nil {
				r := zpasm.Assemble(zpasm.Options{Dialect: *c.builtin, Entry: "main.asm",
					Files: zpasm.MapSource{"main.asm": c.main, "vars.inc": string(inc)}})
				if !r.OK() || !bytes.Equal(r.Image(), got) {
					t.Errorf("built-in assembler differs: % X (%v)", r.Image(), r.Diagnostics)
				}
			}
		})
	}
	for _, d := range []string{"dasm", "kickass"} {
		t.Run(d, func(t *testing.T) {
			t.Skipf("%s is not installed here; its include form is not checked with the real tool", d)
		})
	}
}

func ptr[T any](v T) *T { return &v }

func TestRealCCompiler(t *testing.T) {
	if os.Getenv("PAGEZERO_C_TOOLS") != "1" {
		t.Skip("set PAGEZERO_C_TOOLS=1 to run this test with the real C compilers")
	}
	l := realLayout(t)
	const mainC = "#include \"vars.h\"\nint main(void)\n{\n    va = 3;\n    p = buf;\n    w = w + va;\n    tab[2] = *p;\n    buf[1] = tab[2];\n    return w + va;\n}\n"
	t.Run("cc65", func(t *testing.T) {
		if _, err := exec.LookPath("cl65"); err != nil {
			t.Skip("cl65 is not installed")
		}
		dir := t.TempDir()
		for n, s := range map[string]string{"vars.h": string(Generate(l, "cc65")), "vars.s": string(GenerateCC65Asm(l)), "main.c": mainC} {
			if err := os.WriteFile(filepath.Join(dir, n), []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		runIn(t, dir, "cl65", "-t", "c64", "-l", "out.lst", "-m", "out.map", "-o", "out.prg", "main.c", "vars.s")
		// The compiler's own assembly, assembled with a listing: a store to
		// the zero page variable is two bytes (85 rr: the zero page opcode and one relocated byte), not three (8D rr rr).
		runIn(t, dir, "cl65", "-t", "c64", "-S", "-o", "main.s", "main.c")
		runIn(t, dir, "ca65", "-t", "c64", "-l", "main.lst", "-o", "main.o", "main.s")
		lst, _ := os.ReadFile(filepath.Join(dir, "main.lst"))
		zpStore := false
		for _, ln := range strings.Split(string(lst), "\n") {
			if strings.Contains(ln, "sta") && strings.Contains(ln, "_va") {
				zpStore = true
				if !strings.Contains(ln, " 85 rr ") {
					t.Errorf("a store to va is not a zero page instruction: %q", ln)
				}
			}
		}
		if !zpStore {
			t.Fatalf("no store to _va in the listing:\n%s", lst)
		}
		if mp, _ := os.ReadFile(filepath.Join(dir, "out.map")); !strings.Contains(string(mp), "_va") || !strings.Contains(string(mp), "000002") {
			t.Errorf("the map does not have _va at 2:\n%s", mp)
		}
	})
	t.Run("oscar64", func(t *testing.T) {
		if _, err := exec.LookPath("oscar64"); err != nil {
			t.Skip("oscar64 is not installed; its #define header is not checked with the real tool")
		}
	})
}
