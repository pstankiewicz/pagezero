// Package tilegen exports a CharPad project (a gfx.TileMap) to the files a
// program includes: raw .bin parts in the layout the [[tiles]] entry of the
// project asks for, and an include file for an assembler or a C compiler that
// names the parts with labels and constants.
//
// Everything is in-process: no external program runs. The files are written
// atomically, so a failed export never leaves a truncated file.
package tilegen

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"pagezero/internal/gfx"
	"pagezero/internal/project"
)

// File is one generated file: Suffix is appended to the base name of the
// entry (a part of project.TileParts, or the extension of the include file).
type File struct {
	Part   string // "chars", ..., or "include"
	Suffix string
	Data   []byte
}

// Generate makes the files of one entry from the project t. The raw parts
// come first in the order of project.TileParts (the ones the project has),
// the include file, if the entry asks for one, is last.
func Generate(t *gfx.TileMap, e project.Tiles) ([]File, error) {
	if t == nil {
		return nil, errors.New("not a tile/map project")
	}
	switch e.Map {
	case "", project.MapRows, project.MapColumns:
	default:
		return nil, fmt.Errorf("unknown map layout %q", e.Map)
	}
	switch e.Tiles {
	case "", project.TilesInterleaved, project.TilesPlanar:
	default:
		return nil, fmt.Errorf("unknown tile layout %q", e.Tiles)
	}
	if e.Include != "" && !contains(project.TileIncludes, e.Include) {
		return nil, fmt.Errorf("unknown include %q", e.Include)
	}
	columns := e.Map == project.MapColumns
	planar := e.Tiles == project.TilesPlanar

	var files []File
	add := func(part string, data []byte) {
		for _, tp := range project.TileParts {
			if tp.Part == part {
				files = append(files, File{Part: part, Suffix: tp.Suffix, Data: data})
			}
		}
	}
	add("chars", t.CharsBin())
	add("attribs", t.AttribsBin())
	if t.TileSystem() {
		add("tiles", TilesBin(t, planar))
	}
	add("map", MapBin(t, columns))
	if t.TileSystem() && t.Method() == gfx.ColourPerTile {
		b := make([]byte, t.Tiles())
		for i := range b {
			b[i] = byte(t.TileColour(i))
		}
		add("tilecolours", b)
	}
	if t.TileSystem() && t.Version() >= 6 {
		b := make([]byte, t.Tiles())
		for i := range b {
			b[i] = t.TileTag(i)
		}
		add("tiletags", b)
	}
	if e.Include != "" {
		files = append(files, File{Part: "include", Suffix: project.IncludeExt(e.Include), Data: includeText(t, e, files)})
	}
	return files, nil
}

// MapBin is the map as a raw file: one byte per cell when the map names at
// most 256 things, else 16 bit little endian. The cells follow row after row,
// or with columns column after column.
func MapBin(t *gfx.TileMap, columns bool) []byte {
	w, h := t.MapSize()
	wide := t.MapLimit() > 256
	n := 1
	if wide {
		n = 2
	}
	out := make([]byte, 0, w*h*n)
	put := func(v int) {
		out = append(out, byte(v))
		if wide {
			out = append(out, byte(v>>8))
		}
	}
	if columns {
		for x := 0; x < w; x++ {
			for y := 0; y < h; y++ {
				put(t.MapCell(x, y))
			}
		}
	} else {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				put(t.MapCell(x, y))
			}
		}
	}
	return out
}

// TilesBin is the tile data as a raw file, one byte per character when there
// are at most 256, else 16 bit little endian. Interleaved, a tile follows the
// other with its cells left to right and top to bottom; planar, the first
// cell of every tile comes first, then the second cell of every tile, and so
// on, so that tile n is at index n of each plane.
func TilesBin(t *gfx.TileMap, planar bool) []byte {
	w, h := t.TileSize()
	n := t.Tiles()
	wide := t.Chars() > 256
	size := 1
	if wide {
		size = 2
	}
	out := make([]byte, 0, n*w*h*size)
	put := func(v int) {
		out = append(out, byte(v))
		if wide {
			out = append(out, byte(v>>8))
		}
	}
	if planar {
		for c := 0; c < w*h; c++ {
			for i := 0; i < n; i++ {
				put(t.TileCell(i, c%w, c/w))
			}
		}
	} else {
		for i := 0; i < n; i++ {
			for c := 0; c < w*h; c++ {
				put(t.TileCell(i, c%w, c/w))
			}
		}
	}
	return out
}

// Write writes the files next to base (the absolute path of the entry's out,
// with no extension). The folder is made when it is missing. It returns the
// paths written.
func Write(base string, files []File) ([]string, error) {
	if err := os.MkdirAll(filepath.Dir(base), 0o755); err != nil {
		return nil, err
	}
	var out []string
	for _, f := range files {
		p := base + f.Suffix
		if err := writeAtomic(p, f.Data); err != nil {
			return out, err
		}
		out = append(out, p)
	}
	return out, nil
}

// writeAtomic writes a file through a temporary file in the same folder and a
// rename.
func writeAtomic(name string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(name), ".pagezero-*")
	if err != nil {
		return err
	}
	tn := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tn)
		}
	}()
	if _, err := io.Copy(tmp, bytes.NewReader(data)); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tn, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tn, name); err != nil {
		return err
	}
	ok = true
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Prefix is the name the labels and constants of the include file of an
// entry start with: the last element of out, cut to letters, digits and "_".
func Prefix(out string) string {
	b := path.Base(strings.ReplaceAll(out, `\`, "/"))
	var s strings.Builder
	for _, r := range b {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			s.WriteRune(r)
		default:
			s.WriteByte('_')
		}
		if s.Len() >= 32 {
			break
		}
	}
	p := s.String()
	if p == "" || p == "." || p == "_" {
		return "tiles"
	}
	if p[0] >= '0' && p[0] <= '9' {
		p = "t_" + p
	}
	return p
}
