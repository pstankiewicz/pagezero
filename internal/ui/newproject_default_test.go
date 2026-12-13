package ui

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/project"
)

// The tests have no home folder unless one asks for it, so none writes into
// the real one.
func init() { userHome = func() (string, error) { return "", errors.New("no home in tests") } }

func fakeHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	old := userHome
	userHome = func() (string, error) { return home, nil }
	t.Cleanup(func() { userHome = old })
	return home
}

func TestDefaultProjectsDir(t *testing.T) {
	if defaultProjectsDir() != "" {
		t.Fatal("a folder without a home")
	}
	home := fakeHome(t)
	if got, want := defaultProjectsDir(), filepath.Join(home, "PageZero Projects"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	userHome = func() (string, error) { return "relative", nil }
	if defaultProjectsDir() != "" {
		t.Fatal("a relative home was used")
	}
}

// The dialog starts in the default folder, makes it only when a project is
// created, and remembers the template and the folder for the next start.
func TestNewProjectDefaultsAndRemembers(t *testing.T) {
	home := fakeHome(t)
	cfg := &ide.UserConfig{Dir: t.TempDir()}
	h := newHarnessOpts(t, Options{Config: cfg})
	s := h.s
	def := filepath.Join(home, "PageZero Projects")
	s.runCommand(ide.CmdFileNewProject)
	h.frame()
	if s.np.parent != def || s.np.list[s.np.sel].ID != "asm-irq" {
		t.Fatalf("parent %q sel %d", s.np.parent, s.np.sel)
	}
	if _, err := os.Stat(def); err == nil {
		t.Fatal("the folder was made before a project")
	}
	if !s.nm.on() && s.np.boxR.Min.Y < menuBarDp {
		t.Fatalf("the dialog %v covers the menu bar", s.np.boxR)
	}
	s.np.sel = 3
	s.np.ed.SetText("first")
	s.createProject()
	if s.np.open {
		t.Fatalf("not created: %q", s.np.err)
	}
	if _, err := project.Load(filepath.Join(def, "first")); err != nil {
		t.Fatal(err)
	}
	if s.sess.NewProjectTemplate != s.np.list[3].ID || s.sess.NewProjectParent != def {
		t.Fatalf("session: %q %q", s.sess.NewProjectTemplate, s.sess.NewProjectParent)
	}
	// A new window reads them back from the session.
	s.np = newProject{}
	s.openNewProject()
	if s.np.sel != 3 || s.np.parent != def {
		t.Fatalf("restored sel %d parent %q", s.np.sel, s.np.parent)
	}
}

// A tutorial starts in a fresh folder of the default folder, with no dialog.
func TestTutorialStartsInDefaultFolder(t *testing.T) {
	home := fakeHome(t)
	h := newHarness(t, "", nil)
	s := h.s
	in := firstTutorial(t, h)
	asked := false
	s.dlg.chooseFolder = func() (string, error) { asked = true; return "", nil }
	s.chooseTutorial(in)
	h.waitFor("tutorial", func() bool { return s.tut.run != nil })
	want := filepath.Join(home, "PageZero Projects", "Tutorials", in.ID)
	if asked || s.tut.dir != want {
		t.Fatalf("asked %v dir %q, want %q", asked, s.tut.dir, want)
	}
	// A second start asks; Cancel leaves the folder alone.
	extra := filepath.Join(want, "mine.txt")
	if err := os.WriteFile(extra, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.tut.run = nil
	s.chooseTutorial(in)
	if s.modal == nil || s.tut.run != nil {
		t.Fatal("no question about the earlier run")
	}
	s.cancelModal()
	if _, err := os.Stat(extra); err != nil || s.tut.run != nil {
		t.Fatalf("cancel touched the folder or started: %v", err)
	}
	// Start over empties the folder and starts again in the same place.
	s.chooseTutorial(in)
	s.answerModal(0)
	h.waitFor("second tutorial", func() bool { return s.tut.run != nil })
	if s.tut.dir != want {
		t.Fatalf("second dir %q", s.tut.dir)
	}
	if _, err := os.Stat(extra); err == nil {
		t.Error("start over kept the old file")
	}
}

// The "Choose folder..." link asks for the folder even when a default exists.
func TestTutorialChooseFolderUsesPicker(t *testing.T) {
	fakeHome(t)
	h := newHarness(t, "", nil)
	s := h.s
	in := firstTutorial(t, h)
	dest := filepath.Join(t.TempDir(), "mine")
	s.dlg.chooseFolder = func() (string, error) { return dest, nil }
	s.chooseTutorialFolder(in)
	h.waitFor("tutorial", func() bool { return s.tut.run != nil })
	if s.tut.dir != dest {
		t.Fatalf("dir %q, want %q", s.tut.dir, dest)
	}
}
