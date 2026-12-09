package examples_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/examples"
	"pagezero/internal/settings"
)

// The assembly examples are written to be understood by the real
// assemblers, not only by the built-in one: where ACME or 64tass is on PATH
// the real program assembles the main source and the bytes must be the
// same as the built-in assembler's.
func TestAssemblyExamplesMatchTheRealAssemblers(t *testing.T) {
	for _, e := range examples.All() {
		if e.Language != "asm" || e.Needs != "" {
			continue
		}
		t.Run(e.ID, func(t *testing.T) {
			p := extract(t, e.ID)
			var tg = p.Targets[0]
			for _, c := range p.Targets {
				if c.Name == "loader" {
					tg = c
				}
			}
			tool, args := "acme", []string{"-f", "cbm"}
			if strings.Contains(tg.Assembler, "64tass") {
				tool, args = "64tass", []string{"-C", "-a"}
			}
			path, err := exec.LookPath(tool)
			if err != nil {
				t.Skipf("%s is not on PATH", tool)
			}
			if e.Machine == "x16" && tool == "acme" {
				args = append(args, "--cpu", "65c02")
			}
			res, err := build.Build(context.Background(), p, tg.Name, build.Options{
				Settings: settings.Default(), Compilers: builtin.Compilers(), Trusted: true,
			})
			if err != nil || !res.OK {
				t.Fatalf("built-in build: %v %+v", err, res.Diagnostics)
			}
			want, err := os.ReadFile(res.Output)
			if err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(p.Root, filepath.FromSlash(tg.Sources[0]))
			out := filepath.Join(t.TempDir(), "real.prg")
			if tool == "acme" {
				args = append(args, "-o", out, src)
			} else {
				args = append(args, "-o", out, src)
			}
			cmd := exec.Command(path, args...)
			cmd.Dir = filepath.Dir(src)
			if b, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s: %v\n%s", tool, err, b)
			}
			got, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("%s output differs from the built-in assembler: %d bytes against %d", tool, len(got), len(want))
			}
		})
	}
}
