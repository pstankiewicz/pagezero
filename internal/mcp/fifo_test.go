package mcp

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestFIFONeverBlocksFileTools(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no FIFO")
	}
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

func TestWriteFileReadsOnlyAHead(t *testing.T) {
	big := strings.Repeat("a", oldHeadMax*2) + "\r\n"
	p := filepath.Join(t.TempDir(), "big.txt")
	if err := os.WriteFile(p, []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}
	head, created, err := readOldHead(p)
	if err != nil || created || len(head) != oldHeadMax {
		t.Fatalf("head %d created %v err %v", len(head), created, err)
	}
	_, created, err = readOldHead(p + ".none")
	if err != nil || !created {
		t.Fatalf("missing file: created %v err %v", created, err)
	}
}

func TestReadLineCapWithoutLineBreak(t *testing.T) {
	const max = 40
	for _, c := range []struct {
		in  string
		big bool
	}{
		{strings.Repeat("0", max), false},
		{strings.Repeat("0", max+1), true},
		{strings.Repeat("0", max) + "\n", false},
		{strings.Repeat("0", max+1) + "\n", true},
	} {
		line, big, _ := readLine(bufio.NewReaderSize(bytes.NewReader([]byte(c.in)), 16), max)
		if big != c.big || (!big && len(line) > max) {
			t.Errorf("%d bytes: big %v, want %v", len(c.in), big, c.big)
		}
	}
}

func TestServeReturnsAfterCancelWithStuckCall(t *testing.T) {
	old := cancelWait
	cancelWait = 200 * time.Millisecond
	defer func() { cancelWait = old }()
	srv := NewServer(Config{Dir: t.TempDir(), Version: "test"}, io.Discard)
	srv.wg.Add(1) // a call stuck in a system call
	defer srv.wg.Done()
	inR, inW := io.Pipe()
	defer inW.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, inR) }()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return with a stuck call")
	}
}
