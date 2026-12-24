// Package crashlog keeps a trace of a crash. The app is often started from
// the Finder or the Start menu, where stderr goes nowhere, so a Go panic or
// fatal error would vanish. Install points the runtime's crash output at a
// file of the process in the user's PageZero folder, merged into crash.log at
// the next start: the file gets the goroutine stack of a crash and nothing
// else (no project names, no file contents).
package crashlog

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"
)

// Name is the file in the PageZero folder.
const Name = "crash.log"

// MaxSize is the size above which an old log is started afresh at the next
// start, so the file cannot grow without bound.
const MaxSize = 256 << 10

// Install makes the runtime write crashes to a file of this process,
// dir/crash-<pid>-<start time>.log, so two running copies never share one
// (R65E-P6) and a process id that comes back never meets the trace of the
// run that had it before (R67A-R1). The
// file has to be open to be a crash output, so it is created now; the
// returned function, to be called on a clean exit, removes it again when
// nothing was written. Before that, the files that crashed runs left (not
// empty) are appended to dir/crash.log and removed; crashed says whether
// there was one, so the window can say so once. Empty files of other
// processes are left alone: they belong to copies that are still running,
// unless they are older than staleAfter (a run that was killed).
// Install does nothing (and the function does nothing) when the folder or the
// file cannot be made.
func Install(dir string) (done func(), crashed bool) {
	nop := func() {}
	if dir == "" {
		return nop, false
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nop, false
	}
	own := fmt.Sprintf("crash-%d-%x.log", os.Getpid(), time.Now().UnixNano())
	crashed = collect(dir, own)
	path := filepath.Join(dir, own)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return nop, crashed
	}
	if err := debug.SetCrashOutput(f, debug.CrashOptions{}); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return nop, crashed
	}
	return func() {
		st, err := f.Stat()
		empty := err == nil && st.Size() == 0
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
		_ = f.Close()
		if empty {
			_ = os.Remove(path)
		}
	}, crashed
}

// staleAfter is the age after which an empty crash file of another process
// is taken for the file of a run that was killed, and removed.
const staleAfter = 7 * 24 * time.Hour

// maxCollect bounds the crash files read at one start.
const maxCollect = 16

// collect appends the per-process crash files of earlier runs that are not
// empty to crash.log and removes them. A file is claimed by renaming it
// first, so two copies starting at once do not both merge it.
func collect(dir, own string) bool {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	found, n := false, 0
	for _, e := range ents {
		name := e.Name()
		if n >= maxCollect || name == own || !e.Type().IsRegular() || !strings.HasPrefix(name, "crash-") || !strings.HasSuffix(name, ".log") {
			continue
		}
		if info, err := e.Info(); err != nil || info.Size() == 0 {
			// A copy that is running (or was killed): not a crash trace. An
			// old one is a killed run's and is removed.
			if err == nil && time.Since(info.ModTime()) > staleAfter {
				_ = os.Remove(filepath.Join(dir, name))
			}
			continue
		}
		n++
		src := filepath.Join(dir, name)
		claim := src + fmt.Sprintf(".%d.claim", os.Getpid())
		if os.Rename(src, claim) != nil {
			continue
		}
		data, err := readCapped(claim, MaxSize/2)
		if err != nil || Append(dir, string(data)) != nil {
			_ = os.Rename(claim, src) // kept for the next start
			continue
		}
		found = true
		_ = os.Remove(claim)
	}
	return found
}

func readCapped(path string, n int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, n))
}

// Append adds a record to dir/crash.log: a panic that was recovered (a
// background job of the window), with its stack. The file is started afresh
// when the record would take it over MaxSize, and a record is cut to a
// quarter of that.
func Append(dir, record string) error {
	if dir == "" {
		return errors.New("crashlog: no folder")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if len(record) > MaxSize/4 {
		record = record[:MaxSize/4] + "\n"
	}
	path := filepath.Join(dir, Name)
	flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if st, err := os.Stat(path); err == nil && st.Size()+int64(len(record)) > MaxSize {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(record)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
