package ui

import (
	"image"
	"pagezero/internal/theme"
	"pagezero/internal/ui/kit"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/settings"
)

// The settings dialog (File > Settings): the language, the theme, the VICE
// options and a row that opens the Tools window, where every external program
// is set up (cl65 included). It writes the user's settings file, one line at
// a time (package settings), never a project.

const (
	setLang = iota
	setTheme
	setMotion
	setVideo
	setWarp
	setFastGuest
	setErrHelp
	setWrap
	setRaise
	setToolsLink // opens the Tools window
)

type setRow struct {
	kind int
}

type settingsUI struct {
	open     bool
	rows     []setRow
	set      settings.Settings
	sel, top int
	keyTag   hit // the dialog's box: it takes the keys
	note     string
	focus    bool
	scrim    hit
	close    hit
	hits     []*hit // the rows
}

const setVisible = 12

func (s *state) openSettings() {
	st := &s.setd
	s.closeMenus()
	s.pal.open = false
	st.rows = nil
	st.rows = append(st.rows, setRow{kind: setLang}, setRow{kind: setTheme}, setRow{kind: setMotion}, setRow{kind: setVideo}, setRow{kind: setWarp}, setRow{kind: setFastGuest}, setRow{kind: setErrHelp}, setRow{kind: setRaise}, setRow{kind: setWrap})
	st.rows = append(st.rows, setRow{kind: setToolsLink})
	for len(st.hits) < len(st.rows) {
		st.hits = append(st.hits, new(hit))
	}
	st.open, st.focus, st.note = true, true, ""
	st.sel, st.top = 0, 0
	s.settingsReload()
}

func (s *state) closeSettings() {
	s.setd.open = false
	s.refocus()
}

// settingsReload reads the file again.
func (s *state) settingsReload() {
	s.setd.set = s.userSettings()
}

func (s *state) settingsSelect(i int) {
	st := &s.setd
	st.sel = min(max(i, 0), len(st.rows)-1)
	if st.sel < st.top {
		st.top = st.sel
	}
	if st.sel >= st.top+setVisible {
		st.top = st.sel - setVisible + 1
	}
	st.note = ""
	s.settingsReload()
}

// settingsOpenTools closes the dialog and opens the Tools window.
func (s *state) settingsOpenTools() {
	s.setd.open = false
	s.openTools("")
}

func (s *state) settingsErr(err error) {
	s.setd.note = s.tr.TF("settings_failed", map[string]any{"Err": err})
}

// settingsActivate acts on the selected row (Enter, Space): it flips the
// value, or opens the Tools window on the link.
func (s *state) settingsActivate() {
	s.settingsToggle(s.setd.sel)
}

// settingsStep changes the selected row's value (Left and Right): forward
// with dir > 0, backward with dir < 0. Rows with two values just flip.
func (s *state) settingsStep(dir int) {
	st := &s.setd
	if st.sel >= len(st.rows) {
		return
	}
	if dir < 0 {
		switch st.rows[st.sel].kind {
		case setTheme:
			cur := tok().ID
			if s.themeSystem {
				cur = theme.SystemID
			}
			s.applyTheme(prevThemeID(cur), true)
			st.note = ""
			return
		case setWrap:
			// Back is two steps forward: text, on, off.
			m := wrapModeNext(wrapModeNext(wrapModeOf(st.set.Editor.WordWrap)))
			if err := settings.SetEditorWordWrap(s.cfg.SettingsPath(), m); err != nil {
				s.settingsErr(err)
				return
			}
			s.look.wordWrap = m
			st.note = s.tr.T("settings_saved")
			st.set = s.userSettings()
			return
		case setMotion:
			prev := map[string]string{settings.MotionSystem: settings.MotionFull, settings.MotionFull: settings.MotionReduce, settings.MotionReduce: settings.MotionSystem}[s.motionMode]
			if prev == "" {
				prev = settings.MotionSystem
			}
			s.applyMotion(prev, true)
			st.note = ""
			return
		}
	}
	s.settingsToggle(st.sel)
}

// settingsToggle flips the language, the video standard or the warp option.
func (s *state) settingsToggle(i int) {
	st := &s.setd
	if i < len(st.rows) && st.rows[i].kind == setToolsLink {
		s.settingsOpenTools()
		return
	}
	if s.cfg == nil || i >= len(st.rows) {
		return
	}
	path := s.cfg.SettingsPath()
	var err error
	switch st.rows[i].kind {
	case setLang:
		tag := "en"
		if s.isPolish() == false {
			tag = "pl"
		}
		s.setUILanguage(tag, true)
		st.note = ""
		return
	case setTheme:
		cur := tok().ID
		if s.themeSystem {
			cur = theme.SystemID
		}
		s.applyTheme(nextThemeID(cur), true)
		st.note = ""
		return
	case setMotion:
		next := map[string]string{settings.MotionSystem: settings.MotionReduce, settings.MotionReduce: settings.MotionFull}[s.motionMode]
		if next == "" {
			next = settings.MotionSystem
		}
		s.applyMotion(next, true)
		st.note = ""
		return
	case setVideo:
		v := "ntsc"
		if !st.set.Emulator.NTSC() {
			err = settings.SetEmulatorVideo(path, v)
		} else {
			err = settings.SetEmulatorVideo(path, "pal")
		}
	case setWarp:
		err = settings.SetEmulatorWarp(path, !st.set.Emulator.WarpUntilStart)
	case setFastGuest:
		err = settings.SetEmulatorFastGuestBoot(path, !st.set.Emulator.FastGuestBoot)
	case setErrHelp:
		err = settings.SetDebugErrorHelp(path, !st.set.Debug.ErrorHelp)
	case setWrap:
		mode := wrapModeNext(wrapModeOf(st.set.Editor.WordWrap))
		if err = settings.SetEditorWordWrap(path, mode); err == nil {
			s.look.wordWrap = mode // new tabs follow it at once
		}
	case setRaise:
		err = settings.SetDebugRaiseOnStop(path, !st.set.Debug.RaiseOnStop)
	case setToolsLink:
		s.settingsOpenTools()
		return
	default:
		return
	}
	if err != nil {
		s.settingsErr(err)
		return
	}
	st.note = s.tr.T("settings_saved")
	st.set = s.userSettings()
}

func (s *state) settingsLabel(r setRow) string {
	switch r.kind {
	case setLang:
		return s.tr.T("settings_language")
	case setTheme:
		return s.tr.T("settings_theme")
	case setMotion:
		return s.tr.T("settings_motion")
	case setVideo:
		return s.tr.T("settings_video")
	case setWarp:
		return s.tr.T("settings_warp")
	case setFastGuest:
		return s.tr.T("settings_fast_guest")
	case setErrHelp:
		return s.tr.T("settings_error_help")
	case setWrap:
		return s.tr.T("settings_wrap")
	case setRaise:
		return s.tr.T("settings_raise_on_stop")
	case setToolsLink:
		return s.tr.T("settings_tools")
	}
	return ""
}

func (s *state) settingsValue(r setRow) string {
	st := &s.setd
	switch r.kind {
	case setLang:
		if s.isPolish() {
			return "Polski"
		}
		return "English"
	case setTheme:
		if s.themeSystem {
			return s.tr.T("theme_system")
		}
		return s.themeName(tok())
	case setMotion:
		yes := s.tr.T("settings_motion_off")
		if s.motionReduced() {
			yes = s.tr.T("settings_motion_on")
		}
		if s.motionMode == settings.MotionSystem {
			return s.tr.TF("settings_motion_system", map[string]any{"State": yes})
		}
		return yes
	case setVideo:
		if st.set.Emulator.NTSC() {
			return "NTSC"
		}
		return "PAL"
	case setWarp:
		if st.set.Emulator.WarpUntilStart {
			return s.tr.T("settings_on")
		}
		return s.tr.T("settings_off")
	case setFastGuest:
		if st.set.Emulator.FastGuestBoot {
			return s.tr.T("settings_on")
		}
		return s.tr.T("settings_off")
	case setErrHelp:
		if st.set.Debug.ErrorHelp {
			return s.tr.T("settings_on")
		}
		return s.tr.T("settings_off")
	case setWrap:
		switch wrapModeOf(st.set.Editor.WordWrap) {
		case "on":
			return s.tr.T("settings_wrap_on")
		case "off":
			return s.tr.T("settings_wrap_off")
		}
		return s.tr.T("settings_wrap_text")
	case setRaise:
		if st.set.Debug.RaiseOnStop {
			return s.tr.T("settings_on")
		}
		return s.tr.T("settings_off")
	case setToolsLink:
		return s.tr.T("settings_tools_value")
	}
	return ""
}

func (s *state) layoutSettings(gtx layout.Context) {
	st := &s.setd
	if !st.open {
		return
	}
	win := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: win}, tok().Scrim)
	_ = area(gtx, &st.scrim, image.Rectangle{Max: win}, pointer.Press, pointer.CursorDefault)

	// The router knows the tag only after the frame that registered its
	// filters, so the request is repeated until the focus is there.
	if st.focus {
		if gtx.Source.Focused(&st.keyTag) {
			st.focus = false
		} else {
			gtx.Execute(key.FocusCmd{Tag: &st.keyTag})
		}
	}
	fs := []event.Filter{key.FocusFilter{Target: &st.keyTag}}
	for _, n := range []key.Name{key.NameEscape, key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow, key.NameReturn, key.NameEnter, key.NameSpace} {
		fs = append(fs, key.Filter{Focus: &st.keyTag, Name: n})
	}
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case key.NameEscape:
			s.closeSettings()
			return
		case key.NameUpArrow:
			s.settingsSelect(st.sel - 1)
		case key.NameDownArrow:
			s.settingsSelect(st.sel + 1)
		case key.NameLeftArrow:
			s.settingsStep(-1)
		case key.NameRightArrow:
			s.settingsStep(1)
		case key.NameReturn, key.NameEnter, key.NameSpace:
			s.settingsActivate()
		}
	}

	titleSp, bodySp := unit.Sp(14), unit.Sp(13)
	pad, gap := gtx.Dp(16), gtx.Dp(8)
	rowH, btnH := gtx.Dp(22), gtx.Dp(28)
	boxW := min(gtx.Dp(680), win.X-2*gtx.Dp(20))
	innerW := boxW - 2*pad
	rows := min(len(st.rows), setVisible)
	boxH := pad + s.textH(gtx, titleSp) + gap + rows*rowH + gap + s.textH(gtx, bodySp) + gap + btnH + pad
	top := max((win.Y-boxH)/4, 0)
	box := image.Rect((win.X-boxW)/2, top, (win.X+boxW)/2, top+boxH)
	// The wheel scrolls the rows, over the box and over a row.
	wheel := func(pe pointer.Event) {
		step := int(pe.Scroll.Y) / max(rowH, 1)
		if step == 0 && pe.Scroll.Y != 0 {
			step = int(sign(pe.Scroll.Y))
		}
		st.top = min(max(st.top+step, 0), max(len(st.rows)-setVisible, 0))
	}
	for _, pe := range areaS(gtx, &st.keyTag, box, pointer.Press|pointer.Scroll, pointer.CursorDefault, s.dlgSem(s.tr.T("settings_title"))) {
		if pe.Kind == pointer.Scroll {
			wheel(pe)
		}
	}
	kit.Card(gtx.Ops, gtx, box)

	x0 := box.Min.X + pad
	y := box.Min.Y + pad
	s.drawText(gtx, image.Pt(x0, y), s.tr.T("settings_title"), titleSp, tok().Text, innerW)
	y += s.textH(gtx, titleSp) + gap

	// The labels' column fits the longest label, up to two fifths of the box.
	labelW := gtx.Dp(110)
	for _, r := range st.rows {
		labelW = max(labelW, s.textW(gtx, s.settingsLabel(r), bodySp)+gtx.Dp(4))
	}
	labelW = min(labelW, innerW*3/5)
	for n := 0; n < rows; n++ {
		i := st.top + n
		if i >= len(st.rows) {
			break
		}
		r := st.rows[i]
		rr := image.Rect(box.Min.X+gtx.Dp(2), y, box.Max.X-gtx.Dp(2), y+rowH)
		if i == st.sel {
			kit.FillRRect(gtx.Ops, rr, gtx.Dp(4), tok().Selection)
		}
		right := box.Max.X - pad
		for _, pe := range areaS(gtx, st.hits[i], image.Rect(rr.Min.X, y, right, y+rowH), pointer.Press|pointer.Scroll, pointer.CursorPointer,
			sem{role: roleButton, label: s.settingsLabel(r), desc: s.settingsValue(r), selected: i == st.sel}) {
			if pe.Kind == pointer.Scroll {
				wheel(pe)
			}
			if pe.Kind == pointer.Press {
				// A click selects; a click on the selected row acts on it.
				if i == st.sel {
					s.settingsToggle(i)
				} else {
					s.settingsSelect(i)
				}
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		ty := y + s.vcenter(gtx, bodySp, rowH)
		s.drawText(gtx, image.Pt(x0, ty), s.settingsLabel(r), bodySp, tok().Text, labelW)
		s.drawText(gtx, image.Pt(x0+labelW+gap, ty), s.settingsValue(r), bodySp, tok().TextSecondary, right-(x0+labelW+gap))
		y += rowH
	}
	y += gap

	if st.note != "" {
		s.drawText(gtx, image.Pt(x0, y), st.note, bodySp, tok().TextSecondary, innerW)
	}
	y += s.textH(gtx, bodySp) + gap

	cl := s.tr.T("btn_close")
	cw := s.textW(gtx, cl, bodySp) + 2*gtx.Dp(14)
	cr := image.Rect(box.Max.X-pad-cw, y, box.Max.X-pad, y+btnH)
	if s.btn(gtx, s.btnFor(&st.close), cr, btnSpec{label: cl, textSp: bodySp, noTip: true}) {
		s.closeSettings()
		return
	}
}

func (s *state) isPolish() bool {
	b, _ := s.tr.Language().Base()
	return b.String() == "pl"
}
