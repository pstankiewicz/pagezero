package ui

import (
	"image"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/debugger"
	"pagezero/internal/disk"
	"pagezero/internal/ide"
	"pagezero/internal/sid"
	"pagezero/internal/sidplay"
	"pagezero/internal/ui/gfxed"
)

// TestUXAudit renders every window and panel of the shell for the
// consistency audit: the main window, find bar, palette, menus, settings,
// problems, help, tutorial, encyclopedia, examples, Tools and Emulators, a
// tool window, New Project, the memory map, the sprite editor, the SID
// panel, a disk image, the debugger's dock groups and the timeline,
// notifications and confirmations. Widths come from PZ_AUDIT_WIDTHS
// (default 1280 and 900 px), themes from PZ_SHOTS_THEMES (default: the
// default theme), languages from PZ_SHOTS_LANGS (default: English and
// Polish) and scales from PZ_AUDIT_SCALES (default 1; 2 renders HiDPI
// pixels). It writes PZ_SHOTS/<theme>-<lang>-<width>[@2x]-<view>.png and
// runs only with PZ_SHOTS=<dir>. Everything shown is made up by the test.
func TestUXAudit(t *testing.T) {
	dir := showcaseDir(t)
	list := func(env string, def ...string) []string {
		if v := os.Getenv(env); v != "" {
			return strings.Split(v, ",")
		}
		return def
	}
	for _, th := range list("PZ_SHOTS_THEMES", uxDefaultTheme) {
		for _, lang := range list("PZ_SHOTS_LANGS", "en", "pl") {
			for _, w := range list("PZ_AUDIT_WIDTHS", "1280", "900") {
				for _, sc := range list("PZ_AUDIT_SCALES", "1") {
					width, _ := strconv.Atoi(w)
					scale, _ := strconv.Atoi(sc)
					t.Run(th+"-"+lang+"-"+w+"x"+sc, func(t *testing.T) {
						uxAudit(t, dir, th, lang, width, max(scale, 1))
					})
				}
			}
		}
	}
}

func uxAudit(t *testing.T, dir, th, lang string, width, scale int) {
	im, err := disk.Create(disk.D64, disk.Options{Name: "starfighter", ID: "sf"})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []struct {
		name string
		n    int
	}{{"loader", 900}, {"starfighter", 4200}, {"hiscores", 300}} {
		pn, _ := disk.ParseName(f.name)
		if _, err := im.AddFile(pn, disk.PRG, make([]byte, f.n)); err != nil {
			t.Fatal(err)
		}
	}
	r := newUXBarRigFiles(t, lang, map[string]string{
		"music/neon-skyline.sid": string(showcaseTune()),
		"disk/starfighter.d64":   string(im.Bytes()),
	})
	if !uxTheme(r.harness, th) {
		t.Skipf("no theme %q", th)
	}
	s := r.s
	out := &uiOut{}
	s.sid.newOutput = func(int, int) (sidplay.Output, error) { return out, nil }
	s.sid.hv.cacheDir = t.TempDir()
	t.Cleanup(s.sidShutdown)
	s.setGuide(false, false)
	hgt := 800
	if width < 1280 {
		hgt = 630
	}
	r.scale = float32(scale)
	r.size = image.Pt(width*scale, hgt*scale)
	suffix := ""
	if scale > 1 {
		suffix = "@" + strconv.Itoa(scale) + "x"
	}
	shot := func(view string) {
		t.Helper()
		r.settle(4)
		r.shot(t, dir, th+"-"+lang+"-"+strconv.Itoa(width)+suffix+"-"+view+".png")
	}
	root := s.ws.Project.Root
	r.settle(5)
	shot("main")

	s.openFind(true, false)
	s.fb.find.SetText("border")
	shot("find")
	s.closeFind()

	s.openPalette(palCommands)
	shot("palette")
	s.pal.open = false

	s.openTopMenu(3, false)
	shot("menu")
	s.closeMenus()

	s.openSettings()
	shot("settings")
	s.closeSettings()

	s.openNewProject()
	shot("newproject")
	s.closeNewProject()

	s.openTools("")
	shot("tools")
	s.xt.open = false

	s.disp.Do(ide.CmdToolCalc)
	shot("toolcalc")
	s.closeTool()

	s.openExamples()
	shot("examples")
	s.closeExamples()

	s.openEncyclopedia("raster")
	shot("encyclopedia")
	s.closeEncyclopedia()

	line := showcaseLine(t, showcaseAsm, "BORDER")
	s.ed.SetCaret(s.doc.Buf.LineStart(line-1) + strings.Index("BORDER      = $d020", "$d0") + 1)
	s.disp.Do(ide.CmdHelpSymbol)
	shot("help")
	s.help.visible = false

	r.setFail(true)
	s.disp.Do(ide.CmdBuild)
	r.waitFor("failed", func() bool { return s.ctl.Status().Kind == ide.KindBuildFailed && !s.ctl.Status().Busy })
	r.setFail(false)
	if !s.panel.visible {
		s.toggleProblems()
	}
	shot("problems")
	s.toggleProblems()
	s.dismissToasts()

	s.notify(notice{kind: toastWarning, text: "sprites.png: 2 colours were merged", detail: "320 x 200"})
	s.notify(notice{kind: toastError, text: s.tr.TF("xt_install_failed", map[string]any{"Err": "checksum mismatch"}),
		acts: []toastAct{{label: s.tr.T("toast_show_log"), primary: true}}})
	shot("toasts")
	s.dismissToasts()

	s.disp.Do(ide.CmdToggleMemMap)
	shot("memmap")
	s.disp.Do(ide.CmdToggleMemMap)

	sprites, err := gfxed.NewEditor(s.tr, showcaseSprites(t))
	if err != nil {
		t.Fatal(err)
	}
	sprites.Name = "ship.spr"
	s.addGfx(sprites)
	shot("sprites")

	if _, err := sid.NewChip(sid.MOS6581); err == nil {
		s.openPath(filepath.Join(root, "music", "neon-skyline.sid"))
		u := &s.sid
		r.waitFor("tune", func() bool { return u.sess != nil && u.sess.Snapshot().Frame > 30 })
		shot("sid")
		s.sidShutdown()
	}

	s.openPath(filepath.Join(root, "disk", "starfighter.d64"))
	r.waitFor("disk", func() bool { return s.disk.cur != nil })
	shot("disk")

	s.openPath(filepath.Join(root, "readme.md"))
	s.ed.SetCaret(0)
	s.ed.InsertText("Changed. ")
	s.closeTab(s.fgroup(), s.fgroup().active)
	shot("confirm")
	s.cancelModal()
	s.openPath(filepath.Join(root, "src", "main.asm"))

	bp := showcaseLine(t, showcaseAsm, "            jsr read_joystick")
	s.ed.SetCaret(s.doc.Buf.LineStart(bp - 1))
	r.frame()
	r.press("F9", 0)
	r.startDebugging()
	r.fake.SetRegs(debugger.Registers{A: 0xFF, X: 0x03, SP: 0xF6, P: 0x31, Port0: 0x2F, Port1: 0x35, Raster: 250, Cycle: 14, HasRaster: true})
	r.fake.StopAt(0x085E, debugger.ReasonBreakpoint, "src/main.asm", bp)
	r.waitFor("stop", func() bool { return s.dbgStatus.Stopped() && s.dbg.have })
	for g := range numGroups {
		if !s.groupOn(g) {
			continue
		}
		s.selectGroup(g)
		shot("dock-" + strconv.Itoa(int(g)))
	}
	s.showPanel(tabTimeline)
	shot("timeline")
	r.press(key.NameF5, key.ModShift)
	r.waitFor("stopped", func() bool { return s.dbg == nil })

	// Last: a tutorial opens a project of its own.
	s.openTutorials()
	s.beginTutorial("asm", filepath.Join(t.TempDir(), "tutorial"))
	s.tut.visible = true
	shot("tutorial")
	s.tut.visible = false
}
