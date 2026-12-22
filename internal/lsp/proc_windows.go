//go:build windows

package lsp

import (
	"os/exec"

	"pagezero/internal/procjob"
)

func setGroup(*exec.Cmd) {}

// afterStart puts the server in the job object of the IDE: its children join
// it and die with the IDE, as VICE does.
func afterStart(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = procjob.Assign(cmd.Process.Pid)
	}
}

// killGroup does nothing: the job object has no per-server kill; Close kills
// the server process itself.
func killGroup(*exec.Cmd) {}
