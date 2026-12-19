//go:build windows

package document

import (
	"os"
	"syscall"
)

// fileLinks returns the number of hard links of the file, 1 when unknown.
func fileLinks(path string, _ os.FileInfo) int {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 1
	}
	h, err := syscall.CreateFile(p, 0, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return 1
	}
	defer syscall.CloseHandle(h)
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(h, &info); err != nil {
		return 1
	}
	return int(info.NumberOfLinks)
}

// keepOwner does nothing on Windows: a new file gets the owner of the folder
// rules and the permissions are kept by the caller.
func keepOwner(string, os.FileInfo) error { return nil }
