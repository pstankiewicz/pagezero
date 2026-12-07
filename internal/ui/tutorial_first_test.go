package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/ide"
	"pagezero/internal/tutorial"
)

// beginFirst starts the first-project tutorial in a new folder and waits for
// its main file.
func beginFirst(t *testing.T, lang string) (*harness, string) {
	t.Helper()
	h := memProject(t, lang, map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
	dir := filepath.Join(t.TempDir(), "first")
	h.s.beginTutorial("first", dir)
	if h.s.tut.run == nil {
		t.Fatalf("not started: %q", h.s.status)
	}
	h.waitFor("the tutorial project", func() bool {
		return h.s.ws.Project != nil && h.s.doc != nil && strings.HasSuffix(filepath.ToSlash(h.s.doc.Path), "src/main.asm") && h.idle()
	})
	return h, dir
}

func TestFirstTutorialMakesItsFiles(t *testing.T) {
	_, dir := beginFirst(t, "en")
	b, err := os.ReadFile(filepath.Join(dir, "src", "sprite.bin"))
	if err != nil || len(b) != 64 || strings.Trim(string(b), "\x00") != "" {
		t.Errorf("sprite.bin: %d bytes, %v", len(b), err)
	}
	for _, f := range []string{"pagezero.toml", "src/main.asm", "src/music.asm"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err != nil {
			t.Error(err)
		}
	}
}

// The goals about files, drawn sprites, breakpoints, steps, panels and the
// package follow what the window does.
func TestFirstTutorialGoalsFollowTheWindow(t *testing.T) {
	h, dir := beginFirst(t, "en")
	s := h.s
	r := s.tut.run
	st := ide.Status{}
	// Step 1 waits for a build.
	s.tutPoll(ide.Status{Kind: ide.KindBuilt})
	if r.Step != 1 {
		t.Fatalf("built: step %d", r.Step)
	}
	// The two text steps are typed into main.asm by the button, also while
	// another file is shown.
	if _, err := s.openFile(filepath.Join(dir, "src", "music.asm")); err != nil {
		t.Fatal(err)
	}
	s.tutInsertSolution()
	h.frame()
	if !strings.HasSuffix(filepath.ToSlash(s.doc.Path), "src/main.asm") {
		t.Fatalf("the solution went to %s", s.doc.Path)
	}
	s.tutPoll(st)
	if r.Step != 2 {
		t.Fatalf("pointer step: %d", r.Step)
	}
	s.tutInsertSolution()
	s.tutPoll(st)
	if r.Step != 3 {
		t.Fatalf("include step: %d, text:\n%s", r.Step, s.doc.Buf.Bytes())
	}
	// The sprite is drawn in the editor the !binary line opens; the file is
	// written at once.
	s.tutPoll(st)
	if r.Step != 3 {
		t.Fatal("an empty sprite counted")
	}
	h.at("!binary")
	s.editAtCaret()
	tab := s.curGfx()
	if tab == nil || tab.bin == nil {
		t.Fatalf("no sprite editor: %q", s.status)
	}
	ss := tab.ed.Model().(*gfx.SpriteSet)
	if err := tab.ed.Edit(func() error { return ss.Sprite(0).Set(3, 4, 1) }); err != nil {
		t.Fatal(err)
	}
	s.tutPoll(st)
	if r.Step != 4 {
		t.Fatalf("drawn sprite: step %d, status %q", r.Step, s.status)
	}
	// Build, run, and the memory step is waiting for the machine.
	s.tutPoll(ide.Status{Kind: ide.KindBuilt})
	s.tutPoll(ide.Status{Kind: ide.KindRunning})
	if r.Step != 6 || !r.Wants() {
		t.Fatalf("run: step %d", r.Step)
	}
	// Skip to the debugger chapter.
	for r.Cur().Goal.Kind != tutorial.GoalBreakpoints {
		r.Next(s.tutFacts())
	}
	if r.Update(s.tutFacts()) {
		t.Fatal("no breakpoint yet")
	}
	s.ctl.Breakpoints.Toggle("src/main.asm", 20)
	s.tutPoll(st)
	if r.Cur().Goal.Kind != tutorial.GoalDebug {
		t.Fatalf("breakpoint: %v", r.Cur().Goal.Kind)
	}
	for r.Cur().Goal.Kind != tutorial.GoalPanel {
		r.Next(s.tutFacts())
	}
	if s.tutPanel() != "" {
		t.Fatal("a panel without a dock")
	}
	s.dbg = &debugUI{tab: tabIO}
	s.tutPoll(st)
	if r.Cur().Goal.Kind != tutorial.GoalStep {
		t.Fatalf("panel: %v", r.Cur().Goal.Kind)
	}
	s.dbg = nil
	s.tut.steps++
	s.tutPoll(st)
	for r.Cur().Goal.Kind != tutorial.GoalExport {
		r.Next(s.tutFacts())
	}
	s.tut.exports++
	s.tutPoll(st)
	if r.Done() || r.Cur().Goal.Kind != tutorial.GoalRead {
		t.Fatalf("export: step %d", r.Step)
	}
	r.Next(s.tutFacts())
	if !r.Done() {
		t.Fatal("not finished")
	}
	h.frame()
}

func TestTutorialFileFactsStayInTheProject(t *testing.T) {
	h, _ := beginFirst(t, "en")
	for _, bad := range []string{"../x", "/etc/passwd", `src\main.asm`, "C:/x", ""} {
		if _, ok := h.s.tutFile(bad); ok {
			t.Errorf("%q was read", bad)
		}
	}
	if b, ok := h.s.tutFile("src/sprite.bin"); !ok || len(b) != 64 {
		t.Errorf("sprite: %d bytes, %v", len(b), ok)
	}
	if _, ok := h.s.tutFile("src/none.asm"); ok {
		t.Error("a missing file was read")
	}
	// Unsaved text counts: it is what the user sees.
	h.s.ed.SetCaret(h.s.doc.Buf.Len())
	h.s.ed.InsertText("\n; typed but not saved\n")
	if b, ok := h.s.tutFile("src/main.asm"); !ok || !strings.Contains(string(b), "not saved") {
		t.Error("the open tab was not used")
	}
}

func TestTutorialProjectFilesFollowTheUILanguage(t *testing.T) {
	for _, id := range []string{"basic", "asm", "first"} {
		h := memProject(t, "pl", map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
		dir := filepath.Join(t.TempDir(), id)
		h.s.beginTutorial(id, dir)
		if h.s.tut.run == nil {
			t.Fatalf("%s: %q", id, h.s.status)
		}
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(h.s.tut.run.T.MainPath())))
		if err != nil || !strings.Contains(string(b), "samouczka") || strings.Contains(strings.ToLower(string(b)), "tutorial program") {
			t.Errorf("%s: %q %v", id, b, err)
		}
	}
}
