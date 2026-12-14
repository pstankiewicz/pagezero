package ui

import (
	"path/filepath"
	"strings"

	"pagezero/internal/project"
	"pagezero/internal/ui/gfxed"
)

// The export dialog of a tile/map project that is part of a project folder:
// the base name of the files, the map and tile layouts and the include file.
// It writes the files and the [[tiles]] entry, so the build writes them again
// when the CharPad file changes.

// nextOf returns the value after cur in list, wrapping round.
func nextOf(list []string, cur string) string {
	for i, v := range list {
		if v == cur {
			return list[(i+1)%len(list)]
		}
	}
	return list[0]
}

// askExportTiles asks for the export of the project of the tab; rel is the
// project-relative path of its .ctm file.
func (s *state) askExportTiles(v *gfxed.Editor, rel string, cfg project.Tiles, text string) {
	var a *askStrip
	cur := func() string {
		if a != nil {
			return strings.TrimSpace(a.ed.Text())
		}
		return text
	}
	again := func(c project.Tiles) { s.askExportTiles(v, rel, c, cur()) }
	inc := cfg.Include
	if inc == "" {
		inc = s.tr.T("gfx_tiles_no_include")
	}
	btns := []askButton{
		{label: s.tr.TF("gfx_tiles_map", map[string]any{"Value": cfg.Map}), act: func() {
			c := cfg
			c.Map = nextOf([]string{project.MapRows, project.MapColumns}, cfg.Map)
			again(c)
		}},
		{label: s.tr.TF("gfx_tiles_tiles", map[string]any{"Value": cfg.Tiles}), act: func() {
			c := cfg
			c.Tiles = nextOf([]string{project.TilesInterleaved, project.TilesPlanar}, cfg.Tiles)
			again(c)
		}},
		{label: s.tr.TF("gfx_tiles_include", map[string]any{"Value": inc}), act: func() {
			c := cfg
			c.Include = nextOf(append([]string{""}, project.TileIncludes...), cfg.Include)
			again(c)
		}},
		{label: s.tr.T("gfx_tiles_export"), act: func() { s.exportTiles(v, rel, cfg, cur()) }},
	}
	s.ask(s.tr.T("gfx_tiles_prompt"), text, btns, func(out string) { s.exportTiles(v, rel, cfg, out) })
	a = s.gfx.ask
}

// exportTiles saves the [[tiles]] entry and writes its files. A new entry
// whose files exist already asks first (Replace, a free name, Cancel); the
// export of an entry that exists is the rebuild it is meant to be.
func (s *state) exportTiles(v *gfxed.Editor, rel string, cfg project.Tiles, out string) {
	p := s.ws.Project
	cfg.File, cfg.Out = rel, strings.TrimSpace(out)
	fail := func(err error) {
		s.status = s.tr.TF("gfx_tiles_failed", map[string]any{"Err": s.osErrText(err)})
	}
	if msg := s.tomlEditBlocked(); msg != "" {
		s.status = msg
		return
	}
	base, err := p.Resolve(cfg.Out)
	if err != nil {
		fail(err)
		return
	}
	if _, known := p.TilesByFile(rel); known {
		s.writeTiles(v, cfg, base)
		return
	}
	s.confirmReplaceSet(base, tileSetSuffixes(), func(chosen string) {
		if chosen != base {
			base = chosen
			if r, ok := p.Rel(base); ok {
				cfg.Out = filepath.ToSlash(r)
			}
		}
		s.writeTiles(v, cfg, base)
	})
}

// writeTiles is the second half of exportTiles, after the questions.
func (s *state) writeTiles(v *gfxed.Editor, cfg project.Tiles, base string) {
	p := s.ws.Project
	fail := func(err error) {
		s.status = s.tr.TF("gfx_tiles_failed", map[string]any{"Err": s.osErrText(err)})
	}
	if msg := s.tomlEditBlocked(); msg != "" {
		s.status = msg
		return
	}
	for _, sf := range tileSetSuffixes() {
		if msg := s.writeBlocked(base + sf); msg != "" {
			s.status = msg
			return
		}
	}
	if err := project.SetTiles(p.Root, cfg); err != nil {
		fail(err)
		return
	}
	s.tomlEdited()
	files, err := v.ExportTiles(base, cfg)
	for _, f := range files {
		s.docReloaded(f)
	}
	if err != nil {
		fail(err)
		return
	}
	s.reloadProject()
	s.status = s.tr.TF("gfx_tiles_exported", map[string]any{"Count": len(files), "Name": filepath.Base(files[0])})
	s.gfxWritten(files[0], false)
}

// tilesExportDefaults returns the entry the dialog starts with: the project's
// own entry for the file, else the defaults with the base name of the file.
func tilesExportDefaults(p *project.Project, rel string) (project.Tiles, string) {
	if e, ok := p.TilesByFile(rel); ok {
		return *e, e.Out
	}
	return project.Tiles{Map: project.MapRows, Tiles: project.TilesInterleaved, Include: tileInclude(p)}, strings.TrimSuffix(rel, filepath.Ext(rel))
}

// tileInclude is the include flavour that fits the project: the language of
// its first target's assembler, "acme" when that is not one of the choices.
func tileInclude(p *project.Project) string {
	for _, t := range p.Targets {
		if t.Language == project.LangC {
			return "c"
		}
		switch t.Assembler {
		case "", "auto", "acme", "zpasm", "zpasm-acme":
			return "acme"
		case "64tass", "zpasm-64tass":
			return "64tass"
		case "kickass", "ca65", "dasm":
			return t.Assembler
		}
	}
	return "acme"
}
