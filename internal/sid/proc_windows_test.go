//go:build windows

package sid

import (
	"os/exec"
	"time"
)

// confine bounds the wait after a kill (Windows: no process groups here).
func confine(cmd *exec.Cmd) { cmd.WaitDelay = 5 * time.Second }

func killTree(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
