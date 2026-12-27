package builtin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/lang/basic"
	"pagezero/internal/toolchain"
)

func memDiag(_ any, ds []toolchain.Diagnostic, key string) *toolchain.Diagnostic {
	for i := range ds {
		if ds[i].Key == key {
			return &ds[i]
		}
	}
	return nil
}

func TestBASICMemoryEstimate(t *testing.T) {
	src := "10 dim a(9)\n20 x=1\n30 print \"hi\"\n"
	p := newProject(t, "[[targets]]\nsources = [\"game.bas\"]\n", map[string]string{"game.bas": src})
	res := buildTarget(t, p)
	if !res.OK || res.BasicMemory == nil {
		t.Fatalf("result: %+v %v", res, res.Diagnostics)
	}
	prg, err := os.ReadFile(filepath.Join(p.Root, "build", "main.prg"))
	if err != nil {
		t.Fatal(err)
	}
	m := res.BasicMemory
	if m.Program != len(prg)-2 || m.Variables != 7 || m.Arrays != 5+2+10*5 || m.Unknown == nil || len(m.Unknown) != 0 {
		t.Fatalf("estimate: %+v", m)
	}
	if m.Limit != basic.MemoryDefaultLimit || m.Free != m.Limit-m.Program-m.Variables-m.Arrays || m.StringsCounted || m.TopAssumed {
		t.Fatalf("estimate: %+v", m)
	}
	if len(res.Diagnostics) != 0 {
		t.Fatalf("diagnostics: %v", res.Diagnostics)
	}
}

func TestBASICMemoryTargetLoadAddress(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"g.bas\"]\nbasic_start = 4097\n", map[string]string{"g.bas": "10 print 1\n"})
	res := buildTarget(t, p)
	if !res.OK || res.BasicMemory == nil || res.BasicMemory.Limit != 0xA000-4097 {
		t.Fatalf("%+v %v", res.BasicMemory, res.Diagnostics)
	}
}

func TestBASICMemoryLowWarning(t *testing.T) {
	// 7501 floats are 37505 bytes: under 2048 of the 38911 bytes are left.
	p := newProject(t, "[[targets]]\nsources = [\"g.bas\"]\n", map[string]string{"g.bas": "10 dim a(7500)\n"})
	res := buildTarget(t, p)
	d := memDiag(nil, res.Diagnostics, "bas_mem_low")
	if !res.OK || d == nil || d.Severity != toolchain.Warning || d.Line != 0 {
		t.Fatalf("ok=%v %v", res.OK, res.Diagnostics)
	}
	if !strings.Contains(d.Message, "OUT OF MEMORY") || res.BasicMemory.Free >= basic.LowMemory || res.BasicMemory.Free < 0 {
		t.Fatalf("%q %+v", d.Message, res.BasicMemory)
	}
}

func TestBASICMemoryOverflowIsAnError(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"g.bas\"]\n", map[string]string{"g.bas": "10 dim a(9000)\n"})
	res := buildTarget(t, p)
	d := memDiag(nil, res.Diagnostics, "bas_mem_over")
	if res.OK || d == nil || d.Severity != toolchain.Error {
		t.Fatalf("ok=%v %v", res.OK, res.Diagnostics)
	}
	if res.BasicMemory == nil || res.BasicMemory.Free >= 0 {
		t.Fatalf("%+v", res.BasicMemory)
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build", "main.prg")); err == nil {
		t.Fatal("a program that does not fit was written")
	}
}

func TestBASICMemoryMovedTop(t *testing.T) {
	// With the top at $8000 the same array no longer fits.
	src := "10 poke 56,128:clr\n20 dim a(6500)\n"
	p := newProject(t, "[[targets]]\nsources = [\"g.bas\"]\n", map[string]string{"g.bas": src})
	res := buildTarget(t, p)
	if res.BasicMemory == nil || !res.BasicMemory.TopMoved || res.BasicMemory.Limit != 0x8000-0x0801 {
		t.Fatalf("%+v %v", res.BasicMemory, res.Diagnostics)
	}
	if res.OK || memDiag(nil, res.Diagnostics, "bas_mem_over") == nil {
		t.Fatalf("ok=%v %v", res.OK, res.Diagnostics)
	}
}

func TestBASICMemoryUnreadableTop(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"g.bas\"]\n", map[string]string{"g.bas": "10 poke 56,peek(56)-8\n20 dim a(n)\n"})
	res := buildTarget(t, p)
	m := res.BasicMemory
	if !res.OK || m == nil || !m.TopAssumed || m.Limit != basic.MemoryDefaultLimit || len(m.Unknown) != 1 || m.Unknown[0] != "a" {
		t.Fatalf("%+v %v", m, res.Diagnostics)
	}
	if d := memDiag(nil, res.Diagnostics, "bas_mem_top"); d == nil || d.Severity != toolchain.Info {
		t.Fatalf("%v", res.Diagnostics)
	}
}

func TestSBASICMemoryEstimate(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"a.sbas\"]\n", map[string]string{"a.sbas": "dim grid%(19)\ncount = 1\nprint count\n"})
	res := buildTarget(t, p)
	m := res.BasicMemory
	if !res.OK || m == nil || m.Arrays != 5+2+20*2 || m.Variables != 7 {
		t.Fatalf("%+v %v", m, res.Diagnostics)
	}
	prg, err := os.ReadFile(filepath.Join(p.Root, "build", "main.prg"))
	if err != nil || m.Program != len(prg)-2 {
		t.Fatalf("program %d, file %d (%v)", m.Program, len(prg), err)
	}

	p = newProject(t, "[[targets]]\nsources = [\"a.sbas\"]\n", map[string]string{"a.sbas": "dim big(9000)\n"})
	res = buildTarget(t, p)
	if res.OK || memDiag(nil, res.Diagnostics, "bas_mem_over") == nil {
		t.Fatalf("ok=%v %v", res.OK, res.Diagnostics)
	}
}

func TestMemoryEstimateOnlyForC64BasicV2(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"a.sbas\"]\ndialect = \"simons\"\n", map[string]string{"a.sbas": "cls\nend\n"})
	if res := buildTarget(t, p); res.BasicMemory != nil {
		t.Fatalf("a Simons' BASIC build has an estimate: %+v", res.BasicMemory)
	}
}

func TestBASICMemoryUncertainOverflowIsAWarning(t *testing.T) {
	for _, c := range []struct{ name, src string }{
		// 9000 floats do not fit, but the top is not readable.
		{"top assumed", "10 poke 56,peek(56)-1\n20 dim a(9000)\n"},
		// The same array DIMmed in two branches: only one is counted, so the
		// estimate is uncertain.
		{"redim", "10 if x then dim a(9000):goto 30\n20 dim a(9000)\n30 end\n"},
		// Implicit arrays alone (11 elements per dimension) push it over.
		{"implicit", "10 a(1,1,1,1,1)=1:b(1,1,1,1,1)=1:c(1,1,1,1,1)=1:d(1,1,1,1,1)=1:e(1,1,1,1,1)=1\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newProject(t, "[[targets]]\nsources = [\"g.bas\"]\n", map[string]string{"g.bas": c.src})
			res := buildTarget(t, p)
			d := memDiag(nil, res.Diagnostics, "bas_mem_low")
			if !res.OK || d == nil || d.Severity != toolchain.Warning || res.BasicMemory.Free >= 0 || !strings.Contains(d.Message, "estimate") {
				t.Fatalf("ok=%v mem=%+v %v", res.OK, res.BasicMemory, res.Diagnostics)
			}
			if memDiag(nil, res.Diagnostics, "bas_mem_over") != nil {
				t.Fatalf("error for an uncertain estimate: %v", res.Diagnostics)
			}
		})
	}
}

// A BASIC build is never skipped as up to date, so the estimate is in every
// result (audit 72, R72-R6).
func TestBASICMemoryOnRepeatedIncrementalBuild(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"g.bas\"]\n", map[string]string{"g.bas": "10 print 1\n"})
	for i := 0; i < 2; i++ {
		res, err := build.Build(context.Background(), p, "main", build.Options{Compilers: Compilers(), Incremental: true})
		if err != nil || !res.OK || res.BasicMemory == nil {
			t.Fatalf("build %d: %v %+v", i, err, res)
		}
	}
}

// Arrays DIMmed after a CLR or in different branches are not added up into
// an error (audit 72, R72-B2): the build goes on with a warning.
func TestBASICMemoryClrAndBranchesAreOnlyWarnings(t *testing.T) {
	for _, src := range []string{
		"10 dim a(7000):clr:dim b(7000)\n",
		"10 m=2\n20 if m=1 then dim a(7000)\n30 if m=2 then dim b(7000)\n",
	} {
		p := newProject(t, "[[targets]]\nsources = [\"g.bas\"]\n", map[string]string{"g.bas": src})
		res := buildTarget(t, p)
		if !res.OK || memDiag(nil, res.Diagnostics, "bas_mem_over") != nil || memDiag(nil, res.Diagnostics, "bas_mem_low") == nil {
			t.Errorf("%q: ok=%v %v", src, res.OK, res.Diagnostics)
		}
	}
}
