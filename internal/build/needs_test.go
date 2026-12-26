package build

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

func tgt(name string, needs ...string) string {
	s := "[[targets]]\nname = \"" + name + "\"\nassembler = \"zpasm\"\nsources = [\"src/" + name + ".asm\"]\noutput = \"build/" + name + ".prg\"\n"
	if len(needs) > 0 {
		s += "needs = [\"" + strings.Join(needs, "\", \"") + "\"]\n"
	}
	return s + "\n"
}

func needsProject(t *testing.T, toml string, bad ...string) *project.Project {
	t.Helper()
	files := map[string]string{}
	for _, n := range []string{"a", "b", "c", "d", "main", "drive"} {
		files["src/"+n+".asm"] = goodSrc
	}
	for _, n := range bad {
		files["src/"+n+".asm"] = "* = $0801\n  bogus_op #1\n"
	}
	return newProject(t, toml, files)
}

func buildOrder(t *testing.T, p *project.Project, name string) ([]string, *Result, error) {
	t.Helper()
	var got []string
	needBuilt = func(n string) { got = append(got, n) }
	defer func() { needBuilt = nil }()
	res, err := Build(context.Background(), p, name, Options{Settings: settings.Default()})
	return got, res, err
}

func TestNeedsOrderAndTransitive(t *testing.T) {
	p := needsProject(t, tgt("main", "b")+tgt("b", "a")+tgt("a"))
	got, res, err := buildOrder(t, p, "main")
	if err != nil || !res.OK {
		t.Fatalf("%v %+v", err, res)
	}
	if strings.Join(got, ",") != "a,b" {
		t.Fatalf("order %v", got)
	}
	for _, n := range []string{"a", "b", "main"} {
		if _, err := os.Stat(filepath.Join(p.Root, "build", n+".prg")); err != nil {
			t.Fatalf("%s not built: %v", n, err)
		}
	}
}

func TestNeedsDiamondBuiltOnce(t *testing.T) {
	p := needsProject(t, tgt("main", "b", "c")+tgt("b", "d")+tgt("c", "d")+tgt("d"))
	got, res, err := buildOrder(t, p, "main")
	if err != nil || !res.OK {
		t.Fatalf("%v %+v", err, res)
	}
	if strings.Join(got, ",") != "d,b,c" {
		t.Fatalf("order %v", got)
	}
}

func TestNeedsUnknownAndCycle(t *testing.T) {
	p := needsProject(t, tgt("main")+tgt("a"))
	p.Targets[0].Needs = []string{"nope"}
	_, _, err := buildOrder(t, p, "main")
	if err == nil || !strings.Contains(err.Error(), `"nope"`) || !strings.Contains(err.Error(), "known targets: main, a") || keyOf(err) != "prj_needs_unknown" {
		t.Fatalf("unknown: %v", err)
	}
	p.Targets[0].Needs = []string{"a"}
	p.Targets[1].Needs = []string{"main"}
	_, _, err = buildOrder(t, p, "main")
	if err == nil || !strings.Contains(err.Error(), "main -> a -> main") || keyOf(err) != "prj_needs_cycle" {
		t.Fatalf("cycle: %v", err)
	}
	p.Targets[0].Needs = []string{"main"}
	_, _, err = buildOrder(t, p, "main")
	if err == nil || !strings.Contains(err.Error(), "main -> main") {
		t.Fatalf("self: %v", err)
	}
}

func TestNeedsFailureNamesTarget(t *testing.T) {
	p := needsProject(t, tgt("main", "b")+tgt("b", "a")+tgt("a"), "a")
	got, res, err := buildOrder(t, p, "main")
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || len(got) != 0 {
		t.Fatalf("should stop: ok=%v built=%v", res.OK, got)
	}
	last := res.Diagnostics[len(res.Diagnostics)-1]
	if last.Key != "bld_needs_failed" || !strings.Contains(last.Message, `"a"`) || res.Target != "main" {
		t.Fatalf("diag %+v", last)
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build", "main.prg")); err == nil {
		t.Fatal("main built despite failed need")
	}
}

func TestNeedsStaleOutputRebuilt(t *testing.T) {
	p := needsProject(t, tgt("main", "drive")+tgt("drive"))
	src := filepath.Join(p.Root, "src", "main.asm")
	if err := os.WriteFile(src, []byte("* = $0801\n!binary \"../build/drive.prg\",,2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	build := func() int {
		res, err := Build(context.Background(), p, "main", Options{Settings: settings.Default()})
		if err != nil || !res.OK {
			t.Fatalf("%v %+v", err, res)
		}
		return res.Size
	}
	first := build() // a fresh copy: build/drive.prg does not exist yet
	if err := os.WriteFile(filepath.Join(p.Root, "src", "drive.asm"), []byte("* = $0801\n  lda #1\n  lda #2\n  lda #3\n  rts\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if second := build(); second <= first {
		t.Fatalf("changed drive was not rebuilt before main: %d then %d", first, second)
	}
}

func TestNeedsWithDiskPrograms(t *testing.T) {
	disk := "[[targets]]\nname = \"disk\"\nlanguage = \"disk\"\noutput = \"build/d.d64\"\nneeds = [\"a\"]\nprograms = [{ target = \"main\", name = \"game\" }]\n\n"
	p := needsProject(t, tgt("main", "a")+tgt("a")+disk)
	got, res, err := buildOrder(t, p, "disk")
	if err != nil || !res.OK {
		t.Fatalf("%v %+v", err, res)
	}
	// a is needed by the disk and by main (a program of the disk): once.
	if strings.Join(got, ",") != "a" {
		t.Fatalf("order %v", got)
	}
}

func keyOf(err error) string {
	var k *toolchain.Keyed
	if errors.As(err, &k) {
		return k.Key
	}
	return ""
}
