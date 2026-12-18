package ui

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// rowZoneAt is the centre of the nth list row of the panel in the last frame.
func rowZoneAt(t *testing.T, s *state, n int) image.Point {
	t.Helper()
	i := 0
	for _, z := range s.gp.zones {
		if z.arg != gitZoneRow {
			continue
		}
		if i == n {
			return z.r.Min.Add(z.r.Size().Div(2))
		}
		i++
	}
	t.Fatalf("no row zone %d", n)
	return image.Point{}
}

// A click on a Git row selects it; a double click does what Enter does
// (B34-R2): the diff of a change, switching to a branch.
func TestGitPanelRowDoubleClick(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	cli(t, prog, root, "branch", "side")
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	for name, body := range map[string]string{"new.asm": "rts\n", "main.asm": "nop\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h.refresh()
	gp := &s.gp
	h.frame()
	h.frame()
	now := time.Now()
	tabs := s.totalTabs()
	// Rows: header, main.asm, header, new.asm.
	s.gitPress(rowZoneAt(t, s, 3), now)
	if gp.sel != 3 || s.totalTabs() != tabs {
		t.Fatalf("a single click: sel %d, tabs %d", gp.sel, s.totalTabs())
	}
	s.gitPress(rowZoneAt(t, s, 3), now.Add(100*time.Millisecond))
	h.gitReady(func() bool { return s.totalTabs() == tabs+1 }, "the diff tab")
	// A slow second click is a new single click.
	h.frame()
	s.gitPress(rowZoneAt(t, s, 1), now.Add(time.Second))
	s.gitPress(rowZoneAt(t, s, 1), now.Add(2*time.Second))
	if s.totalTabs() != tabs+1 || gp.sel != 1 {
		t.Fatalf("two slow clicks: sel %d, tabs %d", gp.sel, s.totalTabs())
	}

	// Branches: a double click on another branch switches to it.
	gp.setTab(gitTabBranches)
	h.gitReady(func() bool { h.frame(); return len(gp.branches) == 2 && len(gp.zones) > 0 }, "branches")
	other := 0
	for i, b := range gp.branches {
		if !b.Current {
			other = i
		}
	}
	at := rowZoneAt(t, s, other)
	s.gitPress(at, now.Add(10*time.Second))
	if gp.bsel != other || gp.st.Branch != "main" {
		t.Fatalf("a single click switched: bsel %d branch %q", gp.bsel, gp.st.Branch)
	}
	s.gitPress(at, now.Add(10*time.Second+50*time.Millisecond))
	h.gitReady(func() bool { return gp.st != nil && gp.st.Branch == "side" && h.gitIdle() }, "the switch")
}
