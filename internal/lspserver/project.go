package lspserver

import (
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/gutter"
	"pagezero/internal/ide"
	"pagezero/internal/machine"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// Limits.
const (
	maxProjects = 16
	maxClimb    = 64
)

// proj is a project the server works in, or the folder of a file that no
// project owns (p is nil then: file-only features).
type proj struct {
	root string // absolute folder
	p    *project.Project
	err  error // pagezero.toml exists but does not load
	// idx is the symbol index; for a folder with no project it only holds
	// the open documents.
	idx     *ide.SymbolIndex
	started bool
	// file is the one-file project the built-in assembler uses for a folder
	// with no pagezero.toml.
	file *project.Project
	// synced says the index holds the unsaved text of the open documents.
	synced bool
	// told says the user was told once that builds are off.
	told bool
	// building and again single-flight the build on save.
	building, again bool
}

func (pr *proj) hasProject() bool { return pr.p != nil }

// machine is the machine profile of the project (the C64 for none).
func (pr *proj) machine() machine.Profile {
	if pr.p != nil {
		if m, ok := pr.p.MachineProfile(); ok {
			return m
		}
	}
	return machine.Default()
}

// defaultDefines are the defines of the default profile, as the build uses.
func (pr *proj) defaultDefines() map[string]int64 {
	if pr.p == nil {
		return nil
	}
	return pr.p.Profiles[pr.p.DefaultProfile].Defines
}

// rel is the slash path of abs relative to the project, "" when it lies
// outside it. A file with no project is named by its base name.
func (pr *proj) rel(abs string) string {
	if pr.p != nil {
		r, _ := pr.p.Rel(abs)
		return r
	}
	if filepath.Dir(abs) == pr.root {
		return filepath.Base(abs)
	}
	return ""
}

// index returns the symbol index, started on first use.
func (pr *proj) index() *ide.SymbolIndex {
	if pr.idx == nil {
		pr.idx = &ide.SymbolIndex{}
	}
	if !pr.started {
		pr.started = true
		if pr.p != nil {
			dim := map[string]bool{}
			for _, t := range pr.p.Targets {
				if t.Output == "" {
					continue
				}
				if abs, err := pr.p.Resolve(t.Output); err == nil {
					if d := filepath.Dir(abs); d != pr.root {
						dim[d] = true
					}
				}
			}
			pr.idx.Start(pr.root, dim, nil)
		}
	}
	return pr.idx
}

// assemblerOf is the assembler the project names for a file: the target
// that lists it as a source, else the first assembler target. "auto" when
// none says.
func (pr *proj) assemblerOf(rel string) string {
	if pr.p == nil {
		return "auto"
	}
	first := ""
	for i := range pr.p.Targets {
		t := &pr.p.Targets[i]
		if t.Assembler == "" || t.Assembler == "auto" {
			continue
		}
		if first == "" {
			first = t.Assembler
		}
		for _, src := range t.Sources {
			if strings.EqualFold(filepath.ToSlash(src), rel) {
				return t.Assembler
			}
		}
	}
	if first != "" {
		return first
	}
	return "auto"
}

// builtinAsm says the built-in assembler reads the file in the syntax the
// project builds it with: ACME or 64tass (or zpasm's own pick), not
// KickAssembler, ca65 or DASM. head is the start of the file.
func builtinAsm(assembler, head, ext string) bool {
	if _, ok := gutter.ZPAsmKind(assembler); !ok {
		return false
	}
	if assembler != "" && assembler != "auto" {
		return true
	}
	switch toolchain.Detect(head, ext) {
	case "", toolchain.ACME, toolchain.Tass64, toolchain.ZPAsm, toolchain.ZPAsmACME, toolchain.ZPAsm64tass:
		return true
	}
	return false
}

// projectFor finds the project of a file: one already known whose folder
// holds it, else the nearest pagezero.toml above it. A file with no project
// gets the folder it is in.
func (s *Server) projectFor(path string) *proj {
	if path == "" {
		return nil
	}
	path = filepath.Clean(path)
	var best *proj
	for _, pr := range s.projs {
		if pr.p == nil && pr.err == nil {
			continue
		}
		if within(pr.root, path) && (best == nil || len(pr.root) > len(best.root)) {
			best = pr
		}
	}
	if best != nil {
		return best
	}
	dir := filepath.Dir(path)
	for range maxClimb {
		if _, err := os.Stat(filepath.Join(dir, project.FileName)); err == nil {
			return s.addProject(dir)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return s.loose(filepath.Dir(path))
}

// within says path is inside folder (or is it).
func within(folder, path string) bool {
	f, p := pathKey(folder), pathKey(path)
	if f == p {
		return true
	}
	if !strings.HasSuffix(f, string(filepath.Separator)) {
		f += string(filepath.Separator)
	}
	return strings.HasPrefix(p, f)
}

// addProject loads the project in dir.
func (s *Server) addProject(dir string) *proj {
	for _, pr := range s.projs {
		if pathKey(pr.root) == pathKey(dir) && (pr.p != nil || pr.err != nil) {
			return pr
		}
	}
	pr := &proj{root: dir}
	ws := ide.Discover(dir)
	switch {
	case ws.Err != nil:
		pr.err = ws.Err
	case ws.Project != nil && !ws.Implicit:
		pr.p = ws.Project
		pr.root = ws.Project.Root
	}
	s.keepProject(pr)
	if pr.err != nil {
		s.logf("pagezero.toml in %s has mistakes: %s. File-only features.", dir, firstLine(pr.err.Error()))
	}
	return pr
}

// loose is the pseudo project of a folder with no pagezero.toml.
func (s *Server) loose(dir string) *proj {
	for _, pr := range s.projs {
		if pr.p == nil && pr.err == nil && pathKey(pr.root) == pathKey(dir) {
			return pr
		}
	}
	pr := &proj{root: dir}
	s.keepProject(pr)
	return pr
}

func (s *Server) keepProject(pr *proj) {
	if len(s.projs) >= maxProjects {
		// Drop the oldest one no open document uses.
		for i, old := range s.projs {
			used := false
			for _, d := range s.docs {
				used = used || d.pr == old
			}
			if !used {
				s.projs = append(s.projs[:i], s.projs[i+1:]...)
				break
			}
		}
	}
	s.projs = append(s.projs, pr)
}

func firstLine(s string) string {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}
