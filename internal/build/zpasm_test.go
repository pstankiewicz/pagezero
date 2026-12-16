package build

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

const zpMain = `!macro border .c {
        lda #.c
        sta $d020
}
        * = $0801
start   +border 1
        +border 2
        jsr lib
        rts
!source "inc/lib.asm"
`

func zpProject(t *testing.T, toml string) (res *Result, rootDir string) {
	t.Helper()
	p := newProject(t, toml, map[string]string{
		"src/main.asm":    zpMain,
		"src/inc/lib.asm": "lib      inc $d021\n         rts\n",
	})
	r, err := Build(context.Background(), p, "main", Options{Settings: settings.Default(), Programs: &toolchain.Programs{}})
	if err != nil {
		t.Fatal(err)
	}
	return r, p.Root
}

func TestBuildZPAsm(t *testing.T) {
	// the entry includes a file below its own folder; zpasm is chosen as
	// no external assembler is available
	res, root := zpProject(t, "[[targets]]\nsources = [\"src/main.asm\"]\n")
	if !res.OK || res.Tool != "zpasm" || res.LoadAddress != 0x0801 {
		t.Fatalf("result: %+v", res)
	}
	prg, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0x01, 0x08, 0xa9, 1, 0x8d, 0x20, 0xd0, 0xa9, 2, 0x8d, 0x20, 0xd0, 0x20, 0x0f, 0x08, 0x60, 0xee, 0x21, 0xd0, 0x60}
	if string(prg) != string(want) {
		t.Fatalf("prg = % x\nwant  % x", prg, want)
	}
	// side files next to the output
	for _, f := range []string{res.Artifacts.Labels, res.Artifacts.DebugInfo} {
		if f == "" {
			t.Fatalf("artifacts = %+v", res.Artifacts)
		}
		if _, err := os.Stat(f); err != nil {
			t.Fatal(err)
		}
		if rel, _ := filepath.Rel(root, f); strings.HasPrefix(rel, "..") {
			t.Fatalf("%s is outside the project", f)
		}
	}
	d := res.Debug
	if d == nil || len(d.Warnings) != 0 {
		t.Fatalf("debug info: %+v", d)
	}
	// The build records the state of every source file of the map.
	if st, ok := d.Stamps["src/main.asm"]; !ok || st.Size <= 0 || st.ModTime == 0 {
		t.Fatalf("stamps = %+v", d.Stamps)
	}
	if _, ok := d.Stamps["src/inc/lib.asm"]; !ok {
		t.Fatalf("no stamp for the include: %+v", d.Stamps)
	}
	loc, ok := d.LineAt(0x0806)
	if !ok || loc.File != "src/main.asm" || loc.Line != 2 || !strings.Contains(loc.Via, "macro border") {
		t.Fatalf("LineAt = %+v %v", loc, ok)
	}
	if loc, ok := d.LineAt(0x080f); !ok || loc.File != "src/inc/lib.asm" || loc.Line != 1 {
		t.Fatalf("LineAt(lib) = %+v %v", loc, ok)
	}
	if s, ok := d.Lookup("lib"); !ok || s.Addr != 0x080f {
		t.Fatalf("lib = %+v %v", s, ok)
	}
}

func TestBuildZPAsmChosenExplicitlyAndByDialect(t *testing.T) {
	res, _ := zpProject(t, "[[targets]]\nassembler = \"zpasm-acme\"\nsources = [\"src/main.asm\"]\n")
	if !res.OK || res.Tool != "zpasm" {
		t.Fatalf("result: %+v", res)
	}
	// a 64tass source, the tool is not available: built in, 64tass syntax
	p := newProject(t, "[[targets]]\nsources = [\"a.asm\"]\n", map[string]string{"a.asm": ".cpu \"6502\"\n* = $0801\n  .byte 1, 2\n"})
	r, err := Build(context.Background(), p, "main", Options{Programs: &toolchain.Programs{}})
	if err != nil || !r.OK || r.Tool != "zpasm" || r.Size != 4 {
		t.Fatalf("err %v, result %+v", err, r)
	}
	// the dialect can be forced
	p = newProject(t, "[[targets]]\nassembler = \"zpasm-64tass\"\nsources = [\"a.asm\"]\n", map[string]string{"a.asm": "* = $0801\n  .byte 1, 2\n"})
	r, err = Build(context.Background(), p, "main", Options{Programs: &toolchain.Programs{}})
	if err != nil || !r.OK || r.Size != 4 {
		t.Fatalf("err %v, result %+v", err, r)
	}
}

func TestBuildZPAsmErrors(t *testing.T) {
	p := newProject(t, "[[targets]]\nassembler = \"zpasm\"\nsources = [\"a.asm\"]\n", map[string]string{
		"a.asm": "* = $0801\n  lda nothere\n  sta #1\n",
	})
	res, err := Build(context.Background(), p, "main", Options{Programs: &toolchain.Programs{}})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || len(res.Diagnostics) != 2 {
		t.Fatalf("result: %+v", res)
	}
	d := res.Diagnostics[0]
	if d.File != "a.asm" || d.Line != 2 || d.Col != 7 || d.Severity != toolchain.Error || d.Tool != "zpasm" || !strings.Contains(d.Message, "not defined") {
		t.Fatalf("diagnostic = %+v", d)
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build")); err == nil {
		// nothing may be left behind by a failed build
		entries, _ := os.ReadDir(filepath.Join(p.Root, "build"))
		if len(entries) != 0 {
			t.Fatalf("files left behind: %v", entries)
		}
	}
	if res.Debug != nil {
		t.Fatal("a failed build has debug info")
	}
}

func TestBuildZPAsmRefusesLeavingTheProject(t *testing.T) {
	p := newProject(t, "[[targets]]\nassembler = \"zpasm\"\nsources = [\"a.asm\"]\n", map[string]string{
		"a.asm": "* = $0801\n!source \"..\\\\outside.asm\"\n",
	})
	res, err := Build(context.Background(), p, "main", Options{Programs: &toolchain.Programs{}})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || !strings.Contains(res.Diagnostics[0].Message, "leaves the project") {
		t.Fatalf("result: %+v", res.Diagnostics)
	}
	// a symbolic link to a file outside the project is refused too
	if runtime.GOOS == "windows" {
		return
	}
	outside := filepath.Join(t.TempDir(), "secret.asm")
	if err := os.WriteFile(outside, []byte(" nop\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(p.Root, "link.asm")); err != nil {
		t.Skip("no symbolic links")
	}
	if err := os.WriteFile(filepath.Join(p.Root, "a.asm"), []byte("* = $0801\n!source \"link.asm\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = Build(context.Background(), p, "main", Options{Programs: &toolchain.Programs{}})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK {
		t.Fatalf("an include through a symbolic link out of the project was accepted")
	}
}

func TestBuildZPAsmNamesTheAssumedDialect(t *testing.T) {
	build := func(src string) *Result {
		t.Helper()
		p := newProject(t, "[[targets]]\nsources = [\"src/main.asm\"]\n", map[string]string{"src/main.asm": src})
		r, err := Build(context.Background(), p, "main", Options{Settings: settings.Default(), Programs: &toolchain.Programs{}})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	// no dialect sign: read as ACME, so the message says so
	r := build("* = $0801\n  .byte 1\n")
	if r.OK || len(r.Diagnostics) == 0 {
		t.Fatalf("result: %+v", r)
	}
	d := r.Diagnostics[0]
	if d.Key != "bld_zpasm_assumed_acme" || d.Arg != ".byte" || !strings.Contains(d.Message, "ACME") || !strings.Contains(d.Message, "assembler = \"64tass\"") {
		t.Fatalf("diagnostic = %+v", d)
	}
	// at column 1 ACME reads the directive as a label: same message
	r = build("* = $0801\n.byte 1,2\n")
	if r.OK || len(r.Diagnostics) == 0 || r.Diagnostics[0].Key != "bld_zpasm_assumed_acme" || r.Diagnostics[0].Arg != ".byte" {
		t.Fatalf("column 1: %+v", r.Diagnostics)
	}
	// an ACME sign was there: the plain syntax error stays
	r = build("!to \"x.prg\"\n* = $0801\n  .byte 1\n")
	if r.OK || len(r.Diagnostics) == 0 || r.Diagnostics[0].Key != "" {
		t.Fatalf("with a sign: %+v", r.Diagnostics)
	}
}
