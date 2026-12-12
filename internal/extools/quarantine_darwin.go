package extools

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// quarantineAttr is the extended attribute macOS uses to mark files that
// came from the internet. Gatekeeper checks such a program when it first
// runs and refuses it when it is not notarized, which most of these tools
// are not.
const quarantineAttr = "com.apple.quarantine"

// HasQuarantine reports whether this OS marks downloads (macOS only).
const HasQuarantine = true

// MarkQuarantine marks every file under dir as downloaded, as a browser
// would. PageZero does this for what it downloads itself, so a download
// through PageZero is not less protected than one through a browser.
func MarkQuarantine(dir string) error {
	val := []byte(fmt.Sprintf("0081;%08x;PageZero;", time.Now().Unix()))
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		return unix.Setxattr(p, quarantineAttr, val, 0)
	})
}

// ClearQuarantine removes the mark from every file under dir. The window
// calls it only after the user agreed, and only for a folder PageZero
// installed into its own tools folder.
func ClearQuarantine(dir string) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if err := unix.Removexattr(p, quarantineAttr); err != nil && err != unix.ENOATTR {
			return err
		}
		return nil
	})
}

// Quarantined reports whether p carries the mark.
func Quarantined(p string) bool {
	_, err := unix.Getxattr(p, quarantineAttr, nil)
	return err == nil
}
