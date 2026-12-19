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
	return narrowGitPanelBar(t, lang, width, false)
}

// narrowGitPanelBar is narrowGitPanel with the missing-VICE bar shown or not.
func narrowGitPanelBar(t *testing.T, lang string, width int, bar bool) *harness {
	t.Helper()
	prog := gitEnvUI(t)
	root := gitProject(t)
	cli(t, prog, root, "branch", "a-longer-branch-name")
	if err := os.WriteFile(filepath.Join(root, "main.asm"), []byte("\t* = $0801\n\tnop\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, cfg := gitWindow(t, root)
	forceViceBar(h, bar)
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
			for _, bar := range []bool{false, true} {
				h := narrowGitPanelBar(t, lang, width, bar)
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
						// The tab reads its data in the background: wait for it, or
						// the History rows are drawn (or not) by the race.
						h.refresh()
						if tab == gitTabHistory && len(h.s.gp.commits) == 0 {
							t.Fatal("no commits read")
						}
						var got []item
						var clipped []string
						gitRectSpy = func(k string, r image.Rectangle) { got = append(got, item{k, r}) }
						textClipSpy = func(x string) { clipped = append(clipped, x) }
						h.frame()
						h.frame()
						got = nil
						h.frame()
						gitRectSpy, textClipSpy = nil, nil
						what := fmt.Sprintf("%s %d bar=%v %s tab %d", lang, width, bar, sc, tab)
						for _, c := range clipped {
							if sc == "longbranch" && strings.Contains(c, "feature/") {
								continue // the branch line is cut with an ellipsis and has a tooltip
							}
							if tab == gitTabHistory && strings.HasSuffix(c, " first") {
								continue // a commit row ends with an ellipsis and has a tooltip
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

// The next step of a stash note never drops out: names are shortened and
// listed by budget, and any note still over the rows keeps its end.
func TestGitPanelStashNoteKeepsNextStep(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		for _, nameLen := range []int{20, 45, 90} {
			h := narrowGitPanel(t, lang, 600)
			gp := &h.s.gp
			var files []string
			for i := 0; i < 8; i++ {
				files = append(files, fmt.Sprintf("%0*d", nameLen, i))
			}
			gp.note = h.s.tr.TF("git_stash_clash_apply", map[string]any{"Files": joinShown(files)})
			gp.noteBad = true
			var clipped []string
			textClipSpy = func(x string) { clipped = append(clipped, x) }
			h.frame()
			h.frame()
			clipped = nil
			h.frame()
			textClipSpy = nil
			for _, c := range clipped {
				t.Errorf("%s/%d: note text cut: %q", lang, nameLen, c)
			}
			all := strings.Join(gp.noteLines, " ")
			tail := map[string]string{"en": "Apply again. Nothing was changed and the stash is kept.", "pl": "zastosuj ponownie. Nic nie zmieniono, stash został."}[lang]
			if !strings.HasSuffix(all, tail) {
				t.Errorf("%s/%d: the next step is not visible: %q", lang, nameLen, all)
			}
			if len(gp.noteLines) > gitNoteMaxRows {
				t.Errorf("%s/%d: %d lines", lang, nameLen, len(gp.noteLines))
			}
		}
	}
}

// A note that is too long even so keeps its start and its end.
func TestGitPanelOverlongNoteKeepsEnd(t *testing.T) {
	h := narrowGitPanel(t, "en", 600)
	gp := &h.s.gp
	gp.note = "Start of the note. " + strings.Repeat("filler words go here ", 60) + "Do this next step."
	h.frame()
	h.frame()
	if n := len(gp.noteLines); n != gitNoteMaxRows {
		t.Fatalf("%d lines", n)
	}
	if !strings.HasPrefix(gp.noteLines[0], "Start of") || !strings.HasSuffix(gp.noteLines[len(gp.noteLines)-1], "next step.") || gp.noteLines[2] != "..." {
		t.Errorf("lines %q", gp.noteLines)
	}
}
