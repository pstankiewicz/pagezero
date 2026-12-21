//go:build !windows

package mcp

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestFIFONeverBlocksFileTools(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	if err := syscall.Mkfifo(filepath.Join(r.root, "pipe.txt"), 0o644); err != nil {
		t.Skip(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, isErr, _ := r.tool("read_file", map[string]any{"path": "pipe.txt"}); !isErr {
			t.Error("read_file of a FIFO succeeded")
		}
		if _, isErr, _ := r.tool("write_file", map[string]any{"path": "pipe.txt", "content": "x"}); !isErr {
			t.Error("write_file over a FIFO succeeded")
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a FIFO blocked the file tools")
	}
}
