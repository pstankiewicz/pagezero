package ui

import "strings"

// Soft word wrap: each tab has its own, and the session keeps it. A new
// view starts with the [editor] word_wrap setting: "text" (the default)
// wraps plain text and Markdown files and leaves code to the sideways
// scroll, "on" wraps every file and "off" none.

// wrapDefault says whether a new view of a file in language lang wraps.
func (s *state) wrapDefault(lang string) bool {
	switch strings.ToLower(strings.TrimSpace(s.look.wordWrap)) {
	case "on", "all", "true":
		return true
	case "off", "none", "false":
		return false
	}
	return lang == "text"
}

// toggleWrap turns word wrap on or off in the focused text tab.
func (s *state) toggleWrap() {
	t := s.fgroup().cur()
	if t == nil || t.od == nil || t.ed == nil {
		return
	}
	t.ed.SetWrap(!t.ed.Wrap())
	s.focus = true
	s.touch()
}
