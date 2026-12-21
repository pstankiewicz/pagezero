//go:build !windows

package document

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestFIFONeverBlocksOpen(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "pipe.asm")
	if err := syscall.Mkfifo(p, 0o644); err != nil {
		t.Skip(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := Open(p); err == nil {
			t.Error("Open of a FIFO succeeded")
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a FIFO blocked the open")
	}
}
