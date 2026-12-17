package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

// tomlRig opens a project whose pagezero.toml is text and waits for the tree.
func tomlRig(t *testing.T, text string, files map[string]string) (*harness, string) {
	t.Helper()
	files["pagezero.toml"] = text
	root := writeProject(t, files)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	h.waitFor("project loaded", func() bool { h.frame(); return h.s.ws.Project != nil })
	return h, root
}

// expand opens every folder on the way to rel and waits for the entry.
func (h *harness) expand(root, rel string) string {
	h.t.Helper()
	s := h.s
	parts := strings.Split(rel, "/")
	dir := root
	for _, el := range parts[:len(parts)-1] {
		dir = filepath.Join(dir, el)
		h.waitFor(el+" listed", func() bool { h.frame(); return s.expFind(dir) != nil })
		if n := s.expFind(dir); !n.open {
			s.expToggle(n)
		}
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	h.waitFor(rel+" listed", func() bool { h.frame(); return s.expFind(abs) != nil })
	return abs
}

func (h *harness) renameInTree(root, rel, name string) {
	h.t.Helper()
	s := h.s
	abs := h.expand(root, rel)
	s.expRename(s.expFind(abs))
	s.exp.edit.ed.SetText(name)
	s.expCommitEdit()
	s.settleBg()
}

func (h *harness) sources() []string {
	return h.s.ws.Project.Targets[0].Sources
}

const tomlMain = "name = \"p\"\n[[targets]]\nname = \"main\"\nsources = [\"src/main.asm\", \"src/lib/util.asm\"]\n"

func TestRenameMainSourceUpdatesProject(t *testing.T) {
	h, root := tomlRig(t, tomlMain, map[string]string{"src/main.asm": "nop\n", "src/lib/util.asm": "rts\n"})
	h.renameInTree(root, "src/main.asm", "start.asm")
	if got := h.sources(); got[0] != "src/start.asm" || got[1] != "src/lib/util.asm" {
		t.Fatalf("sources %v (status %q)", got, h.s.status)
	}
	data, _ := os.ReadFile(filepath.Join(root, "pagezero.toml"))
	if !strings.Contains(string(data), `"src/start.asm"`) || !strings.Contains(h.s.status, "toml_follow_done") && !strings.Contains(h.s.status, "src/start.asm") {
		t.Fatalf("file %q status %q", data, h.s.status)
	}
}

func TestMoveSourceUpdatesProjectAndUndoRestores(t *testing.T) {
	h, root := tomlRig(t, tomlMain, map[string]string{"src/main.asm": "nop\n", "src/lib/util.asm": "rts\n", "app/x.txt": "x\n"})
	s := h.s
	h.expand(root, "src/main.asm")
	h.expand(root, "app/x.txt")
	from, to := filepath.Join(root, "src", "main.asm"), filepath.Join(root, "app", "main.asm")
	s.expMoveMany([]*node{s.expFind(from)}, s.expFind(filepath.Join(root, "app")))
	s.settleBg()
	if got := h.sources(); got[0] != "app/main.asm" {
		t.Fatalf("after move %v", got)
	}
	s.undoMove([]movedPair{{from, to}})
	s.settleBg()
	if got := h.sources(); got[0] != "src/main.asm" {
		t.Fatalf("after undo %v (status %q)", got, s.status)
	}
}

func TestRenameFolderWithSourceUpdatesProject(t *testing.T) {
	h, root := tomlRig(t, tomlMain, map[string]string{"src/main.asm": "nop\n", "src/lib/util.asm": "rts\n"})
	h.renameInTree(root, "src", "code")
	if got := h.sources(); got[0] != "code/main.asm" || got[1] != "code/lib/util.asm" {
		t.Fatalf("sources %v", got)
	}
}

func TestRenameMusicLoaderAndDiskFilesUpdateProject(t *testing.T) {
	text := tomlMain + `
[[music]]
file = "music/a.sid"
song = "music/a.sng"
tracker = "goattracker"

[[targets]]
name = "disk"
language = "disk"
output = "build/d.d64"
programs = [{ target = "main" }]
files = [{ path = "data/x.bin" }]
`
	h, root := tomlRig(t, text, map[string]string{"src/main.asm": "nop\n", "src/lib/util.asm": "rts\n", "music/a.sid": "x", "music/a.sng": "s", "data/x.bin": "y"})
	h.renameInTree(root, "music/a.sid", "b.sid")
	h.renameInTree(root, "music/a.sng", "b.sng")
	h.renameInTree(root, "data", "assets")
	p := h.s.ws.Project
	if p.Music[0].File != "music/b.sid" || p.Music[0].Song != "music/b.sng" || p.Targets[1].Files[0].Path != "assets/x.bin" {
		t.Fatalf("music %+v files %+v", p.Music, p.Targets[1].Files)
	}
}

func TestRenameKeepsTomlWithUnsavedTab(t *testing.T) {
	h, root := tomlRig(t, tomlMain, map[string]string{"src/main.asm": "nop\n", "src/lib/util.asm": "rts\n"})
	s := h.s
	s.openPath(filepath.Join(root, "pagezero.toml"))
	h.frame()
	s.doc.Buf.Edit(0, 0, []byte("# x\n"), 0)
	h.renameInTree(root, "src/main.asm", "start.asm")
	data, _ := os.ReadFile(filepath.Join(root, "pagezero.toml"))
	if strings.Contains(string(data), "start.asm") || s.status != s.tr.T("toml_follow_dirty") {
		t.Fatalf("file %q status %q", data, s.status)
	}
}

// The Git panel looks again after every change of the tree.
func TestExplorerChangesRefreshGitPanel(t *testing.T) {
	root := demoProject(t)
	ide.TrashHook = func(p string) error { return os.Rename(p, p+".trashed") }
	defer func() { ide.TrashHook = nil }()
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	clean := func() { s.gp.dirty = false }
	dirty := func(what string) {
		t.Helper()
		if !s.gp.dirty {
			t.Fatalf("%s: the Git panel was not asked to refresh", what)
		}
	}
	s.exp.sel = s.exp.root
	clean()
	s.expNew(false)
	s.exp.edit.ed.SetText("fresh.asm")
	s.expCommitEdit()
	dirty("create")
	h.waitFor("listed", func() bool { return s.expFind(filepath.Join(root, "fresh.asm")) != nil })
	clean()
	s.expRename(s.expFind(filepath.Join(root, "fresh.asm")))
	s.exp.edit.ed.SetText("other.asm")
	s.expCommitEdit()
	dirty("rename")
	h.waitFor("listed", func() bool { return s.expFind(filepath.Join(root, "other.asm")) != nil })
	clean()
	s.expDeleteNodes([]*node{s.expFind(filepath.Join(root, "other.asm"))})
	if s.modal != nil {
		s.modal.btns[0].act()
	}
	dirty("delete")
	clean()
	src, dst := filepath.Join(root, "readme.txt"), filepath.Join(root, "src")
	s.expMoveMany([]*node{s.expFind(src)}, s.expFind(dst))
	dirty("move")
	clean()
	s.undoMove([]movedPair{{src, filepath.Join(dst, "readme.txt")}})
	dirty("undo move")
}

func TestRenameMarksOpenDocumentGitGutterStale(t *testing.T) {
	h := bmProject(t, "en")
	s := h.s
	root := s.ws.Project.Root
	od := s.docByPath(filepath.Join(root, "main.asm"))
	od.gitStale = false
	to := filepath.Join(root, "start.asm")
	if err := os.Rename(filepath.Join(root, "main.asm"), to); err != nil {
		t.Fatal(err)
	}
	s.renamePath(filepath.Join(root, "main.asm"), to)
	if !od.gitStale || !s.gp.dirty {
		t.Fatalf("stale %v dirty %v", od.gitStale, s.gp.dirty)
	}
}
