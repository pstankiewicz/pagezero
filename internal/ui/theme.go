package ui

import (
	"pagezero/internal/ide"
	"pagezero/internal/settings"
	"pagezero/internal/theme"
	"pagezero/internal/ui/appearance"
	"pagezero/internal/ui/motion"
)

// tok returns the design tokens of the active theme. Read it where a
// colour is drawn: a theme switch then shows on the next frame.
func tok() *theme.Theme { return theme.Active() }

// applyTheme makes the theme with the ID the window's theme (the default
// for an empty or unknown ID) and, when save is set, writes it to
// "[ui] theme" in the settings file. The switch is live: the open editors
// take the new colours and the next frame draws everything with them.
func (s *state) applyTheme(id string, save bool) {
	s.themeSystem = id == "" || id == theme.SystemID
	t := theme.Resolve(id)
	if s.themeSystem {
		t = systemTheme()
		id = theme.SystemID
	}
	s.themeCommitted, s.themePreview = t, ""
	changed := theme.Use(t)
	s.styleTheme()
	// Before the first frame the window draws the theme anyway.
	if changed && s.wake != nil && s.drawn {
		s.wake()
	}
	if !save || s.cfg == nil {
		return // without a config folder nothing is written (tests)
	}
	path := s.cfg.SettingsPath()
	s.saveSetting(func(x *settings.Settings) { x.UI.Theme = id },
		func() error { return settings.SetUITheme(path, id) }, nil,
		func(error) { s.langSig = s.settingsSig() }) // our own write is not an edit by hand
}

// systemTheme is the theme for the system's look: PageZero Light for a
// light system, PageZero Dark for a dark one and where it cannot be told.
func systemTheme() *theme.Theme {
	if dark, ok := systemDark(); ok && !dark {
		return theme.ByID("pagezero-light")
	}
	return theme.Default()
}

// systemDark asks the system whether it is set to a dark look (tests
// replace it).
var systemDark = appearance.Dark

// themeSync follows a change of the system's look while the theme is
// "follow the system" (the window calls it when it gets the focus).
func (s *state) themeSync() {
	if !s.themeSystem {
		return
	}
	if t := systemTheme(); t != tok() {
		s.themeCommitted = t
		theme.Use(t)
		s.styleTheme()
		if s.wake != nil {
			s.wake()
		}
	}
}

// appearanceItems is the View > Appearance menu: theme and fonts. The
// language is two items of the View menu itself.
func (s *state) appearanceItems() []menuItem {
	out := []menuItem{{cmd: ide.CmdThemeSystem}}
	out = append(out, s.themeItems()...)
	return append(out, menuItem{sep: true}, menuItem{cmd: ide.CmdViewPixelFont}, menuItem{cmd: ide.CmdViewPetsciiGlyphs})
}

// styleTheme gives the material theme and every editor view the colours
// of the active theme.
func (s *state) styleTheme() {
	t := tok()
	if s.th != nil {
		s.th.Palette.Bg = t.Chrome
		s.th.Palette.Fg = t.Text
		s.th.Palette.ContrastBg = t.AccentFill
		s.th.Palette.ContrastFg = t.OnAccent
	}
	s.restyleEditors()
}

// themeOf returns the theme a theme command switches to, or nil.
func themeOf(c ide.Command) *theme.Theme {
	for _, tc := range ide.ThemeCommands {
		if tc.Cmd == c {
			return theme.ByID(tc.ThemeID)
		}
	}
	return nil
}

// themeCmds is the menu of the themes.
func (s *state) themeItems() []menuItem {
	out := make([]menuItem, 0, len(ide.ThemeCommands))
	for _, tc := range ide.ThemeCommands {
		out = append(out, menuItem{cmd: tc.Cmd})
	}
	return out
}

// registerThemeCommands binds the theme commands.
func (s *state) registerThemeCommands() {
	for _, tc := range ide.ThemeCommands {
		id := tc.ThemeID
		s.disp.On(tc.Cmd, func() { s.applyTheme(id, true) })
	}
	s.disp.On(ide.CmdThemeSystem, func() { s.applyTheme(theme.SystemID, true) })
}

// nextThemeID is the theme after the one with the ID, in the order of the
// settings (the first after the last): a click on the Theme row of the
// settings dialog goes through them.
func nextThemeID(id string) string {
	all := theme.All()
	if id == theme.SystemID {
		return all[0].ID
	}
	if all[len(all)-1].ID == id {
		return theme.SystemID
	}
	for i, t := range all {
		if t.ID == id {
			return all[(i+1)%len(all)].ID
		}
	}
	return all[0].ID
}

// prevThemeID is the theme before id; "follow the system" sits between the
// last theme and the first.
func prevThemeID(id string) string {
	all := theme.All()
	if id == theme.SystemID {
		return all[len(all)-1].ID
	}
	if all[0].ID == id {
		return theme.SystemID
	}
	for i, t := range all {
		if t.ID == id {
			return all[i-1].ID
		}
	}
	return all[0].ID
}

// themeName is the display name of a theme in the language of the window.
func (s *state) themeName(t *theme.Theme) string { return s.tr.T(t.NameKey) }

// applyMotion sets the Reduce motion setting (settings.MotionSystem,
// MotionReduce or MotionFull) and, with save, writes it.
func (s *state) applyMotion(mode string, save bool) {
	s.motionMode = settings.UI{ReduceMotion: mode}.Motion()
	s.motionSync()
	if !save || s.cfg == nil {
		return
	}
	path, mode := s.cfg.SettingsPath(), s.motionMode
	s.saveSetting(func(x *settings.Settings) { x.UI.ReduceMotion = mode },
		func() error { return settings.SetUIReduceMotion(path, mode) }, nil,
		func(error) { s.langSig = s.settingsSig() }) // our own write is not an edit by hand
}

// motionSync turns the transitions off or on for the setting; "system"
// asks the system again (the window calls it when it gets the focus).
func (s *state) motionSync() {
	motion.SetReduced(s.motionReduced())
}

// motionReduced reports whether the setting turns the transitions off now.
func (s *state) motionReduced() bool {
	switch s.motionMode {
	case settings.MotionReduce:
		return true
	case settings.MotionFull:
		return false
	}
	return systemReducedMotion()
}

// systemReducedMotion asks the system whether it wants less motion
// (tests replace it).
var systemReducedMotion = motion.SystemReduced

// themePreviewFrame shows the theme of the highlighted row of the theme menu
// (View > Appearance) while the pointer or the arrow keys are on it, and goes
// back to the chosen theme when the highlight leaves the themes or the menu
// closes. Choosing a row commits it (applyTheme).
func (s *state) themePreviewFrame() {
	want := s.themeUnderHighlight()
	if want == s.themePreview {
		return
	}
	s.themePreview = want
	var t *theme.Theme
	switch {
	case want == theme.SystemID:
		t = systemTheme()
	case want != "":
		t = theme.ByID(want)
	default:
		t = s.themeCommitted
	}
	if t == nil {
		return
	}
	if theme.Use(t) {
		s.styleTheme()
		if s.wake != nil {
			s.wake()
		}
	}
}

// themeUnderHighlight is the ID of the theme the open menu highlights, or "".
func (s *state) themeUnderHighlight() string {
	m := &s.menu
	if !m.active() {
		return ""
	}
	p := m.pop
	for p != nil && p.child != nil {
		p = p.child
	}
	if p == nil || p.sel < 0 || p.sel >= len(p.items) {
		return ""
	}
	c := p.items[p.sel].cmd
	if c == ide.CmdThemeSystem {
		return theme.SystemID
	}
	if t := themeOf(c); t != nil {
		return t.ID
	}
	return ""
}
