package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

// Add to project copies the tune into music/, lists it and writes the include
// and the player at the caret in one step; the same tune twice is one entry.
func TestSIDAddToProjectCopiesListsAndInserts(t *testing.T) {
	h := musicRig(t, nil)
	ext := filepath.Join(t.TempDir(), "Tune.sid")
	if err := os.WriteFile(ext, tunePSID(0x2000, 0x100), 0o644); err != nil {
		t.Fatal(err)
	}
	h.s.sidAddPath(ext)
	if _, err := os.Stat(filepath.Join(h.s.ws.Project.Root, "music", "Tune.sid")); err != nil {
		t.Fatalf("not copied: %v (%q)", err, h.s.status)
	}
	got := string(h.s.doc.Buf.Bytes())
	for _, want := range []string{"* = $2000", ".binary \"../music/Tune.sid\"", "jsr music_play", "music_init = $2000"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	h.s.sidAddPath(ext)
	if n := len(h.s.ws.Project.Music); n != 1 {
		t.Fatalf("%d tunes after adding the same file twice", n)
	}
	if _, err := os.Stat(filepath.Join(h.s.ws.Project.Root, "music", "Tune-2.sid")); err == nil {
		t.Error("a second copy was made")
	}
}

func TestSIDAddToProjectNeedsATune(t *testing.T) {
	h := musicRig(t, nil)
	h.s.disp.Do(ide.CmdSIDAddToProject)
	if h.s.status != h.s.tr.T("sid_add_none") {
		t.Fatalf("status %q", h.s.status)
	}
}
