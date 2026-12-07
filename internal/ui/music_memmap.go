package ui

import (
	"fmt"
	"path/filepath"

	"pagezero/internal/memmap"
	"pagezero/internal/music"
)

// maxDeclaredTunes bounds the tunes read for one memory map (the project file
// caps the entries as well).
const maxDeclaredTunes = 64

// withDeclaredTunes adds the tunes of the project file's [[music]] entries
// to the media of the memory map. A tune that a source includes by its file
// is already there at the same range, and is not added twice.
func (s *state) withDeclaredTunes(media []memmap.Segment) []memmap.Segment {
	p := s.ws.Project
	if p == nil {
		return media
	}
	for i, m := range p.Music {
		if i >= maxDeclaredTunes {
			break
		}
		abs, err := p.Resolve(m.File)
		if err != nil {
			continue
		}
		info, err := music.Read(abs)
		if err != nil {
			continue
		}
		seg := info.Segment()
		seg.Name = m.Name
		seg.File = "pagezero.toml"
		dup := false
		for _, e := range media {
			if e.Kind == memmap.KindMusic && e.Start == seg.Start && e.End == seg.End {
				dup = true
				break
			}
		}
		if !dup {
			media = append(media, seg)
		}
	}
	return media
}

// tuneRoutines words the init and play addresses of a tune segment.
func (s *state) tuneRoutines(sg memmap.Segment) string {
	args := map[string]any{"Init": fmt.Sprintf("%04X", sg.Init), "Play": fmt.Sprintf("%04X", sg.Play)}
	if sg.Play == 0 {
		return s.tr.TF("memmap_tune_noplay", args)
	}
	return s.tr.TF("memmap_tune_routines", args)
}

// musicAbs returns the absolute path of a project-relative tune file.
func (s *state) musicAbs(rel string) (string, error) {
	if s.ws.Project == nil {
		return "", fmt.Errorf("no project")
	}
	abs, err := s.ws.Project.Resolve(rel)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}
