//go:build !linux && !windows

package xmega65

import "syscall"

// macOS and the BSDs cannot tie a child to its parent's death; the process
// group, Stop and Shutdown are all there is.
func pdeathsig(*syscall.SysProcAttr) {}
