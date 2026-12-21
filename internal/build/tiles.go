package build

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"pagezero/internal/fsutil"
	"pagezero/internal/gfx/gfxfile"
	"pagezero/internal/project"
	"pagezero/internal/tilegen"
	"pagezero/internal/toolchain"
)

// The tile export pre-step. Before a target is built, every [[tiles]] entry
// of the project whose generated files are missing, or older than the .ctm or
// than the project file (a layout may have changed), is exported again, in
// this process: no external program runs. The files are written atomically
// and are plain project files, so the incremental build sees them like any
// other input of the sources that include them.

// KeyTilesGen is the message ID of a failed export.
const KeyTilesGen = "bld_tiles"

// RegenerateTiles writes the files of the stale [[tiles]] entries and returns
// the problems, each naming the .ctm file (a missing .ctm is a problem only
// when files are missing too). It never touches anything outside the project
// folder.
func RegenerateTiles(p *project.Project) []toolchain.Diagnostic {
	var out []toolchain.Diagnostic
	fail := func(e project.Tiles, err error) {
		out = append(out, toolchain.Diagnostic{
			File: e.File, Severity: toolchain.Error, Tool: "tiles", Key: KeyTilesGen, Arg: err.Error(),
			Message: fmt.Sprintf("cannot export %s: %v", e.File, err),
		})
	}
	var projTime time.Time
	if st, err := os.Stat(filepath.Join(p.Root, project.FileName)); err == nil {
		projTime = st.ModTime()
	}
	for _, e := range p.Tiles {
		ctm, err := p.Resolve(e.File)
		if err != nil {
			fail(e, err)
			continue
		}
		var base string
		if base, err = p.Resolve(e.Out); err != nil {
			fail(e, err)
			continue
		}
		stale, err := tilesStale(p, e, base, projTime)
		if err != nil {
			fail(e, err)
			continue
		}
		if !stale {
			continue
		}
		st, err := os.Stat(ctm)
		if err != nil {
			fail(e, err)
			continue
		}
		if !st.Mode().IsRegular() || st.Size() > gfxfile.MaxInput {
			fail(e, fmt.Errorf("%s is not a CharPad file the editor reads", e.File))
			continue
		}
		data, err := fsutil.ReadRegular(ctm)
		if err != nil {
			fail(e, err)
			continue
		}
		t, err := gfxfile.ReadCTM(data)
		if err != nil {
			fail(e, err)
			continue
		}
		files, err := tilegen.Generate(t, e)
		if err != nil {
			fail(e, err)
			continue
		}
		for _, f := range files {
			if _, err := p.Resolve(e.Out + f.Suffix); err != nil {
				fail(e, err)
				files = nil
				break
			}
		}
		if files == nil {
			continue
		}
		if _, err := tilegen.Write(base, files); err != nil {
			fail(e, err)
		}
	}
	return out
}

// tilesStale says whether the files of an entry have to be written: one of
// the files every export has is missing or not newer than the .ctm or the
// project file. A missing .ctm with all the files there is not stale; with
// files missing it is an error.
func tilesStale(p *project.Project, e project.Tiles, base string, projTime time.Time) (bool, error) {
	ctm, _ := p.Resolve(e.File)
	st, cerr := os.Stat(ctm)
	names := []string{"_chars.bin", "_attribs.bin", "_map.bin"}
	if e.Include != "" {
		names = append(names, project.IncludeExt(e.Include))
	}
	for _, n := range names {
		o, err := os.Stat(base + n)
		if err != nil || !o.Mode().IsRegular() {
			if cerr != nil {
				return false, cerr
			}
			return true, nil
		}
		if cerr != nil {
			continue
		}
		if st.ModTime().After(o.ModTime()) || projTime.After(o.ModTime()) {
			return true, nil
		}
	}
	return false, nil
}
