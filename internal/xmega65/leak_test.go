//go:build !windows

package xmega65

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

func waitDead(t *testing.T, pid int) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if !alive(pid) {
			return
		}
	}
	t.Fatalf("process %d still runs", pid)
}

// A fake emulator that starts a child and sleeps: Stop on a failure path
// (the test gives up after launching) must end the emulator and the child.
func TestStopKillsEmulatorAndChild(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "xmega65")
	pidFile := filepath.Join(dir, "child.pid")
	script := "#!/bin/sh\nsleep 300 &\necho $! > '" + pidFile + "'\nwait\n"
	if err := os.WriteFile(exe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := Launch(Config{Exe: exe, PRG: filepath.Join(dir, "t.prg"), WorkDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	guardEmulator(t, p)
	var child int
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		b, _ := os.ReadFile(pidFile)
		if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
			child = n
			break
		}
	}
	if child == 0 {
		t.Fatal("the fake emulator did not start its child")
	}
	pid := p.cmd.Process.Pid
	// The failure path: the test has failed and only Cleanup runs.
	_ = p.Stop()
	select {
	case <-p.Exited():
	default:
		t.Fatal("Stop returned while the emulator runs")
	}
	waitDead(t, pid)
	waitDead(t, child)
}
