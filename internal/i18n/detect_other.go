//go:build !windows

package i18n

// systemLanguage has no OS lookup yet outside Windows. Linux sessions set
// LANG; on macOS an app started from Finder has no LANG, so it falls back
// to English until the CoreFoundation lookup is added.
func systemLanguage() string { return "" }
