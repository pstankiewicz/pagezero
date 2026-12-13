package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKeyboardSavesAnEffectWithTheRecordedNotes(t *testing.T) {
	root := writeProject(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "nop\n"})
	h := newHarness(t, filepath.Join(root, "src", "main.asm"), nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil && h.s.doc.Path != "" })
	s := h.s
	u := &s.sid
	// Without Rec only the last note is kept.
	u.kbdLast = 69
	s.kbdSaveEffect()
	b, err := os.ReadFile(filepath.Join(root, "music", "effects.sfx"))
	if err != nil || !strings.Contains(string(b), "kbd1") {
		t.Fatalf("first effect: %v %q (status %q)", err, b, s.status)
	}
	// Recorded notes become the steps of the next one.
	u.kbdRec, u.kbdNotes = true, []int{60, 64, 67}
	s.kbdSaveEffect()
	b, _ = os.ReadFile(filepath.Join(root, "music", "effects.sfx"))
	if !strings.Contains(string(b), "kbd2") || strings.Count(string(b), "kbd") < 2 {
		t.Fatalf("second effect: %q", b)
	}
	if len(u.kbdNotes) != 0 {
		t.Fatal("the recorded notes stay after saving")
	}
	if e := s.sfxCur(); e == nil || e.Name != "kbd2" || len(e.Arp) != 3 || e.Arp[2] != 7 {
		t.Fatalf("selected effect %+v", e)
	}
}
