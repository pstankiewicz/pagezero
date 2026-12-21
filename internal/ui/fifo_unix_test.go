//go:build !windows

package ui

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// within fails the test when f takes longer than two seconds: a FIFO that
// is opened for reading waits for a writer for ever.
func within(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("%s: a FIFO blocked the read", what)
	}
}

func mkfifoAt(t *testing.T, p string) string {
	t.Helper()
	if err := syscall.Mkfifo(p, 0o644); err != nil {
		t.Skip(err)
	}
	return p
}

func TestFIFOsNeverBlockTheReaders(t *testing.T) {
	h := musicRig(t, nil)
	root := h.s.ws.Project.Root
	pipe := mkfifoAt(t, filepath.Join(root, "pipe.sid"))
	within(t, "musicAddPath", func() {
		if got := h.s.musicAddPath(pipe); got != "" {
			t.Errorf("a FIFO was added as %q", got)
		}
	})
	within(t, "memmapSourceText", func() {
		if _, ok := h.s.memmapSourceText("pipe.sid"); ok {
			t.Error("a FIFO gave a source text")
		}
	})
	within(t, "tunesOf", func() {
		h.s.tunesOf("src/main.asm", "* = $1000\n.binary \"../pipe.sid\"\n!binary \"../pipe.sid\"\n")
	})
	within(t, "sfx readLimited", func() {
		if _, err := readLimited(pipe, 100); err == nil {
			t.Error("a FIFO was read")
		}
	})
	within(t, "readCapped", func() {
		if _, err := readCapped(pipe, 100); err == nil {
			t.Error("a FIFO was read")
		}
	})
	within(t, "preview disk reader", func() {
		od := h.s.docs[0]
		req := h.s.previewRequest(od, "src/main.asm")
		if o, ok := req.Files.(overlaySource); ok && o.disk != nil {
			if _, err := o.disk("pipe.sid"); err == nil {
				t.Error("a FIFO was read")
			}
		}
	})
}

func TestFIFONeverHangsTheImportDialog(t *testing.T) {
	h, root := gfxExportWindow(t)
	pipe := mkfifoAt(t, filepath.Join(root, "pipe.png"))
	h.s.startImport()
	d := h.s.gfx.imp
	h.s.loadImage(pipe)
	h.waitFor("the load to end", func() bool { h.s.pollImport(d); return !d.loading })
	if d.loadErr == nil {
		t.Fatal("a FIFO was loaded as a picture")
	}
}
