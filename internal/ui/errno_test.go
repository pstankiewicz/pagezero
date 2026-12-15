package ui

import (
	"syscall"
	"testing"
)

func TestErrnoClassifiers(t *testing.T) {
	if !errnoDiskFull(syscall.ENOSPC) || !errnoReadOnly(syscall.EROFS) {
		t.Fatal("the portable codes are not recognised")
	}
	if errnoDiskFull(syscall.EROFS) || errnoReadOnly(syscall.ENOSPC) {
		t.Fatal("the codes are mixed up")
	}
}
