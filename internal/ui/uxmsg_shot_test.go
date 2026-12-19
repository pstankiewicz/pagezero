package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/ide"
)

// TestUXMsgShots renders the messages and states of the window: the hint,
// a build under way and one with errors, the tutorial, the help panel, an
// encyclopedia article and the confirmation dialogs, at 1280 and 800 px.
// Themes come from PZ_SHOTS_THEMES (default: PageZero Dark, PageZero Light
// and Solarized Light), languages from PZ_SHOTS_LANGS (default: English and
// Polish). It runs only with PZ_SHOTS=<dir>. Everything shown is made up by
// the test.
func TestUXMsgShots(t *testing.T) {
	dir := showcaseDir(t)
	themes := []string{"pagezero-dark", "pagezero-light", "solarized-light"}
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
				uxMsgShots(t, dir, th, lang)
			})
		}
	}
}

func uxMsgShots(t *testing.T, dir, th, lang string) {
	r := newUXBarRig(t, lang)
	if !uxTheme(r.harness, th) {
		t.Skipf("no theme %q", th)
	}
	s := r.s
	both := func(v string) {
		for _, w := range []int{1280, 800} {
			r.size = image.Pt(w, 800*w/1280+100)
			r.settle(4)
			r.shot(t, dir, th+"-"+lang+"-"+v+"-"+itoa(w)+".png")
		}
		r.size = image.Pt(1280, 800)
	}

	// The hint of the next step.
	s.setGuide(true, false)
	r.settle(5)
	both("hint")
	s.setGuide(false, false)

	// Toasts of each kind, stacked (the oldest of four waits).
	s.notify(notice{kind: toastInfo, text: "Older message that waits"})
	s.notify(notice{kind: toastWarning, text: s.tr.T("toast_show_log") + ": sprites.png 2 colours", detail: "320 x 200"})
	s.status = s.tr.TF("gfx_exported", map[string]any{"Name": "title.koa"})
	s.notifyWritten(filepath.Join(s.exp.root.path, "assets", "title.koa"), false)
	s.status = s.tr.TF("gt_recorded", map[string]any{"Path": "tests/level1.gametest.toml", "Frames": 412})
	s.notifyWritten(filepath.Join(s.exp.root.path, "tests", "level1.gametest.toml"), true)
	s.notify(notice{kind: toastError, text: s.tr.TF("xt_install_failed", map[string]any{"Err": "checksum mismatch"}),
		acts: []toastAct{{label: s.tr.T("toast_show_log"), primary: true}}})
	both("toasts")
	s.dismissToasts()

	// A build under way: the spinner, then the progress toast with Cancel.
	old := taskToastAfter
	taskToastAfter = 10 * time.Millisecond
	defer func() { taskToastAfter = old }()
	r.setHold(make(chan struct{}))
	s.disp.Do(ide.CmdBuild)
	r.waitFor("building", func() bool { return s.ctl.Status().Kind == ide.KindBuilding })
	r.waitFor("progress toast", func() bool { return s.toastByKey("task:ctl") != nil })
	both("building")
	close(r.holdCh())
	r.setHold(nil)
	r.waitFor("built", func() bool { return !s.ctl.Status().Busy })
	r.setFail(true)
	s.disp.Do(ide.CmdBuild)
	r.waitFor("failed", func() bool { return s.ctl.Status().Kind == ide.KindBuildFailed && !s.ctl.Status().Busy })
	r.setFail(false)
	both("errors")
	if s.panel.visible {
		s.toggleProblems()
	}
	s.dismissToasts()

	// A download with a known size: the percentage in the status bar and
	// the progress bar in the toast.
	x := s.xtInit()
	x.busy, x.note = true, s.tr.TF("xt_installing", map[string]any{"Name": "dasm"})
	x.cancel = func() {}
	x.log.ReportBytes(3<<20, 8<<20)
	r.waitFor("download toast", func() bool { return s.toastByKey("task:tools") != nil })
	both("download")
	x.busy, x.cancel = false, nil
	x.log.Reset()
	r.settle(2)

	// The help panel on a memory cell.
	line := showcaseLine(t, showcaseAsm, "BORDER")
	s.ed.SetCaret(s.doc.Buf.LineStart(line-1) + strings.Index("BORDER      = $d020", "$d0") + 1)
	s.disp.Do(ide.CmdHelpSymbol)
	both("help")
	s.help.visible = false

	// A tutorial step with code.
	s.openTutorials()
	s.beginTutorial("asm", filepath.Join(t.TempDir(), "tutorial"))
	if r := s.tut.run; r != nil {
		for i, st := range r.T.Steps {
			if strings.Contains(tutText(st.Text), "\n    ") {
				r.Step = i // the first step with code
				break
			}
		}
	}
	s.tut.visible = true
	both("tutorial")
	s.tut.visible = false

	// An encyclopedia article with inline code.
	s.openEncyclopedia("raster")
	both("encyclopedia")
	s.closeEncyclopedia()

	// Confirmations: closing a changed file, deleting a file.
	s.ed.InsertText("; changed\n")
	s.closeTab(s.fgroup(), s.fgroup().active)
	both("confirm-unsaved")
	s.cancelModal()
	s.expDelete(&node{name: "main.asm", path: filepath.Join(s.exp.root.path, "src", "main.asm")})
	both("confirm-delete")
	s.cancelModal()
}
