//go:build !windows

package lsp

import (
	"bufio"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

func waitGone(t *testing.T, pid int) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if !alive(pid) {
			return
		}
	}
	t.Fatalf("process %d still runs", pid)
}

// A server that ends but leaves a child holding standard error must still
// show as exited, and the leftover must be killed (audit 53, A53-P3).
func TestProcExitedWithChildHoldingStderr(t *testing.T) {
	old := procWaitDelay
	procWaitDelay = 200 * time.Millisecond
	defer func() { procWaitDelay = old }()
	p, err := StartProc("sh", []string{"-c", "sleep 60 & echo $!; exit 0"}, "")
	if err != nil {
		t.Skip("no sh:", err)
	}
	defer p.Close()
	line, _ := bufio.NewReader(p).ReadString('\n')
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatalf("pid %q: %v", line, err)
	}
	select {
	case <-p.Exited():
	case <-time.After(5 * time.Second):
		syscall.Kill(pid, syscall.SIGKILL)
		t.Fatal("Exited stays open")
	}
	if !errors.Is(p.ExitErr(), exec.ErrWaitDelay) {
		t.Logf("exit error: %v", p.ExitErr())
	}
	waitGone(t, pid)
}

// Close ends the whole process group of the server.
func TestProcCloseKillsGroup(t *testing.T) {
	p, err := StartProc("sh", []string{"-c", "sleep 60 & echo $!; wait"}, "")
	if err != nil {
		t.Skip("no sh:", err)
	}
	line, _ := bufio.NewReader(p).ReadString('\n')
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatalf("pid %q: %v", line, err)
	}
	p.Close()
	select {
	case <-p.Exited():
	case <-time.After(5 * time.Second):
		syscall.Kill(pid, syscall.SIGKILL)
		t.Fatal("Exited stays open")
	}
	waitGone(t, pid)
}
