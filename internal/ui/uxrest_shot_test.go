package ui

import (
	"image"
	"os"
	"strings"
	"testing"
)

// TestUXRestShots renders the dialogs that use the shared button component
// (new project, Tools and emulators, a tutorial step, the picture import)
// and the menu bar of a narrow window. Themes come from PZ_SHOTS_THEMES
// (default: PageZero Dark and Light), languages from PZ_SHOTS_LANGS. It runs
// only with PZ_SHOTS=<dir>. Everything shown is made up by the test.
func TestUXRestShots(t *testing.T) {
	dir := showcaseDir(t)
	themes := []string{"pagezero-dark", "pagezero-light"}
	if v := os.Getenv("PZ_SHOTS_THEMES"); v != "" {
		themes = strings.Split(v, ",")
	}
	langs := []string{"en", "pl"}
	if v := os.Getenv("PZ_SHOTS_LANGS"); v != "" {
		langs = strings.Split(v, ",")
	}
	for _, th := range themes {
		for _, lang := range langs {
			t.Run(th+"-"+lang, func(t *testing.T) {
				name := func(v string) string { return th + "-" + lang + "-" + v + ".png" }
				r := newUXBarRig(t, lang)
				if !uxTheme(r.harness, th) {
					t.Skipf("no theme %q", th)
				}
				s := r.s
				s.setGuide(false, false)
				r.settle(5)

				s.openNewProject()
				r.settle(3)
				r.shot(t, dir, name("newproject"))
				s.np.sel, s.np.reveal = len(s.np.list)-1, true
				r.size = image.Pt(800, 600)
				r.settle(3)
				r.shot(t, dir, name("newproject-small"))
				r.size = image.Pt(1280, 800)
				s.closeNewProject()

				s.openTools("")
				r.settle(5)
				r.shot(t, dir, name("tools"))
				s.xt.open = false

				s.openTutorials()
				if len(s.tut.list) > 0 {
					s.beginTutorial(s.tut.list[0].ID, t.TempDir())
				}
				s.tut.visible = true
				r.settle(5)
				r.shot(t, dir, name("tutorial"))
				s.tut.visible = false

				s.startImport()
				r.settle(8)
				r.shot(t, dir, name("import"))
				s.cancelImport()

				r.size = image.Pt(600, 500)
				r.settle(3)
				r.shot(t, dir, name("menubar600"))
				r.size = image.Pt(420, 500)
				r.settle(3)
				r.shot(t, dir, name("menubar420"))
			})
		}
	}
}
