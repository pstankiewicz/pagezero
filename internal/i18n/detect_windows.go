package i18n

import (
	"syscall"
	"unsafe"
)

var procGetUserDefaultLocaleName = syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultLocaleName")

// systemLanguage asks Windows for the user's locale name, e.g. "pl-PL".
func systemLanguage() string {
	const localeNameMaxLength = 85
	var buf [localeNameMaxLength]uint16
	n, _, _ := procGetUserDefaultLocaleName.Call(uintptr(unsafe.Pointer(&buf[0])), localeNameMaxLength)
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:])
}
