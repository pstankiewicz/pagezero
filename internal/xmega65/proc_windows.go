//go:build windows

package xmega65

import (
	"os/exec"

	"pagezero/internal/procjob"
)

func prepare(*exec.Cmd) {}

// bind puts the started emulator into the IDE's job object (package
// procjob), shared with VICE: Windows kills it when the IDE process ends for
// any reason, a crash or a hard kill included.
func bind(cmd *exec.Cmd) error { return procjob.Assign(cmd.Process.Pid) }

func killTree(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
