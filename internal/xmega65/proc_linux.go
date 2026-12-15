//go:build linux

package xmega65

import "syscall"

// pdeathsig makes the kernel send SIGKILL to the emulator when the IDE (or
// a test binary killed by its timeout) dies. The signal is tied to the
// thread that started the child, so Launch starts it from a locked thread.
func pdeathsig(a *syscall.SysProcAttr) { a.Pdeathsig = syscall.SIGKILL }
