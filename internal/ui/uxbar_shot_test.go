package ui

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/debugger"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/ide/idetest"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// TestUXBarShots renders the main window's toolbar and status bar in the
// states they show: no project, a project at rest, a build under way, a
// build with errors, a debug session stopped in the computer and in drive
// 8, and a narrow window (800 and 600 px). Themes come from
// PZ_SHOTS_THEMES (default: PageZero Dark, PageZero Light and Nord),
// languages from PZ_SHOTS_LANGS (default: English and Polish). It runs only
// with PZ_SHOTS=<dir>. Everything shown is made up by the test.
func TestUXBarShots(t *testing.T) {
	dir := showcaseDir(t)
	themes := []string{"pagezero-dark", "pagezero-light", "nord"}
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
				uxBarShots(t, dir, th, lang)
			})
		}
	}
}

// uxBarRig is the showcase project in a window whose builds can be held
// (to show a build under way) or made to fail.
type uxBarRig struct {
	*debugRig
	mu   sync.Mutex    // guards hold and fail: builds run on other goroutines
	hold chan struct{} // a build waits until it is closed; nil: none waits
	fail bool          // the next build reports errors
}

func (r *uxBarRig) holdCh() chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.hold
}

func (r *uxBarRig) setHold(c chan struct{}) {
	r.mu.Lock()
	r.hold = c
	r.mu.Unlock()
}

func (r *uxBarRig) failing() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.fail
}

func (r *uxBarRig) setFail(b bool) {
	r.mu.Lock()
	r.fail = b
	r.mu.Unlock()
}

func newUXBarRig(t *testing.T, lang string) *uxBarRig {
	t.Helper()
	return newUXBarRigFiles(t, lang, nil)
}

// newUXBarRigFiles is newUXBarRig with more files in the project.
func newUXBarRigFiles(t *testing.T, lang string, extra map[string]string) *uxBarRig {
	t.Helper()
	files := showcaseFiles()
	for k, v := range extra {
		files[k] = v
	}
	root := showcaseProject(t, "starfighter", files)
	deps, _ := fakeDeps(t, true)
	fake := idetest.New()
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return fake, nil }
	cfgPath := filepath.Join(t.TempDir(), "settings.toml")
	deps.SettingsPath = func() (string, error) { return cfgPath, nil }
	load := deps.LoadSettings
	deps.LoadSettings = func() (settings.Settings, error) {
		s, err := load()
		s.UI.Language = lang
		return s, err
	}
	r := &uxBarRig{}
	realBuild := deps.Build
	deps.Build = func(ctx context.Context, p *project.Project, target string, o pzbuild.Options) (*pzbuild.Result, error) {
		if hold := r.holdCh(); hold != nil {
			select {
			case <-hold:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if r.failing() {
			return &pzbuild.Result{Target: target, Duration: 180 * time.Millisecond, Diagnostics: []toolchain.Diagnostic{
				{File: "src/main.asm", Line: 12, Col: 13, Severity: toolchain.Error, Message: "unknown label 'border_colour'"},
				{File: "src/main.asm", Line: 20, Col: 9, Severity: toolchain.Error, Message: "value out of range"},
				{File: "src/main.asm", Line: 31, Col: 1, Severity: toolchain.Warning, Message: "label 'unused' is never used"},
			}}, nil
		}
		return realBuild(ctx, p, target, o)
	}
	tr, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, size: image.Pt(1280, 800)}
	h.s = newState(Options{Tr: tr, Path: filepath.Join(root, "src", "main.asm"), Deps: deps}, func() {})
	h.frame()
	h.frame()
	h.waitLoaded()
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	r.debugRig = &debugRig{harness: h, fake: fake}
	return r
}

func (r *uxBarRig) settle(n int) {
	for i := 0; i < n; i++ {
		r.frame()
		time.Sleep(5 * time.Millisecond)
	}
}

func uxBarShots(t *testing.T, dir, th, lang string) {
	name := func(v string) string { return th + "-" + lang + "-" + v + ".png" }

	// No project.
	{
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		deps, _ := fakeDeps(t, true)
		h := &harness{t: t, size: image.Pt(1280, 800)}
		h.s = newState(Options{Tr: tr, Deps: deps}, func() {})
		h.frame()
		h.frame()
		h.waitLoaded()
		if !uxTheme(h, th) {
			t.Skipf("no theme %q", th)
		}
		h.s.setGuide(false, false)
		for i := 0; i < 5; i++ {
			h.frame()
		}
		h.shot(t, dir, name("noproject"))
	}

	r := newUXBarRig(t, lang)
	uxTheme(r.harness, th)
	s := r.s
	s.setGuide(false, false)
	r.settle(5)
	r.shot(t, dir, name("idle"))
	for _, w := range []int{800, 600} {
		r.size = image.Pt(w, 600)
		r.settle(3)
		r.shot(t, dir, name("idle-"+itoa(w)))
	}
	r.size = image.Pt(1280, 800)

	// A build under way.
	r.setHold(make(chan struct{}))
	s.disp.Do(ide.CmdBuild)
	r.waitFor("building", func() bool { return s.ctl.Status().Kind == ide.KindBuilding })
	r.settle(3)
	r.shot(t, dir, name("building"))
	close(r.holdCh())
	r.setHold(nil)
	r.waitFor("built", func() bool { return !s.ctl.Status().Busy })
	r.settle(3)
	r.shot(t, dir, name("built"))

	// Tooltips of the toolbar and the status bar, and the selector's menu.
	s.dbar.hover = "debug"
	r.settle(2)
	r.shot(t, dir, name("tip-debug"))
	s.dbar.hover, s.dbar.stateFor("debug").hover = "", false
	s.sbar.hover = "mem"
	r.settle(2)
	r.shot(t, dir, name("tip-mem"))
	s.sbar.hover, s.sbar.stateFor("mem").hover = "", false
	sel := s.tbar.rects["sel"]
	s.openTargetSelector(image.Pt(sel.Min.X, sel.Max.Y+2))
	r.settle(2)
	r.shot(t, dir, name("selector"))
	s.closeMenus()
	r.settle(2)

	// A build with errors.
	r.setFail(true)
	s.disp.Do(ide.CmdBuild)
	r.waitFor("failed", func() bool { k := s.ctl.Status().Kind; return k == ide.KindBuildFailed && !s.ctl.Status().Busy })
	r.setFail(false)
	r.settle(3)
	r.shot(t, dir, name("errors"))
	if s.panel.visible {
		s.toggleProblems()
	}
	s.disp.Do(ide.CmdBuild)
	r.waitFor("built again", func() bool { return s.ctl.Status().Kind == ide.KindBuilt })

	// Debugging, stopped in the computer.
	bp := showcaseLine(t, showcaseAsm, "            jsr read_joystick")
	s.ed.SetCaret(s.doc.Buf.LineStart(bp - 1))
	r.startDebugging()
	r.fake.SetRegs(debugger.Registers{A: 0xFF, X: 0x03, Y: 0x00, SP: 0xF6, P: 0x31, Port0: 0x2F, Port1: 0x35, Raster: 250, Cycle: 14, HasRaster: true})
	r.fake.StopAt(0x085E, debugger.ReasonBreakpoint, "src/main.asm", bp)
	r.waitFor("stop", func() bool { return s.dbgStatus.Stopped() && s.dbg.have })
	r.settle(5)
	r.shot(t, dir, name("debug"))
	for _, w := range []int{800, 600} {
		r.size = image.Pt(w, 600)
		r.settle(3)
		r.shot(t, dir, name("debug-"+itoa(w)))
	}
	r.size = image.Pt(1280, 800)
	s.disp.Do(ide.CmdStop)
	r.waitFor("stopped", func() bool { return !s.dbgStatus.Active })

	// Debugging drive 8.
	d := newDriveRig(t, lang)
	uxTheme(d.harness, th)
	d.s.setGuide(false, false)
	d.startDebugging()
	d.stopComputer(2)
	d.stopDrive(1, 4)
	for i := 0; i < 5; i++ {
		d.frame()
		time.Sleep(5 * time.Millisecond)
	}
	d.shot(t, dir, name("drive"))
	d.s.disp.Do(ide.CmdStop)
}
