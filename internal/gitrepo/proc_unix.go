//go:build unix

package gitrepo

import (
	"os/exec"
	"syscall"
)

// configure puts git in a session of its own: it has no controlling
// terminal, so ssh cannot open /dev/tty to ask for a passphrase and fails
// instead of waiting for input nobody can give. On cancel the whole process
// group is killed, ssh and credential helpers included.
func configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}
