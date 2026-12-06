//go:build windows

package gitrepo

import (
	"os/exec"
	"syscall"
)

// configure keeps git from opening a console window.
func configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
