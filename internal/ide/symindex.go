package ide

import (
	"io"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"pagezero/internal/fsutil"
	"pagezero/internal/project"
	"pagezero/internal/symidx"
	"pagezero/internal/walkguard"
)

// Limits of the project symbol index.
const (
	MaxSymbolFiles   = 5000
	MaxSymbolsTotal  = 200_000
	maxIncludeDepth  = 16
	maxClosureFiles  = 2000
	maxCompleteItems = 600
)

// SymHit is a symbol with the project-relative file it is defined in.
type SymHit struct {
	File string // slash separated
	Lang string
	symidx.Symbol
}

type symEntry struct {
	rel  string
	info *symidx.Info
}

// SymbolIndex is the project-wide list of symbols: the labels, constants,
// macros, functions, BASIC line numbers, C functions and Prog8 blocks and
// subs of every source file under the project folder. It is built once, off
// the UI goroutine and lazily (nothing runs until Start), is capped, and one
// file is read again after it is saved (Update). All methods are safe to call
// from any goroutine.
type SymbolIndex struct {
	mu        sync.Mutex
	root      string
	started   bool
	done      bool
	truncated bool
	refused   bool
	total     int
	files     map[string]*symEntry // by foldKey(rel)
	gen       uint64
	// Caches rebuilt when gen changes.
	cgen   uint64
	all    []SymHit
	byName map[string][]int // lower case name -> indexes in all
	// resolved is the include graph by foldKey, rebuilt with the caches.
	graph map[string][]string
	rev   map[string][]string
}

func foldKey(rel string) string {
	if project.FoldCase() {
		return strings.ToLower(rel)
	}
	return rel
}

// Generation changes whenever the index does.
func (x *SymbolIndex) Generation() uint64 {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.gen
}

// Root is the folder the index was started for.
func (x *SymbolIndex) Root() string {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.root
}

// Started reports whether Start was called.
func (x *SymbolIndex) Started() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.started
}

// Done reports whether the first build finished, and whether a limit cut it.
func (x *SymbolIndex) Done() (done, truncated bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.done, x.truncated
}

// Refused reports whether the root is too large to index (a home folder or a
// disk root), so the index stays empty.
func (x *SymbolIndex) Refused() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.refused
}

// Start builds the index in a goroutine (once). dim lists absolute folders
// left out (the build output). done is called when the build ends.
func (x *SymbolIndex) Start(root string, dim map[string]bool, done func()) {
	x.mu.Lock()
	if x.started {
		x.mu.Unlock()
		return
	}
	x.started, x.root = true, root
	x.files = map[string]*symEntry{}
	if walkguard.Refused(root) {
		x.refused, x.done = true, true
		x.gen++
		x.mu.Unlock()
		if done != nil {
			done()
		}
		return
	}
	x.mu.Unlock()
	go func() {
		defer func() {
			_ = recover()
			x.mu.Lock()
			x.done = true
			x.gen++
			x.mu.Unlock()
			if done != nil {
				done()
			}
		}()
		list, cut := scanFiles(root, dim)
		if cut {
			x.mu.Lock()
			x.truncated = true
			x.mu.Unlock()
		}
		n := 0
		for _, rel := range list {
			if symidx.LangOf(rel) == "" {
				continue
			}
			if n++; n > MaxSymbolFiles {
				x.mu.Lock()
				x.truncated = true
				x.mu.Unlock()
				return
			}
			x.UpdateFile(rel)
		}
	}()
}

// readLimited reads a regular file of at most symidx.MaxFileBytes.
func readLimited(abs string) ([]byte, bool) {
	f, err := fsutil.OpenRegular(abs)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > symidx.MaxFileBytes {
		return nil, false
	}
	data, err := io.ReadAll(io.LimitReader(f, symidx.MaxFileBytes+1))
	if err != nil || len(data) > symidx.MaxFileBytes {
		return nil, false
	}
	return data, true
}

// UpdateFile reads a file of the project from disk and replaces its symbols;
// a file that is gone or unreadable is dropped. rel is slash separated.
func (x *SymbolIndex) UpdateFile(rel string) {
	root := x.Root()
	if root == "" || !safeRel(rel) {
		return
	}
	data, ok := readLimited(filepath.Join(root, filepath.FromSlash(rel)))
	if !ok {
		x.Remove(rel)
		return
	}
	x.Update(rel, data)
}

// Update replaces the symbols of a file with those of data (the text of an
// open buffer, for example).
func (x *SymbolIndex) Update(rel string, data []byte) {
	if !safeRel(rel) {
		return
	}
	info := symidx.Scan(rel, data)
	if info == nil {
		x.Remove(rel)
		return
	}
	k := foldKey(rel)
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.files == nil {
		x.files = map[string]*symEntry{}
	}
	if old := x.files[k]; old != nil {
		x.total -= len(old.info.Syms)
	}
	if x.total+len(info.Syms) > MaxSymbolsTotal {
		info.Syms = info.Syms[:max(MaxSymbolsTotal-x.total, 0)]
		x.truncated = true
	}
	x.total += len(info.Syms)
	x.files[k] = &symEntry{rel: rel, info: info}
	x.gen++
}

// Remove drops a file.
func (x *SymbolIndex) Remove(rel string) {
	k := foldKey(rel)
	x.mu.Lock()
	defer x.mu.Unlock()
	if old := x.files[k]; old != nil {
		x.total -= len(old.info.Syms)
		delete(x.files, k)
		x.gen++
	}
}

// safeRel says rel is a project-relative path that stays inside the project.
func safeRel(rel string) bool {
	if rel == "" || strings.HasPrefix(rel, "/") || strings.ContainsAny(rel, "\\:\x00") {
		return false
	}
	for _, el := range strings.Split(rel, "/") {
		if el == ".." || el == "" {
			return false
		}
	}
	return true
}

// refresh rebuilds the caches when the index changed. The caller holds mu.
func (x *SymbolIndex) refresh() {
	if x.cgen == x.gen && x.all != nil || x.files == nil {
		return
	}
	rels := make([]string, 0, len(x.files))
	for _, e := range x.files {
		rels = append(rels, e.rel)
	}
	sort.Strings(rels)
	x.all = x.all[:0]
	x.byName = map[string][]int{}
	x.graph = map[string][]string{}
	x.rev = map[string][]string{}
	has := func(c string) (string, bool) {
		e, ok := x.files[foldKey(c)]
		if !ok {
			return "", false
		}
		return e.rel, true
	}
	for _, rel := range rels {
		e := x.files[foldKey(rel)]
		for _, s := range e.info.Syms {
			x.byName[strings.ToLower(s.Name)] = append(x.byName[strings.ToLower(s.Name)], len(x.all))
			x.all = append(x.all, SymHit{File: rel, Lang: e.info.Lang, Symbol: s})
		}
		from := foldKey(rel)
		for _, inc := range e.info.Includes {
			if target, ok := symidx.ResolveInclude(rel, inc, has); ok {
				t := foldKey(target)
				if t != from {
					x.graph[from] = append(x.graph[from], t)
					x.rev[t] = append(x.rev[t], from)
				}
			}
		}
	}
	if x.all == nil {
		x.all = []SymHit{}
	}
	x.cgen = x.gen
}

// Symbols returns every symbol, sorted by file and line. The slice is shared:
// do not change it.
func (x *SymbolIndex) Symbols() []SymHit {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.refresh()
	return x.all
}

// FileSymbols lists the symbols of one file in source order.
func (x *SymbolIndex) FileSymbols(rel string) []SymHit {
	x.mu.Lock()
	defer x.mu.Unlock()
	e := x.files[foldKey(rel)]
	if e == nil {
		return nil
	}
	out := make([]SymHit, len(e.info.Syms))
	for i, s := range e.info.Syms {
		out[i] = SymHit{File: e.rel, Lang: e.info.Lang, Symbol: s}
	}
	return out
}

// Lookup finds the definitions of a name. A name of a language that ignores
// case (BASIC) matches without case, the others exactly.
func (x *SymbolIndex) Lookup(name string) []SymHit {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.refresh()
	var out []SymHit
	for _, i := range x.byName[strings.ToLower(name)] {
		h := x.all[i]
		if h.Name == name || symidx.FoldsCase(h.Lang) {
			out = append(out, h)
		}
	}
	return out
}

// Reach returns the files that rel includes, directly or not, with rel
// itself first (breadth first, at most maxClosureFiles).
func (x *SymbolIndex) Reach(rel string) []string { return x.walk(rel, false) }

// Component returns the files connected to rel by includes in either
// direction, with rel first: the files that belong to one program.
func (x *SymbolIndex) Component(rel string) []string { return x.walk(rel, true) }

func (x *SymbolIndex) walk(rel string, both bool) []string {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.refresh()
	start := foldKey(rel)
	seen := map[string]bool{start: true}
	order := []string{start}
	depth := map[string]int{start: 0}
	for i := 0; i < len(order) && len(order) < maxClosureFiles; i++ {
		cur := order[i]
		if depth[cur] >= maxIncludeDepth {
			continue
		}
		next := x.graph[cur]
		if both {
			next = append(append([]string(nil), next...), x.rev[cur]...)
		}
		for _, n := range next {
			if !seen[n] {
				seen[n] = true
				depth[n] = depth[cur] + 1
				order = append(order, n)
			}
		}
	}
	out := make([]string, 0, len(order))
	for i, k := range order {
		if e := x.files[k]; e != nil {
			out = append(out, e.rel)
		} else if i == 0 {
			out = append(out, rel)
		}
	}
	return out
}

// sameFamily says two languages share one namespace of symbols.
func sameFamily(a, b string) bool { return a == b }

// Definitions finds where name, used in the file from (of language lang), is
// defined: in the files from includes first, else in the files of the same
// program, else anywhere in the project. A BASIC line number is never a
// definition of a name.
func (x *SymbolIndex) Definitions(from, lang, name string) []SymHit {
	hits := x.Lookup(name)
	var cand []SymHit
	for _, h := range hits {
		if sameFamily(h.Lang, lang) && h.Kind != symidx.KindLine && !(h.Kind == symidx.KindFunc && h.Detail == "declaration" && hasDefinition(hits, h)) {
			cand = append(cand, h)
		}
	}
	if len(cand) == 0 {
		return nil
	}
	for _, scope := range [][]string{x.Reach(from), x.Component(from)} {
		in := map[string]bool{}
		for _, f := range scope {
			in[foldKey(f)] = true
		}
		var out []SymHit
		for _, h := range cand {
			if in[foldKey(h.File)] {
				out = append(out, h)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return cand
}

// hasDefinition says hits holds a definition of the same function as the
// declaration d.
func hasDefinition(hits []SymHit, d SymHit) bool {
	for _, h := range hits {
		if h.Kind == symidx.KindFunc && h.Detail != "declaration" && h.Name == d.Name && sameFamily(h.Lang, d.Lang) {
			return true
		}
	}
	return false
}

// Completions lists the symbols a file of language lang can use: those of the
// files it includes and the files of its program, never more than
// maxCompleteItems, one per name.
func (x *SymbolIndex) Completions(from, lang string) []SymHit {
	var out []SymHit
	seen := map[string]bool{}
	for _, scope := range [][]string{x.Reach(from), x.Component(from)} {
		for _, f := range scope {
			if foldKey(f) == foldKey(from) {
				continue
			}
			for _, h := range x.FileSymbols(f) {
				if !sameFamily(h.Lang, lang) || h.Kind == symidx.KindLine || seen[h.Name] {
					continue
				}
				seen[h.Name] = true
				if out = append(out, h); len(out) >= maxCompleteItems {
					return out
				}
			}
		}
	}
	return out
}

// Rank finds the symbols that match a typed query, best first. An empty query
// gives the first limit symbols of scope (all files when scope is nil), or
// those of the files in scope.
func (x *SymbolIndex) Rank(query string, limit int, scope func(file string) bool) []SymHit {
	all := x.Symbols()
	names := make([]string, 0, len(all))
	idx := make([]int, 0, len(all))
	for i, h := range all {
		if scope != nil && !scope(h.File) {
			continue
		}
		names = append(names, h.Name)
		idx = append(idx, i)
	}
	rk := RankFuzzy(query, names, limit)
	out := make([]SymHit, 0, len(rk))
	for _, r := range rk {
		out = append(out, all[idx[r.Index]])
	}
	return out
}

// FilesOfLang lists the indexed files of a language, sorted, slash separated.
func (x *SymbolIndex) FilesOfLang(lang string) []string {
	x.mu.Lock()
	defer x.mu.Unlock()
	var out []string
	for _, e := range x.files {
		if e.info != nil && e.info.Lang == lang {
			out = append(out, e.rel)
		}
	}
	sort.Strings(out)
	return out
}
