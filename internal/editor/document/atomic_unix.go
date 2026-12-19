//go:build !windows

package document

import (
	"os"
	"syscall"
)

// fileLinks returns the number of hard links of the file, 1 when unknown.
func fileLinks(path string, fi os.FileInfo) int {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return int(st.Nlink)
	}
	return 1
}

// keepOwner gives the file at path the owner and group of the file fi
// describes. A nil result means the owner is the same afterwards (or was
// already); an error means a replacement would change it, so the caller writes
// in place instead.
func keepOwner(path string, fi os.FileInfo) error {
	want, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	have, err := os.Stat(path)
	if err != nil {
		return err
	}
	if cur, ok := have.Sys().(*syscall.Stat_t); ok && cur.Uid == want.Uid && cur.Gid == want.Gid {
		return nil
	}
	return os.Chown(path, int(want.Uid), int(want.Gid))
}
