package ide

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/preload"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

func preloadProject(t *testing.T) *project.Project {
	t.Helper()
	root := t.TempDir()
	toml := "name = \"p\"\n[[targets]]\nname = \"main\"\nsources = [\"a.asm\"]\npreload = [\"lib\"]\n[[targets]]\nname = \"lib\"\nsources = [\"b.asm\"]\n"
	p, err := project.Parse([]byte(toml), root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "x.prg"), []byte{0x00, 0xC2, 5, 6}, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPreloadSpecs(t *testing.T) {
	p := preloadProject(t)
	got := PreloadSpecs(p, "main", []PreloadSpec{{Target: "lib"}, {File: "x.prg"}})
	if len(got) != 2 || got[0].Target != "lib" || got[1].File != "x.prg" {
		t.Errorf("%v", got)
	}
	if got := PreloadSpecs(p, "lib", nil); len(got) != 0 {
		t.Errorf("lib: %v", got)
	}
}

func TestResolvePreload(t *testing.T) {
	p := preloadProject(t)
	ctx := context.Background()
	build := func(name string) (string, error) { return "x.prg", nil }
	blocks, err := ResolvePreload(ctx, p, "main", []PreloadSpec{{Target: "lib"}, {File: `x.prg`}}, build)
	if err != nil || len(blocks) != 2 || blocks[0].Addr != 0xC200 || len(blocks[0].Data) != 2 {
		t.Fatalf("%v %v", blocks, err)
	}
	for want, spec := range map[string]PreloadSpec{
		"does not exist":    {Target: "nope"},
		"itself":            {Target: "main"},
		"not a path":        {File: "../x.prg"},
		"only .prg":         {File: "a.asm"},
		"not more than one": {Target: "lib", File: "x.prg"},
		"more than one":     {Target: "lib", Data: true, Address: 1, Bytes: "01"},
		"is outside":        {Data: true, Address: 70000, Bytes: "01"},
		"I/O area":          {Data: true, Address: 0xD000, Bytes: "01"},
	} {
		if _, err := ResolvePreload(ctx, p, "main", []PreloadSpec{spec}, build); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: %v (want %q)", spec, err, want)
		}
	}
	if err := CheckPreload(blocks[:1], filepath.Join(p.Root, "x.prg"), "main"); err == nil || !strings.Contains(err.Error(), "overlaps the program") {
		t.Errorf("overlap with the program: %v", err)
	}
}

// Run of a chosen program (Disk tab, graphics editor) in a project whose
// target has a `preload` key: the key belongs to the target, not to the
// chosen program, so the run is not refused (audit 74, B2).
func TestChosenProgramIgnoresTheTargetsPreload(t *testing.T) {
	toml := "[[targets]]\nname = \"main\"\nsources = [\"a.bas\"]\npreload = [\"lib\"]\n[[targets]]\nname = \"lib\"\nsources = [\"b.bas\"]\n"
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n", "b.bas": "10 print 2\n"}, toml)
	prg := filepath.Join(t.TempDir(), "game.prg")
	if err := os.WriteFile(prg, []byte{0x01, 0x08, 0, 0, 0}, 0o644); err != nil {
		t.Fatal(err)
	}
	r.ctl.deps.StartProgram = func(context.Context, Session, string) error { return nil }
	for _, p := range []string{prg, "/x/game.d64"} {
		if st := r.job(Job{Target: "main", Program: p}); st.Kind != KindRunning {
			t.Fatalf("%s: status %+v err %v", p, st, st.Err)
		}
	}
}

// The errors of a preload carry a key and the values of the message, so the
// UI words them in its language; Error stays the English text.
func TestPreloadErrorsAreKeyed(t *testing.T) {
	p := preloadProject(t)
	_, err := ResolvePreload(context.Background(), p, "main", []PreloadSpec{{Target: "nope"}}, nil)
	var k *toolchain.Keyed
	if !errors.As(err, &k) || k.Key != "preload_no_target" || !strings.HasPrefix(k.Arg, "nope"+toolchain.ArgSep) {
		t.Fatalf("%#v %v", k, err)
	}
	if !strings.Contains(err.Error(), "does not exist") {
		t.Error(err)
	}
}

func TestResolvePreloadData(t *testing.T) {
	p := preloadProject(t)
	// Bytes in the target's own key reach the specs, and resolve to a block
	// that is not read from a file.
	p.Targets[0].Preload = append(p.Targets[0].Preload, project.PreloadItem{Data: true, Address: 0xCF2D, Bytes: "46 32"})
	specs := PreloadSpecs(p, "main", []PreloadSpec{{Data: true, Address: 0xCF2D, Bytes: "46 32"}})
	if len(specs) != 2 || !specs[1].Data {
		t.Fatalf("specs %v", specs)
	}
	blocks, err := ResolvePreload(context.Background(), p, "main", specs[1:], nil)
	if err != nil || len(blocks) != 1 || blocks[0].Addr != 0xCF2D || string(blocks[0].Data) != "F2" {
		t.Fatalf("%v %v", blocks, err)
	}
	if err := CheckPreload(blocks, filepath.Join(p.Root, "none.d64"), "main"); err != nil {
		t.Error(err)
	}
	more := []preload.Block{{Name: "lib", Addr: 0xCF00, Data: make([]byte, 0x40)}}
	if err := CheckPreload(append(blocks, more...), "", "main"); err == nil || !strings.Contains(err.Error(), "overlaps preload") {
		t.Errorf("overlap with a block: %v", err)
	}
}
