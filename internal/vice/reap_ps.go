//go:build !linux && !windows

package vice

import (
	"context"
	"io"
	"os/exec"
	"syscall"
	"time"
)

// listProcesses reads the process list from ps. Its output is capped; on
// any failure the list is empty and nothing is ended.
func listProcesses() []reapProc {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/ps", "-axww", "-o", "pid=,ppid=,command=")
	cmd.WaitDelay = time.Second
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil
	}
	out, _ := io.ReadAll(io.LimitReader(pipe, 16<<20))
	_ = cmd.Wait()
	return parsePS(string(out))
}

func killProcess(pid int, force bool) {
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	_ = syscall.Kill(pid, sig)
}
