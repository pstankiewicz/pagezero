// Package crashlog keeps a trace of a crash. The app is often started from
// the Finder or the Start menu, where stderr goes nowhere, so a Go panic or
// fatal error would vanish. Install points the runtime's crash output at
// crash.log in the user's PageZero folder: the file gets the goroutine stack
// of a crash and nothing else (no project names, no file contents).
package crashlog

import (
	"os"
	"path/filepath"
	"runtime/debug"
)

// Name is the file in the PageZero folder.
const Name = "crash.log"

// MaxSize is the size above which an old log is started afresh at the next
// start, so the file cannot grow without bound.
const MaxSize = 256 << 10

// Install makes the runtime write crashes to dir/crash.log (appended). The
// file has to be open to be a crash output, so it is created now; the
// returned function, to be called on a clean exit, removes it again when
// nothing was written. Install does nothing (and the function does nothing)
// when the folder or the file cannot be made.
func Install(dir string) (done func()) {
	nop := func() {}
	if dir == "" {
		return nop
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nop
	}
	path := filepath.Join(dir, Name)
	flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if st, err := os.Stat(path); err == nil && st.Size() > MaxSize {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return nop
	}
	if err := debug.SetCrashOutput(f, debug.CrashOptions{}); err != nil {
		_ = f.Close()
		return nop
	}
	return func() {
		st, err := f.Stat()
		empty := err == nil && st.Size() == 0
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
		_ = f.Close()
		if empty {
			_ = os.Remove(path)
		}
	}
}
