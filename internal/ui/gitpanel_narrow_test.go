package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/i18n"
)

// narrowGitPanel opens the Git panel of a repository with a changed file in
// a window of the given width and language.
func narrowGitPanel(t *testing.T, lang string, width int) *harness {
	t.Helper()
	prog := gitEnvUI(t)
	root := gitProject(t)
	cli(t, prog, root, "branch", "a-longer-branch-name")
	if err := os.WriteFile(filepath.Join(root, "main.asm"), []byte("\t* = $0801\n\tnop\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, cfg := gitWindow(t, root)
	tr, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}
	h.s.tr = tr
	h.size = image.Pt(width, 760)
	h.showGit(cfg, root)
	h.refresh()
	return h
}

// The Git panel of a narrow window (600 px, in Polish too) does not draw
// tabs, buttons and texts over one another, does not cut a label and does not
// leave the window, on every tab (B16-P1).
func TestGitPanelNarrowNoOverlapNoCut(t *testing.T) {
	type item struct {
		kind string
		r    image.Rectangle
	}
	for _, lang := range []string{"en", "pl"} {
		for _, width := range []int{600, 1280} {
			h := narrowGitPanel(t, lang, width)
			for _, sc := range []string{"plain", "operation", "diverged", "longbranch"} {
				st := h.s.gp.st
				saved := *st
				switch sc {
				case "operation":
					st.Operation = "rebase"
				case "diverged":
					st.Upstream, st.HasAB, st.Ahead, st.Behind = "origin/main", true, 1, 2
				case "longbranch":
					st.Branch = strings.Repeat("feature/", 7) + "abcd"
					st.Upstream = "origin/" + st.Branch
				}
				for tab := gitTabChanges; tab <= gitTabModules; tab++ {
					h.s.gp.setTab(tab)
					var got []item
					var clipped []string
					gitRectSpy = func(k string, r image.Rectangle) { got = append(got, item{k, r}) }
					textClipSpy = func(x string) { clipped = append(clipped, x) }
					h.frame()
					h.frame()
					got = nil
					h.frame()
					gitRectSpy, textClipSpy = nil, nil
					what := fmt.Sprintf("%s %d %s tab %d", lang, width, sc, tab)
					for _, c := range clipped {
						if sc == "longbranch" && strings.Contains(c, "feature/") {
							continue // the branch line is cut with an ellipsis and has a tooltip
						}
						t.Errorf("%s: text does not fit its width: %q", what, c)
					}
					nb := 0
					for i, a := range got {
						if a.kind == "button" {
							nb++
						}
						if a.r.Min.X < 0 || a.r.Max.X > width {
							t.Errorf("%s: %s %v leaves the window", what, a.kind, a.r)
						}
						for _, b := range got[i+1:] {
							// Texts sit inside their tab; the texts of a row
							// meet only their own columns.
							if a.kind == "text" && b.kind == "text" || a.kind == "tab" && b.kind == "text" || a.kind == "text" && b.kind == "tab" {
								continue
							}
							if a.r.Overlaps(b.r) {
								t.Errorf("%s: %s %v overlaps %s %v", what, a.kind, a.r, b.kind, b.r)
							}
						}
					}
					if nb < 4 {
						t.Errorf("%s: only %d buttons drawn", what, nb)
					}
				}
				*st = saved
			}
		}
	}
}

// TestGitPanelNarrowScreenshots writes shots of every tab; it runs only with
// PZ_SHOTS=<dir>.
func TestGitPanelNarrowScreenshots(t *testing.T) {
	dir := showcaseDir(t)
	for _, lang := range []string{"en", "pl"} {
		for _, width := range []int{600, 1280} {
			for _, th := range []string{"pagezero-dark", "pagezero-light"} {
				h := narrowGitPanel(t, lang, width)
				if !uxTheme(h, th) {
					t.Skip("no theme " + th)
				}
				for tab := gitTabChanges; tab <= gitTabModules; tab++ {
					h.s.gp.setTab(tab)
					h.frame()
					h.shot(t, dir, fmt.Sprintf("git-%s-%d-%s-%d.png", lang, width, th, tab))
				}
			}
		}
	}
}

// A long note (a stash that clashes with many files) wraps by measured
// width: no line is cut with an ellipsis and its last words stay visible.
func TestGitPanelLongNoteWrapsNeverEllipsised(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := narrowGitPanel(t, lang, 600)
		gp := &h.s.gp
		names := strings.TrimSuffix(strings.Repeat("assets/music/tune-name.asm, ", 8), ", ")
		gp.note = "The stash clashes with 8 files: " + names + ", ... Resolve them in the Conflicts group, then apply it again."
		gp.noteBad = true
		var clipped []string
		textClipSpy = func(x string) { clipped = append(clipped, x) }
		h.frame()
		h.frame()
		clipped = nil
		h.frame()
		textClipSpy = nil
		for _, c := range clipped {
			t.Errorf("%s: note text cut: %q", lang, c)
		}
		if n := len(gp.noteLines); n < 3 || gp.noteRows != min(n, gitNoteMaxRows) {
			t.Errorf("%s: %d lines, %d rows", lang, n, gp.noteRows)
		}
		if last := gp.noteLines[len(gp.noteLines)-1]; !strings.HasSuffix(last, "again.") {
			t.Errorf("%s: last line %q", lang, last)
		}
	}
}
