package toolchain

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestExomizerOption(t *testing.T) {
	for _, ok := range []string{"-q", "-B", "-n", "-x1", "-x3", "-p1", "-p32", "-p9"} {
		if !ExomizerOption(ok) {
			t.Errorf("%q should be allowed", ok)
		}
	}
	for _, bad := range []string{"", "-o", "-o/x", "-p0", "-p33", "-p100", "-p", "-x0", "-x4", "-s", "--help", "-t64", "@list", "sys", "-q -B", "-l"} {
		if ExomizerOption(bad) {
			t.Errorf("%q must not be allowed", bad)
		}
	}
}

func abs(parts ...string) string {
	return filepath.Join(append([]string{string(filepath.Separator)}, parts...)...)
}

func TestPlanPackExomizer(t *testing.T) {
	in, out, exe := abs("p", "main.prg"), abs("p", ".tmp.prg"), abs("opt", "exomizer")
	cases := []struct {
		name string
		req  PackRequest
		want []string
	}{
		{"start", PackRequest{ID: "exomizer", In: in, Out: out, Start: 0x810, HasStart: true, Options: []string{"-q"}},
			[]string{"sfx", "0x0810", "-q", "-o", out, in}},
		{"sys", PackRequest{ID: "exomizer", In: in, Out: out}, []string{"sfx", "sys", "-o", out, in}},
		{"basic", PackRequest{ID: "exomizer", In: in, Out: out, Basic: true}, []string{"sfx", "basic", "-o", out, in}},
	}
	for _, c := range cases {
		plan, err := PlanPack(c.req, exe)
		if err != nil {
			t.Fatal(c.name, err)
		}
		if len(plan.Steps) != 1 || plan.Steps[0].Path != exe || strings.Join(plan.Steps[0].Args, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s: %+v, want %q", c.name, plan.Steps, c.want)
		}
	}
	if _, err := PlanPack(PackRequest{ID: "exomizer", In: in, Out: out, Options: []string{"-o/etc/x"}}, exe); err == nil {
		t.Error("a forbidden option must be refused")
	}
	if _, err := PlanPack(PackRequest{ID: "exomizer", In: in, Out: in}, exe); err == nil {
		t.Error("input and output must differ")
	}
	if _, err := PlanPack(PackRequest{ID: "exomizer", In: in, Out: out}, "exomizer"); err == nil {
		t.Error("a relative program path must be refused")
	}
}

func TestPlanPackCustom(t *testing.T) {
	in, out, prog := abs("p", "main.prg"), abs("p", ".tmp.prg"), abs("opt", "pk")
	req := PackRequest{ID: "pk", In: in, Out: out, Program: prog, Args: []string{"-s{start}", "{in}", "{out}", "-x"}, Start: 0x80d, HasStart: true}
	plan, err := PlanPack(req, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.Steps[0].Args; strings.Join(got, "|") != "-s0x080D|"+in+"|"+out+"|-x" {
		t.Fatalf("args %q", got)
	}
	req.HasStart = false
	if _, err := PlanPack(req, ""); err == nil {
		t.Error("{start} without pack_start must be refused")
	}
	req.Program = "pk"
	req.HasStart = true
	if _, err := PlanPack(req, ""); err == nil {
		t.Error("a relative program must be refused")
	}
}

func TestPackDiagnosticsAreDefensive(t *testing.T) {
	out := "Exomizer 3.1.2\r\nerror: cannot open file\r\nWARNING: truncated\nERROR:x\x01y\nerrors found\n  error: indented\nnoise\n"
	ds := PackDiagnostics("exomizer", out)
	if len(ds) != 4 {
		t.Fatalf("%d diagnostics: %+v", len(ds), ds)
	}
	if ds[0].Severity != Error || ds[0].Message != "cannot open file" || ds[1].Severity != Warning || ds[2].Message != "xy" || ds[3].Message != "indented" {
		t.Fatalf("%+v", ds)
	}
	if ds[0].Tool != "exomizer" {
		t.Fatal("tool label missing")
	}

	// A flood of lines and a very long line stay bounded.
	flood := strings.Repeat("error: "+strings.Repeat("x", 1000)+"\n", 5000)
	ds = PackDiagnostics("p", flood)
	if len(ds) != maxPackDiags {
		t.Fatalf("%d diagnostics, want %d", len(ds), maxPackDiags)
	}
	for _, d := range ds {
		if len(d.Message) > maxPackDiagText {
			t.Fatalf("message of %d bytes", len(d.Message))
		}
	}
	// Text beyond the cap is not read at all.
	late := strings.Repeat(" \n", PackOutputMax) + "error: too late\n"
	if ds := PackDiagnostics("p", late); len(ds) != 0 {
		t.Fatalf("read past the cap: %+v", ds)
	}
}
