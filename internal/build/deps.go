package build

import (
	"bytes"
	"crypto/sha256"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"pagezero/internal/fsutil"
	"pagezero/internal/project"
)

// The dependency graph of a target: the sources it lists, and every file of
// the project they name (include files, binary data, graphics, music, C
// headers, Prog8 modules), found transitively. A file is a dependency when a
// name in the text of a source resolves to a regular file inside the project:
// next to the file that names it, next to the entry source, in the project
// folder, or in an include folder of the target. A name that resolves to
// nothing is remembered too, so creating the file later changes the target's
// inputs.
//
// The scan is deliberately generous: any quoted string, and the word after an
// include-like directive, is tried as a file name. A spurious dependency only
// costs a rebuild when that file changes; a missed one would leave a stale
// program, so over-approximating is the safe side. Everything is a linear
// scan over bounded input.

// Limits of the scan.
const (
	maxDepFiles     = 4096
	maxDepDepth     = 32
	maxDepScanBytes = 4 << 20 // a larger file is hashed but not read for names
	maxNameLen      = 260
)

// depFile is a file a target depends on.
type depFile struct {
	Rel  string // project-relative, slash separated
	Hash [sha256.Size]byte
}

// depGraph is the result of a scan.
type depGraph struct {
	Files   []depFile // sorted by Rel
	Missing []string  // names that resolved to nothing, sorted
	// Truncated is set when a limit was hit; the target is then never
	// skipped (its inputs are not fully known).
	Truncated bool
}

type depScanner struct {
	p       *project.Project
	entry   string // folder of the entry source
	incDirs []string
	seen    map[string]bool
	files   []depFile
	missing map[string]bool
	trunc   bool
}

// scanDeps follows the names in the texts of roots (absolute paths of
// sources). extra are files that are dependencies without being read for names
// (a jar of the project).
func scanDeps(p *project.Project, roots []string, incDirs []string, extra []string) depGraph {
	s := &depScanner{p: p, incDirs: incDirs, seen: map[string]bool{}, missing: map[string]bool{}}
	if len(roots) > 0 {
		s.entry = filepath.Dir(roots[0])
	}
	for _, r := range roots {
		s.visit(r, 0, true)
	}
	for _, e := range extra {
		s.visit(e, 0, false)
	}
	g := depGraph{Files: s.files, Truncated: s.trunc}
	sort.Slice(g.Files, func(i, j int) bool { return g.Files[i].Rel < g.Files[j].Rel })
	for m := range s.missing {
		g.Missing = append(g.Missing, m)
	}
	sort.Strings(g.Missing)
	return g
}

func (s *depScanner) visit(abs string, depth int, scan bool) {
	key := abs
	if project.FoldCase() {
		key = strings.ToLower(abs)
	}
	if s.seen[key] {
		return
	}
	if len(s.files) >= maxDepFiles {
		s.trunc = true
		return
	}
	s.seen[key] = true
	rel, ok := s.p.Rel(abs)
	if !ok {
		return
	}
	f, err := fsutil.OpenRegular(abs)
	if err != nil {
		// A listed file that cannot be read: hash its absence, the build
		// reports the real problem.
		s.files = append(s.files, depFile{Rel: rel})
		return
	}
	defer f.Close()
	h := sha256.New()
	var head []byte
	if scan {
		head, err = io.ReadAll(io.LimitReader(f, maxDepScanBytes+1))
		h.Write(head)
		if err == nil && len(head) > maxDepScanBytes {
			// Too big to read for names: hash the rest and stop there.
			_, _ = io.Copy(h, f)
			scan = false
		}
	} else {
		_, _ = io.Copy(h, f)
	}
	var d depFile
	d.Rel = rel
	copy(d.Hash[:], h.Sum(nil))
	s.files = append(s.files, d)
	if !scan || depth >= maxDepDepth {
		if depth >= maxDepDepth {
			s.trunc = true
		}
		return
	}
	if !textLike(head) {
		return
	}
	for _, name := range candidateNames(head) {
		target, found := s.resolve(name, filepath.Dir(abs))
		if !found {
			s.missing[name] = true
			continue
		}
		s.visit(target, depth+1, true)
	}
}

// resolve finds the regular file a name stands for.
func (s *depScanner) resolve(name, dir string) (string, bool) {
	name = strings.ReplaceAll(name, `\`, "/")
	variants := []string{name}
	if !strings.Contains(path.Base(name), ".") {
		variants = append(variants, name+".p8") // a Prog8 module is imported by name
	}
	bases := []string{dir}
	if s.entry != "" && s.entry != dir {
		bases = append(bases, s.entry)
	}
	bases = append(bases, s.p.Root)
	bases = append(bases, s.incDirs...)
	for _, v := range variants {
		for _, b := range bases {
			cand := filepath.Join(b, filepath.FromSlash(v))
			rel, ok := s.p.Rel(cand)
			if !ok {
				continue
			}
			abs, err := s.p.Resolve(rel) // symbolic links stay inside the project
			if err != nil {
				continue
			}
			if st, err := os.Stat(abs); err == nil && st.Mode().IsRegular() {
				return abs, true
			}
		}
	}
	return "", false
}

// textLike reports whether data looks like source text: no NUL byte in the
// first 4 KB.
func textLike(b []byte) bool {
	if len(b) > 4096 {
		b = b[:4096]
	}
	return bytes.IndexByte(b, 0) < 0
}

// includeWords are directives that take a file name; the word after one is a
// name even without quotes (DASM "include file.asm", Prog8 "%import textio").
var includeWords = map[string]bool{
	"include": true, ".include": true, "incbin": true, ".incbin": true, "incdir": true,
	"%import": true, "%asminclude": true, "%asmbinary": true,
	"!source": true, "!src": true, "!binary": true, "!bin": true,
	".binary": true, ".import": true, "#import": true, "#include": true,
}

// candidateNames lists the file names a text may refer to: every double
// quoted string, and the unquoted word after an include-like directive.
// Names are short, have no control characters and are not repeated.
func candidateNames(data []byte) []string {
	var out []string
	seen := map[string]bool{}
	add := func(n string) {
		n = strings.TrimSpace(n)
		if n == "" || len(n) > maxNameLen || seen[n] || strings.HasPrefix(n, "<") {
			return
		}
		for i := 0; i < len(n); i++ {
			if n[i] < 0x20 || n[i] == 0x7f {
				return
			}
		}
		seen[n] = true
		out = append(out, n)
	}
	for len(data) > 0 {
		var line []byte
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			line, data = data[:i], data[i+1:]
		} else {
			line, data = data, nil
		}
		// quoted strings
		rest := line
		for {
			i := bytes.IndexByte(rest, '"')
			if i < 0 {
				break
			}
			rest = rest[i+1:]
			j := bytes.IndexByte(rest, '"')
			if j < 0 {
				break
			}
			add(string(rest[:j]))
			rest = rest[j+1:]
		}
		// the word after an include-like directive
		fields := strings.Fields(strings.TrimRight(string(line), "\r"))
		for i := 0; i+1 < len(fields) && i < 4; i++ {
			if includeWords[strings.ToLower(fields[i])] && !strings.HasPrefix(fields[i+1], `"`) {
				w := fields[i+1]
				if k := strings.IndexAny(w, ",;"); k >= 0 {
					w = w[:k]
				}
				add(w)
			}
		}
	}
	return out
}
