package fsutil

import "os"

// openNonblock is os.Open: Windows has no FIFOs in the file system, and a
// named pipe is not a path the check above lets through.
func openNonblock(path string) (*os.File, error) { return os.Open(path) }
