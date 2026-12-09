package build

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/gfxfile"
	"pagezero/internal/project"
	"pagezero/internal/settings"
)

const tilesProject = `name = "t"

[[targets]]
name = "main"
sources = ["main.asm"]
assembler = "zpasm"

[[tiles]]
file = "gfx/level.ctm"
out = "gfx/level"
map = "columns"
include = "acme"
`

// tilesFixture makes a project folder with a CharPad file of a 3x2 map.
func tilesFixture(t *testing.T) (*project.Project, string) {
	t.Helper()
	root := t.TempDir()
	m, err := gfx.NewTileMap(gfx.TileHires, 2, 2, 3, 2)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := gfxfile.WriteCTM(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "gfx"), 0o755); err != nil {
		t.Fatal(err)
	}
	for n, b := range map[string][]byte{
		"gfx/level.ctm": raw, "pagezero.toml": []byte(tilesProject),
		"main.asm": []byte("* = $2000\n!source \"gfx/level.inc\"\n"),
	} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(n)), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, err := project.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return p, root
}

func setTime(t *testing.T, path string, d time.Duration) {
	t.Helper()
	tm := time.Now().Add(d)
	if err := os.Chtimes(path, tm, tm); err != nil {
		t.Fatal(err)
	}
}

func TestRegenerateTiles(t *testing.T) {
	p, root := tilesFixture(t)
	ctm := filepath.Join(root, "gfx", "level.ctm")
	mapBin := filepath.Join(root, "gfx", "level_map.bin")
	inc := filepath.Join(root, "gfx", "level.inc")
	setTime(t, ctm, -time.Hour)
	setTime(t, filepath.Join(root, "pagezero.toml"), -time.Hour)

	// Missing: written.
	if d := RegenerateTiles(p); len(d) != 0 {
		t.Fatalf("%v", d)
	}
	b, err := os.ReadFile(mapBin)
	if err != nil || len(b) != 6 {
		t.Fatalf("map %v %v", b, err)
	}
	if _, err := os.Stat(inc); err != nil {
		t.Fatal(err)
	}

	// Newer than the .ctm: left alone (a marker byte stays).
	if err := os.WriteFile(mapBin, []byte("marker"), 0o644); err != nil {
		t.Fatal(err)
	}
	if d := RegenerateTiles(p); len(d) != 0 {
		t.Fatalf("%v", d)
	}
	if b, _ := os.ReadFile(mapBin); string(b) != "marker" {
		t.Error("an up to date file was written again")
	}

	// Older than the .ctm: written again.
	setTime(t, mapBin, -2*time.Hour)
	if d := RegenerateTiles(p); len(d) != 0 {
		t.Fatalf("%v", d)
	}
	if b, _ := os.ReadFile(mapBin); len(b) != 6 {
		t.Errorf("not regenerated: %q", b)
	}
	if _, err := os.Stat(filepath.Join(root, "gfx", ".pagezero-tmp")); err == nil {
		t.Error("temporary file left")
	}

	// A missing include file counts as stale, too.
	if err := os.Remove(inc); err != nil {
		t.Fatal(err)
	}
	if d := RegenerateTiles(p); len(d) != 0 {
		t.Fatalf("%v", d)
	}
	if _, err := os.Stat(inc); err != nil {
		t.Error("the include file was not written again")
	}

	// A newer project file (the layout may have changed) is stale, too.
	if err := os.WriteFile(mapBin, []byte("marker"), 0o644); err != nil {
		t.Fatal(err)
	}
	setTime(t, mapBin, -30*time.Minute)
	setTime(t, filepath.Join(root, "pagezero.toml"), -10*time.Minute)
	setTime(t, ctm, -time.Hour)
	if d := RegenerateTiles(p); len(d) != 0 {
		t.Fatalf("%v", d)
	}
	if b, _ := os.ReadFile(mapBin); len(b) != 6 {
		t.Error("not regenerated after the project file changed")
	}
}

func TestRegenerateTilesProblems(t *testing.T) {
	p, root := tilesFixture(t)
	ctm := filepath.Join(root, "gfx", "level.ctm")

	// A broken .ctm: a problem that names it.
	if err := os.WriteFile(ctm, []byte("CTM\x07junk"), 0o644); err != nil {
		t.Fatal(err)
	}
	d := RegenerateTiles(p)
	if len(d) != 1 || d[0].File != "gfx/level.ctm" || d[0].Key != KeyTilesGen || d[0].Arg == "" {
		t.Fatalf("%+v", d)
	}
	// The build stops with that problem.
	res, err := Build(context.Background(), p, "main", Options{Settings: settings.Settings{}})
	if err != nil || res.OK || len(res.Diagnostics) != 1 || res.Diagnostics[0].File != "gfx/level.ctm" {
		t.Fatalf("%+v %v", res, err)
	}

	// A missing .ctm with no files: a problem; with all files there: none.
	if err := os.Remove(ctm); err != nil {
		t.Fatal(err)
	}
	if d := RegenerateTiles(p); len(d) != 1 {
		t.Fatalf("missing: %+v", d)
	}
	for _, n := range []string{"_chars.bin", "_attribs.bin", "_map.bin", ".inc"} {
		if err := os.WriteFile(filepath.Join(root, "gfx", "level"+n), []byte{1}, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if d := RegenerateTiles(p); len(d) != 0 {
		t.Fatalf("files without the .ctm: %+v", d)
	}
}

// TestBuildUsesGeneratedFiles builds a program with the built-in assembler
// that includes the generated file and checks the map is in it.
func TestBuildUsesGeneratedFiles(t *testing.T) {
	p, root := tilesFixture(t)
	res, err := Build(context.Background(), p, "main", Options{Settings: settings.Settings{}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("%+v", res.Diagnostics)
	}
	prg, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := os.ReadFile(filepath.Join(root, "gfx", "level_map.bin"))
	if !bytes.Contains(prg, want) || len(want) != 6 {
		t.Errorf("the map is not in the program")
	}
}
