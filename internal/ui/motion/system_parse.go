package motion

import "strings"

// maxSettingLen caps what is read from an external program or a settings
// file: longer input is not a setting.
const maxSettingLen = 1 << 16

// parseGSettingsBool reads the output of `gsettings get`: "true" or "false"
// with white space around it. Anything else is not an answer.
func parseGSettingsBool(out string) (val, ok bool) {
	if len(out) > 64 {
		return false, false
	}
	switch strings.TrimSpace(out) {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

// iniAnimations finds gtk-enable-animations in the text of a GTK settings.ini
// and reports its value. ok is false when the key is not there or its value
// is not a boolean. The last assignment wins, as in GTK.
func iniAnimations(data []byte) (enabled, ok bool) {
	if len(data) > maxSettingLen {
		data = data[:maxSettingLen]
	}
	s := string(data)
	for len(s) > 0 {
		var line string
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			line, s = s[:i], s[i+1:]
		} else {
			line, s = s, ""
		}
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || line[0] == ';' || line[0] == '[' {
			continue
		}
		k, v, found := strings.Cut(line, "=")
		if !found || strings.TrimSpace(k) != "gtk-enable-animations" {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "1":
			enabled, ok = true, true
		case "false", "0":
			enabled, ok = false, true
		}
	}
	return enabled, ok
}
