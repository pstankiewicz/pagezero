package ui

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"pagezero/internal/debugger"
	"pagezero/internal/editor/view"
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

// dbgIcon is the picture of a toolbar button.
type dbgIcon int

const (
	iconContinue dbgIcon = iota
	iconPause
	iconStop
	iconStepInto
	iconStepOver
	iconStepOut
	iconRunToCursor
	iconStepBack
	iconStepBackOver
	iconRunBack
	iconDock
	iconCPU   // an arrow in the colour of the computer's position
	iconDrive // an arrow in the colour of a drive's position
)

// dbgItem is a button of the toolbar.
type dbgItem struct {
	id      string
	icon    dbgIcon
	cmd     ide.Command // its key is shown in the tooltip ("" for none)
	label   string
	enabled bool
	on      bool // the selected target, or the dock when it is shown
	sep     bool // a separator before it
	keep    bool // keeps its label in a narrow window
	act     func()
}

// debugBarUI is the toolbar's state: the pointer areas of its buttons and
// the button under the pointer.
type debugBarUI struct {
	hits  map[string]*hit
	hover string
}

func (b *debugBarUI) hitFor(id string) *hit {
	if b.hits == nil {
		b.hits = map[string]*hit{}
	}
	h := b.hits[id]
	if h == nil {
		h = new(hit)
		b.hits[id] = h
	}
	return h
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

// dbgItemW is the width of a button, with or without its label.
func (s *state) dbgItemW(gtx layout.Context, it dbgItem, labels bool) int {
	pad := gtx.Dp(6)
	w := pad + gtx.Dp(dbgIconDp) + pad
	if labels || it.keep {
		w += s.textW(gtx, it.label, shellTextSp) + gtx.Dp(4)
	}
	return w
}

// debugBarTip is the tooltip of a button: its name and key.
func (s *state) debugBarTip(it dbgItem) string {
	if it.cmd == "" {
		return it.label
	}
	name := it.label
	if !it.keep {
		name = s.cmdTitle(it.cmd) // the menu's name, which may be longer
	}
	if k := s.shortcut(it.cmd); k != "" {
		return name + "  " + k
	}
	return name
}

// layoutDebugBar draws the toolbar.
func (s *state) layoutDebugBar(gtx layout.Context) layout.Dimensions {
	b := &s.dbar
	width := gtx.Constraints.Max.X
	h := gtx.Dp(dbgBarDp)
	size := image.Pt(width, h)
	fill(gtx, image.Rectangle{Max: size}, colTabIdle)
	fill(gtx, image.Rect(0, 0, width, 1), colBorder)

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

	y := (h - gtx.Dp(dbgBtnDp)) / 2
	bh := gtx.Dp(dbgBtnDp)
	var clicked func()
	var tip string
	var tipAt image.Rectangle
	button := func(x int, it dbgItem, withLabel bool) int {
		w := s.dbgItemW(gtx, it, withLabel)
		r := image.Rect(x, y, x+w, y+bh)
		cur := pointer.CursorDefault
		if it.enabled {
			cur = pointer.CursorPointer
		}
		for _, pe := range areaS(gtx, b.hitFor(it.id), r, pointer.Press|pointer.Enter|pointer.Leave, cur, sem{role: roleButton, label: s.debugBarTip(it), disabled: !it.enabled, selected: it.on}) {
			switch pe.Kind {
			case pointer.Enter:
				b.hover = it.id
			case pointer.Leave:
				if b.hover == it.id {
					b.hover = ""
				}
			case pointer.Press:
				if it.enabled && pe.Buttons == pointer.ButtonPrimary {
					clicked = it.act
				}
			}
		}
		look := btnNormal
		switch {
		case !it.enabled && it.on:
			look = btnPrimary // the current target while the program runs
		case !it.enabled:
			look = btnOff
		case it.on:
			look = btnPrimary
		}
		hover := it.enabled && b.hover == it.id
		fg := paintButton(gtx, r, look, hover)
		ic := gtx.Dp(dbgIconDp)
		box := image.Rect(r.Min.X+gtx.Dp(6), r.Min.Y+(bh-ic)/2, r.Min.X+gtx.Dp(6)+ic, r.Min.Y+(bh-ic)/2+ic)
		drawDbgIcon(gtx, box, it.icon, s.dbgIconColor(it, fg))
		if withLabel || it.keep {
			s.drawText(gtx, image.Pt(box.Max.X+gtx.Dp(4), r.Min.Y+s.vcenter(gtx, shellTextSp, bh)), it.label, shellTextSp, fg, 0)
		}
		if b.hover == it.id {
			tip, tipAt = s.debugBarTip(it), r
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
			fill(gtx, image.Rect(x+sepW/2-gap, y+gtx.Dp(3), x+sepW/2-gap+1, y+bh-gtx.Dp(3)), colBorder)
			x += sepW
		}
		x = button(x, it, labels) + gap
	}
	button(right, dock, false)
	if showState {
		s.drawText(gtx, image.Pt(right-pad-stateW, s.vcenter(gtx, shellTextSp, h)), state, shellTextSp, colDim, 0)
	}
	if tip != "" {
		s.drawDebugBarTip(gtx, tip, tipAt, width)
	}
	if clicked != nil {
		clicked()
		gtx.Execute(op.InvalidateCmd{})
	}
	return layout.Dimensions{Size: size}
}

// dbgIconColor is the colour of a button's icon: the run and stop buttons
// and the target arrows have their own colours while they can act.
func (s *state) dbgIconColor(it dbgItem, fg color.NRGBA) color.NRGBA {
	switch {
	case it.icon == iconCPU:
		return view.DefaultStyle.Caret
	case it.icon == iconDrive:
		return view.DefaultStyle.DriveArrow
	case !it.enabled:
		return fg
	case it.icon == iconContinue:
		return view.DefaultStyle.ChangeAdded
	case it.icon == iconStop:
		return view.DefaultStyle.Breakpoint
	}
	return fg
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

// drawDebugBarTip draws a tooltip above the button at r, over the editor.
func (s *state) drawDebugBarTip(gtx layout.Context, tip string, r image.Rectangle, width int) {
	pad := gtx.Dp(6)
	w := s.textW(gtx, tip, shellTextSp) + 2*pad
	th := s.textH(gtx, shellTextSp) + gtx.Dp(6)
	x := min(max(r.Min.X, 0), max(width-w, 0))
	box := image.Rect(x, -th-gtx.Dp(2), x+w, -gtx.Dp(2))
	fill(gtx, box, colPopup)
	outline(gtx, box, colBorder)
	s.drawText(gtx, image.Pt(box.Min.X+pad, box.Min.Y+gtx.Dp(3)), tip, shellTextSp, colText, 0)
}

// drawDbgIcon draws an icon in the square r.
func drawDbgIcon(gtx layout.Context, r image.Rectangle, icon dbgIcon, c color.NRGBA) {
	x0, y0 := float32(r.Min.X), float32(r.Min.Y)
	u := float32(r.Dx())
	pt := func(x, y float32) f32.Point { return f32.Pt(x0+x*u, y0+y*u) }
	poly := func(ps ...f32.Point) {
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(ps[0])
		for _, q := range ps[1:] {
			p.LineTo(q)
		}
		p.Close()
		paint.FillShape(gtx.Ops, c, clip.Outline{Path: p.End()}.Op())
	}
	rect := func(ax, ay, bx, by float32) { poly(pt(ax, ay), pt(bx, ay), pt(bx, by), pt(ax, by)) }
	sw := max(float32(gtx.Dp(1.6)), 1)
	line := func(ax, ay, bx, by float32) {
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(pt(ax, ay))
		p.LineTo(pt(bx, by))
		paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: sw}.Op())
	}
	arc := func(ax, ay, cx, cy, bx, by float32) {
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(pt(ax, ay))
		p.QuadTo(pt(cx, cy), pt(bx, by))
		paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: sw}.Op())
	}
	dot := func(x, y float32) { rect(x-0.11, y-0.11, x+0.11, y+0.11) }
	switch icon {
	case iconContinue:
		poly(pt(0.22, 0.12), pt(0.86, 0.5), pt(0.22, 0.88))
	case iconPause:
		rect(0.22, 0.15, 0.42, 0.85)
		rect(0.58, 0.15, 0.78, 0.85)
	case iconStop:
		rect(0.2, 0.2, 0.8, 0.8)
	case iconStepInto:
		line(0.5, 0.04, 0.5, 0.5)
		poly(pt(0.26, 0.42), pt(0.74, 0.42), pt(0.5, 0.68))
		dot(0.5, 0.86)
	case iconStepOut:
		line(0.5, 0.66, 0.5, 0.22)
		poly(pt(0.26, 0.3), pt(0.74, 0.3), pt(0.5, 0.04))
		dot(0.5, 0.86)
	case iconStepOver:
		arc(0.12, 0.62, 0.5, -0.2, 0.84, 0.46)
		poly(pt(0.66, 0.44), pt(1.0, 0.44), pt(0.84, 0.7))
		dot(0.5, 0.86)
	case iconStepBackOver:
		arc(0.88, 0.62, 0.5, -0.2, 0.16, 0.46)
		poly(pt(0.0, 0.44), pt(0.34, 0.44), pt(0.16, 0.7))
		dot(0.5, 0.86)
	case iconRunToCursor:
		line(0.04, 0.5, 0.56, 0.5)
		poly(pt(0.46, 0.26), pt(0.46, 0.74), pt(0.74, 0.5))
		rect(0.8, 0.12, 0.92, 0.88)
	case iconStepBack:
		rect(0.12, 0.18, 0.24, 0.82)
		poly(pt(0.86, 0.18), pt(0.86, 0.82), pt(0.3, 0.5))
	case iconRunBack:
		poly(pt(0.52, 0.18), pt(0.52, 0.82), pt(0.06, 0.5))
		poly(pt(0.96, 0.18), pt(0.96, 0.82), pt(0.5, 0.5))
	case iconDock:
		outline(gtx, image.Rect(r.Min.X, r.Min.Y+r.Dy()/8, r.Max.X, r.Max.Y-r.Dy()/8), c)
		rect(0, 0.55, 1, 0.875)
	case iconCPU, iconDrive:
		poly(pt(0.25, 0.2), pt(0.8, 0.5), pt(0.25, 0.8))
	}
}
