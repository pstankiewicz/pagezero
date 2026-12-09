package templates_test

import (
	"context"
	"os"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/lang/basic"
	"pagezero/internal/project"
	"pagezero/internal/templates"
	"pagezero/internal/toolchain"
)

// buildTemplate makes a template and builds its main target with the
// built-in tools; the build must be clean.
func buildTemplate(t *testing.T, id string) (*build.Result, *project.Project) {
	t.Helper()
	dir, err := templates.Create(id, "T "+id, t.TempDir())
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
		t.Fatalf("%s: build failed: %+v\n%s", id, res.Diagnostics, res.ToolOutput)
	}
	for _, d := range res.Diagnostics {
		if d.Severity != toolchain.Info {
			t.Errorf("%s: %v", id, d)
		}
	}
	return res, p
}

// The Plus/4 and C128 templates build for their machine: the PRG loads
// where its BASIC starts, BASIC is tokenized in the machine's dialect, and
// the SYS line of the machine code calls the code right behind the stub.
func TestPlus4AndC128TemplatesBuild(t *testing.T) {
	for _, c := range []struct {
		id, machine, dialect string
		load                 uint16
	}{
		{"plus4-basic", "plus4", "basic35", 0x1001},
		{"plus4-asm", "plus4", "", 0x1001},
		{"c128-basic", "c128", "basic7", 0x1C01},
		{"c128-asm", "c128", "", 0x1C01},
	} {
		tpl, _ := templates.Get(c.id)
		if tpl.Machine != c.machine || tpl.Expansions() != nil {
			t.Errorf("%s: machine %q", c.id, tpl.Machine)
		}
		res, p := buildTemplate(t, c.id)
		if p.Machine != c.machine || res.LoadAddress != c.load || res.Dialect != c.dialect {
			t.Errorf("%s: machine %s load $%04X dialect %q", c.id, p.Machine, res.LoadAddress, res.Dialect)
		}
		prg, err := os.ReadFile(res.Output)
		if err != nil {
			t.Fatal(err)
		}
		if int(prg[0])|int(prg[1])<<8 != int(c.load) {
			t.Errorf("%s: PRG header % X", c.id, prg[:2])
		}
		if c.dialect == "" {
			start, ok := res.Debug.Lookup("start")
			sys, ok2 := basic.SysAddressAt(prg, c.load)
			if !ok || !ok2 || sys != uint16(start.Addr) || sys != c.load+12 {
				t.Errorf("%s: SYS %d %v, start %+v", c.id, sys, ok2, start)
			}
			continue
		}
		d, _ := basic.DialectByID(c.dialect)
		if got := basic.DetectDialect(prg); got != d {
			t.Errorf("%s: the PRG reads as %v", c.id, got)
		}
	}
}
