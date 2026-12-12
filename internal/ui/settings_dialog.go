package ui

import (
	"image"
	"pagezero/internal/theme"
	"pagezero/internal/ui/kit"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/settings"
)

// The settings dialog (File > Settings): the language, the theme, the VICE
// options and a row that opens the Tools window, where the external programs
// are set up. It writes the user's settings file, one line at a time
// (package settings), never a project. The one program the Tools window has
// no row for (cl65) keeps its row here, with a Detect button that runs the
// same search as a build does.

const (
	setTool = iota
	setLang
	setTheme
	setMotion
	setVideo
	setWarp
	setFastGuest
	setErrHelp
	setToolsLink // opens the Tools window
)

type setRow struct {
	kind int
	id   string // the tool ID (settings.ToolKeys)
}

type settingsUI struct {
	open     bool
	rows     []setRow
	set      settings.Settings
	sel, top int
	ed       widget.Editor
	note     string
	focus    bool
	scrim    hit
	box      hit
	save     hit
	close    hit
	hits     []*hit // the rows
	detect   []*hit // the Detect buttons
}

const setVisible = 12

// settingsOwnsTool says whether the program has a row in the settings dialog:
// the Tools window has the others (it finds, checks, installs and locates
// them), so they are not listed twice.
func settingsOwnsTool(id string) bool { return id == "cl65" }

func (s *state) openSettings() {
	st := &s.setd
	s.closeMenus()
	s.pal.open = false
	st.rows = nil
	st.rows = append(st.rows, setRow{kind: setLang}, setRow{kind: setTheme}, setRow{kind: setMotion}, setRow{kind: setVideo}, setRow{kind: setWarp}, setRow{kind: setFastGuest}, setRow{kind: setErrHelp})
	st.rows = append(st.rows, setRow{kind: setToolsLink})
	for _, k := range settings.ToolKeys {
		if settingsOwnsTool(k.ID) {
			st.rows = append(st.rows, setRow{kind: setTool, id: k.ID})
		}
	}
	for len(st.hits) < len(st.rows) {
		st.hits = append(st.hits, new(hit))
		st.detect = append(st.detect, new(hit))
	}
	st.ed.SingleLine, st.ed.Submit = true, true
	st.open, st.focus, st.note = true, true, ""
	st.sel, st.top = 0, 0
	s.settingsReload()
}

func (s *state) closeSettings() {
	s.setd.open = false
	s.refocus()
}

// settingsReload reads the file again and puts the selected value in the
// field.
func (s *state) settingsReload() {
	st := &s.setd
	st.set = s.userSettings()
	st.ed.SetText("")
	if st.sel < len(st.rows) && st.rows[st.sel].kind == setTool {
		st.ed.SetText(st.set.Tool(st.rows[st.sel].id))
	}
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

// settingsSave writes the text of the field to the selected program row.
func (s *state) settingsSave() {
	st := &s.setd
	if st.sel < len(st.rows) && st.rows[st.sel].kind == setToolsLink {
		s.settingsOpenTools()
		return
	}
	if s.cfg == nil || st.sel >= len(st.rows) || st.rows[st.sel].kind != setTool {
		return
	}
	id := st.rows[st.sel].id
	if err := settings.SetTool(s.cfg.SettingsPath(), id, strings.TrimSpace(st.ed.Text())); err != nil {
		s.settingsErr(err)
		return
	}
	st.note = s.tr.T("settings_saved")
	st.set = s.userSettings()
	s.reloadTrust()
}

// settingsDetect looks for the program of row i and, when found, saves it.
func (s *state) settingsDetect(i int) {
	st := &s.setd
	if s.cfg == nil || i >= len(st.rows) || st.rows[i].kind != setTool {
		return
	}
	st.sel = i
	id := st.rows[i].id
	p, err := settings.Detect(id)
	if err != nil {
		st.note = s.tr.TF("settings_not_found", map[string]any{"Name": id})
		return
	}
	if err := settings.SetTool(s.cfg.SettingsPath(), id, p); err != nil {
		s.settingsErr(err)
		return
	}
	s.settingsReload()
	st.note = s.tr.TF("settings_found", map[string]any{"Path": p})
}

// settingsToggle flips the language, the video standard or the warp option.
func (s *state) settingsToggle(i int) {
	st := &s.setd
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
	case setToolsLink:
		return s.tr.T("settings_tools")
	case setTool:
		switch r.id {
		case "vice":
			return s.tr.T("settings_vice_c64")
		case "vice_vic20":
			return s.tr.T("settings_vice_vic20")
		case "vice_plus4":
			return s.tr.T("settings_vice_plus4")
		case "vice_c128":
			return s.tr.T("settings_vice_c128")
		case "vice_x16":
			return s.tr.T("settings_vice_x16")
		case "vice_mega65":
			return s.tr.T("settings_vice_mega65")
		case "cl65":
			return s.tr.T("settings_cl65")
		}
	}
	return r.id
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
	case setToolsLink:
		return s.tr.T("settings_tools_value")
	}
	if v := st.set.Tool(r.id); v != "" {
		return v
	}
	return s.tr.T("settings_from_path")
}

func (s *state) layoutSettings(gtx layout.Context) {
	st := &s.setd
	if !st.open {
		return
	}
	win := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: win}, tok().Scrim)
	_ = area(gtx, &st.scrim, image.Rectangle{Max: win}, pointer.Press, pointer.CursorDefault)

	if st.focus {
		st.focus = false
		gtx.Execute(key.FocusCmd{Tag: &st.ed})
	}
	var fs []event.Filter
	for _, n := range []key.Name{key.NameEscape, key.NameUpArrow, key.NameDownArrow} {
		fs = append(fs, key.Filter{Focus: &st.ed, Name: n})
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
		}
	}
	for {
		ev, ok := st.ed.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			s.settingsSave()
		}
	}

	titleSp, bodySp := unit.Sp(14), unit.Sp(13)
	pad, gap := gtx.Dp(16), gtx.Dp(8)
	rowH, fieldH, btnH := gtx.Dp(22), gtx.Dp(26), gtx.Dp(28)
	boxW := min(gtx.Dp(680), win.X-2*gtx.Dp(20))
	innerW := boxW - 2*pad
	rows := min(len(st.rows), setVisible)
	boxH := pad + s.textH(gtx, titleSp) + gap + rows*rowH + gap + fieldH + gap + s.textH(gtx, bodySp) + gap + btnH + pad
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
	for _, pe := range areaS(gtx, &st.box, box, pointer.Press|pointer.Scroll, pointer.CursorDefault, s.dlgSem(s.tr.T("settings_title"))) {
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
	labelW = min(labelW, innerW*2/5)
	detLabel := s.tr.T("settings_detect")
	detW := s.textW(gtx, detLabel, bodySp) + 2*gtx.Dp(10)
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
		if r.kind == setTool {
			dr := image.Rect(right-detW, y+1, right, y+rowH-1)
			if s.btn(gtx, s.btnFor(st.detect[i]), dr, btnSpec{label: detLabel, size: kit.Small, textSp: bodySp, tip: detLabel + " " + s.settingsLabel(r)}) {
				s.settingsDetect(i)
			}
			right = dr.Min.X - gap
		}
		for _, pe := range areaS(gtx, st.hits[i], image.Rect(rr.Min.X, y, right, y+rowH), pointer.Press|pointer.Scroll, pointer.CursorPointer,
			sem{role: roleButton, label: s.settingsLabel(r), desc: s.settingsValue(r), selected: i == st.sel}) {
			if pe.Kind == pointer.Scroll {
				wheel(pe)
			}
			if pe.Kind == pointer.Press {
				s.settingsSelect(i)
				if r.kind != setTool {
					s.settingsToggle(i)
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

	// The field of the selected program.
	in := image.Rect(x0, y, box.Max.X-pad, y+fieldH)
	kit.FillRRect(gtx.Ops, in, gtx.Dp(4), tok().Focus)
	kit.FillRRect(gtx.Ops, in.Inset(1), gtx.Dp(3), tok().Base)
	func() {
		defer op.Offset(in.Min.Add(image.Pt(gtx.Dp(6), gtx.Dp(3)))).Push(gtx.Ops).Pop()
		g := gtx
		g.Constraints = layout.Exact(in.Size().Sub(image.Pt(gtx.Dp(12), gtx.Dp(6))))
		if st.sel < len(st.rows) {
			st.ed.SemanticLabel = s.settingsLabel(st.rows[st.sel])
		}
		m := material.Editor(s.th, &st.ed, "")
		m.TextSize, m.Color = bodySp, tok().Text
		m.Layout(g)
	}()
	y += fieldH + gap
	if st.note != "" {
		s.drawText(gtx, image.Pt(x0, y), st.note, bodySp, tok().TextSecondary, innerW)
	}
	y += s.textH(gtx, bodySp) + gap

	sl, cl := s.tr.T("settings_save"), s.tr.T("btn_close")
	sw := s.textW(gtx, sl, bodySp) + 2*gtx.Dp(14)
	cw := s.textW(gtx, cl, bodySp) + 2*gtx.Dp(14)
	cr := image.Rect(box.Max.X-pad-cw, y, box.Max.X-pad, y+btnH)
	sr := image.Rect(cr.Min.X-gap-sw, y, cr.Min.X-gap, y+btnH)
	if s.btn(gtx, s.btnFor(&st.save), sr, btnSpec{label: sl, textSp: bodySp, variant: kit.Primary, noTip: true}) {
		s.settingsSave()
	}
	if s.btn(gtx, s.btnFor(&st.close), cr, btnSpec{label: cl, textSp: bodySp, noTip: true}) {
		s.closeSettings()
		return
	}
}

func (s *state) isPolish() bool {
	b, _ := s.tr.Language().Base()
	return b.String() == "pl"
}
