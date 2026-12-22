//go:build windows

package vice

import (
	"os/exec"

	"pagezero/internal/procjob"
)

// On Windows the emulator joins the IDE's job object, which kills it when the
// IDE process ends for any reason (package procjob).

func prepare(*exec.Cmd) {}

// bind puts the started process into the job. VICE is already running for a
// moment before this; it has no children of its own that would escape.
func bind(cmd *exec.Cmd) error { return procjob.Assign(cmd.Process.Pid) }
