//go:build !windows

package opencbm

import (
	"os"
	"os/exec"
)

// interruptOnCancel sends SIGINT instead of a kill: d64copy catches it and
// resets the IEC bus (main.c "SIGINT caught"). WaitDelay then kills it.
func interruptOnCancel(cmd *exec.Cmd) {
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
}
