package toolchain

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The 65C02 (Commander X16) turns on each assembler's CPU option; ca65 and
// ld65 switch to cc65's cx16 target. The 6502 gets none of it.
func TestPlansFor65C02(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "cc65")
	bin := func(name string) string { return filepath.Join(root, "bin", name) }
	p := Programs{Acme: bin("acme"), Tass64: bin("64tass"), Ca65: bin("ca65"), Ld65: bin("ld65"), CC65Home: home}
	for _, c := range []struct {
		kind Kind
		cpu  []string // in the first step's arguments
	}{
		{ACME, []string{"--cpu", "65c02"}},
		{Tass64, []string{"--m65c02"}},
		{CA65, []string{"-t", "cx16"}},
	} {
		a, _ := ByKind(c.kind)
		req := testRequest(root)
		plan, err := a.Plan(req, p)
		if err != nil {
			t.Fatal(err)
		}
		if args := strings.Join(plan.Steps[0].Args, " "); strings.Contains(args, strings.Join(c.cpu, " ")) {
			t.Errorf("%s: 6502 args %q have %q", c.kind, args, c.cpu)
		}
		req.CPU = CPU65C02
		if plan, err = a.Plan(req, p); err != nil {
			t.Fatal(err)
		}
		if args := strings.Join(plan.Steps[0].Args, " "); !strings.Contains(args, strings.Join(c.cpu, " ")) {
			t.Errorf("%s: 65C02 args %q lack %q", c.kind, args, c.cpu)
		}
		if c.kind == CA65 {
			link := plan.Steps[len(plan.Steps)-1].Args
			if !slices.Contains(link, filepath.Join(home, "cfg", "cx16-asm.cfg")) || !slices.Contains(link, filepath.Join(home, "lib", "cx16.lib")) {
				t.Errorf("ld65 args %q", link)
			}
		}
	}
}

// The real assemblers, when installed, take a 65C02 instruction with the
// CPU option: STZ $02 is $64 $02.
func TestRealTools65C02(t *testing.T) {
	p := realPrograms(t)
	src := map[Kind]string{
		ACME:   "* = $0801\n  stz $02\n  bra *\n",
		Tass64: "* = $0801\n  stz $02\n  bra *\n",
		CA65:   ".segment \"CODE\"\n  stz $02\n  bra *\n",
	}
	for _, kind := range []Kind{ACME, Tass64, CA65} {
		if checkPrograms(kind, p) != nil {
			t.Run(string(kind), func(t *testing.T) { t.Skipf("%s is not installed", kind) })
			continue
		}
		t.Run(string(kind), func(t *testing.T) {
			a, _ := ByKind(kind)
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(root, "src", "main.s")
			if err := os.WriteFile(file, []byte(src[kind]), 0o644); err != nil {
				t.Fatal(err)
			}
			req := Request{Root: root, Sources: []string{file}, Output: filepath.Join(root, "build", "main.prg"), FoldCase: foldCase(), CPU: CPU65C02}
			plan, err := a.Plan(req, p)
			if err != nil {
				t.Fatal(err)
			}
			res, err := Run(context.Background(), plan, RunOptions{})
			if err != nil || !res.OK {
				t.Fatalf("failed: %v\n%s", err, res.Output())
			}
			prg, err := os.ReadFile(plan.Artifacts.PRG)
			if err != nil {
				t.Fatal(err)
			}
			if prg[0] != 0x01 || prg[1] != 0x08 || !bytes.Contains(prg, []byte{0x64, 0x02, 0x80, 0xFE}) {
				t.Fatalf("prg % x", prg)
			}
		})
	}
}

// cc65 builds for the X16 with its cx16 target; oscar64 and llvm-mos are
// not checked against the X16 and refuse it.
func TestCCompilersForX16(t *testing.T) {
	root := t.TempDir()
	p := cPrograms(root)
	req := cRequest(root)
	req.Machine = "x16"
	plan, err := cc65Adapter{}.Plan(req, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range plan.Steps {
		if !strings.Contains(argString(s), "-t cx16") {
			t.Errorf("%s: %s", s.Tool, argString(s))
		}
	}
	if link := plan.Steps[len(plan.Steps)-1].Args; link[len(link)-1] != "cx16.lib" {
		t.Errorf("ld65 args %q", link)
	}
	if _, err := (oscar64Adapter{}).Plan(req, p); err == nil {
		t.Error("oscar64 planned for the X16")
	}
	if _, err := (llvmAdapter{}).Plan(req, p); err == nil {
		t.Error("llvm-mos planned for the X16")
	}
}
