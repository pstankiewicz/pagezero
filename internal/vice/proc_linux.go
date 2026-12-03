//go:build linux

package vice

import (
	"os/exec"
	"syscall"
)

// prepare makes the kernel send SIGKILL to VICE when the IDE dies, however
// it dies. The signal is tied to the thread that started the child, which
// is why Launch starts it from a goroutine locked to its thread.
func prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}

// bind runs after a successful start.
func bind(*exec.Cmd) error { return nil }
