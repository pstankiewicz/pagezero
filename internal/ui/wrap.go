package ui

import "strings"

// Soft word wrap: each tab has its own, and the session keeps it. A new
// view starts with the [editor] word_wrap setting: "text" (the default)
// wraps plain text and Markdown files and leaves code to the sideways
// scroll, "on" wraps every file and "off" none.

// wrapModeOf normalises the [editor] word_wrap value to "text", "on" or
// "off" (the spellings wrapDefault accepts; anything else is "text").
func wrapModeOf(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "on", "all", "true":
		return "on"
	case "off", "none", "false":
		return "off"
	}
	return "text"
}

// wrapModeNext is the mode after m in the Settings row: text, on, off.
func wrapModeNext(m string) string {
	switch m {
	case "text":
		return "on"
	case "on":
		return "off"
	}
	return "text"
}

// wrapDefault says whether a new view of a file in language lang wraps.
func (s *state) wrapDefault(lang string) bool {
	switch wrapModeOf(s.look.wordWrap) {
	case "on":
		return true
	case "off":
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
