//go:build !darwin

package extools

// HasQuarantine reports whether this OS marks downloads (macOS only).
const HasQuarantine = false

// MarkQuarantine does nothing outside macOS.
func MarkQuarantine(dir string) error { return nil }

// ClearQuarantine does nothing outside macOS.
func ClearQuarantine(dir string) error { return nil }

// Quarantined is always false outside macOS.
func Quarantined(p string) bool { return false }
