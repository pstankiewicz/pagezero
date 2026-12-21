//go:build !windows

package source

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestFIFONeverBlocksTheRead(t *testing.T) {
	p := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(p, 0o644); err != nil {
		t.Skip(err)
	}
	done := make(chan error, 1)
	go func() { _, err := ReadBinary(p, BinaryRef{Size: -1}); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a FIFO was read")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a FIFO blocked the read")
	}
}
