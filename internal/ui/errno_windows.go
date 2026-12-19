//go:build windows

package ui

import "syscall"

// On Windows syscall.ENOSPC and EROFS are invented values: a full disk and a
// write-protected disk come as Win32 codes.
func errnoDiskFull(en syscall.Errno) bool {
	return en == 112 || en == 39 || en == syscall.ENOSPC // ERROR_DISK_FULL, ERROR_HANDLE_DISK_FULL
}

func errnoReadOnly(en syscall.Errno) bool {
	return en == 19 || en == syscall.EROFS // ERROR_WRITE_PROTECT
}

func errnoNameTooLong(en syscall.Errno) bool {
	return en == 206 || en == syscall.ENAMETOOLONG // ERROR_FILENAME_EXCED_RANGE
}
