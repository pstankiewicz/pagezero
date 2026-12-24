package ui

import (
	"path/filepath"
	"strings"

	"pagezero/internal/ide"
	"pagezero/internal/problems"
)

// A rename or a move of a file or folder is one event: renamePath is called
// once with the old and the new path (also for the undo of a move, with the two
// swapped) and hands it to every holder of a path in pathHolders. A new piece
// of state that stores a file path joins that list, with a function that lists
// the paths it holds; TestRenameReachesEveryPathHolder checks that no old path
// is left in any of them.
type pathHolder struct {
	name string
	// follow moves the paths of the holder; from and to are absolute.
	follow func(from, to string)
	// paths lists the paths the holder keeps, as it keeps them (absolute or
	// project-relative); nil when it keeps none or cannot list them.
	paths func() []string
}

// renameMovers returns the functions that map a stored path to its new place:
// abs for absolute paths, rel for project-relative ones (slashes). Each gives
// the new path and whether it moved.
func (s *state) renameMovers(from, to string) (abs, rel func(string) (string, bool)) {
	key := ide.PathKey(from)
	// The keys ignore case where the file system does, and a letter's lower
	// case may have another byte length (İ, i), so the rest of a matching
	// path is cut after as many elements as from has, never by its bytes.
	fromElems := strings.Count(filepath.Clean(from), string(filepath.Separator)) + 1
	abs = func(p string) (string, bool) {
		if p == "" {
			return "", false
		}
		k := ide.PathKey(p)
		switch {
		case k == key:
			return to, true
		case strings.HasPrefix(k, key+string(filepath.Separator)):
			return filepath.Join(to, afterSeps(filepath.Clean(p), fromElems, filepath.Separator)), true
		}
		return "", false
	}
	rel = func(string) (string, bool) { return "", false }
	if p := s.ws.Project; p != nil {
		rf, ok1 := p.Rel(from)
		rt, ok2 := p.Rel(to)
		if ok1 && ok2 && rf != "" && rt != "" {
			rf, rt = filepath.ToSlash(rf), filepath.ToSlash(rt)
			fold := ide.PathKey("A") != "A" // case-insensitive file system
			kf := rf
			if fold {
				kf = strings.ToLower(rf)
			}
			rel = func(f string) (string, bool) {
				if f == "" {
					return "", false
				}
				f = strings.ReplaceAll(f, `\`, "/")
				k := f
				if fold {
					k = strings.ToLower(f)
				}
				switch {
				case k == kf:
					return rt, true
				case strings.HasPrefix(k, kf+"/"):
					return rt + "/" + afterSeps(f, strings.Count(rf, "/")+1, '/'), true
				}
				return "", false
			}
		}
	}
	return abs, rel
}

// afterSeps returns the part of p after its n-th separator sep ("" when it
// has fewer).
func afterSeps(p string, n int, sep byte) string {
	for i := 0; i < len(p); i++ {
		if p[i] == sep {
			if n--; n == 0 {
				return p[i+1:]
			}
		}
	}
	return ""
}

// pathHolders lists everything that keeps a file path and must follow a
// rename. The order is the order of the work.
func (s *state) pathHolders() []pathHolder {
	var hs []pathHolder
	add := func(name string, follow func(from, to string), paths func() []string) {
		hs = append(hs, pathHolder{name, follow, paths})
	}
	mv := func(f func(abs, rel func(string) (string, bool))) func(from, to string) {
		return func(from, to string) {
			abs, rel := s.renameMovers(from, to)
			f(abs, rel)
		}
	}
	add("marks", s.moveMarks, func() []string {
		var out []string
		for _, b := range s.ctl.Bookmarks.List() {
			out = append(out, b.File)
		}
		for _, b := range s.ctl.Breakpoints.List() {
			out = append(out, b.File)
		}
		return out
	})
	// The history keeps its versions under keys of the old path; a test reads
	// them with the store (TestLocalHistoryFollowsFileRename).
	add("history", s.histMove, nil)
	add("debug", s.debugFollow, func() []string {
		var out []string
		if r := s.ctl.Status().Result; r != nil && r.Debug != nil {
			out = append(out, r.Debug.Files()...)
		}
		if s.infoOverride != nil {
			out = append(out, s.infoOverride.Files()...)
		}
		return out
	})
	add("debug here", mv(func(_, rel func(string) (string, bool)) {
		if one := s.oneShot; one != nil {
			if n, ok := rel(one.file); ok {
				one.file = n
			}
		}
	}), func() []string {
		if one := s.oneShot; one != nil {
			return []string{one.file}
		}
		return nil
	})
	add("toml", s.tomlFollow, func() []string {
		var out []string
		if p := s.ws.Project; p != nil {
			for _, t := range p.Targets {
				out = append(out, t.Sources...)
			}
		}
		return out
	})
	add("side files", s.sideFilesFollow, nil)
	add("git", func(string, string) { s.gitDirty() }, nil)
	add("tabs", mv(s.followTabs), s.tabPaths)
	add("flow graph", mv(func(_, rel func(string) (string, bool)) {
		f := &s.flow
		f.g.MapFiles(rel)
		if n, ok := rel(f.doc); ok {
			f.doc = n
		}
	}), func() []string {
		var out []string
		if g := s.flow.g; g != nil {
			for _, n := range g.Nodes {
				out = append(out, n.File)
			}
			for _, e := range g.Edges {
				out = append(out, e.File)
			}
		}
		return append(out, s.flow.doc)
	})
	add("memory map", mv(func(_, rel func(string) (string, bool)) { s.mm.m.MapFiles(rel) }), func() []string {
		var out []string
		if m := s.mm.m; m != nil {
			for _, sg := range m.Segments {
				out = append(out, sg.File)
			}
		}
		return out
	})
	add("xray", mv(func(_, rel func(string) (string, bool)) {
		x := &s.xray
		if n, ok := rel(x.doc); ok {
			x.doc = n
		}
		if x.loc != nil {
			for i := range x.loc.items {
				if n, ok := rel(x.loc.items[i].file); ok {
					x.loc.items[i].file = n
				}
			}
		}
	}), func() []string {
		out := []string{s.xray.doc}
		if l := s.xray.loc; l != nil {
			for _, it := range l.items {
				out = append(out, it.file)
			}
		}
		return out
	})
	add("coverage", mv(func(_, rel func(string) (string, bool)) { s.keep.cov = s.keep.cov.MapFiles(rel) }), func() []string {
		var out []string
		if c := s.keep.cov; c != nil {
			for _, f := range c.Files {
				out = append(out, f.Path)
			}
		}
		return out
	})
	add("profile", mv(func(_, rel func(string) (string, bool)) {
		s.keep.a = s.keep.a.MapFiles(rel)
		s.keep.tl = s.keep.tl.MapFiles(rel)
	}), func() []string {
		var out []string
		if a := s.keep.a; a != nil {
			for _, h := range a.Hot {
				out = append(out, h.File)
			}
			for f := range a.Heat {
				out = append(out, f)
			}
		}
		if t := s.keep.tl; t != nil {
			for _, r := range t.Routines {
				out = append(out, r.File)
			}
		}
		return out
	})
	add("problems", mv(func(_, rel func(string) (string, bool)) {
		s.probs.MapFiles(rel)
		for _, ps := range s.probSlices() {
			var c []problems.Problem // a copy: the old slice may be shared
			for i := range *ps {
				if n, ok := rel((*ps)[i].File); ok {
					if c == nil {
						c = append([]problems.Problem(nil), *ps...)
					}
					c[i].File = n
				}
			}
			if c != nil {
				*ps = c
			}
		}
		for k, v := range s.asmt.markVer {
			if n, ok := rel(k); ok {
				delete(s.asmt.markVer, k)
				s.asmt.markVer[n] = v
			}
		}
	}), func() []string {
		var out []string
		s.probs.Each(func(p problems.Problem) { out = append(out, p.File) })
		for _, ps := range s.probSlices() {
			for _, p := range *ps {
				out = append(out, p.File)
			}
		}
		for k := range s.asmt.markVer {
			out = append(out, k)
		}
		return out
	})
	add("find in files", mv(s.followFindFiles), s.findFilesPaths)
	return hs
}

// probSlices are the lists of problems the window keeps apart from the list
// of the panel.
func (s *state) probSlices() []*[]problems.Problem {
	return []*[]problems.Problem{&s.lint, &s.asmt.probs, &s.gt.probs}
}

// followTabs moves the paths of the open documents and of the tabs that have a
// file of their own: graphics, disk images and hex.
func (s *state) followTabs(abs, _ func(string) (string, bool)) {
	moved := abs
	for _, od := range s.docs {
		if np, ok := moved(od.doc.Path); ok {
			relang := od.doc.Moved(np)
			od.relProj = nil // the project-relative name is stale
			od.gitStale = true
			if relang { // another extension: highlighter, language and providers follow
				s.afterSaveAs(od)
			}
		}
	}
	for _, t := range s.gfx.tabs {
		if t.bin != nil {
			if np, ok := moved(t.bin.abs); ok {
				t.bin.abs = np
			}
		}
		if t.link != nil || t.bin != nil {
			continue
		}
		if np, ok := moved(t.ed.File.Path); ok {
			if t.ed.Name == filepath.Base(t.ed.File.Path) {
				t.ed.Name = filepath.Base(np)
			}
			t.ed.File.Path = np
		}
	}
	for _, m := range s.disk.models {
		if np, ok := moved(m.path); ok {
			m.path = np
		}
	}
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.bt != nil {
				if np, ok := moved(t.bt.doc.Path); ok {
					t.bt.doc.Path = np
				}
			}
			if t.gt != nil && t.gv != nil && t.gv != t.gt.ed && t.gt.link == nil && t.gt.bin == nil {
				if np, ok := moved(t.gv.File.Path); ok { // the view of another group
					if t.gv.Name == filepath.Base(t.gv.File.Path) {
						t.gv.Name = filepath.Base(np)
					}
					t.gv.File.Path = np
				}
			}
		}
	}
}

// tabPaths lists the paths of the open documents and of the file tabs.
func (s *state) tabPaths() []string {
	var out []string
	for _, od := range s.docs {
		out = append(out, od.doc.Path)
	}
	for _, t := range s.gfx.tabs {
		if t.bin != nil {
			out = append(out, t.bin.abs)
		}
		if t.link == nil && t.bin == nil {
			out = append(out, t.ed.File.Path)
		}
	}
	for _, m := range s.disk.models {
		out = append(out, m.path)
	}
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.bt != nil {
				out = append(out, t.bt.doc.Path)
			}
		}
	}
	return out
}

// followFindFiles makes the results of Find in Files, the place the selection
// goes to and the undo of the last bulk edit name the renamed files, so that
// Replace All still reaches a file that was renamed after the search.
func (s *state) followFindFiles(abs, rel func(string) (string, bool)) {
	f := &s.fb.ff
	for i := range f.files {
		fr := &f.files[i]
		if n, ok := abs(fr.Path); ok {
			fr.Path = n
		}
		if n, ok := rel(fr.Rel); ok {
			fr.Rel = n
		}
	}
	if f.want != nil {
		if n, ok := rel(f.want.rel); ok {
			f.want.rel = n
		}
	}
	if u := s.bulk; u != nil {
		for i := range u.files {
			if n, ok := rel(u.files[i].rel); ok {
				u.files[i].rel = n
			}
		}
	}
}

func (s *state) findFilesPaths() []string {
	var out []string
	for _, fr := range s.fb.ff.files {
		out = append(out, fr.Path, fr.Rel)
	}
	if w := s.fb.ff.want; w != nil {
		out = append(out, w.rel)
	}
	if u := s.bulk; u != nil {
		for _, bf := range u.files {
			out = append(out, bf.rel)
		}
	}
	return out
}
