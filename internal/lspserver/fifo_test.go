package lspserver

import (
	"io"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

func TestTextOfFIFODoesNotBlock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no FIFO")
	}
	p := filepath.Join(t.TempDir(), "pipe.asm")
	if err := syscall.Mkfifo(p, 0o644); err != nil {
		t.Skip(err)
	}
	s := New(Config{}, io.Discard)
	done := make(chan *text, 1)
	go func() { done <- s.textOf(p) }()
	select {
	case tx := <-done:
		if tx != nil {
			t.Fatal("text of a FIFO")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("textOf blocked on a FIFO")
	}
}
