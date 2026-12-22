//go:build !windows

package xmega65

import (
	"os/exec"
	"syscall"
)

// prepare puts the emulator in its own process group, so that Stop ends it
// together with anything it spawned. On Linux the kernel also kills it when
// the thread that started it dies (see proc_linux.go).
func prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	pdeathsig(cmd.SysProcAttr)
}

// killTree kills the emulator's whole process group, then the process.
func killTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	_ = cmd.Process.Kill()
}

// bind does nothing here: Linux uses the parent-death signal (proc_linux.go);
// macOS and the BSDs have no way to tie a child to its parent's death.
func bind(*exec.Cmd) error { return nil }
