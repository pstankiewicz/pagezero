package ui

import (
	"image"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// The "not trusted" notice and its explanation wrap at 600 px instead of
// ending with an ellipsis (A17-P2).
func TestGitUntrustedNoticeWrapsNarrow(t *testing.T) {
	gitEnvUI(t)
	for _, lang := range []string{"en", "pl"} {
		for _, bar := range []bool{false, true} {
			root := gitProject(t)
			h, _ := gitWindow(t, root)
			forceViceBar(h, bar)
			tr, err := i18n.New(lang)
			if err != nil {
				t.Fatal(err)
			}
			h.s.tr = tr
			h.size = image.Pt(600, 760)
			h.s.disp.Do(ide.CmdGitToggle)
			h.frame()
			h.frame()
			if h.s.gp.state != gpsUntrusted {
				t.Fatalf("%s bar=%v: state %v", lang, bar, h.s.gp.state)
			}
			var clipped []string
			textClipSpy = func(x string) { clipped = append(clipped, x) }
			h.frame()
			h.frame()
			textClipSpy = nil
			for _, c := range clipped {
				if c == h.s.gp.root {
					continue // a long path may end with an ellipsis
				}
				t.Errorf("%s bar=%v: cut text %q", lang, bar, c)
			}
		}
	}
}

// The Branches tab says it is reading until the first result is in; only
// then may it say there are no branches (audit 17).
func TestGitBranchesLoadingState(t *testing.T) {
	h := narrowGitPanel(t, "en", 600)
	gp := &h.s.gp
	if gp.branchesRead {
		t.Fatal("branches marked read before the tab was opened")
	}
	gp.setTab(gitTabBranches)
	h.refresh()
	if !gp.branchesRead || len(gp.branches) == 0 {
		t.Fatalf("read %v, %d branches", gp.branchesRead, len(gp.branches))
	}
	gp.reset(gp.root)
	if gp.branchesRead {
		t.Fatal("reset keeps the read flag")
	}
}
