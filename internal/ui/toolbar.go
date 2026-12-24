package ui

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"pagezero/internal/ide"
	"pagezero/internal/machine"
	"pagezero/internal/settings"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// The main toolbar: one row under the menu bar (on macOS, where the menus
// are in the system's menu bar, the first row of the window). At rest it
// has Run, Debug and Build, and Stop while something runs; during a debug
// session the debug group takes their place (Continue or Pause, Stop, the
// steps, the reverse group, the Computer and Drive 8 targets) and the
// toggle of the debug panels sits at the right end, so there is one row
// of debug buttons, not two. At the right is the machine selector: the
// project's machine and emulator with a dot for the emulator's state. View
// > Show Toolbar hides the row; during a debug session it shows anyway.
// In a narrow window the buttons lose their labels first, then the
// selector its emulator; every tooltip names the command and its key.

const toolbarDp = 30

// toolbarUI is the toolbar's state.
type toolbarUI struct {
	visible bool
	sel     btnState // the machine selector
	// pin is the build target chosen in the selector ("" builds the target
	// of the open file); ultimate says Run sends to the Ultimate instead of
	// VICE. Both last until another project is opened.
	pin      string
	ultimate bool
	// rects are the rectangles drawn in the last frame by ID ("sel" for the
	// selector), in window coordinates (tests).
	rects map[string]image.Rectangle
}

// toolbarShown reports whether the toolbar is drawn.
func (s *state) toolbarShown() bool {
	return s.tbar.visible || s.debugBarShown() || s.gt.rec != nil
}

// toggleToolbar shows or hides the toolbar.
func (s *state) toggleToolbar() {
	s.tbar.visible = !s.tbar.visible
	s.touch()
}

// toolbarItems lists the buttons at the left of the toolbar: the debug
// group during a debug session, else Run, Debug, Build and Stop.
func (s *state) toolbarItems() []dbgItem {
	if s.debugBarShown() {
		return s.debugBarItems()
	}
	st := s.ctl.Status()
	idle := (s.wsLoaded && s.ws.Project != nil || s.folderWithoutProject()) && !st.Busy && s.gt.rec == nil
	why := ""
	if s.gt.rec != nil {
		why = s.tr.T("why_recording")
	}
	do := func(c ide.Command) func() { return func() { s.disp.Do(c) } }
	run := dbgItem{id: "run", icon: iconContinue, cmd: ide.CmdRun, label: s.tr.T("tb_run"), enabled: idle, why: why, act: do(ide.CmdRun)}
	if s.runsOnUltimate() {
		run.cmd, run.act, run.label = ide.CmdRunUltimate, do(ide.CmdRunUltimate), s.tr.T("tb_run_ultimate")
	}
	out := []dbgItem{
		run,
		{id: "debug", icon: icons.Bug, cmd: ide.CmdDebug, label: s.tr.T("tb_debug"), enabled: idle, why: why, act: do(ide.CmdDebug)},
		{id: "build", icon: icons.Hammer, cmd: ide.CmdBuild, label: s.tr.T("tb_build"), enabled: idle, why: why, act: do(ide.CmdBuild)},
	}
	if st.Busy || s.ctl.SessionRunning() {
		out = append(out, dbgItem{id: "stop", icon: iconStop, cmd: ide.CmdStop, label: s.tr.T("dbgbar_stop"), enabled: true, sep: true, act: do(ide.CmdStop)},
			dbgItem{id: "restart", icon: icons.RotateCcw, cmd: ide.CmdRestartProgram, label: s.tr.T("dbgbar_restart"), enabled: s.cmdEnabled(ide.CmdRestartProgram), act: do(ide.CmdRestartProgram)})
		if s.ctl.SessionRunning() {
			out = append(out, dbgItem{id: "applyChanges", icon: icons.Zap, cmd: ide.CmdApplyChanges, label: s.tr.T("dbgbar_apply_changes"), enabled: s.cmdEnabled(ide.CmdApplyChanges), act: do(ide.CmdApplyChanges)})
		}
	}
	if s.gt.rec != nil {
		// While a game test is recorded: end it and save it, or add an
		// assertion on the screen now.
		out = append(out,
			dbgItem{id: "stopRecording", icon: icons.CircleDot, cmd: ide.CmdGameTestStop, label: s.tr.T("tb_stop_recording"), enabled: true, sep: true, keep: true, act: do(ide.CmdGameTestStop)},
			dbgItem{id: "addAssertion", icon: icons.Plus, cmd: ide.CmdGameTestAddAssert, label: s.tr.T("tb_add_assertion"), enabled: true, act: do(ide.CmdGameTestAddAssert)})
	}
	return out
}

// runsOnUltimate says the Run button sends to the Ultimate.
func (s *state) runsOnUltimate() bool {
	return s.tbar.ultimate && s.ws.Project != nil && s.machineProfile().IsC64()
}

// runsBuiltin says Run starts the program in the built-in emulator: the
// settings choose it and the project is a C64 one.
func (s *state) runsBuiltin() bool {
	return s.ws.Project != nil && s.machineProfile().IsC64() && s.userSettings().Emulator.RunBuiltin()
}

// dockItem is the toggle of the debug panels at the right end.
func (s *state) dockItem() dbgItem {
	return dbgItem{id: "dock", icon: iconDock, cmd: ide.CmdToggleDebugDock, label: s.tr.T("dbgbar_panels"), tip: s.tr.T("dbgbar_panels_tip"), enabled: true,
		on: s.dbg != nil && !s.dbg.hidden, act: func() { s.disp.Do(ide.CmdToggleDebugDock) }}
}

// The selector's three widths.
const (
	selFull    = iota // dot, machine · emulator, chevron
	selCompact        // dot, machine, chevron
	selMini           // dot, chevron
)

// tbMode is one way to fit the toolbar: labels on the buttons, labels on
// the target buttons (Computer, Drive 8), the selector's width.
type tbMode struct {
	labels, keep bool
	sel          int
}

var tbModes = []tbMode{
	{true, true, selFull}, {false, true, selFull}, {false, true, selCompact}, {false, false, selCompact}, {false, false, selMini},
}

// tbSpec is the button of an item in a mode.
func (s *state) tbSpec(it dbgItem, m tbMode) btnSpec {
	b := s.dbgSpec(it, m.labels)
	if !m.labels && !m.keep {
		b.label = ""
	}
	return b
}

// layoutToolbar draws the toolbar at org (window coordinates) and returns
// its height.
func (s *state) layoutToolbar(gtx layout.Context, org image.Point) int {
	w := gtx.Constraints.Max.X
	h := gtx.Dp(toolbarDp)
	fill(gtx, image.Rect(0, 0, w, h), tok().Chrome)
	fill(gtx, image.Rect(0, h-1, w, h), tok().Border)
	if s.tbar.rects == nil {
		s.tbar.rects = map[string]image.Rectangle{}
	}
	clear(s.tbar.rects)

	items := s.toolbarItems()
	debug := s.debugBarShown()
	pad, gap, sepW := gtx.Dp(8), gtx.Dp(3), gtx.Dp(12)
	dock := s.dockItem()
	dockW := 0
	if debug {
		dockW = s.btnW(gtx, s.dbgSpec(dock, false)) + gap*2
	}
	itemsW := func(m tbMode) int {
		n := 0
		for _, it := range items {
			n += s.btnW(gtx, s.tbSpec(it, m)) + gap
			if it.sep {
				n += sepW
			}
		}
		return n
	}
	mode := tbModes[len(tbModes)-1]
	for _, m := range tbModes {
		if pad+itemsW(m)+gtx.Dp(8)+s.selectorW(gtx, m.sel)+dockW+pad <= w {
			mode = m
			break
		}
	}

	bh := kit.Height(gtx, kit.Small)
	y := (h - bh) / 2
	var clicked func()
	right := w - pad
	if debug {
		dr := image.Rect(right-dockW+2*gap, y, right, y+bh)
		if s.toolbarBtn(gtx, org, dock, dr, s.dbgSpec(dock, false)) {
			clicked = dock.act
		}
		right -= dockW
	}
	selR := image.Rect(right-s.selectorW(gtx, mode.sel), y, right, y+bh)
	selR.Min.X = max(selR.Min.X, pad)
	if s.layoutSelector(gtx, org, selR, mode.sel) {
		clicked = func() { s.openTargetSelector(org.Add(image.Pt(selR.Min.X, selR.Max.Y+gtx.Dp(2)))) }
	}
	limit := selR.Min.X - gtx.Dp(8)

	x := pad
	for _, it := range items {
		spec := s.tbSpec(it, mode)
		bw := s.btnW(gtx, spec)
		sw := 0
		if it.sep {
			sw = sepW
		}
		if x+sw+bw > limit {
			break // a very narrow window: the selector stays reachable
		}
		if it.sep {
			fill(gtx, image.Rect(x+sepW/2-gap, y+gtx.Dp(3), x+sepW/2-gap+1, y+bh-gtx.Dp(3)), tok().Border)
			x += sepW
		}
		if s.toolbarBtn(gtx, org, it, image.Rect(x, y, x+bw, y+bh), spec) {
			clicked = it.act
		}
		x += bw + gap
	}
	if clicked != nil {
		clicked()
		gtx.Execute(op.InvalidateCmd{})
	}
	return h
}

// toolbarBtn draws one button of the toolbar and reports a click.
func (s *state) toolbarBtn(gtx layout.Context, org image.Point, it dbgItem, r image.Rectangle, spec btnSpec) bool {
	st := s.dbar.stateFor(it.id)
	if s.dbar.hover == it.id && !st.hover {
		// Shown by a test: the tooltip at once.
		st.hover, st.since = true, gtx.Now.Add(-tipDelay)
	}
	s.tbar.rects[it.id] = r.Add(org)
	return s.btn(gtx, st, r, spec)
}

// emulatorName is the name of a machine's emulator.
func emulatorName(p machine.Profile) string {
	switch p.Emulator {
	case machine.EmulatorX16:
		return "x16emu"
	case machine.EmulatorMEGA65:
		return "Xemu"
	}
	return "VICE"
}

// targetNames are the selector's machine (short, with a VIC-20's
// expansion) and emulator; without a project the machine is "No project"
// and the emulator empty.
func (s *state) targetNames() (mach, emu string) {
	if s.ws.Project == nil {
		return s.tr.T("tb_no_project"), ""
	}
	p := s.machineProfile()
	mach = p.ShortName
	if e := p.Expansion; e != "" && e != "none" {
		mach += " +" + strings.ToUpper(e)
	}
	emu = emulatorName(p)
	switch {
	case s.runsBuiltin():
		emu = s.tr.T("tb_target_builtin_short")
	case s.runsOnUltimate():
		emu = "Ultimate"
	}
	return mach, emu
}

// selectorText is the selector's text at a width.
func (s *state) selectorText(kind int) string {
	mach, emu := s.targetNames()
	switch {
	case kind == selMini:
		return ""
	case kind == selCompact || emu == "":
		return mach
	}
	return mach + " · " + emu
}

// The emulator's state, as the selector's dot shows it.
const (
	runIdle = iota
	runRunning
	runDebugging
	runError
)

// runState is the emulator's state for the dot.
func (s *state) runState() int {
	st := s.ctl.Status()
	switch {
	case s.dbgStatus.Active:
		return runDebugging
	case st.Running || s.ctl.SessionRunning() || st.Kind == ide.KindLaunching:
		return runRunning
	}
	switch st.Kind {
	case ide.KindCrashed, ide.KindNoVice, ide.KindError, ide.KindUltimateFailed, ide.KindNoUltimate:
		return runError
	}
	return runIdle
}

// runDotColor is the colour of the dot for a state.
func runDotColor(state int) color.NRGBA {
	switch state {
	case runRunning:
		return tok().OK
	case runDebugging:
		return tok().Hue.Orange
	case runError:
		return tok().Error
	}
	return tok().TextSecondary
}

// runStateText names a state in the selector's tooltip.
func (s *state) runStateText(state int) string {
	switch state {
	case runRunning:
		return s.tr.T("tb_state_running")
	case runDebugging:
		return s.tr.T("tb_state_debugging")
	case runError:
		return s.tr.T("tb_state_error")
	}
	return s.tr.T("tb_state_idle")
}

// selectorW is the selector's width.
func (s *state) selectorW(gtx layout.Context, kind int) int {
	w := gtx.Dp(8) + gtx.Dp(8) + gtx.Dp(6) + gtx.Dp(12) + gtx.Dp(6)
	if t := s.selectorText(kind); t != "" {
		w += s.textW(gtx, t, shellTextSp) + gtx.Dp(6)
	}
	return w
}

// selectorTip is the selector's tooltip: the machine, the emulator and its
// state; without a project, the Tools window it opens, with its key.
func (s *state) selectorTip() (name, keys string) {
	if s.ws.Project == nil {
		return s.cmdTitle(ide.CmdToolsWindow), s.shortcut(ide.CmdToolsWindow)
	}
	_, emu := s.targetNames()
	if s.runsBuiltin() {
		return s.tr.TF("tb_target_tip_builtin", map[string]any{"Machine": s.machineProfile().Name}), ""
	}
	args := map[string]any{"Machine": s.machineProfile().Name, "Emulator": emu, "State": s.runStateText(s.runState())}
	if t := s.buildTarget(); t != "" {
		args["Target"] = t
		return s.tr.TF("tb_target_tip_build", args), ""
	}
	return s.tr.TF("tb_target_tip", args), ""
}

// layoutSelector draws the machine selector at r and reports a click.
func (s *state) layoutSelector(gtx layout.Context, org image.Point, r image.Rectangle, kind int) bool {
	st := &s.tbar.sel
	if s.dbar.hover == "sel" && !st.hover {
		st.hover, st.since = true, gtx.Now.Add(-tipDelay)
	}
	s.tbar.rects["sel"] = r.Add(org)
	name, keys := s.selectorTip()
	clicked := s.pressArea(gtx, st, r, false, sem{role: roleButton, label: name, desc: keys})
	fg := kit.PaintButton(gtx.Ops, gtx, r, kit.Look{Variant: kit.Secondary, Size: kit.Small, Hover: st.hover, Pressed: st.pressed})
	x := r.Min.X + gtx.Dp(8)
	d := gtx.Dp(8)
	cy := r.Min.Y + r.Dy()/2
	dot := image.Rect(x, cy-d/2, x+d, cy-d/2+d)
	paint.FillShape(gtx.Ops, runDotColor(s.runState()), clip.Ellipse(dot).Op(gtx.Ops))
	x += d + gtx.Dp(6)
	if t := s.selectorText(kind); t != "" {
		chev := gtx.Dp(12) + gtx.Dp(6) + gtx.Dp(6)
		x += s.drawText(gtx, image.Pt(x, r.Min.Y+s.vcenter(gtx, shellTextSp, r.Dy())), t, shellTextSp, fg, max(r.Max.X-chev-x, 1)) + gtx.Dp(6)
	}
	ic := gtx.Dp(12)
	cx := min(x, r.Max.X-gtx.Dp(6)-ic)
	icons.Draw(gtx.Ops, icons.ChevronDown, image.Rect(cx, cy-ic/2, cx+ic, cy-ic/2+ic), tok().TextSecondary)
	s.hoverTip(gtx, st, r, name, keys, false)
	return clicked
}

// targetMenuItems is the selector's menu: the build target when the
// project has several, the machine, its RAM expansion and the video
// standard (see machineMenuItems), VICE or the Ultimate for a C64 project,
// and the Tools window. It is nil when there is nothing to choose.
func (s *state) targetMenuItems() []menuItem {
	p := s.ws.Project
	if p == nil {
		return nil
	}
	var out []menuItem
	var named []string
	for _, t := range p.Targets {
		if t.Name != "" {
			named = append(named, t.Name)
		}
	}
	if len(named) >= 2 {
		out = append(out, menuItem{label: s.tr.T("tb_target_menu_build"), disabled: true},
			menuItem{label: s.tr.T("tb_target_auto"), checked: s.tbar.pin == "", act: func() { s.setPin("") }})
		for _, n := range named {
			out = append(out, menuItem{label: n, checked: s.tbar.pin == n, act: func() { s.setPin(n) }})
		}
	}
	if mi := s.machineMenuItems(); len(mi) > 0 {
		if len(out) > 0 {
			out = append(out, menuItem{sep: true})
		}
		out = append(out, mi...)
	}
	if s.machineProfile().IsC64() {
		if len(out) > 0 {
			out = append(out, menuItem{sep: true})
		}
		builtin := s.runsBuiltin()
		out = append(out, menuItem{label: s.tr.T("tb_target_run_on"), disabled: true},
			menuItem{label: "VICE", checked: !builtin && !s.tbar.ultimate, act: func() { s.setRunBuiltin(false); s.setUltimate(false) }},
			menuItem{label: s.tr.T("tb_target_ultimate"), checked: !builtin && s.tbar.ultimate, act: func() { s.setRunBuiltin(false); s.setUltimate(true) }},
			menuItem{label: s.tr.T("tb_target_builtin"), checked: builtin, act: func() { s.setRunBuiltin(true) }})
	}
	if len(out) == 0 {
		return nil
	}
	return append(out, menuItem{sep: true}, menuItem{cmd: ide.CmdToolsWindow})
}

// setPin pins a build target (or "" for the open file's) and remembers it
// in the project's session.
func (s *state) setPin(n string) { s.tbar.pin, s.sessDirty = n, true }

// setUltimate chooses where Run sends a C64 program and remembers it.
func (s *state) setUltimate(on bool) { s.tbar.ultimate, s.sessDirty = on, true }

// setRunBuiltin chooses whether Run starts a C64 program in the built-in
// emulator (true) or in VICE or the Ultimate, and saves it in the settings.
func (s *state) setRunBuiltin(on bool) {
	if s.cfg == nil || s.userSettings().Emulator.RunBuiltin() == on {
		return
	}
	v := settings.RunTargetVICE
	if on {
		v = settings.RunTargetBuiltin
	}
	path := s.cfg.SettingsPath()
	s.saveSetting(func(x *settings.Settings) { x.Emulator.RunTarget = v },
		func() error { return settings.SetEmulatorRunTarget(path, v) }, nil,
		nil)
}

// openTargetSelector opens the selector's menu at a window position, or
// the Tools window when there is nothing to choose.
func (s *state) openTargetSelector(at image.Point) {
	if items := s.targetMenuItems(); items != nil {
		s.openContext(items, at)
		return
	}
	s.disp.Do(ide.CmdToolsWindow)
}

// buildTarget is the target a build, run or debug start builds: the one
// chosen in the selector while the project has it, else the open file's.
func (s *state) buildTarget() string {
	p := s.ws.Project
	if pin := s.tbar.pin; pin != "" {
		for _, t := range p.Targets {
			if t.Name == pin {
				return pin
			}
		}
	}
	return ide.PickBuildTarget(p, s.doc.Path)
}
