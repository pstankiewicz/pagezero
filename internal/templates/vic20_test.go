package templates_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/lang/basic"
	"pagezero/internal/project"
	"pagezero/internal/templates"
	"pagezero/internal/toolchain"
)

// buildVIC20 makes the VIC-20 template with an expansion and builds it with
// the built-in assembler.
func buildVIC20(t *testing.T, exp string) (*build.Result, *project.Project) {
	t.Helper()
	dir, err := templates.CreateWith("vic20-asm", "Vic "+exp, t.TempDir(), templates.Options{Expansion: exp})
	if err != nil {
		t.Fatal(err)
	}
	p, err := project.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	res, err := build.Build(context.Background(), p, "main",
		build.Options{Compilers: builtin.Compilers(), Programs: &toolchain.Programs{}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("%s: build failed: %+v\n%s", exp, res.Diagnostics, res.ToolOutput)
	}
	for _, d := range res.Diagnostics {
		t.Errorf("%s: %v", exp, d)
	}
	return res, p
}

// The program loads where BASIC starts with the expansion, and its BASIC
// stub calls the code right behind it.
func TestVIC20TemplateBuildsPerExpansion(t *testing.T) {
	for exp, load := range map[string]uint16{"none": 0x1001, "3k": 0x0401, "8k": 0x1201, "16k": 0x1201, "24k": 0x1201, "32k": 0x1201} {
		res, p := buildVIC20(t, exp)
		if p.Machine != "vic20" || p.Expansion != exp {
			t.Errorf("%s: project %s %s", exp, p.Machine, p.Expansion)
		}
		if res.LoadAddress != load || res.Tool != "zpasm" {
			t.Errorf("%s: load $%04X tool %s", exp, res.LoadAddress, res.Tool)
		}
		prg, err := os.ReadFile(res.Output)
		if err != nil {
			t.Fatal(err)
		}
		if int(prg[0])|int(prg[1])<<8 != int(load) {
			t.Errorf("%s: PRG header %02X %02X", exp, prg[0], prg[1])
		}
		sys, ok := basic.SysAddressAt(prg, load)
		if !ok || sys != load+12 {
			t.Errorf("%s: SYS %d %v", exp, sys, ok)
		}
		// The stub's link points at the end-of-program zeros.
		if link := int(prg[2]) | int(prg[3])<<8; link != int(load)+10 || prg[12] != 0 || prg[13] != 0 {
			t.Errorf("%s: link $%04X", exp, link)
		}
		// The code after the stub starts with LDA #$93.
		if prg[14] != 0xA9 || prg[15] != 0x93 {
			t.Errorf("%s: code % X", exp, prg[14:16])
		}
		if !strings.Contains(string(prg), "HELLO, VIC-20!") {
			t.Errorf("%s: no message", exp)
		}
	}
}

func TestVIC20TemplateOptions(t *testing.T) {
	tpl, ok := templates.Get("vic20-asm")
	if !ok || tpl.Machine != "vic20" || len(tpl.Expansions()) != 6 {
		t.Fatalf("template %+v", tpl)
	}
	fl, err := tpl.FilesWith("x", templates.Options{Expansion: "8k"})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fl {
		if strings.Contains(string(f.Data), "@") && strings.HasSuffix(f.Path, ".asm") {
			for _, ph := range []string{"@EXPANSION@", "@LOAD@", "@SYS@", "@SYSBYTES@", "@SCREEN@", "@COLOR@", "@NEXT@"} {
				if strings.Contains(string(f.Data), ph) {
					t.Errorf("%s keeps %s", f.Path, ph)
				}
			}
		}
		if f.Path == "src/main.asm" && (!strings.Contains(string(f.Data), "SCREEN  = $1000") || !strings.Contains(string(f.Data), "COLOR   = $9400")) {
			t.Errorf("8k addresses wrong:\n%s", f.Data)
		}
	}
	if _, err := tpl.FilesWith("x", templates.Options{Expansion: "64k"}); !errors.Is(err, templates.ErrOption) {
		t.Errorf("64k: %v", err)
	}
	c64, _ := templates.Get("asm-irq")
	if c64.Expansions() != nil {
		t.Error("a C64 template has expansions")
	}
	if _, err := c64.FilesWith("x", templates.Options{Expansion: "8k"}); !errors.Is(err, templates.ErrOption) {
		t.Errorf("C64 with 8k: %v", err)
	}
	// The default is the unexpanded machine.
	if _, err := templates.Create("vic20-asm", "plain", t.TempDir()); err != nil {
		t.Fatal(err)
	}
}
