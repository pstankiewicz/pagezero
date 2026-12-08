package gfxed

import (
	"errors"

	"pagezero/internal/project"
	"pagezero/internal/tilegen"
)

// ExportTiles writes the files of a [[tiles]] entry from the project as it is
// in the editor (the raw parts in the layouts the entry names, and its include
// file). base is the absolute path of the entry's out, with no extension. It
// returns the paths written.
func (e *Editor) ExportTiles(base string, entry project.Tiles) ([]string, error) {
	if e.tm == nil {
		return nil, errors.New("not a tile/map project")
	}
	files, err := tilegen.Generate(e.tm, entry)
	if err != nil {
		return nil, err
	}
	return tilegen.Write(base, files)
}
