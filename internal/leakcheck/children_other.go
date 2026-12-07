//go:build !(darwin || linux || freebsd || netbsd || openbsd)

package leakcheck

// Children cannot count child processes on this system; it returns -1.
func Children() int { return -1 }

// ChildPIDs cannot list child processes on this system.
func ChildPIDs() ([]int, bool) { return nil, false }
