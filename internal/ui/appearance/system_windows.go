//go:build windows

package appearance

import "golang.org/x/sys/windows/registry"

// Dark reports whether apps should be dark (Windows: Settings >
// Personalization > Colors > Choose your mode). ok is false when the value
// is missing (older Windows).
func Dark() (dark, ok bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false, false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return false, false
	}
	return v == 0, true
}
