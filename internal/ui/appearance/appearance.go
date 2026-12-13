// Package appearance reads whether the system is set to a dark or a light
// look, so the window can follow it.
package appearance

// Parse reads the value of the GNOME key org.gnome.desktop.interface
// color-scheme as printed by gsettings ('prefer-dark', 'prefer-light',
// 'default'). "default" means the system has no preference and is reported
// as light. ok is false for anything else.
func Parse(out string) (dark, ok bool) {
	if len(out) > 64 {
		return false, false
	}
	switch trimQuotes(out) {
	case "prefer-dark":
		return true, true
	case "prefer-light", "default":
		return false, true
	}
	return false, false
}

func trimQuotes(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\'' || s[0] == '"') {
		s = s[1:]
	}
	for len(s) > 0 {
		c := s[len(s)-1]
		if c != ' ' && c != '\'' && c != '"' && c != '\n' && c != '\r' && c != '\t' {
			break
		}
		s = s[:len(s)-1]
	}
	return s
}
