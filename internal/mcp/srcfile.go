package mcp

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"pagezero/internal/project"
)

// srcSearchMax bounds the entries looked at when a file is searched by name.
const srcSearchMax = 20000

// findProjectFile maps the file of a file:line argument to a project-relative
// path: the path as given when the file exists (from the project root), then
// the same path from the folder of a target's source, then the one file of
// the project whose path ends in the name. ambiguous lists the candidates
// when several files fit. found false with no error: nothing fits (the caller
// decides, a breakpoint may name a file that does not exist yet).
func findProjectFile(p *project.Project, file string) (rel string, found bool, err error) {
	file = strings.ReplaceAll(file, `\`, "/")
	for strings.HasPrefix(file, "./") {
		file = file[2:]
	}
	exists := func(r string) bool {
		abs, err := p.Resolve(r)
		if err != nil {
			return false
		}
		st, err := os.Stat(abs)
		return err == nil && !st.IsDir()
	}
	if exists(file) {
		return file, true, nil
	}
	for _, t := range p.Targets {
		if len(t.Sources) == 0 {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(strings.ReplaceAll(t.Sources[0], `\`, "/")))
		if dir != "." && exists(dir+"/"+file) {
			return dir + "/" + file, true, nil
		}
	}
	tail := "/" + strings.ToLower(file)
	var cands []string
	n := 0
	_ = filepath.WalkDir(p.Root, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return nil
		}
		if n++; n > srcSearchMax {
			return filepath.SkipAll
		}
		if d.IsDir() {
			if skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		r, e := filepath.Rel(p.Root, path)
		if e != nil {
			return nil
		}
		r = filepath.ToSlash(r)
		if strings.HasSuffix("/"+strings.ToLower(r), tail) {
			cands = append(cands, r)
		}
		return nil
	})
	sort.Strings(cands)
	switch len(cands) {
	case 0:
		return "", false, nil
	case 1:
		return cands[0], true, nil
	}
	if len(cands) > 10 {
		cands = cands[:10]
	}
	return "", false, fmt.Errorf("the file name %q is ambiguous: it matches %s; give the path from the project root", file, strings.Join(cands, ", "))
}
