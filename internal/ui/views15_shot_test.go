package ui

import (
	"fmt"
	"image"
	"os"
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/packcmp"
)

// TestViews15Shots writes screenshots of the views new in 1.5 (Frame X-ray,
// Flow, Variables Map, Game Routines, Compare Packers, the asset diff, the
// Record Animation question, Settings > Real hardware and the Trackmo
// template) in two themes, both languages and two widths, from synthetic
// data, for the audit and the docs. It runs only with PZ_SHOTS=<dir>.
func TestViews15Shots(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, th := range []string{"pagezero-light", "pagezero-dark"} {
		for _, lang := range []string{"en", "pl"} {
			for _, w := range []int{600, 1280} {
				name := func(v string) string { return fmt.Sprintf("v15-%s-%s-%s-%d.png", th, lang, v, w) }
				size := image.Pt(w, 760)
				setup := func(h *harness) *harness {
					h.size = size
					uxTheme(h, th)
					return h
				}
				h := setup(xrayHarness(t, lang))
				xrayOpen(t, h)
				h.s.xraySelect(100, 6, true)
				h.frame()
				h.shot(t, dir, name("xray"))

				h = setup(flowHarness(t, lang))
				flowOpen(t, h)
				h.shot(t, dir, name("flow"))

				h = setup(varsHarness(t, lang, uiVars))
				h.s.runCommand(ide.CmdViewVarsMap)
				h.frame()
				h.frame()
				h.shot(t, dir, name("vars"))

				h = setup(flowHarness(t, lang))
				h.s.openRoutines()
				h.frame()
				h.shot(t, dir, name("routines"))

				h = setup(newPackRig(t, "[[targets]]\nname = \"main\"\nsources = [\"a.asm\"]\n"))
				if lang == "pl" {
					h.s.disp.Do(ide.CmdViewLanguagePl)
				}
				h.s.showPackCompare("main", []packcmp.Row{
					{ID: "exomizer", Status: packcmp.OK, Size: 800, Percent: 80, Cycles: 40000, Frames: 2.03},
					{ID: "tscrunch", Status: packcmp.OK, Size: 850, Percent: 85, Cycles: 10000, Frames: 0.5, Differs: true},
					{ID: "dali", Status: packcmp.Missing},
					{ID: "zx0", Status: packcmp.DataOnly, Size: 700, Percent: 70},
					{ID: "x", Status: packcmp.Failed, Key: "pc_err_nosys"},
				})
				h.frame()
				h.shot(t, dir, name("packcmp"))

				if lang == "en" {
					root, _ := assetRepo(t)
					gh, cfg := gitWindow(t, root)
					setup(gh)
					av := openAssetDiff(t, gh, cfg, root, "hero.spd")
					gh.gitReady(func() bool { return av.res != nil }, "the comparison")
					gh.frame()
					gh.shot(t, dir, name("assetdiff"))
				}

				h = setup(flowHarness(t, lang))
				h.s.showAnimQuestion()
				h.frame()
				h.shot(t, dir, name("recordanim"))

				h = setup(flowHarness(t, lang))
				h.s.openSettings()
				h.s.setd.sel = settingsRowOf(t, h.s, setHWPort)
				h.frame()
				h.shot(t, dir, name("settings-hardware"))

				h = setup(flowHarness(t, lang))
				h.s.openNewProject()
				for i, tp := range h.s.np.list {
					if tp.ID == "trackmo" {
						h.s.np.sel = i
					}
				}
				h.frame()
				h.shot(t, dir, name("newproject-trackmo"))
			}
		}
	}
}
