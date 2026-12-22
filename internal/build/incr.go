package build

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"

	"pagezero/internal/fsutil"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// Incremental builds. With Options.Incremental a target whose inputs did not
// change since its last successful build is not built again: its result is
// restored from the cache and Result.Skipped is set.
//
// The inputs of a target are hashed into one key (see inputKey): the
// configuration of the target and of its profile, the content of its sources
// and of every project file they name (see deps.go), the settings that choose
// the tool, the packer, and PageZero itself (the built-in assemblers are part
// of it). The tools used are checked by name, size and modification time
// when the entry is read. An entry is used only when the output file is
// still there with the content it was written with, and so are the side
// files the build made. Anything doubtful means a rebuild; the cache can only
// cost time, never give a stale program.
//
// What is cached: targets built by an assembler, a C compiler or Prog8. BASIC
// targets (built in, in-process, microseconds; MOSpeed's line table cannot be
// restored) always build, and disk and cartridge targets always write their
// image (they are built in too) but build their programs incrementally, so a
// changed program rebuilds exactly its dependents.
//
// The cache is one JSON file in <project>/.pagezero/, a folder that holds a
// .gitignore with "*" so that nothing in it reaches git. It is never read
// through a symbolic link.

// CacheDir is the project folder PageZero keeps its own files in.
const CacheDir = ".pagezero"

// cacheFile is the incremental build cache inside CacheDir.
const cacheFile = "build-cache.json"

const (
	cacheVersion = 1
	maxCacheSize = 4 << 20
	maxKeepOut   = 64 << 10 // tool output kept with an entry
)

var cacheMu sync.Mutex // one reader or writer of the cache file at a time

type toolStamp struct {
	Path  string
	Size  int64
	MTime int64
}

type cacheEntry struct {
	Key         string
	OutputHash  string
	Tool        string
	ToolStamps  []toolStamp
	Artifacts   toolchain.Artifacts // absolute paths, as the build made them
	Present     []string            // artifact paths that existed after the build
	Diagnostics []toolchain.Diagnostic
	ToolOutput  string
	Language    project.Language
	LoadAddress uint16
	Size        int
	PackTool    string
	PackedFrom  int
	PackedTo    int
}

type cacheDoc struct {
	Version int
	Entries map[string]cacheEntry // "<target>|<profile>"
}

func entryName(target, profile string) string { return target + "|" + profile }

// cacheable says whether a target of this language is cached.
func cacheable(lang project.Language) bool {
	switch lang {
	case project.LangASM, project.LangC, project.LangProg8:
		return true
	}
	return false
}

// incr is the state of the incremental handling of one Build call.
type incr struct {
	p       *project.Project
	t       *project.Target
	profile string
	key     string
	name    string
	ok      bool // the key could be computed and the cache is usable
}

// newIncr computes the key of a target; the result's ok is false when the
// cache must not be used for it (an unreadable input, a scan limit hit).
func newIncr(p *project.Project, t *project.Target, lang project.Language, profile string, prof project.Profile,
	sources []string, output string, debug bool, opts Options) *incr {

	in := &incr{p: p, t: t, profile: profile, name: entryName(t.Name, profile)}
	var incDirs []string
	for _, d := range t.IncludeDirs {
		if abs, err := p.Resolve(d); err == nil {
			incDirs = append(incDirs, abs)
		}
	}
	var extra []string
	if t.Prog8c != "" {
		if abs, err := p.Resolve(t.Prog8c); err == nil {
			extra = append(extra, abs)
		}
	}
	g := scanDeps(p, sources, incDirs, extra)
	if g.Truncated {
		return in
	}

	h := sha256.New()
	w := func(parts ...string) {
		for _, s := range parts {
			h.Write([]byte(strconv.Itoa(len(s))))
			h.Write([]byte{':'})
			h.Write([]byte(s))
		}
	}
	w("pagezero-build-cache", strconv.Itoa(cacheVersion), selfStamp())
	tj, err := json.Marshal(t)
	if err != nil {
		return in
	}
	w("target", string(tj), "profile", profile, "lang", string(lang), "machine", p.Machine, "expansion", p.Expansion,
		"debug", strconv.FormatBool(debug), "fold", strconv.FormatBool(project.FoldCase()))
	names := make([]string, 0, len(prof.Defines))
	for n := range prof.Defines {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		w("define", n, strconv.FormatInt(prof.Defines[n], 10))
	}
	if rel, ok := p.Rel(output); ok {
		w("output", rel)
	}
	s := opts.Settings
	w("choose", s.Tools.DefaultAssembler, s.Tools.DefaultCompiler, s.Tools.CC65Home, availabilitySig(opts))
	if t.Pack != "" {
		w("pack", packSig(opts, t.Pack))
	}
	for _, f := range g.Files {
		w("file", f.Rel, hex.EncodeToString(f.Hash[:]))
	}
	for _, m := range g.Missing {
		w("missing", m)
	}
	in.key = hex.EncodeToString(h.Sum(nil))
	in.ok = true
	return in
}

// selfStamp identifies this PageZero binary: the built-in assemblers and the
// compilers' glue are part of it.
var selfStamp = sync.OnceValue(func() string {
	exe, err := os.Executable()
	if err != nil {
		return "unknown"
	}
	st, err := os.Stat(exe)
	if err != nil {
		return "unknown"
	}
	return fmt.Sprintf("%s|%d|%d", filepath.Base(exe), st.Size(), st.ModTime().UnixNano())
})

// availabilitySig says which assemblers and C compilers can be found; an
// "auto" target builds with the first one available, so a tool appearing or
// going changes what is built.
func availabilitySig(opts Options) string {
	programs := opts.Programs
	if programs == nil {
		pr := ResolvePrograms(opts.Settings)
		programs = &pr
	}
	sig := ""
	for _, k := range toolchain.Available(*programs) {
		sig += string(k) + ","
	}
	sig += "|"
	for _, k := range toolchain.AvailableCompilers(*programs) {
		sig += string(k) + ","
	}
	return sig
}

// packSig describes the packer: its program (and the stamp of the file) and
// the arguments of a user's packer.
func packSig(opts Options, id string) string {
	prog, args, problem := ResolvePacker(opts.Settings, id)
	if problem != nil {
		return id + "|unresolved"
	}
	st := stampOf(prog)
	return fmt.Sprintf("%s|%s|%d|%d|%q", id, st.Path, st.Size, st.MTime, args)
}

func stampOf(path string) toolStamp {
	ts := toolStamp{Path: path}
	if st, err := os.Stat(path); err == nil {
		ts.Size, ts.MTime = st.Size(), st.ModTime().UnixNano()
	} else {
		ts.Size = -1
	}
	return ts
}

// toolStamps lists the files of the tool a build used.
func toolStamps(res *Result, p *project.Project, t *project.Target, opts Options) []toolStamp {
	programs := opts.Programs
	if programs == nil {
		pr := ResolvePrograms(opts.Settings)
		programs = &pr
	}
	var files []string
	add := func(f ...string) {
		for _, x := range f {
			if x != "" {
				files = append(files, x)
			}
		}
	}
	switch res.Tool {
	case "acme":
		add(programs.Acme)
	case "64tass":
		add(programs.Tass64)
	case "kickass":
		add(programs.Java, programs.KickAssJar)
	case "ca65":
		add(programs.Ca65, programs.Ld65)
	case "dasm":
		add(programs.Dasm)
	case "cc65":
		add(programs.CC65, programs.Ca65, programs.Ld65)
	case "oscar64":
		add(programs.Oscar64)
	case "llvm-mos":
		add(programs.LLVMMOS)
	case "prog8c":
		if tl := opts.Prog8Tools; tl != nil {
			add(tl.Prog8c, tl.Java, tl.Tass64)
		} else {
			// The same lookup as ResolveProg8, without starting Java.
			s := opts.Settings
			if t.Prog8c == "" {
				if p8, err := settings.Resolve(s.Tools.Prog8c, "prog8c"); err == nil {
					add(p8)
				} else if s.Tools.Prog8c != "" {
					add(s.Tools.Prog8c)
				}
			}
			if tass, err := settings.Resolve(s.Tools.Tass64, "64tass"); err == nil {
				add(tass)
			}
			if j, err := settings.Resolve(s.Tools.Java, "java"); err == nil {
				add(j)
			}
		}
	}
	stamps := make([]toolStamp, 0, len(files)+1)
	for _, f := range files {
		stamps = append(stamps, stampOf(f))
	}
	if t.Pack != "" {
		if prog, _, problem := ResolvePacker(opts.Settings, t.Pack); problem == nil {
			stamps = append(stamps, stampOf(prog))
		}
	}
	return stamps
}

func fileHash(path string) (string, bool) {
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxPRG {
		return "", false
	}
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, maxPRG+1)); err != nil {
		return "", false
	}
	return hex.EncodeToString(h.Sum(nil)), true
}

// ---- the cache file ----

func cachePaths(p *project.Project) (dir, file string) {
	dir = filepath.Join(p.Root, CacheDir)
	return dir, filepath.Join(dir, cacheFile)
}

// loadCache reads the cache file; a missing, damaged, oversized or foreign
// one is an empty cache.
func loadCache(p *project.Project) cacheDoc {
	empty := cacheDoc{Version: cacheVersion, Entries: map[string]cacheEntry{}}
	dir, file := cachePaths(p)
	if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
		return empty
	}
	if st, err := os.Lstat(file); err != nil || !st.Mode().IsRegular() || st.Size() > maxCacheSize {
		return empty
	}
	f, err := fsutil.OpenRegular(file)
	if err != nil {
		return empty
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxCacheSize+1))
	if err != nil || len(data) > maxCacheSize {
		return empty
	}
	var doc cacheDoc
	if err := json.Unmarshal(data, &doc); err != nil || doc.Version != cacheVersion || doc.Entries == nil {
		return empty
	}
	return doc
}

// ensureCacheDir makes <project>/.pagezero with a .gitignore that ignores
// everything in it. It refuses a symbolic link or a file in its place.
func ensureCacheDir(p *project.Project) (string, error) {
	dir, _ := cachePaths(p)
	st, err := os.Lstat(dir)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err := os.Mkdir(dir, 0o755); err != nil {
			return "", err
		}
	case err != nil:
		return "", err
	case !st.IsDir():
		return "", fmt.Errorf("%s is not a folder", CacheDir)
	}
	ig := filepath.Join(dir, ".gitignore")
	if _, err := os.Lstat(ig); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(ig, []byte("*\n"), 0o644); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// restore returns the result of the last build of the target when nothing
// changed; ok is false when it must be built.
func (in *incr) restore(opts Options, res *Result, output string) bool {
	if !in.ok || opts.Rebuild {
		return false
	}
	cacheMu.Lock()
	doc := loadCache(in.p)
	cacheMu.Unlock()
	e, found := doc.Entries[in.name]
	if !found || e.Key != in.key {
		return false
	}
	if e.Tool == string(toolchain.KickAss) && !opts.Trusted {
		return false // the build itself refuses it (ErrNeedsTrust)
	}
	if in.t.Prog8c != "" && !opts.Trusted {
		return false // a project jar: the build refuses it (ErrNeedsTrustProg8)
	}
	for _, ts := range e.ToolStamps {
		if now := stampOf(ts.Path); now != ts {
			return false
		}
	}
	h, ok := fileHash(output)
	if !ok || h != e.OutputHash {
		return false
	}
	for _, f := range e.Present {
		if err := confine(in.p, f); err != nil {
			return false
		}
		if st, err := os.Stat(f); err != nil || !st.Mode().IsRegular() {
			return false
		}
	}
	res.Tool = e.Tool
	res.Language = e.Language
	res.Artifacts = e.Artifacts
	res.Diagnostics = append([]toolchain.Diagnostic(nil), e.Diagnostics...)
	res.ToolOutput = e.ToolOutput
	res.PackTool, res.PackedFrom, res.PackedTo = e.PackTool, e.PackedFrom, e.PackedTo
	res.Skipped = true
	finishOutput(res, output)
	if !res.OK || res.Size != e.Size || res.LoadAddress != e.LoadAddress {
		return false
	}
	return true
}

// store records a successful build.
func (in *incr) store(res *Result, opts Options, output string) {
	if !in.ok || !res.OK || res.Skipped {
		return
	}
	h, ok := fileHash(output)
	if !ok {
		return
	}
	e := cacheEntry{
		Key: in.key, OutputHash: h, Tool: res.Tool, ToolStamps: toolStamps(res, in.p, in.t, opts),
		Artifacts: res.Artifacts, Diagnostics: res.Diagnostics, Language: res.Language,
		LoadAddress: res.LoadAddress, Size: res.Size,
		PackTool: res.PackTool, PackedFrom: res.PackedFrom, PackedTo: res.PackedTo,
	}
	e.Artifacts.PRG = output
	out := res.ToolOutput
	if len(out) > maxKeepOut {
		out = out[:maxKeepOut]
	}
	e.ToolOutput = out
	for _, f := range artifactPaths(res.Artifacts) {
		if st, err := os.Stat(f); err == nil && st.Mode().IsRegular() {
			e.Present = append(e.Present, f)
		}
	}
	cacheMu.Lock()
	defer cacheMu.Unlock()
	dir, err := ensureCacheDir(in.p)
	if err != nil {
		return
	}
	file := filepath.Join(dir, cacheFile)
	if st, err := os.Lstat(file); err == nil && !st.Mode().IsRegular() {
		return // never write through a link
	}
	doc := loadCache(in.p)
	doc.Entries[in.name] = e
	// Entries of targets that no longer exist are dropped.
	for k := range doc.Entries {
		keep := false
		for i := range in.p.Targets {
			for _, pr := range []string{project.ProfileDebug, project.ProfileRelease} {
				if k == entryName(in.p.Targets[i].Name, pr) {
					keep = true
				}
			}
		}
		if !keep {
			delete(doc.Entries, k)
		}
	}
	data, err := json.Marshal(doc)
	if err != nil || len(data) > maxCacheSize {
		return
	}
	_ = writeAtomic(file, data)
}

// ClearCache removes the incremental build cache of a project; the next build
// of every target runs in full.
func ClearCache(p *project.Project) error {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	_, file := cachePaths(p)
	if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
