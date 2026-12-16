//go:build windows

package opencbm

import "os/exec"

// interruptOnCancel keeps the default: the program is killed (a process
// cannot be sent Ctrl+C without a console of its own).
func interruptOnCancel(*exec.Cmd) {}
