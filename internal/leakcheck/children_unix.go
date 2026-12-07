//go:build darwin || linux || freebsd || netbsd || openbsd

package leakcheck

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// maxPSOutput bounds what is read from ps.
const maxPSOutput = 4 << 20

// Children counts the live child processes of the test process with ps;
// -1 when ps cannot be run. The ps run itself is not counted.
func Children() int {
	pids, ok := ChildPIDs()
	if !ok {
		return -1
	}
	return len(pids)
}

// ChildPIDs lists the live child processes of the test process (zombies,
// which are exited but not waited for, included: they are a leak too).
func ChildPIDs() ([]int, bool) {
	cmd := exec.Command("ps", "-A", "-o", "pid=,ppid=")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, false
	}
	if err := cmd.Start(); err != nil {
		return nil, false
	}
	self, me := cmd.Process.Pid, os.Getpid()
	var pids []int
	sc := bufio.NewScanner(io.LimitReader(out, maxPSOutput))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 2 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		if err1 == nil && err2 == nil && ppid == me && pid != self {
			pids = append(pids, pid)
		}
	}
	_, _ = io.Copy(io.Discard, out)
	if err := cmd.Wait(); err != nil {
		return nil, false
	}
	return pids, true
}
