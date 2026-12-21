//go:build !windows

package ide

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestFIFONeverBlocksKeymap(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "keymap.toml")
	if err := syscall.Mkfifo(p, 0o644); err != nil {
		t.Skip(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, _, err := LoadKeymap(p); err == nil {
			t.Error("LoadKeymap of a FIFO succeeded")
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a FIFO blocked the open")
	}
}
