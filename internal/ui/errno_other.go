//go:build !windows

package ui

import "syscall"

func errnoDiskFull(en syscall.Errno) bool { return en == syscall.ENOSPC }

func errnoReadOnly(en syscall.Errno) bool { return en == syscall.EROFS }

func errnoNameTooLong(en syscall.Errno) bool { return en == syscall.ENAMETOOLONG }
