package ide

import (
	"pagezero/internal/music"
	"pagezero/internal/project"
)

// ProjectSIDChips returns the SID chips VICE gets besides the one at $D400
// for a run of the project: the addresses of its sid_chips and the extra
// chips named in the headers of its tunes (the tunes that exist; a tune not
// made yet has none). The error is a *music.ChipError when an address is not
// one VICE takes or there are more chips than VICE has; the run is not started
// then (Status.Kind is KindBadSIDChips).
func ProjectSIDChips(p *project.Project) ([]uint16, error) {
	if p == nil {
		return nil, nil
	}
	var infos []*music.Info
	for i, e := range p.Music {
		if i >= project.MaxMusic {
			break
		}
		abs, err := p.Resolve(e.File)
		if err != nil {
			continue
		}
		if in, err := music.Read(abs); err == nil {
			infos = append(infos, in)
		}
	}
	return music.ExtraChips(p.SIDChipAddrs(), infos)
}
