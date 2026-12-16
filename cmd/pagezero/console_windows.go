//go:build windows

package main

import (
	"os"
	"syscall"
)

// The Windows release is a GUI program (-H windowsgui), which starts without a
// console and so without standard output. For the command-line mode it
// attaches to the console of the program that started it (cmd.exe,
// PowerShell, Windows Terminal) and points the standard streams at it, unless
// they were redirected to a file or a pipe, which stay as they are.
func attachConsole() {
	const attachParentProcess = ^uintptr(0) // (DWORD)-1
	k32 := syscall.NewLazyDLL("kernel32.dll")
	if r, _, _ := k32.NewProc("AttachConsole").Call(attachParentProcess); r == 0 {
		return // no parent console: keep what there is
	}
	if !validHandle(syscall.STD_OUTPUT_HANDLE) {
		if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			os.Stdout = f
		}
	}
	if !validHandle(syscall.STD_ERROR_HANDLE) {
		if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			os.Stderr = f
		}
	}
}

// validHandle reports whether a standard handle exists.
func validHandle(id int) bool {
	v, err := syscall.GetStdHandle(id)
	return err == nil && v != 0 && v != syscall.InvalidHandle
}
