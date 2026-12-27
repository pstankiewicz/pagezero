package build

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"pagezero/internal/fsutil"
	"pagezero/internal/lang/mcassist"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// The machine code assistant looks at every file of an assembler target
// together: the names the other files define and a CPU directive in one of
// them count for all. A MachineScope reads the files (the sources of the
// target and what they include) and keeps what it learned of each, so that
// checking again after one keystroke reads only what changed.

const (
	// maxScopeFiles bounds the files of one target the scope reads.
	maxScopeFiles = 256
	// maxScopeBytes bounds the size of a file it reads.
	maxScopeBytes = mcassist.MaxBytes
)

// Files gives the scope the text of files. Stamp is a string that changes
// when the text does (a modification time and size, or the version of an open
// buffer); ok is false for a file that cannot be read. The scope reads a file
// only when its stamp changed.
type Files interface {
	Stamp(abs string) (stamp string, ok bool)
	Read(abs string) (data []byte, ok bool)
}

// DiskFiles reads from disk.
type DiskFiles struct{}

// Stamp implements Files.
func (DiskFiles) Stamp(abs string) (string, bool) {
	st, err := os.Stat(abs)
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxScopeBytes {
		return "", false
	}
	return strconv.FormatInt(st.ModTime().UnixNano(), 36) + ":" + strconv.FormatInt(st.Size(), 36), true
}

// Read implements Files.
func (DiskFiles) Read(abs string) ([]byte, bool) {
	if _, ok := (DiskFiles{}).Stamp(abs); !ok {
		return nil, false
	}
	data, err := fsutil.ReadRegular(abs)
	return data, err == nil
}

// MachineScope remembers the scans of the files of assembler targets.
type MachineScope struct {
	mu    sync.Mutex
	files map[string]scopeEntry
}

type scopeEntry struct {
	stamp   string
	dialect mcassist.Dialect
	scan    mcassist.Scan
}

// scan reads a file and scans it, from the cache when it did not change.
func (m *MachineScope) scan(abs string, d mcassist.Dialect, fs Files) (mcassist.Scan, bool) {
	stamp, ok := fs.Stamp(abs)
	if !ok {
		return mcassist.Scan{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.files[abs]; ok && e.stamp == stamp && e.dialect == d {
		return e.scan, true
	}
	data, ok := fs.Read(abs)
	if !ok {
		return mcassist.Scan{}, false
	}
	sc := mcassist.ScanAsm(data, d)
	if m.files == nil {
		m.files = map[string]scopeEntry{}
	}
	if len(m.files) > 4*maxScopeFiles {
		clear(m.files)
	}
	m.files[abs] = scopeEntry{stamp, d, sc}
	return sc, true
}

// asmTarget reports a target that is assembled.
func asmTarget(t *project.Target) bool {
	switch t.Language {
	case project.LangASM:
		return true
	case project.LangAuto:
		if len(t.Sources) > 0 {
			return languageOf(t.Sources[0]) == project.LangASM
		}
	}
	return false
}

// TargetDialect is the assembler a target uses as the assistant knows it: the
// one the target names, else the one the directives of src show.
func TargetDialect(t *project.Target, src []byte) mcassist.Dialect {
	if d := mcassist.DialectOf(t.Assembler); d != mcassist.Generic {
		return d
	}
	return mcassist.Detect(src)
}

// includeBases are the folders an include of the file abs is looked up in,
// as the assemblers do it when the build runs them in the folder of the
// entry source (no include or library folder is passed for assemblers; a
// target's include_dirs are for C): ACME and DASM search the working folder
// only, KickAssembler, 64tass and ca65 search the folder of the including
// file as well. For an assembler the reader cannot tell (zpasm, auto) both
// count.
func includeBases(d mcassist.Dialect, entryDir, abs string) []string {
	switch d {
	case mcassist.ACME, mcassist.DASM:
		return []string{entryDir}
	}
	if dir := filepath.Dir(abs); dir != entryDir {
		return []string{dir, entryDir}
	}
	return []string{entryDir}
}

// scopeFiles are the sources of a target and what they include, entry
// sources first; whole is false when an include could not be found, a file
// could not be read or the file limit cut the scope, and why then names the
// first such reason (key and argument of a message, see scopeNote).
func (m *MachineScope) scopeFiles(p *project.Project, t *project.Target, fs Files) (files []string, scans map[string]mcassist.Scan, d mcassist.Dialect, whole bool, why scopeWhy) {
	scans = map[string]mcassist.Scan{}
	whole = true
	miss := func(key, arg string) {
		whole = false
		if why.Key == "" {
			why = scopeWhy{key, arg}
		}
	}
	fold := project.FoldCase()
	key := func(s string) string {
		if fold {
			return strings.ToLower(s)
		}
		return s
	}
	seen := map[string]bool{}
	var queue []string
	for _, s := range t.Sources {
		abs, err := p.Resolve(s)
		if err != nil {
			continue
		}
		if !seen[key(abs)] {
			seen[key(abs)] = true
			queue = append(queue, abs)
		}
	}
	if len(queue) == 0 {
		return nil, nil, mcassist.Generic, false, scopeWhy{}
	}
	entryDir := filepath.Dir(queue[0])
	d = mcassist.DialectOf(t.Assembler)
	if d == mcassist.Generic {
		if data, ok := fs.Read(queue[0]); ok {
			d = mcassist.Detect(data)
		}
	}
	cut := false
	for len(queue) > 0 && len(files) < maxScopeFiles {
		abs := queue[0]
		queue = queue[1:]
		sc, ok := m.scan(abs, d, fs)
		if !ok {
			rel, _ := p.Rel(abs)
			miss("mc_scope_unread", filepath.ToSlash(rel))
			continue
		}
		files = append(files, abs)
		scans[abs] = sc
		if sc.IncludesCut {
			cut = true // the files past the cut are unknown
		}
		for _, inc := range sc.Includes {
			found := ""
			for _, base := range includeBases(d, entryDir, abs) {
				cand := filepath.Join(base, filepath.FromSlash(strings.ReplaceAll(inc, `\`, "/")))
				if _, ok := p.Rel(cand); !ok {
					continue // never outside the project
				}
				if _, ok := fs.Stamp(cand); ok {
					found = cand
					break
				}
			}
			if found == "" {
				miss("mc_scope_include", inc)
				continue
			}
			if !seen[key(found)] {
				seen[key(found)] = true
				queue = append(queue, found)
			}
		}
	}
	if len(queue) > 0 {
		miss("mc_scope_limit", strconv.Itoa(maxScopeFiles))
	}
	if cut {
		miss("mc_scope_cut", strconv.Itoa(mcassist.MaxIncludes)) // after the others: they say more
	}
	return files, scans, d, whole, why
}

// scopeWhy is the reason the scope of a target is not whole: the key of the
// message and its argument.
type scopeWhy struct{ Key, Arg string }

// scopeNote is the one information diagnostic of a build for a target whose
// scope is not whole: the undefined-name check is off, and why.
func scopeNote(p *project.Project, t *project.Target, why scopeWhy) (toolchain.Diagnostic, bool) {
	if why.Key == "" || len(t.Sources) == 0 {
		return toolchain.Diagnostic{}, false
	}
	abs, err := p.Resolve(t.Sources[0])
	if err != nil {
		return toolchain.Diagnostic{}, false
	}
	rel, ok := p.Rel(abs)
	if !ok {
		return toolchain.Diagnostic{}, false
	}
	var msg string
	switch why.Key {
	case "mc_scope_include":
		msg = fmt.Sprintf("Names are not checked for undefined labels: the include %s was not found. Build first if a tool writes it, or fix the path.", why.Arg)
	case "mc_scope_unread":
		msg = fmt.Sprintf("Names are not checked for undefined labels: %s could not be read.", why.Arg)
	case "mc_scope_cut":
		msg = fmt.Sprintf("Names are not checked for undefined labels: a file has more than %s includes. Split it or include less per file.", why.Arg)
	default:
		msg = fmt.Sprintf("Names are not checked for undefined labels: the target has more than %s files. Split it into smaller targets to check them.", why.Arg)
	}
	return toolchain.Diagnostic{File: filepath.ToSlash(rel), Line: 1, Severity: toolchain.Info, Message: msg,
		Tool: "assist", Key: why.Key, Arg: why.Arg}, true
}

// AsmOptions are the options for checking the assembler source abs of the
// project: the assembler, and, when abs belongs to a target, the names and
// the CPU directives of all its files. ok is false when abs belongs to no
// target.
func (m *MachineScope) AsmOptions(p *project.Project, abs string, src []byte, fs Files) (mcassist.AsmOptions, bool) {
	for i := range p.Targets {
		t := &p.Targets[i]
		if !asmTarget(t) {
			continue
		}
		files, scans, d, whole, _ := m.scopeFiles(p, t, fs)
		if opt, ok := optionsFor(abs, src, files, scans, d, whole, cartInput(p, t)); ok {
			opt.NotC64 = !p.IsC64()
			return opt, true
		}
	}
	return mcassist.AsmOptions{}, false
}

// cartInput reports a target that a cartridge target takes as the contents of
// a chip: its code lives in the ROM areas on purpose.
func cartInput(p *project.Project, t *project.Target) bool {
	for i := range p.Targets {
		for _, c := range p.Targets[i].Chips {
			if c.Target == t.Name {
				return true
			}
		}
	}
	return false
}

// optionsFor are the options of abs, one of files (false when it is not).
func optionsFor(abs string, src []byte, files []string, scans map[string]mcassist.Scan, d mcassist.Dialect, whole, rom bool) (mcassist.AsmOptions, bool) {
	same := func(a, b string) bool {
		if project.FoldCase() {
			return strings.EqualFold(a, b)
		}
		return a == b
	}
	in := false
	for _, f := range files {
		if same(f, abs) {
			in = true
		}
	}
	if !in {
		return mcassist.AsmOptions{}, false
	}
	// a target the reader could not follow whole is not judged for names
	opt := mcassist.AsmOptions{Dialect: d, Complete: whole, ROM: rom}
	if opt.Dialect == mcassist.Generic {
		opt.Dialect = mcassist.Detect(src)
	}
	if whole {
		opt.External = map[string]bool{}
	} else {
		// a file the scan could not read may switch undocumented opcodes on
		// and defines names unknown to it: only the file's own text counts
		opt.IllegalOK = true
	}
	for _, f := range files {
		if same(f, abs) {
			continue
		}
		sc := scans[f]
		if sc.Illegal {
			opt.IllegalOK = true
		}
		if whole {
			for _, n := range sc.Names {
				opt.External[n] = true
			}
			for n, v := range sc.Consts {
				if opt.ExternalConsts == nil {
					opt.ExternalConsts = map[string]int{}
				}
				opt.ExternalConsts[n] = v
			}
			for _, st := range sc.Stores {
				if len(opt.ExternalStores) < mcassist.MaxScanStores {
					opt.ExternalStores = append(opt.ExternalStores, st)
				}
			}
		}
	}
	return opt, true
}

// machineDiagnostics are the findings of the machine code assistant for the
// files of an assembler or C target, as the diagnostics of a build.
func machineDiagnostics(p *project.Project, t *project.Target, lang project.Language, sources []string) []toolchain.Diagnostic {
	var out []toolchain.Diagnostic
	add := func(abs string, fs []mcassist.Finding) {
		rel, ok := p.Rel(abs)
		if !ok {
			return
		}
		for _, f := range fs {
			col := f.Col + 1
			if f.End <= f.Col {
				col = 0 // the whole line
			}
			sev := toolchain.Info
			switch f.Severity {
			case mcassist.Error, mcassist.Warning:
				sev = toolchain.Warning // the C64 takes these programs: never stop a build
			}
			out = append(out, toolchain.Diagnostic{File: rel, Line: f.Line + 1, Col: col, Severity: sev,
				Message: f.Message, Tool: "assist", Key: f.Key, Arg: toolchain.PackArgs(f.Args)})
		}
	}
	if lang == project.LangC {
		for _, abs := range sources {
			switch strings.ToLower(filepath.Ext(abs)) {
			case ".c", ".h":
			default:
				continue
			}
			if data, ok := (DiskFiles{}).Read(abs); ok {
				add(abs, mcassist.C(data))
			}
		}
		return out
	}
	var m MachineScope
	files, scans, d, whole, why := m.scopeFiles(p, t, DiskFiles{})
	if dg, ok := scopeNote(p, t, why); ok {
		out = append(out, dg)
	}
	for _, abs := range files {
		data, ok := (DiskFiles{}).Read(abs)
		if !ok {
			continue
		}
		if opt, ok := optionsFor(abs, data, files, scans, d, whole, cartInput(p, t)); ok {
			opt.NotC64 = !p.IsC64()
			add(abs, mcassist.Asm(data, opt))
		}
	}
	return out
}
