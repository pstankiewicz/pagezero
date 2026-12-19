package tilegen

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/gfxfile"
	"pagezero/internal/project"
)

// sample makes a project of 2x2 tiles, 3 tiles, a 5x3 map whose cells are
// all different from their neighbours, per tile colours and tags. With wide
// it has more than 256 characters, so the tile data is 16 bit.
func sample(t testing.TB, wide bool) *gfx.TileMap {
	t.Helper()
	m, err := gfx.NewTileMap(gfx.TileHires, 2, 2, 5, 3)
	if err != nil {
		t.Fatal(err)
	}
	n := 13
	if wide {
		n = 300
	}
	for m.Chars() < n {
		if _, err := m.AddChar(); err != nil {
			t.Fatal(err)
		}
	}
	for m.Tiles() < 3 {
		if _, err := m.AddTile(); err != nil {
			t.Fatal(err)
		}
	}
	for tile := 0; tile < 3; tile++ {
		for c := 0; c < 4; c++ {
			ch := tile*4 + c + 1
			if wide {
				ch += 280 // the high byte is set
			}
			if err := m.SetTileCell(tile, c%2, c/2, ch); err != nil {
				t.Fatal(err)
			}
		}
	}
	for y := 0; y < 3; y++ {
		for x := 0; x < 5; x++ {
			if err := m.SetMapCell(x, y, (x+2*y)%3); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := m.SetMethod(gfx.ColourPerTile); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := m.SetTileColour(i, 5+i); err != nil {
			t.Fatal(err)
		}
		if err := m.SetTileTag(i, byte(0x10+i)); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func byPart(files []File) map[string][]byte {
	out := map[string][]byte{}
	for _, f := range files {
		out[f.Part] = f.Data
	}
	return out
}

func TestMapLayouts(t *testing.T) {
	m := sample(t, false)
	rows := MapBin(m, false)
	cols := MapBin(m, true)
	if len(rows) != 15 || len(cols) != 15 {
		t.Fatalf("sizes %d %d", len(rows), len(cols))
	}
	w, h := m.MapSize()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			want := byte(m.MapCell(x, y))
			if rows[y*w+x] != want {
				t.Fatalf("rows (%d,%d)", x, y)
			}
			if cols[x*h+y] != want {
				t.Fatalf("columns (%d,%d)", x, y)
			}
		}
	}
	if bytes.Equal(rows, cols) {
		t.Error("the layouts are the same bytes")
	}
}

func TestMapWide(t *testing.T) {
	m, err := gfx.NewTileMap(gfx.TileHires, 0, 0, 3, 2)
	if err != nil {
		t.Fatal(err)
	}
	for m.Chars() < 300 {
		if _, err := m.AddChar(); err != nil {
			t.Fatal(err)
		}
	}
	for i, v := range []int{1, 257, 299, 0, 256, 2} {
		if err := m.SetMapCell(i%3, i/3, v); err != nil {
			t.Fatal(err)
		}
	}
	rows := MapBin(m, false)
	want := []byte{1, 0, 1, 1, 43, 1, 0, 0, 0, 1, 2, 0}
	if !bytes.Equal(rows, want) {
		t.Errorf("rows %v", rows)
	}
	cols := MapBin(m, true)
	want = []byte{1, 0, 0, 0, 1, 1, 0, 1, 43, 1, 2, 0}
	if !bytes.Equal(cols, want) {
		t.Errorf("columns %v", cols)
	}
}

func TestTileLayouts(t *testing.T) {
	for _, wide := range []bool{false, true} {
		m := sample(t, wide)
		inter, planar := TilesBin(m, false), TilesBin(m, true)
		size := 1
		if wide {
			size = 2
		}
		if len(inter) != 12*size || len(planar) != 12*size {
			t.Fatalf("wide %v: sizes %d %d", wide, len(inter), len(planar))
		}
		val := func(b []byte, i int) int {
			if wide {
				return int(b[2*i]) | int(b[2*i+1])<<8
			}
			return int(b[i])
		}
		for tile := 0; tile < 3; tile++ {
			for c := 0; c < 4; c++ {
				want := m.TileCell(tile, c%2, c/2)
				if got := val(inter, tile*4+c); got != want {
					t.Errorf("wide %v interleaved tile %d cell %d: %d, want %d", wide, tile, c, got, want)
				}
				if got := val(planar, c*3+tile); got != want {
					t.Errorf("wide %v planar tile %d cell %d: %d, want %d", wide, tile, c, got, want)
				}
			}
		}
	}
}

func TestGenerateParts(t *testing.T) {
	m := sample(t, false)
	files, err := Generate(m, project.Tiles{Out: "gfx/level", Map: "columns", Tiles: "planar", Include: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Suffix)
	}
	if got := strings.Join(names, " "); got != "_chars.bin _attribs.bin _tiles.bin _map.bin _tilecolours.bin _tiletags.bin .inc" {
		t.Errorf("files: %s", got)
	}
	p := byPart(files)
	if !bytes.Equal(p["tilecolours"], []byte{5, 6, 7}) || !bytes.Equal(p["tiletags"], []byte{0x10, 0x11, 0x12}) {
		t.Errorf("colours %v tags %v", p["tilecolours"], p["tiletags"])
	}
	if !bytes.Equal(p["map"], MapBin(m, true)) || !bytes.Equal(p["tiles"], TilesBin(m, true)) {
		t.Error("the parts do not follow the layout")
	}
	if len(p["chars"]) != 8*m.Chars() || len(p["attribs"]) != m.Chars() {
		t.Errorf("chars %d attribs %d", len(p["chars"]), len(p["attribs"]))
	}
	// The default layout is rows, interleaved.
	d, err := Generate(m, project.Tiles{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(byPart(d)["map"], MapBin(m, false)) || !bytes.Equal(byPart(d)["tiles"], TilesBin(m, false)) {
		t.Error("the defaults are not rows and interleaved")
	}
	for _, f := range d {
		if f.Part == "include" {
			t.Error("an include file without include")
		}
	}
	// A project without the tile system has no tile parts.
	c, err := gfx.NewTileMap(gfx.TileHires, 0, 0, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	cf, err := Generate(c, project.Tiles{})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range cf {
		if f.Part == "tiles" || f.Part == "tilecolours" || f.Part == "tiletags" {
			t.Errorf("part %s of a charset project", f.Part)
		}
	}
	for _, bad := range []project.Tiles{{Map: "x"}, {Tiles: "x"}, {Include: "masm"}} {
		if _, err := Generate(m, bad); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	if _, err := Generate(nil, project.Tiles{}); err == nil {
		t.Error("nil project accepted")
	}
}

// TestRoundTripThroughCTM writes a project as .ctm, reads it, exports it in
// every layout and rebuilds the project's map and tiles from the bytes.
func TestRoundTripThroughCTM(t *testing.T) {
	for _, wide := range []bool{false, true} {
		src := sample(t, wide)
		raw, err := gfxfile.WriteCTM(src)
		if err != nil {
			t.Fatal(err)
		}
		m, err := gfxfile.ReadCTM(raw)
		if err != nil {
			t.Fatal(err)
		}
		for _, mp := range []string{project.MapRows, project.MapColumns} {
			for _, tl := range []string{project.TilesInterleaved, project.TilesPlanar} {
				files, err := Generate(m, project.Tiles{Out: "a", Map: mp, Tiles: tl})
				if err != nil {
					t.Fatal(err)
				}
				p := byPart(files)
				mv, tv := 1, 1
				if m.MapLimit() > 256 {
					mv = 2
				}
				if m.Chars() > 256 {
					tv = 2
				}
				at := func(b []byte, size, i int) int {
					if size == 2 {
						return int(b[2*i]) | int(b[2*i+1])<<8
					}
					return int(b[i])
				}
				w, h := m.MapSize()
				for y := 0; y < h; y++ {
					for x := 0; x < w; x++ {
						i := y*w + x
						if mp == project.MapColumns {
							i = x*h + y
						}
						if at(p["map"], mv, i) != m.MapCell(x, y) {
							t.Fatalf("wide %v %s: map (%d,%d)", wide, mp, x, y)
						}
					}
				}
				n := m.Tiles()
				for tile := 0; tile < n; tile++ {
					for c := 0; c < 4; c++ {
						i := tile*4 + c
						if tl == project.TilesPlanar {
							i = c*n + tile
						}
						if at(p["tiles"], tv, i) != m.TileCell(tile, c%2, c/2) {
							t.Fatalf("wide %v %s: tile %d cell %d", wide, tl, tile, c)
						}
					}
				}
			}
		}
	}
}

func TestWriteAtomic(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "sub", "level")
	files := []File{{Part: "map", Suffix: "_map.bin", Data: []byte{1, 2, 3}}, {Part: "include", Suffix: ".inc", Data: []byte("x")}}
	out, err := Write(base, files)
	if err != nil || len(out) != 2 {
		t.Fatalf("%v %v", out, err)
	}
	if b, _ := os.ReadFile(base + "_map.bin"); !bytes.Equal(b, []byte{1, 2, 3}) {
		t.Errorf("%v", b)
	}
	// Overwrite; no temporary file stays behind.
	files[0].Data = []byte{9}
	if _, err := Write(base, files); err != nil {
		t.Fatal(err)
	}
	ents, _ := os.ReadDir(filepath.Dir(base))
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".pagezero-") {
			t.Errorf("temporary file %s left", e.Name())
		}
	}
	if len(ents) != 2 {
		t.Errorf("%d files", len(ents))
	}
	// A folder that cannot be made is an error.
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(filepath.Join(dir, "file", "x", "level"), files); err == nil {
		t.Error("write below a file succeeded")
	}
}

func TestWriteFailureLeavesTheOldSet(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "level")
	files := []File{{Part: "map", Suffix: "_map.bin", Data: []byte{1}}, {Part: "include", Suffix: ".inc", Data: []byte("x")}}
	if _, err := Write(base, files); err != nil {
		t.Fatal(err)
	}
	files[0].Data = []byte{2}
	files[1].Suffix = "/missing/x.inc" // the second file cannot be written
	if _, err := Write(base, files); err == nil {
		t.Fatal("the write succeeded")
	}
	if b, _ := os.ReadFile(base + "_map.bin"); !bytes.Equal(b, []byte{1}) {
		t.Errorf("the first file changed: %v", b)
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 2 {
		t.Errorf("%d files, want the 2 old ones", len(ents))
	}
}

func TestPrefix(t *testing.T) {
	for in, want := range map[string]string{
		"gfx/level":    "level",
		"level":        "level",
		"gfx/1st-room": "t_1st_room",
		"a/b c":        "b_c",
		"gfx/Ünï":      "_n_",
	} {
		if got := Prefix(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
