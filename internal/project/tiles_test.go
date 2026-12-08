package project

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTilesParse(t *testing.T) {
	p, err := Parse([]byte(musicBase+`
[[tiles]]
file = "gfx/level.ctm"
out = "gfx/level"
map = "columns"
tiles = "planar"
include = "kickass"

[[tiles]]
file = "gfx/Title.CTM"
out = "gfx/title"
`), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Tiles) != 2 {
		t.Fatalf("%+v", p.Tiles)
	}
	if e := p.Tiles[0]; e.Map != MapColumns || e.Tiles != TilesPlanar || e.Include != "kickass" {
		t.Errorf("%+v", e)
	}
	// Defaults are filled in.
	if e := p.Tiles[1]; e.Map != MapRows || e.Tiles != TilesInterleaved || e.Include != "" {
		t.Errorf("%+v", e)
	}
	if e, ok := p.TilesByFile("gfx/level.ctm"); !ok || e.Out != "gfx/level" {
		t.Errorf("by file: %+v %v", e, ok)
	}
	if e, part, ok := p.TilesByOutput("gfx/level_tilecolours.bin"); !ok || part != "tilecolours" || e.File != "gfx/level.ctm" {
		t.Errorf("by output: %+v %q %v", e, part, ok)
	}
	if _, _, ok := p.TilesByOutput("gfx/level_other.bin"); ok {
		t.Error("an unknown part was found")
	}
}

func TestTilesRejects(t *testing.T) {
	cases := map[string]string{
		"no file":          "out = \"gfx/a\"\n",
		"no out":           "file = \"a.ctm\"\n",
		"not ctm":          "file = \"a.bin\"\nout = \"a\"\n",
		"file escapes":     "file = \"../a.ctm\"\nout = \"a\"\n",
		"out escapes":      "file = \"a.ctm\"\nout = \"../a\"\n",
		"out escapes deep": "file = \"a.ctm\"\nout = \"gfx/../../a\"\n",
		"file absolute":    "file = \"/tmp/a.ctm\"\nout = \"a\"\n",
		"out absolute":     "file = \"a.ctm\"\nout = \"/tmp/a\"\n",
		"file drive":       "file = \"C:/a.ctm\"\nout = \"a\"\n",
		"out drive":        "file = \"a.ctm\"\nout = \"C:/a\"\n",
		"file drive rel":   "file = \"C:a.ctm\"\nout = \"a\"\n",
		"file backslash":   "file = \"gfx\\\\a.ctm\"\nout = \"a\"\n",
		"out backslash":    "file = \"a.ctm\"\nout = \"gfx\\\\a\"\n",
		"out unc":          "file = \"a.ctm\"\nout = \"//host/share/a\"\n",
		"out reserved":     "file = \"a.ctm\"\nout = \"gfx/nul\"\n",
		"bad map":          "file = \"a.ctm\"\nout = \"a\"\nmap = \"diagonal\"\n",
		"bad tiles":        "file = \"a.ctm\"\nout = \"a\"\ntiles = \"zigzag\"\n",
		"bad include":      "file = \"a.ctm\"\nout = \"a\"\ninclude = \"masm\"\n",
		"include path":     "file = \"a.ctm\"\nout = \"a\"\ninclude = \"/usr/bin/acme\"\n",
		"program":          "file = \"a.ctm\"\nout = \"a\"\nprogram = \"/bin/sh\"\n",
		"command":          "file = \"a.ctm\"\nout = \"a\"\ncommand = \"x\"\n",
	}
	for name, body := range cases {
		if _, err := Parse([]byte(musicBase+"[[tiles]]\n"+body), t.TempDir()); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := Parse([]byte(musicBase+"[[tiles]]\nfile = \"a.ctm\"\nout = \"x\"\n[[tiles]]\nfile = \"b.ctm\"\nout = \"x\"\n"), t.TempDir()); err == nil {
		t.Error("the same out twice was accepted")
	}
}

func TestTilesTooMany(t *testing.T) {
	var b strings.Builder
	b.WriteString(musicBase)
	for i := 0; i <= MaxTiles; i++ {
		fmt.Fprintf(&b, "[[tiles]]\nfile = \"m%d.ctm\"\nout = \"m%d\"\n", i, i)
	}
	if _, err := Parse([]byte(b.String()), t.TempDir()); err == nil {
		t.Error("too many entries accepted")
	}
}

func TestTilesSymlinkOutsideRefused(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "gfx")); err != nil {
		t.Skip("no symbolic links:", err)
	}
	if _, err := Parse([]byte(musicBase+"[[tiles]]\nfile = \"a.ctm\"\nout = \"gfx/a\"\n"), root); err == nil {
		t.Error("an out below a link that leaves the project was accepted")
	}
}

func TestSplitTilePart(t *testing.T) {
	for in, want := range map[string][2]string{
		"gfx/level_map.bin":          {"gfx/level", "map"},
		"level_chars.bin":            {"level", "chars"},
		"a/B_TILETAGS.BIN":           {"a/B", "tiletags"},
		"level_tilecolours.bin":      {"level", "tilecolours"},
		"level_attribs.bin":          {"level", "attribs"},
		"level_tiles.bin":            {"level", "tiles"},
		"level.bin":                  {"", ""},
		"_map.bin":                   {"", ""},
		"gfx/level_map.bin.backup":   {"", ""},
		"gfx/level_overview.bin":     {"", ""},
		"gfx/level_tilecolours.bin2": {"", ""},
	} {
		b, part, ok := SplitTilePart(in)
		if (want[0] != "") != ok || b != want[0] || part != want[1] {
			t.Errorf("%q: %q %q %v", in, b, part, ok)
		}
	}
}

func TestSetTilesKeepsText(t *testing.T) {
	orig := "# my project\r\n" + strings.ReplaceAll(musicBase, "\n", "\r\n")
	root := writeProjectFile(t, orig)
	if err := SetTiles(root, Tiles{File: "gfx/a.ctm", Out: "gfx/a", Include: "acme"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(root, FileName))
	if !strings.HasPrefix(string(b), orig) {
		t.Errorf("the text before the entry changed:\n%q", b)
	}
	if strings.Contains(strings.ReplaceAll(string(b), "\r\n", ""), "\n") {
		t.Errorf("an LF line end in a CRLF file:\n%q", b)
	}
	// Another entry, then change the first one: the second and the comment stay.
	if err := SetTiles(root, Tiles{File: "gfx/b.ctm", Out: "gfx/b"}); err != nil {
		t.Fatal(err)
	}
	if err := SetTiles(root, Tiles{File: "gfx/a.ctm", Out: "gfx/a2", Map: "columns", Tiles: "planar", Include: "c"}); err != nil {
		t.Fatal(err)
	}
	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Tiles) != 2 {
		t.Fatalf("%+v", p.Tiles)
	}
	if e := p.Tiles[0]; e.File != "gfx/a.ctm" || e.Out != "gfx/a2" || e.Map != "columns" || e.Tiles != "planar" || e.Include != "c" {
		t.Errorf("%+v", e)
	}
	if e := p.Tiles[1]; e.File != "gfx/b.ctm" || e.Out != "gfx/b" {
		t.Errorf("%+v", e)
	}
	b, _ = os.ReadFile(filepath.Join(root, FileName))
	if !strings.HasPrefix(string(b), orig) {
		t.Errorf("the text before the entries changed:\n%q", b)
	}
	// A refused entry changes nothing.
	before := string(b)
	if err := SetTiles(root, Tiles{File: "../x.ctm", Out: "x"}); err == nil {
		t.Error("escape accepted")
	}
	if err := SetTiles(root, Tiles{File: "gfx/c.ctm", Out: "gfx/a2"}); err == nil {
		t.Error("a duplicate out was accepted")
	}
	after, _ := os.ReadFile(filepath.Join(root, FileName))
	if string(after) != before {
		t.Error("the file changed after a refused entry")
	}
}

func TestSetTilesReplacesInMiddle(t *testing.T) {
	root := writeProjectFile(t, musicBase+"\n[[tiles]]\nfile = \"a.ctm\" # the level\nout = \"a\"\n\n[[tiles]]\nfile = \"b.ctm\"\nout = \"b\"\n\n[profiles.debug]\ndefines = { X = 1 }\n")
	if err := SetTiles(root, Tiles{File: "a.ctm", Out: "aa", Include: "dasm"}); err != nil {
		t.Fatal(err)
	}
	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Tiles) != 2 || p.Tiles[0].Out != "aa" || p.Tiles[0].Include != "dasm" || p.Tiles[1].Out != "b" || p.Profiles["debug"].Defines["X"] != 1 {
		t.Errorf("%+v %+v", p.Tiles, p.Profiles)
	}
}
