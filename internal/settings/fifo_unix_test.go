//go:build !windows

package settings

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestFIFONeverBlocksLoad(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "settings.toml")
	if err := syscall.Mkfifo(p, 0o644); err != nil {
		t.Skip(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, _, err := Load(p); err == nil {
			t.Error("Load of a FIFO succeeded")
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a FIFO blocked the open")
	}
}
