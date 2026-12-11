package ui

import (
	"pagezero/internal/ide"
	"pagezero/internal/settings"
	"pagezero/internal/theme"
)

// tok returns the design tokens of the active theme. Read it where a
// colour is drawn: a theme switch then shows on the next frame.
func tok() *theme.Theme { return theme.Active() }

// applyTheme makes the theme with the ID the window's theme (the default
// for an empty or unknown ID) and, when save is set, writes it to
// "[ui] theme" in the settings file. The switch is live: the open editors
// take the new colours and the next frame draws everything with them.
func (s *state) applyTheme(id string, save bool) {
	t := theme.Resolve(id)
	changed := theme.Use(t)
	s.styleTheme()
	if changed && s.wake != nil {
		s.wake()
	}
	if !save || s.cfg == nil {
		return // without a config folder nothing is written (tests)
	}
	if err := settings.SetUITheme(s.cfg.SettingsPath(), t.ID); err != nil {
		s.status = s.tr.TF("error_settings", map[string]any{"Err": err})
	}
	s.langSig = s.settingsSig()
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
}

// nextThemeID is the theme after the one with the ID, in the order of the
// settings (the first after the last): a click on the Theme row of the
// settings dialog goes through them.
func nextThemeID(id string) string {
	all := theme.All()
	for i, t := range all {
		if t.ID == id {
			return all[(i+1)%len(all)].ID
		}
	}
	return all[0].ID
}

// themeName is the display name of a theme in the language of the window.
func (s *state) themeName(t *theme.Theme) string { return s.tr.T(t.NameKey) }
