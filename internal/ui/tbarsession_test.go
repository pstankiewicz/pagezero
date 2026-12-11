package ui

import (
	"path/filepath"
	"testing"

	"pagezero/internal/ide"
)

// TestToolbarChoicesSurviveReopen checks that the pinned build target and
// the Run-on-Ultimate choice go into the project's session and come back.
func TestToolbarChoicesSurviveReopen(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
	s := h.s
	if s.sess == nil {
		s.sess = &ide.SavedSession{}
	}
	s.setPin("main")
	s.setUltimate(true)
	if !s.sessDirty {
		t.Error("the choice does not mark the session dirty")
	}
	ws := s.snapshot()
	if ws.Target != "main" || !ws.RunUltimate {
		t.Fatalf("snapshot = %q, %v", ws.Target, ws.RunUltimate)
	}
	s.sess.SetWorkspace(s.exp.rootPath(), ws)
	s.tbar.pin, s.tbar.ultimate = "", false
	s.applyWorkspace(s.ws)
	if s.tbar.pin != "main" || !s.tbar.ultimate {
		t.Errorf("after reopen: pin %q, ultimate %v", s.tbar.pin, s.tbar.ultimate)
	}
}

// TestSessionTargetIsCleaned checks that a damaged pinned name is dropped.
func TestSessionTargetIsCleaned(t *testing.T) {
	long := make([]byte, 300)
	for i := range long {
		long[i] = 'a'
	}
	for name, in := range map[string]string{"long": string(long), "control": "a\nb"} {
		w := &ide.WorkspaceState{Target: in}
		ss := &ide.SavedSession{}
		ss.SetWorkspace("/p", w)
		path := filepath.Join(t.TempDir(), "session.json")
		if err := ide.SaveSession(path, ss); err != nil {
			t.Fatal(err)
		}
		back, err := ide.LoadSession(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := back.Workspace("/p"); got != nil && got.Target != "" {
			t.Errorf("%s: target %q kept", name, got.Target)
		}
	}
}
