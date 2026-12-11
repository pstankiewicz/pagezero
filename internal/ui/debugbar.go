package ui

import (
	"image"
	"image/color"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"

	"gioui.org/layout"
	"gioui.org/op"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

// The debug toolbar: one row between the editor and the dock while a debug
// session is active, also when the dock is hidden. It has the run and step
// commands (the same commands as the menu and the keys), the reverse group
// when the session records a timeline, and the CPU the debugger shows when
// it can debug a drive. A button that cannot act now is drawn dimmed. In a
// narrow window the buttons lose their labels; the tooltip always names the
// command and its key.

const (
	dbgBarDp  = 28
	dbgBtnDp  = 22
	dbgIconDp = 14
)

// The icons of the toolbar's buttons (Lucide).
const (
	iconContinue     = icons.Play
	iconPause        = icons.Pause
	iconStop         = icons.Square
	iconStepInto     = icons.ArrowDownToLine
	iconStepOver     = icons.RedoDot
	iconStepOut      = icons.ArrowUpFromLine
	iconRunToCursor  = icons.ArrowRightToLine
	iconStepBack     = icons.StepBack
	iconStepBackOver = icons.UndoDot
	iconRunBack      = icons.Rewind
	iconDock         = icons.PanelBottom
	iconCPU          = icons.Cpu       // in the colour of the computer's position
	iconDrive        = icons.HardDrive // in the colour of a drive's position
)

// dbgItem is a button of the toolbar.
type dbgItem struct {
	id      string
	icon    icons.Icon
	cmd     ide.Command // its key is shown in the tooltip ("" for none)
	label   string
	enabled bool
	on      bool // the selected target, or the dock when it is shown
	sep     bool // a separator before it
	keep    bool // keeps its label in a narrow window
	act     func()
}

// debugBarUI is the toolbar's state: the buttons' states by ID, and the
// button the tooltip shows (tests set it to show one at once).
type debugBarUI struct {
	btns  map[string]*btnState
	hover string
}

func (b *debugBarUI) stateFor(id string) *btnState {
	if b.btns == nil {
		b.btns = map[string]*btnState{}
	}
	st := b.btns[id]
	if st == nil {
		st = new(btnState)
		b.btns[id] = st
	}
	return st
}

// debugBarShown reports whether the toolbar is drawn: while a debug session
// is active.
func (s *state) debugBarShown() bool {
	return s.dbg != nil && !s.dbg.retained && s.dbgStatus.Active
}

// debugBarItems lists the buttons for the state of the session.
func (s *state) debugBarItems() []dbgItem {
	ds := s.dbgStatus
	d := s.ctl.Debug()
	measuring := ds.Measure.Running
	stopped := ds.Stopped() && !measuring
	running := ds.State == debugger.Running && !measuring
	do := func(c ide.Command) func() { return func() { s.disp.Do(c) } }
	var out []dbgItem
	if running {
		out = append(out, dbgItem{id: "pause", icon: iconPause, cmd: ide.CmdPause, label: s.tr.T("dbgbar_pause"), enabled: true, act: do(ide.CmdPause)})
	} else {
		cont := ide.CmdContinue
		if s.shortcut(cont) == "" {
			cont = ide.CmdDebug // Start Debugging / Continue
		}
		out = append(out, dbgItem{id: "continue", icon: iconContinue, cmd: cont, label: s.tr.T("dbgbar_continue"), enabled: stopped, act: do(ide.CmdContinue)})
	}
	out = append(out,
		dbgItem{id: "stop", icon: iconStop, cmd: ide.CmdStop, label: s.tr.T("dbgbar_stop"), enabled: true, act: do(ide.CmdStop)},
		dbgItem{id: "stepInto", icon: iconStepInto, cmd: ide.CmdStepInto, label: s.tr.T("dbgbar_step_into"), enabled: stopped, sep: true, act: do(ide.CmdStepInto)},
		dbgItem{id: "stepOver", icon: iconStepOver, cmd: ide.CmdStepOver, label: s.tr.T("dbgbar_step_over"), enabled: stopped, act: do(ide.CmdStepOver)},
		dbgItem{id: "stepOut", icon: iconStepOut, cmd: ide.CmdStepOut, label: s.tr.T("dbgbar_step_out"), enabled: stopped, act: do(ide.CmdStepOut)},
		dbgItem{id: "runToCursor", icon: iconRunToCursor, cmd: ide.CmdRunToCursor, label: s.tr.T("dbgbar_run_to_cursor"), enabled: stopped && s.relPath(s.cur) != "", act: do(ide.CmdRunToCursor)},
	)
	if d != nil && d.CanRewind() {
		// The timeline is the computer's: not while a drive is the target.
		back := stopped && d.TargetUnit() == 0
		out = append(out,
			dbgItem{id: "stepBack", icon: iconStepBack, cmd: ide.CmdStepBack, label: s.tr.T("dbgbar_step_back"), enabled: back, sep: true, act: do(ide.CmdStepBack)},
			dbgItem{id: "stepBackOver", icon: iconStepBackOver, cmd: ide.CmdStepBackOver, label: s.tr.T("dbgbar_step_back_over"), enabled: back, act: do(ide.CmdStepBackOver)},
			dbgItem{id: "runBack", icon: iconRunBack, cmd: ide.CmdRunBack, label: s.tr.T("dbgbar_run_back"), enabled: back, act: do(ide.CmdRunBack)},
		)
	}
	if d != nil && d.DriveDebug() {
		cur := d.TargetUnit()
		units := []int{0, 8}
		if cur > 8 {
			units = append(units, cur)
		}
		for i, u := range units {
			u := u
			icon := iconDrive
			if u == 0 {
				icon = iconCPU
			}
			out = append(out, dbgItem{
				id: "target" + string(rune('0'+u/8)) + string(rune('0'+u%8)), icon: icon, cmd: ide.CmdDebugSwitchTarget,
				label: s.targetName(u), enabled: stopped, on: u == cur, sep: i == 0, keep: true,
				act: func() { s.chooseDebugTarget(u) },
			})
		}
	}
	return out
}

// chooseDebugTarget makes a unit the target (0: the computer).
func (s *state) chooseDebugTarget(unit int) {
	d := s.ctl.Debug()
	if d == nil || d.TargetUnit() == unit {
		return
	}
	if !d.DriveDebug() {
		s.status = s.tr.T("dbg_target_unsupported")
		return
	}
	if !d.Status().Stopped() {
		s.status = s.tr.T("dbg_target_running")
		return
	}
	s.setDebugTarget(d, unit)
}

// dbgSpec is the button of an item, with or without its label.
func (s *state) dbgSpec(it dbgItem, labels bool) btnSpec {
	b := btnSpec{
		icon: it.icon, variant: kit.Ghost, size: kit.Small, cmd: it.cmd, off: !it.enabled,
		tip: s.debugBarName(it), tipAbove: true,
	}
	if it.on {
		b.variant, b.on = kit.Toggle, true
	}
	if labels || it.keep {
		b.label = it.label
	}
	b.iconCol = s.dbgIconColor(it)
	return b
}

// dbgItemW is the width of a button, with or without its label.
func (s *state) dbgItemW(gtx layout.Context, it dbgItem, labels bool) int {
	return s.btnW(gtx, s.dbgSpec(it, labels))
}

// debugBarName is the name of a button in its tooltip: the menu's name of
// its command, which may be longer than the label.
func (s *state) debugBarName(it dbgItem) string {
	if it.cmd == "" || it.keep {
		return it.label
	}
	return s.cmdTitle(it.cmd)
}

// debugBarTip is the tooltip of a button: its name and key.
func (s *state) debugBarTip(it dbgItem) string {
	name, keys := s.btnTip(s.dbgSpec(it, false))
	if keys != "" {
		return name + "  " + keys
	}
	return name
}

// layoutDebugBar draws the toolbar.
func (s *state) layoutDebugBar(gtx layout.Context) layout.Dimensions {
	b := &s.dbar
	width := gtx.Constraints.Max.X
	h := gtx.Dp(dbgBarDp)
	size := image.Pt(width, h)
	fill(gtx, image.Rectangle{Max: size}, tok().Raised)
	fill(gtx, image.Rect(0, 0, width, 1), tok().Border)

	items := s.debugBarItems()
	dock := dbgItem{id: "dock", icon: iconDock, cmd: ide.CmdToggleDebugDock, label: s.tr.T("dbgbar_panels"), enabled: true, on: !s.dbg.hidden, act: func() { s.disp.Do(ide.CmdToggleDebugDock) }}
	pad := gtx.Dp(8)
	gap := gtx.Dp(3)
	sepW := gtx.Dp(12)
	state := s.debugBarState()
	stateW := s.textW(gtx, state, shellTextSp)
	need := func(labels bool) int {
		n := pad + s.dbgItemW(gtx, dock, false) + pad
		for _, it := range items {
			n += s.dbgItemW(gtx, it, labels) + gap
			if it.sep {
				n += sepW
			}
		}
		return n
	}
	labels := need(true)+stateW+pad <= width
	showState := need(labels)+stateW+pad <= width

	bh := gtx.Dp(dbgBtnDp)
	y := (h - bh) / 2
	var clicked func()
	button := func(x int, it dbgItem, withLabel bool) int {
		spec := s.dbgSpec(it, withLabel)
		w := s.btnW(gtx, spec)
		r := image.Rect(x, y, x+w, y+bh)
		st := b.stateFor(it.id)
		if b.hover == it.id && !st.hover {
			// Shown by a test: the tooltip at once.
			st.hover, st.since = true, gtx.Now.Add(-tipDelay)
		}
		if s.btn(gtx, st, r, spec) {
			clicked = it.act
		}
		return x + w
	}

	right := width - pad - s.dbgItemW(gtx, dock, false)
	x := pad
	for _, it := range items {
		sw := 0
		if it.sep {
			sw = sepW
		}
		if x+sw+s.dbgItemW(gtx, it, labels) > right-gap {
			break // a very narrow window: the dock button stays reachable
		}
		if it.sep {
			fill(gtx, image.Rect(x+sepW/2-gap, y+gtx.Dp(3), x+sepW/2-gap+1, y+bh-gtx.Dp(3)), tok().Border)
			x += sepW
		}
		x = button(x, it, labels) + gap
	}
	button(right, dock, false)
	if showState {
		s.drawText(gtx, image.Pt(right-pad-stateW, s.vcenter(gtx, shellTextSp, h)), state, shellTextSp, tok().TextSecondary, 0)
	}
	if clicked != nil {
		clicked()
		gtx.Execute(op.InvalidateCmd{})
	}
	return layout.Dimensions{Size: size}
}

// dbgIconColor is the colour of a button's icon: the run and stop buttons
// and the target arrows have their own colours while they can act; zero
// for the label's colour.
func (s *state) dbgIconColor(it dbgItem) color.NRGBA {
	switch {
	case it.icon == iconCPU:
		return tok().Editor.Caret
	case it.icon == iconDrive:
		return tok().Editor.DriveArrow
	case !it.enabled || it.on:
		return color.NRGBA{}
	case it.icon == iconContinue:
		return tok().OK
	case it.icon == iconStop:
		return tok().Error
	}
	return color.NRGBA{}
}

// debugBarState is the short state at the right of the toolbar.
func (s *state) debugBarState() string {
	ds := s.dbgStatus
	switch {
	case ds.Measure.Running:
		return s.tr.T("dbgbar_state_measuring")
	case ds.State == debugger.Running:
		return s.tr.T("dbgbar_state_running")
	case ds.Stopped() && ds.Stop != nil && ds.Stop.HasDrive:
		return s.tr.TF("dbgbar_state_stopped_drive", map[string]any{"Unit": debugger.DriveUnit(ds.Stop.Space), "PC": hex4(ds.Stop.Drive.PC)})
	case ds.Stopped() && ds.Stop != nil:
		return s.tr.TF("dbgbar_state_stopped", map[string]any{"PC": hex4(ds.Stop.PC)})
	case ds.Stopped():
		return s.tr.T("dbgbar_state_stopped_plain")
	}
	return ""
}
