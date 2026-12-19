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

// A double click or Enter on a stash row opens its patch and changes no file
// (B35-P1); Apply onto a dirty tree asks first; Tags rows show the tagged
// commit (B35-R1); a double click on a section header does nothing (B35-R3).
func TestGitPanelStashTagsHeaderRows(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	main := filepath.Join(root, "main.asm")
	if err := os.WriteFile(main, []byte("stashed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "stash", "push", "-m", "away")
	cli(t, prog, root, "tag", "v1")
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp
	if err := os.WriteFile(main, []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.frame()
	h.frame()
	now := time.Now()
	tabs := s.totalTabs()

	// Changes: a double click on the header stages nothing.
	s.gitPress(rowZoneAt(t, s, 0), now)
	s.gitPress(rowZoneAt(t, s, 0), now.Add(50*time.Millisecond))
	h.gitReady(h.gitIdle, "idle")
	h.refresh()
	h.gitReady(func() bool { h.frame(); return gp.st != nil && h.gitIdle() }, "status")
	if gp.st == nil || len(gp.st.Staged) != 0 || s.totalTabs() != tabs {
		t.Fatalf("header double click: staged %v, tabs %d", gp.st != nil && len(gp.st.Staged) != 0, s.totalTabs())
	}

	// Stash.
	gp.setTab(gitTabStash)
	h.gitReady(func() bool { h.frame(); return len(gp.stashes) == 1 && len(gp.zones) > 0 }, "stashes")
	at := rowZoneAt(t, s, 0)
	s.gitPress(at, now.Add(time.Second))
	s.gitPress(at, now.Add(time.Second+50*time.Millisecond))
	h.gitReady(func() bool { return s.totalTabs() == tabs+1 }, "the stash patch tab")
	if b, _ := os.ReadFile(main); string(b) != "dirty\n" {
		t.Fatalf("a double click changed main.asm: %q", b)
	}
	// Apply onto the dirty tree asks, the default is Cancel.
	s.gitStashOp("apply")
	h.gitReady(func() bool { h.frame(); return s.modal != nil }, "the question for apply onto a dirty tree")
	s.answerModal(1)
	h.gitIdle()
	if b, _ := os.ReadFile(main); string(b) != "dirty\n" {
		t.Fatalf("cancel changed main.asm: %q", b)
	}

	// Tags: a double click shows the commit.
	gp.setTab(gitTabTags)
	h.gitReady(func() bool { h.frame(); return len(gp.tags) == 1 && len(gp.zones) > 0 }, "tags")
	at = rowZoneAt(t, s, 0)
	s.gitPress(at, now.Add(5*time.Second))
	s.gitPress(at, now.Add(5*time.Second+50*time.Millisecond))
	h.gitReady(func() bool { return s.totalTabs() == tabs+2 }, "the tag commit tab")
}
