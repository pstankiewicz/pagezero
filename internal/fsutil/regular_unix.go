//go:build !windows

package fsutil

import (
	"os"
	"syscall"
)

// openNonblock opens with O_NONBLOCK, so a FIFO put in place after the
// check opens at once instead of waiting for a writer. A regular file
// ignores the flag.
func openNonblock(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
