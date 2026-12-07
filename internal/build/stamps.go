package build

import (
	"os"

	"pagezero/internal/debuginfo"
	"pagezero/internal/project"
)

// maxStamps bounds how many source files a build records.
const maxStamps = 5000

// stampSources records the size and modification time of every source file of
// the address map, so the editor can tell a file that has changed since the
// build (its line numbers no longer match the addresses).
func stampSources(p *project.Project, in *debuginfo.Info) {
	if in == nil {
		return
	}
	files := in.Files()
	if len(files) > maxStamps {
		files = files[:maxStamps]
	}
	in.Stamps = make(map[string]debuginfo.Stamp, len(files))
	for _, rel := range files {
		abs, err := p.Resolve(rel)
		if err != nil {
			continue
		}
		if st, err := os.Stat(abs); err == nil && st.Mode().IsRegular() {
			in.Stamps[rel] = debuginfo.Stamp{Size: st.Size(), ModTime: st.ModTime().UnixNano()}
		}
	}
}
