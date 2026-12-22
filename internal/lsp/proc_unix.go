//go:build !windows

package lsp

import (
	"os/exec"
	"syscall"
)

// setGroup puts the server in a process group of its own, so that Close can
// end the server together with the compilers and drivers it started.
func setGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func afterStart(*exec.Cmd) {}

// killGroup kills the process group of the server.
func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
