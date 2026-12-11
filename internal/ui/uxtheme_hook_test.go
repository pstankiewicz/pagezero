package ui

import "pagezero/internal/theme"

const uxDefaultTheme = "pagezero-dark"

// uxTheme switches the window of h to a theme for the screenshots of
// TestUXShots; it reports false for an unknown theme.
func uxTheme(h *harness, id string) bool {
	if theme.ByID(id) == nil {
		return false
	}
	h.s.applyTheme(id, false)
	h.t.Cleanup(func() { theme.Use(nil) })
	h.frame()
	return true
}
