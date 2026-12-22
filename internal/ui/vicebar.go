package ui

import (
	"context"
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"pagezero/internal/extools"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// The missing-VICE bar. One frame after the first, a background check looks
// for a usable VICE (the same check the Tools window makes). When there is
// none, a bar under the toolbar says so; its button installs VICE with the
// package manager (after a confirmation) or opens the Tools window on VICE.
// A Run that failed because VICE was missing waits: when a check finds VICE
// (after the user installed or located it), the Run starts again by itself.
// Closing the Tools window without VICE found cancels that waiting Run.
// The check runs once; nothing here costs anything while idle.

// viceToolID is the tool the bar is about: the VICE of the C64.
const viceToolID = "vice_c64"

// viceBar is the state of the bar.
type viceBar struct {
	started   bool
	missing   bool // the last check found no usable VICE
	dismissed bool // the user closed the bar (until the next failed Run)
	// pinned (tests only) keeps missing as a test set it: a check does not
	// change it, so a layout test sees the bar with or without VICE.
	pinned  bool
	open, x btnState
	// direct is the package manager recipe the bar's button runs; set when
	// a check finds VICE missing and a package manager is there.
	direct    extools.Recipe
	hasDirect bool
}

// viceBarShown reports whether the bar is drawn.
func (s *state) viceBarShown() bool { return s.vb.missing && !s.vb.dismissed }

// viceBarFrame starts the one startup check. It needs the user's config
// folder (the settings the check reads), so a run without one has no bar, only a toast.
func (s *state) viceBarFrame() {
	vb := &s.vb
	if vb.started || s.cfg == nil {
		return
	}
	vb.started = true
	t, ok := extools.BySetting("vice.c64")
	if !ok {
		return
	}
	x := s.xtInit()
	check, goos := x.check, x.goos
	go func() {
		env := extools.Env{Settings: s.loadSettingsFile(), GOOS: goos}
		defer func() { _ = recover() }()
		st := check(context.Background(), t, env)
		s.xtPost(func() { s.viceChecked(st) })
	}()
}

// viceChecked takes in the result of a check of VICE: it shows or hides the
// bar and starts the Run that was waiting for VICE.
func (s *state) viceChecked(st extools.State) {
	vb := &s.vb
	usable := xtUsable(st)
	if !vb.pinned {
		vb.missing = !usable
	}
	vb.hasDirect = false
	if !usable {
		if tl, ok := extools.ByID(viceToolID); ok {
			vb.direct, vb.hasDirect = s.xtDirectInstall(tl)
		}
	}
	s.xtResume(viceToolID, st)
}

// viceRunFailed notes that a Run found VICE missing: the bar shows (again)
// and the Run is repeated once VICE is there.
func (s *state) viceRunFailed() {
	vb := &s.vb
	if s.xt.missing != viceToolID {
		return
	}
	vb.missing, vb.dismissed = true, false
	if s.cfg == nil {
		// No settings folder: no check and no bar, so the failed Run says
		// why (audit 49, C49-R3).
		s.notify(notice{kind: toastWarning, key: "nocfg", text: s.tr.T("settings_no_folder_start")})
	}
	s.xtRunFailed()
}

// layoutViceBar draws the bar at the top of the current transform and
// returns its height. The text wraps to more lines when the window is too
// narrow for one, and the bar grows to hold them: nothing is cut.
func (s *state) layoutViceBar(gtx layout.Context) int {
	vb := &s.vb
	w := gtx.Constraints.Max.X
	pad := gtx.Dp(10)
	is := kit.IconSize(gtx, kit.Regular)
	bh := kit.Height(gtx, kit.Small)

	label := s.tr.T("xt_missing_link")
	if vb.hasDirect {
		label = s.tr.T("vice_bar_install")
	}
	ob := btnSpec{label: label, size: kit.Small, variant: kit.Primary, noTip: true}
	ow := s.btnW(gtx, ob)
	tx := pad + is + gtx.Dp(8)
	// The buttons sit at the right edge: the dismiss button, then the open one.
	textRight := w - pad - bh - gtx.Dp(8) - ow - gtx.Dp(8)
	textW := max(textRight-tx, 0)
	lines := []string{s.tr.T("vice_bar_text")}
	if s.textW(gtx, lines[0], shellTextSp) > textW {
		lines = s.wrapWords(gtx, lines[0], textW)
	}
	lh := s.textH(gtx, shellTextSp)
	h := max(gtx.Dp(toolbarDp), len(lines)*lh+2*gtx.Dp(6))

	fill(gtx, image.Rect(0, 0, w, h), tok().Chrome)
	fill(gtx, image.Rect(0, h-1, w, h), tok().Border)
	semOnly(gtx, image.Rect(0, 0, w, h), sem{label: s.tr.T("vice_bar_text")}) // the bar's text for a screen reader
	icons.Draw(gtx.Ops, icons.TriangleAlert, image.Rect(pad, (h-is)/2, pad+is, (h-is)/2+is), tok().Warning)

	by := (h - bh) / 2
	xb := image.Rect(w-pad-bh, by, w-pad, by+bh)
	xKey, xFocus := viceBtnKeys(gtx, &vb.x)
	if s.btn(gtx, &vb.x, xb, btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small, focused: xFocus, tip: s.tr.T("vice_bar_dismiss")}) || xKey {
		vb.dismissed = true
	}
	oKey, oFocus := viceBtnKeys(gtx, &vb.open)
	ob.focused = oFocus
	or := image.Rect(xb.Min.X-gtx.Dp(8)-ow, by, xb.Min.X-gtx.Dp(8), by+bh)
	if s.btn(gtx, &vb.open, or, ob) || oKey {
		s.viceBarAct()
	}
	top := (h - len(lines)*lh) / 2
	for i, ln := range lines {
		s.drawText(gtx, image.Pt(tx, top+i*lh+s.vcenter(gtx, shellTextSp, lh)), ln, shellTextSp, tok().Text, textW)
	}
	return h
}

// viceBtnKeys makes a button of the bar reachable by keyboard: it can take
// the focus (Tab and Shift+Tab move between the buttons and the rest of the
// window) and Enter or Space presses it. It reports a key press and whether
// the button has the focus (drawn with the focus ring).
func viceBtnKeys(gtx layout.Context, b *btnState) (pressed, focused bool) {
	fs := []event.Filter{key.FocusFilter{Target: &b.tag}}
	for _, n := range []key.Name{key.NameReturn, key.NameEnter, key.NameSpace} {
		fs = append(fs, key.Filter{Focus: &b.tag, Name: n})
	}
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		if ke, isKey := ev.(key.Event); isKey && ke.State == key.Press {
			pressed = true
		}
	}
	return pressed, gtx.Source.Focused(&b.tag)
}

// viceBarAct is the bar's button: it asks to install VICE with the package
// manager when there is one (the Tools window shows the progress), else it
// opens the Tools window on VICE.
func (s *state) viceBarAct() {
	vb := &s.vb
	s.openTools(viceToolID)
	if !vb.hasDirect {
		return
	}
	if tl, ok := extools.ByID(viceToolID); ok {
		s.xtAskInstall(tl, vb.direct)
	}
}
