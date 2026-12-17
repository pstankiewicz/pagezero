package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/coverage"
	"pagezero/internal/flow"
	"pagezero/internal/memmap"
	"pagezero/internal/problems"
	"pagezero/internal/profiler"
	"pagezero/internal/search"
)

// holdsPath says whether a stored path is the renamed one or is under it,
// as an absolute path or as a project-relative one.
func holdsPath(stored string, olds ...string) bool {
	stored = filepath.ToSlash(stored)
	for _, o := range olds {
		o = filepath.ToSlash(o)
		if stored == o || strings.HasPrefix(stored, o+"/") {
			return true
		}
	}
	return false
}

// fillHolders puts the project file rel into every holder of a path that the
// test can fill without a build.
func fillHolders(s *state, root, rel string) {
	abs := filepath.Join(root, filepath.FromSlash(rel))
	s.flow.g = &flow.Graph{Nodes: []flow.Node{{File: rel, Line: 1}}, Edges: []flow.Edge{{File: rel}}}
	s.flow.doc = rel
	s.mm.m = &memmap.Map{Segments: []memmap.Segment{{Name: "x", File: rel, Line: 1}}}
	s.xray.doc = rel
	s.xray.loc = &xrayLoc{items: []xrayItem{{file: rel, line: 1}}}
	s.keep.cov = &coverage.Report{Files: []coverage.File{{Path: rel}}}
	s.keep.a = &profiler.Analysis{Hot: []profiler.Hot{{Routine: profiler.Routine{File: rel}}}, Heat: map[string]map[int]uint64{rel: {1: 5}}}
	s.keep.tl = &profiler.Timeline{Routines: []profiler.Routine{{File: rel}}}
	s.probs.Set([]problems.Problem{{File: rel, Line: 1, Message: "m"}})
	s.lint = []problems.Problem{{File: rel, Line: 1}}
	s.asmt.probs = []problems.Problem{{File: rel, Line: 1}}
	s.gt.probs = []problems.Problem{{File: rel, Line: 1}}
	s.asmt.markVer = map[string]uint64{rel: 3}
	s.fb.ff.files = []search.FileResult{{Rel: rel, Path: abs}}
	s.fb.ff.want = &ffPos{rel: rel, line: 1}
	s.bulk = &bulkUndo{files: []bulkFile{{rel: rel}}}
	s.oneShot = &oneShotBP{file: rel, line: 1, created: true}
	s.ctl.Bookmarks.Set(rel, 1, "b")
	if len(s.ctl.Breakpoints.List()) == 0 {
		s.ctl.Breakpoints.Toggle(rel, 1)
	}
}

func TestRenameReachesEveryPathHolder(t *testing.T) {
	h := memProject(t, "en", map[string]string{
		"main.asm":     "start\n\tnop\n",
		"lib/util.asm": "util\n\trts\n",
	}, "main.asm")
	s := h.s
	root := s.ws.Project.Root
	s.openPath(filepath.Join(root, "lib", "util.asm"))
	h.frame()

	rename := func(from, to string) {
		t.Helper()
		if err := os.Rename(from, to); err != nil {
			t.Fatal(err)
		}
		s.renamePath(from, to)
		s.settleBg()
	}
	check := func(olds ...string) {
		t.Helper()
		seen := 0
		for _, ph := range s.pathHolders() {
			if ph.paths == nil {
				continue
			}
			ps := ph.paths()
			if ph.name == "marks" && len(ps) < 2 {
				t.Errorf("marks list %v; the bookmark and the breakpoint were not set", ps)
			}
			for _, p := range ps {
				seen++
				if holdsPath(p, olds...) {
					t.Errorf("%s still holds %q", ph.name, p)
				}
			}
		}
		if seen < 20 {
			t.Errorf("only %d paths listed; the holders were not filled", seen)
		}
	}

	fillHolders(s, root, "lib/util.asm")
	file := filepath.Join(root, "lib", "util.asm")
	rename(file, filepath.Join(root, "lib", "tools.asm"))
	check("lib/util.asm", file)
	if got := s.flow.g.Nodes[0].File; got != "lib/tools.asm" {
		t.Errorf("flow node file %q", got)
	}
	if got := s.mm.m.Segments[0].File; got != "lib/tools.asm" {
		t.Errorf("segment file %q", got)
	}
	if s.keep.cov.StateOf("lib/tools.asm", 1) != coverage.NoCode || len(s.keep.cov.Files) != 1 {
		t.Errorf("coverage index not rebuilt")
	}

	// A folder, and the undo of it.
	fillHolders(s, root, "lib/tools.asm")
	lib, code := filepath.Join(root, "lib"), filepath.Join(root, "code")
	rename(lib, code)
	check("lib", lib)
	if got := s.flow.g.Nodes[0].File; got != "code/tools.asm" {
		t.Errorf("after folder rename: %q", got)
	}
	rename(code, lib)
	check("code", code)
	if got := s.mm.m.Segments[0].File; got != "lib/tools.asm" {
		t.Errorf("after undo: %q", got)
	}
}

func TestFlowOpenAfterRenameFindsTheFile(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "start\n\tnop\n", "inc.asm": "inc\n\trts\n"}, "main.asm")
	s := h.s
	root := s.ws.Project.Root
	fillHolders(s, root, "inc.asm")
	s.flow.sel = 0
	from, to := filepath.Join(root, "inc.asm"), filepath.Join(root, "inc2.asm")
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	s.renamePath(from, to)
	s.flowOpen(0)
	if strings.Contains(s.status, "missing") || !strings.HasSuffix(s.doc.Path, "inc2.asm") {
		t.Fatalf("doc %q status %q", s.doc.Path, s.status)
	}
}

func TestRenameWarningIsNotOverwrittenByTheTomlMessage(t *testing.T) {
	h, root := tomlRig(t, tomlMain, map[string]string{
		"src/main.asm":             "nop\n",
		"src/lib/util.asm":         "rts\n",
		"src/start.vsf":            "x",
		"tests/play.gametest.toml": "snapshot = \"src/start.vsf\"\n",
	})
	s := h.s
	s.openPath(filepath.Join(root, "tests", "play.gametest.toml"))
	h.frame()
	s.doc.Buf.Edit(0, 0, []byte("# x\n"), 0)
	h.renameInTree(root, "src", "code")
	dirty := s.tr.TF("side_follow_dirty", map[string]any{"Files": "tests/play.gametest.toml"})
	if !strings.Contains(s.status, dirty) {
		t.Fatalf("warning lost: %q", s.status)
	}
	if !strings.Contains(s.status, "code") {
		t.Fatalf("toml message lost: %q", s.status)
	}
}

func TestReplaceInFilesFollowsRenameOfOpenFile(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "start\n\tnop\n", "irq.asm": "start\n\trts\n"}, "main.asm")
	s := h.s
	root := s.ws.Project.Root
	from, to := filepath.Join(root, "irq.asm"), filepath.Join(root, "irq2.asm")
	s.openPath(from)
	h.frame()
	s.fb.ff.files = []search.FileResult{{Rel: "irq.asm", Path: from}}
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	s.renamePath(from, to)
	if f := s.fb.ff.files[0]; f.Rel != "irq2.asm" || f.Path != to {
		t.Fatalf("result not moved: %+v", f)
	}
	if od := s.docByPath(s.fb.ff.files[0].Path); od == nil {
		t.Fatal("the open document is not found under the new path")
	}
}

func TestSkippedFilesMessageIsPlural(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := memProject(t, lang, map[string]string{"main.asm": "nop\n"}, "main.asm")
		seen := map[string]bool{}
		for _, n := range []int{1, 2, 5} {
			msg := h.s.pluralWith("findfiles_done_skipped", n, map[string]any{"Matches": "m", "Files": "f", "Skipped": n})
			if strings.Contains(msg, "findfiles_done_skipped") || seen[msg] {
				t.Errorf("%s %d: %q", lang, n, msg)
			}
			seen[msg] = true
		}
	}
}

// TestRenameDoesNotChangeSharedResults renames while another goroutine reads
// the profile, timeline and coverage results the way a debug session's
// readers do; with -race a rename that changes them in place is reported.
func TestRenameDoesNotChangeSharedResults(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "nop\n", "inc.asm": "rts\n"}, "main.asm")
	s := h.s
	root := s.ws.Project.Root
	fillHolders(s, root, "inc.asm")
	a, tl, cov := s.keep.a, s.keep.tl, s.keep.cov
	stop := make(chan struct{})
	done := make(chan int)
	go func() {
		n := 0
		for {
			select {
			case <-stop:
				done <- n
				return
			default:
			}
			for _, hot := range a.Hot {
				n += len(hot.File)
			}
			for f, m := range a.Heat {
				n += len(f) + len(m)
			}
			for _, r := range tl.Routines {
				n += len(r.File)
			}
			for _, f := range cov.Files {
				n += len(f.Path)
			}
			cov.StateOf("inc.asm", 1)
		}
	}()
	names := []string{"inc.asm", "inc2.asm"}
	for i := 0; i < 50; i++ {
		from, to := filepath.Join(root, names[i%2]), filepath.Join(root, names[(i+1)%2])
		s.renamePath(from, to)
	}
	close(stop)
	<-done
	if a.Hot[0].File != "inc.asm" || tl.Routines[0].File != "inc.asm" || cov.Files[0].Path != "inc.asm" {
		t.Fatal("a shared result was changed")
	}
	if s.keep.a.Hot[0].File != "inc.asm" || s.keep.cov.Files[0].Path != "inc.asm" {
		t.Fatalf("not back after 50 renames: %q", s.keep.a.Hot[0].File)
	}
}

// A Debug to Here breakpoint made before a rename is still found, and taken
// away, under the new name.
func TestRenameMovesTheDebugHereBreakpoint(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "start\n\tnop\n"}, "main.asm")
	s := h.s
	root := s.ws.Project.Root
	s.ctl.ToggleBreakpoint("main.asm", 2)
	s.oneShot = &oneShotBP{file: "main.asm", line: 2, created: true}
	from, to := filepath.Join(root, "main.asm"), filepath.Join(root, "start.asm")
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	s.renamePath(from, to)
	if s.oneShot.file != "start.asm" {
		t.Fatalf("one-shot file %q", s.oneShot.file)
	}
	s.dropOneShot()
	if bs := s.ctl.Breakpoints.List(); len(bs) != 0 {
		t.Fatalf("breakpoints left: %v", bs)
	}
}
