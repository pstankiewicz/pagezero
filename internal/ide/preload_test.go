package ide

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/project"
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
		"does not exist":   {Target: "nope"},
		"itself":           {Target: "main"},
		"not a path":       {File: "../x.prg"},
		"only .prg":        {File: "a.asm"},
		"target or a file": {Target: "lib", File: "x.prg"},
	} {
		if _, err := ResolvePreload(ctx, p, "main", []PreloadSpec{spec}, build); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: %v (want %q)", spec, err, want)
		}
	}
	if err := CheckPreload(blocks[:1], filepath.Join(p.Root, "x.prg"), "main"); err == nil || !strings.Contains(err.Error(), "overlaps the program") {
		t.Errorf("overlap with the program: %v", err)
	}
}
