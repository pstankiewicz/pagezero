package ui

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

// openPaths lists the paths of the open text tabs.
func openPaths(s *state) []string {
	var out []string
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.od != nil && t.od.doc.Path != "" {
				out = append(out, t.od.doc.Path)
			}
		}
	}
	return out
}

func hasPath(ps []string, p string) bool {
	for _, q := range ps {
		if q == p {
			return true
		}
	}
	return false
}

// TestDropOpensFiles: dropped text files open in tabs, also from outside
// the project; a file that cannot be opened is named in the status.
func TestDropOpensFiles(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	out := writeProject(t, map[string]string{"a.asm": "\tlda #1\n", "notes.txt": "hello\n", "blob.dat": "secret\n"})
	a, notes, blob := filepath.Join(out, "a.asm"), filepath.Join(out, "notes.txt"), filepath.Join(out, "blob.dat")
	s.dropq.push([]string{a, notes})
	h.frame()
	ps := openPaths(s)
	if !hasPath(ps, a) || !hasPath(ps, notes) {
		t.Fatalf("open tabs %q", ps)
	}
	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		if err := os.Chmod(blob, 0); err != nil {
			t.Fatal(err)
		}
		s.status = ""
		s.dropq.push([]string{blob})
		h.frame()
		if hasPath(openPaths(s), blob) {
			t.Error("an unreadable file opened")
		}
		if !strings.Contains(s.status, "blob.dat") {
			t.Errorf("status %q does not name the file", s.status)
		}
	}
	if s.ws.Project == nil || s.ws.Implicit {
		t.Error("dropping files changed the project")
	}
}

// TestDropOpensFolder: a dropped folder opens as the project (after the
// question about unsaved files), the files of the same drop open once it is
// loaded, and a second folder is ignored with a note.
func TestDropOpensFolder(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	other := writeProject(t, map[string]string{"pagezero.toml": musicToml, "src/game.asm": "rts\n"})
	third := t.TempDir()
	loose := filepath.Join(writeProject(t, map[string]string{"x.asm": "nop\n"}), "x.asm")

	// Unsaved work: the question comes first; Cancel keeps the project.
	h.typeText("x")
	before := s.ws.Project.Root
	s.dropq.push([]string{other, third, loose})
	h.frame()
	if s.modal == nil {
		t.Fatal("no question about unsaved files")
	}
	s.cancelModal()
	h.frame()
	if s.ws.Project == nil || s.ws.Project.Root != before {
		t.Fatal("the project changed after Cancel")
	}

	// Don't Save: the folder opens, then the loose file.
	s.dropq.push([]string{other, third, loose})
	h.frame()
	if s.modal == nil {
		t.Fatal("no question the second time")
	}
	if !strings.Contains(s.status, filepath.Base(other)) {
		t.Errorf("status %q does not say only %s opened", s.status, filepath.Base(other))
	}
	for i, b := range s.modal.btns {
		if !b.def && !b.cancel {
			s.answerModal(i)
			break
		}
	}
	h.waitFor("the dropped project", func() bool {
		return s.wsLoaded && s.ws.Project != nil && s.ws.Project.Root == other
	})
	h.frame()
	if !hasPath(openPaths(s), loose) {
		t.Errorf("the dropped file did not open with the folder: %q", openPaths(s))
	}
}

// TestDropPictureStartsImport: a PNG opens the graphics import with it.
func TestDropPictureStartsImport(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	p, q := filepath.Join(dir, "pic.png"), filepath.Join(dir, "two.png")
	for _, f := range []string{p, q} {
		if err := os.WriteFile(f, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s.dropq.push([]string{p, q})
	h.frame()
	d := s.gfx.imp
	if d == nil || d.path != p {
		t.Fatalf("import %+v", d)
	}
	if !strings.Contains(s.status, "two.png") {
		t.Errorf("status %q does not name the second picture", s.status)
	}
	s.cancelImport()
}

// TestDropIgnoresOther: what is neither a file nor a folder is named.
func TestDropIgnoresOther(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	s.dropPaths([]string{filepath.Join(t.TempDir(), "missing.asm")})
	if !strings.Contains(s.status, "missing.asm") {
		t.Errorf("status %q", s.status)
	}
	if s.ws.Project == nil {
		t.Fatal("no project")
	}
}

// TestCloseRequestAsks: closing the window with unsaved files asks; Cancel
// keeps the window, Don't Save closes it, and the close that follows is let
// through. Without unsaved files the window closes at once.
func TestCloseRequestAsks(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	closed := 0
	s.closeWindow = func() { closed++ }
	if s.closeRequested() {
		t.Fatal("a close without unsaved files was stopped")
	}

	h.typeText("x")
	if !s.closeRequested() || s.modal == nil {
		t.Fatal("a close with unsaved files was not stopped to ask")
	}
	if !s.closeRequested() {
		t.Fatal("a second close while asking went through")
	}
	s.cancelModal()
	h.frame()
	if closed != 0 {
		t.Fatal("Cancel closed the window")
	}

	if !s.closeRequested() {
		t.Fatal("not asked again")
	}
	for i, b := range s.modal.btns {
		if !b.def && !b.cancel {
			s.answerModal(i)
			break
		}
	}
	if closed != 1 || !s.closeOK {
		t.Fatalf("Don't Save: closed %d, closeOK %v", closed, s.closeOK)
	}
	if s.closeRequested() {
		t.Fatal("the close after Don't Save was stopped")
	}
}

// TestFileExitLetsTheCloseThrough: File > Exit (Windows, Linux) asks once;
// the close it starts is not asked about again.
func TestFileExitLetsTheCloseThrough(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	closed := 0
	s.closeWindow = func() { closed++ }
	s.runCommand(ide.CmdFileExit)
	if closed != 1 || !s.closeOK || s.closeRequested() {
		t.Fatalf("closed %d, closeOK %v", closed, s.closeOK)
	}
}
