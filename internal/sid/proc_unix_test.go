//go:build !windows

package sid

import (
	"os/exec"
	"syscall"
	"time"
)

// confine makes a VICE child unable to outlive its context: it runs in its
// own process group, the group is killed on cancel, and WaitDelay stops
// Run waiting for a child that holds the pipes after the kill.
func confine(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		return cmd.Process.Kill()
	}
	cmd.WaitDelay = 5 * time.Second
}

// killTree kills the child's whole process group.
func killTree(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Process.Kill()
	}
}
