package project

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// Tiles is the export of a CharPad project (.ctm) to files an assembler or a
// C compiler includes. The build writes them again when the .ctm is newer.
//
//	[[tiles]]
//	file = "gfx/level.ctm"          # the CharPad project
//	out = "gfx/level"               # base name of the generated files
//	map = "rows"                    # rows (default) or columns
//	tiles = "interleaved"           # interleaved (default) or planar
//	include = "acme"                # acme, 64tass, kickass, ca65, dasm, c or ""
//
// The generated files are out + "_chars.bin", "_attribs.bin", "_tiles.bin",
// "_map.bin", "_tilecolours.bin" and "_tiletags.bin" (the ones the project
// has), and out + ".inc" (out + ".h" for c) when include is set. Only paths
// and names of layouts are in the file: no program is ever named.
type Tiles struct {
	File    string `toml:"file"`
	Out     string `toml:"out"`
	Map     string `toml:"map"`
	Tiles   string `toml:"tiles"`
	Include string `toml:"include"`
}

// MaxTiles bounds the [[tiles]] entries of a project.
const MaxTiles = 64

// The values of the layout fields.
const (
	MapRows          = "rows"
	MapColumns       = "columns"
	TilesInterleaved = "interleaved"
	TilesPlanar      = "planar"
)

// TileIncludes are the values of include besides "".
var TileIncludes = []string{"acme", "64tass", "kickass", "ca65", "dasm", "c"}

// TilePart is one raw file of an export.
type TilePart struct {
	Part   string // "chars", "attribs", "tiles", "map", "tilecolours", "tiletags"
	Suffix string // appended to out
}

// TileParts are the raw files of an export, in the order they are written.
var TileParts = []TilePart{
	{"chars", "_chars.bin"}, {"attribs", "_attribs.bin"}, {"tiles", "_tiles.bin"},
	{"map", "_map.bin"}, {"tilecolours", "_tilecolours.bin"}, {"tiletags", "_tiletags.bin"},
}

// IncludeExt is the extension of the generated include file of a dialect.
func IncludeExt(include string) string {
	if include == "c" {
		return ".h"
	}
	return ".inc"
}

// Issue keys of the [[tiles]] fields; the UI translates them.
const (
	KeyTilesMany    = "prj_tiles_many"
	KeyTilesFile    = "prj_tiles_file"
	KeyTilesOut     = "prj_tiles_out"
	KeyTilesDup     = "prj_tiles_dup"
	KeyTilesMap     = "prj_tiles_map"
	KeyTilesLayout  = "prj_tiles_layout"
	KeyTilesInclude = "prj_tiles_include"
)

// checkTiles validates the entries and fills in the default layouts.
func checkTiles(list []Tiles, root string, fold bool, add addFunc, addErr func(field string, err error)) {
	if len(list) > MaxTiles {
		add("tiles", KeyTilesMany, fmt.Sprint(MaxTiles), "too many tiles entries (limit %d)", MaxTiles)
		return
	}
	for i := range list {
		t := &list[i]
		field := fmt.Sprintf("tiles[%d]", i)
		if t.File == "" {
			add(field+".file", KeyTilesFile, "", "the CharPad file is required")
		} else if _, err := resolveIn(root, t.File, fold); err != nil {
			addErr(field+".file", err)
		} else if !strings.EqualFold(filepath.Ext(t.File), ".ctm") {
			add(field+".file", KeyTilesFile, fmt.Sprintf("%q", t.File), "the file must be a .ctm file")
		}
		if t.Out == "" {
			add(field+".out", KeyTilesOut, "", "the base name of the generated files is required")
		} else if _, err := resolveIn(root, t.Out, fold); err != nil {
			addErr(field+".out", err)
		}
		switch t.Map {
		case "":
			t.Map = MapRows
		case MapRows, MapColumns:
		default:
			add(field+".map", KeyTilesMap, fmt.Sprintf("%q", t.Map), "map must be %q or %q, not %q", MapRows, MapColumns, t.Map)
		}
		switch t.Tiles {
		case "":
			t.Tiles = TilesInterleaved
		case TilesInterleaved, TilesPlanar:
		default:
			add(field+".tiles", KeyTilesLayout, fmt.Sprintf("%q", t.Tiles), "tiles must be %q or %q, not %q", TilesInterleaved, TilesPlanar, t.Tiles)
		}
		if t.Include != "" && !contains(TileIncludes, t.Include) {
			add(field+".include", KeyTilesInclude, fmt.Sprintf("%q", t.Include), "unknown include %q (%s)", t.Include, strings.Join(TileIncludes, ", "))
		}
		for j := 0; j < i; j++ {
			if t.Out != "" && samePath(list[j].Out, t.Out, fold) {
				add(field+".out", KeyTilesDup, fmt.Sprintf("%q", t.Out), "the base name %q is used twice", t.Out)
			}
		}
	}
}

// TilesByFile returns the entry of a .ctm file, matched the way the OS
// matches file names.
func (p *Project) TilesByFile(rel string) (*Tiles, bool) {
	fold := FoldCase()
	for i := range p.Tiles {
		if samePath(p.Tiles[i].File, rel, fold) {
			return &p.Tiles[i], true
		}
	}
	return nil, false
}

// TilesByOutput finds the entry that generates the file rel (project-relative,
// slash separated) and which part of the export it is ("chars", "map", ...).
func (p *Project) TilesByOutput(rel string) (*Tiles, string, bool) {
	fold := FoldCase()
	for i := range p.Tiles {
		t := &p.Tiles[i]
		for _, tp := range TileParts {
			if samePath(t.Out+tp.Suffix, rel, fold) {
				return t, tp.Part, true
			}
		}
	}
	return nil, "", false
}

// SplitTilePart splits the name of a generated raw file into the base name
// and the part: "gfx/level_map.bin" is "gfx/level" and "map".
func SplitTilePart(rel string) (base, part string, ok bool) {
	low := strings.ToLower(rel)
	for _, tp := range TileParts {
		if strings.HasSuffix(low, tp.Suffix) && len(rel) > len(tp.Suffix) {
			return rel[:len(rel)-len(tp.Suffix)], tp.Part, true
		}
	}
	return "", "", false
}

// tilesBlock is the text of an entry, with no blank line before it.
func tilesBlock(t Tiles) string {
	var b strings.Builder
	b.WriteString("[[tiles]]\n")
	fmt.Fprintf(&b, "file = %s\n", tomlString(t.File))
	fmt.Fprintf(&b, "out = %s\n", tomlString(t.Out))
	if t.Map != "" {
		fmt.Fprintf(&b, "map = %s\n", tomlString(t.Map))
	}
	if t.Tiles != "" {
		fmt.Fprintf(&b, "tiles = %s\n", tomlString(t.Tiles))
	}
	fmt.Fprintf(&b, "include = %s\n", tomlString(t.Include))
	return b.String()
}

// SetTiles writes the entry of t.File into the project file of the folder
// root: the existing entry of that file is replaced, else one is appended. The
// text elsewhere is kept as it is. The result must load again as a valid
// project; if it does not, nothing is written.
func SetTiles(root string, t Tiles) error {
	return editFile(root, func(text string, p *Project) (string, error) {
		crlf := strings.Contains(text, "\r\n")
		if _, ok := p.TilesByFile(t.File); !ok {
			if !strings.HasSuffix(text, "\n") {
				text += eolOf("\n", crlf)
			}
			return text + eolOf("\n"+tilesBlock(t), crlf), nil
		}
		lines := strings.SplitAfter(text, "\n")
		start, end := -1, len(lines)
		for i, l := range lines {
			tr := strings.TrimSpace(l)
			if start >= 0 {
				if strings.HasPrefix(tr, "[") {
					end = i
					break
				}
				continue
			}
			if tr == "[[tiles]]" && blockHasFile(lines[i+1:], t.File) {
				start = i
			}
		}
		if start < 0 {
			return "", errors.New("project: the entry of the tiles could not be found in the text")
		}
		// Keep the blank lines that separate this entry from the next one.
		for end > start+1 && strings.TrimSpace(lines[end-1]) == "" {
			end--
		}
		return strings.Join(lines[:start], "") + eolOf(tilesBlock(t), crlf) + strings.Join(lines[end:], ""), nil
	})
}

func eolOf(s string, crlf bool) string {
	if crlf {
		return strings.ReplaceAll(s, "\n", "\r\n")
	}
	return s
}

// blockHasFile reports whether the lines up to the next table set file to
// the value.
func blockHasFile(lines []string, file string) bool {
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") {
			return false
		}
		k := strings.IndexByte(t, '=')
		if k < 0 || strings.TrimSpace(t[:k]) != "file" {
			continue
		}
		val := strings.TrimSpace(t[k+1:])
		if h := strings.Index(val, "#"); h > 0 && strings.HasSuffix(strings.TrimSpace(val[:h]), `"`) {
			val = strings.TrimSpace(val[:h])
		}
		return val == tomlString(file) || val == "'"+file+"'"
	}
	return false
}
