//go:build !windows

package x16emu

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Stop must end the emulator and anything it started.
func TestStopKillsEmulatorAndChild(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "x16emu")
	pidFile := filepath.Join(dir, "child.pid")
	script := "#!/bin/sh\nsleep 300 &\necho $! > '" + pidFile + "'\nwait\n"
	if err := os.WriteFile(exe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := Launch(Config{Exe: exe, PRG: filepath.Join(dir, "t.prg"), WorkDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Stop() })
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
	_ = p.Stop()
	for _, id := range []int{pid, child} {
		end := time.Now().Add(5 * time.Second)
		for syscall.Kill(id, 0) == nil {
			if time.Now().After(end) {
				t.Fatalf("process %d still runs", id)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
}
