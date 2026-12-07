//go:build !windows && !(darwin && cgo)

package i18n

// systemLanguage has no OS lookup here. Linux sessions set LANG; macOS is
// handled in detect_darwin.go.
func systemLanguage() string { return "" }
