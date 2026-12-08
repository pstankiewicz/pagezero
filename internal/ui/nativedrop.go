package ui

import (
	"path/filepath"
	"strings"
	"sync"

	"gioui.org/io/event"
)

// Files dropped from the operating system.
//
// Gio 0.10.3 does not deliver them (docs/notes/gio-drag-drop.md), so each
// platform file registers a drop target on the native window handle that the
// window's ViewEvent carries:
//
//	nativedrop_darwin.go   NSView: registerForDraggedTypes (cgo, Objective-C)
//	nativedrop_windows.go  HWND: DragAcceptFiles and WM_DROPFILES (subclass)
//	nativedrop_x11.go      XDND on a proxy window of the X11 window (cgo)
//	nativedrop_other.go    nothing (Wayland, mobile, web)
//
// The platform code runs on a thread of its own (the main thread, the window
// thread, the X11 reader). It only hands the paths to dropQueue.push; the UI
// goroutine takes them in the next frame (dropFrame) and runs the same
// dropPaths as a Gio-delivered drop, so the caps and the .sid rules are shared.

// dropQueue passes dropped paths from the platform thread to the UI.
type dropQueue struct {
	mu    sync.Mutex
	paths [][]string
	wake  func()
}

// maxDropBatches bounds what a flood of drops can pile up before a frame.
const maxDropBatches = 16

// push checks and queues the paths of one drop and asks for a frame. It is
// safe to call from any goroutine or thread, and it never waits for the
// window: the wakeup runs on a goroutine of its own. On macOS push runs on
// the main thread, and Gio's Invalidate called there deadlocks (it holds the
// window's invalidation lock while the wakeup, run at once on the main
// thread, takes it again; see nmQueue). The lock here is only held to
// append.
func (q *dropQueue) push(paths []string) {
	ok := cleanDropPaths(paths)
	if len(ok) == 0 {
		return
	}
	q.mu.Lock()
	if len(q.paths) < maxDropBatches {
		q.paths = append(q.paths, ok)
	}
	wake := q.wake
	q.mu.Unlock()
	if wake != nil {
		go wake()
	}
}

func (q *dropQueue) setWake(f func()) {
	q.mu.Lock()
	q.wake = f
	q.mu.Unlock()
}

// take returns the queued batches and empties the queue.
func (q *dropQueue) take() [][]string {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := q.paths
	q.paths = nil
	return out
}

// cleanDropPaths keeps absolute paths of sane length and drops the rest, at
// most maxDropFiles of them. What the OS names is not trusted: an empty name,
// a NUL byte, a relative path or an overlong path never reaches dropPaths.
func cleanDropPaths(paths []string) []string {
	var out []string
	for _, p := range paths {
		if p == "" || len(p) > maxDropPath || strings.ContainsRune(p, 0) || !filepath.IsAbs(p) {
			continue
		}
		out = append(out, filepath.Clean(p))
		if len(out) == maxDropFiles {
			break
		}
	}
	return out
}

// nativeDropEvent is called for every window event. The platform code reacts
// to its native view event and ignores the rest.
func (s *state) nativeDropEvent(ev event.Event) {
	s.dropq.setWake(s.wake)
	nativeDropListen(ev, s.dropq.push)
}

// nativeDropFrame handles what the platform queued since the last frame.
func (s *state) nativeDropFrame() {
	for _, paths := range s.dropq.take() {
		s.dropPaths(paths)
	}
}
