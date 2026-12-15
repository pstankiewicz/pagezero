//go:build !linux && !windows

package x16emu

import "syscall"

// macOS and the BSDs cannot tie a child to its parent's death; the process
// group, Stop and Shutdown are all there is.
func pdeathsig(*syscall.SysProcAttr) {}
