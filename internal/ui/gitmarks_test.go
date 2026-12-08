package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/editor/view"
	"pagezero/internal/gitdiff"
	"pagezero/internal/ide"
)

// gitProject makes a project that is a git repository with one commit.
func gitProject(t *testing.T) (root string) {
	t.Helper()
	prog, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	root = writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"main.asm\"]\n",
		"main.asm":      "\t* = $0801\nstart\tlda #$00\n\tsta $d020\n\tjmp start\n",
	})
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "gc.auto=0", "-c", "maintenance.auto=false", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "first"}} {
		cmd := exec.Command(prog, append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return root
}

func TestGitMarkersFollowEditsAndCompare(t *testing.T) {
	root := gitProject(t)
	h := newHarnessOpts(t, Options{Path: filepath.Join(root, "main.asm")})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	s := h.s
	s.git.SetDebounce(15 * time.Millisecond)

	// The file equals HEAD: no marks, but the column is there.
	h.waitFor("the base text", func() bool {
		h.frame()
		return s.cur.git != nil && s.cur.git.Result() != nil
	})
	if s.ed.Change == nil {
		t.Fatal("the editor has no change column")
	}
	for line := 0; line < 4; line++ {
		if m := s.ed.Change(line); m != 0 {
			t.Fatalf("line %d marked %v before any edit", line, m)
		}
	}

	// Edit: append a line and change another one.
	s.ed.SetCaret(s.doc.Buf.Len())
	s.ed.InsertText("\trts\n")
	s.ed.SetCaret(0)
	s.ed.InsertText("; new\n")
	h.waitFor("the marks", func() bool { h.frame(); return s.ed.Change(0) != 0 })
	if m := s.ed.Change(0); m&view.ChangeAdded == 0 {
		t.Errorf("line 0: %v", m)
	}
	if m := s.ed.Change(1); m != 0 {
		t.Errorf("line 1: %v", m)
	}
	if m := s.ed.Change(5); m&view.ChangeAdded == 0 {
		t.Errorf("line 5: %v", m)
	}

	// Compare with HEAD: a read-only view of HEAD in a new group.
	s.disp.Do(ide.CmdGitCompare)
	h.waitFor("the comparison", func() bool { h.frame(); return s.groupCount() == 2 })
	groups := s.groups()
	cmp := groups[1].tabs[0]
	if cmp.od.cmpSrc == nil || !cmp.od.doc.Buf.ReadOnly() || cmp.od.doc.Path != "" {
		t.Fatalf("comparison document: %+v", cmp.od)
	}
	if got := string(cmp.od.doc.Buf.Bytes()); got != "\t* = $0801\nstart\tlda #$00\n\tsta $d020\n\tjmp start\n" {
		t.Errorf("HEAD text %q", got)
	}
	if !strings.Contains(s.tabTitle(cmp), "main.asm") || !strings.Contains(s.tabTitle(cmp), "HEAD") {
		t.Errorf("title %q", s.tabTitle(cmp))
	}
	if s.cur != s.docs[0] || s.fgroup() != groups[0] {
		t.Error("the focus left the source")
	}
	// Typing into the HEAD view changes nothing.
	cmp.ed.SetCaret(0)
	cmp.ed.InsertText("zzz")
	if strings.Contains(string(cmp.od.doc.Buf.Bytes()), "zzz") || cmp.od.doc.Buf.Modified() {
		t.Error("the HEAD view is editable")
	}
	h.frame()
	// Compare once more shows the same view, not another one.
	s.disp.Do(ide.CmdGitCompare)
	h.frame()
	if len(s.docs) != 2 {
		t.Errorf("%d documents after a second Compare", len(s.docs))
	}
	if cmp.ed.Change == nil {
		t.Fatal("the HEAD view has no change column")
	}

	// The toggle switches the column off and on (the second Compare moved
	// the focus to the HEAD view).
	s.focusGroup(groups[0])
	s.disp.Do(ide.CmdViewGitMarkers)
	h.frame()
	if s.gitMarks || s.ed.Change != nil {
		t.Fatalf("markers still on: %v %v", s.gitMarks, s.ed.Change != nil)
	}
	s.disp.Do(ide.CmdViewGitMarkers)
	h.waitFor("the markers back", func() bool { h.frame(); return s.ed.Change != nil && s.ed.Change(0) != 0 })
}

func TestGitMarkersNoRepoNoErrors(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"main.asm\"]\n",
		"main.asm":      "nop\n",
	})
	h := newHarnessOpts(t, Options{Path: filepath.Join(root, "main.asm")})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	s := h.s
	h.waitFor("the base read", func() bool {
		h.frame()
		return s.cur.git != nil && s.cur.git.Base() != nil
	})
	if s.ed.Change(0) != 0 {
		t.Error("marks outside a repository")
	}
	if s.status != "" && strings.Contains(strings.ToLower(s.status), "git") {
		t.Errorf("status %q", s.status)
	}
	// Compare says why it cannot.
	s.disp.Do(ide.CmdGitCompare)
	h.waitFor("the message", func() bool { h.frame(); return s.status != "" })
	if s.groupCount() != 1 {
		t.Error("a comparison opened")
	}
}

func TestGitCompareUnsavedFile(t *testing.T) {
	h := newHarnessOpts(t, Options{})
	h.s.disp.Do(ide.CmdGitCompare)
	if h.s.status == "" || h.s.groupCount() != 1 {
		t.Errorf("status %q groups %d", h.s.status, h.s.groupCount())
	}
}

func TestChangeMarkValuesMatch(t *testing.T) {
	// The view and the diff share bit values (see gitmarks.go).
	if uint8(view.ChangeAdded) != gitdiff.Added || uint8(view.ChangeRemoved) != gitdiff.Removed {
		t.Fatal("mark values differ")
	}
}

func TestGitMarkersIgnoreKeysLatency(t *testing.T) {
	// Typing never waits for git: a burst of keys only touches the debounce.
	root := gitProject(t)
	h := newHarnessOpts(t, Options{Path: filepath.Join(root, "main.asm")})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	h.s.git.SetDebounce(time.Hour)
	for range 50 {
		h.press(key.NameEnd, key.ModShortcut)
		h.typeText("x")
	}
	if got := h.s.git.TakeDue(); got != nil {
		t.Errorf("a job became due before the debounce time: %v", got)
	}
}

// Switching the folder drops every document; their git handles (with the
// file's text at HEAD) must go with them, not stay in the service for the
// rest of the session.
func TestSwitchingFolderUntracksGitFiles(t *testing.T) {
	root := gitProject(t)
	h := newHarnessOpts(t, Options{Path: filepath.Join(root, "main.asm")})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	s := h.s
	h.waitFor("the base text", func() bool { return s.cur.git != nil && s.cur.git.Base() != nil })
	if n := s.git.Tracked(); n != 1 {
		t.Fatalf("%d files tracked", n)
	}
	s.openFolderPath(t.TempDir())
	h.waitFor("the other folder", func() bool { return h.s.wsLoaded })
	if n := s.git.Tracked(); n != 0 {
		t.Fatalf("%d files still tracked after the folder was switched", n)
	}
}
