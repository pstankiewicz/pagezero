package ui

import (
	"os"

	"pagezero/internal/project"
)

// tilesSource finds the CharPad project a generated file (a raw part of a
// tile export, as the include file names it) comes from: through the [[tiles]]
// entry that writes it, else by the naming convention (name_map.bin comes
// from name.ctm, next to it). It returns the absolute path of the .ctm and the
// part ("map", "chars", ...).
func (s *state) tilesSource(abs string) (string, string, bool) {
	p := s.ws.Project
	if p == nil {
		return "", "", false
	}
	rel, ok := p.Rel(abs)
	if !ok {
		return "", "", false
	}
	if e, part, ok := p.TilesByOutput(rel); ok {
		if ctm, err := p.Resolve(e.File); err == nil {
			return ctm, part, true
		}
		return "", "", false
	}
	base, part, ok := project.SplitTilePart(rel)
	if !ok {
		return "", "", false
	}
	ctm, err := p.Resolve(base + ".ctm")
	if err != nil {
		return "", "", false
	}
	if st, err := os.Stat(ctm); err != nil || !st.Mode().IsRegular() {
		return "", "", false
	}
	return ctm, part, true
}
