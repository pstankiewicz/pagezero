//go:build windows

package ide

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// shFileOp is SHFILEOPSTRUCTW.
type shFileOp struct {
	Hwnd         uintptr
	Func         uint32
	From         *uint16
	To           *uint16
	Flags        uint16
	Aborted      int32
	NameMappings uintptr
	Title        *uint16
}

const (
	foDelete          = 3
	fofSilent         = 0x0004
	fofNoConfirmation = 0x0010
	fofAllowUndo      = 0x0040
	fofNoErrorUI      = 0x0400
)

// maxRecycleScan bounds how many $I files one search reads.
const maxRecycleScan = 50000

// trashUndo sends path to the Recycle Bin and returns a function that moves
// that item back. It finds the item in <volume>\$Recycle.Bin (the $I file
// with the original path and the deletion time) right after the move, so the
// undo restores that exact deletion, not a later one of the same path. A
// network share has no Recycle Bin of its own: the undo is nil there.
func trashUndo(path string) (func() error, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, trash(path)
	}
	start := time.Now().Add(-5 * time.Second)
	if err := trash(path); err != nil {
		return nil, err
	}
	vol := filepath.VolumeName(abs)
	if vol == "" || strings.HasPrefix(vol, `\\`) {
		return nil, nil
	}
	ent, ok := findRecycle(vol, abs, start)
	if !ok {
		return func() error { return ErrNotInTrash }, nil
	}
	return func() error { return restoreRecycle(ent, abs) }, nil
}

// findRecycle searches the Recycle Bin folders of a volume for the newest
// entry of orig deleted at or after notBefore.
func findRecycle(vol, orig string, notBefore time.Time) (recycleEntry, bool) {
	root := vol + `\$Recycle.Bin`
	sids, err := os.ReadDir(root)
	if err != nil {
		return recycleEntry{}, false
	}
	var entries []recycleEntry
	scanned := 0
	for _, sid := range sids {
		if !sid.IsDir() {
			continue
		}
		dir := filepath.Join(root, sid.Name())
		files, err := os.ReadDir(dir) // other users' folders are refused: skipped
		if err != nil {
			continue
		}
		for _, f := range files {
			if scanned >= maxRecycleScan {
				break
			}
			if f.IsDir() || !strings.HasPrefix(f.Name(), "$I") {
				continue
			}
			scanned++
			full := filepath.Join(dir, f.Name())
			fh, err := os.Open(full)
			if err != nil {
				continue
			}
			b, err := io.ReadAll(io.LimitReader(fh, maxRecycleInfo+1))
			fh.Close()
			if err != nil {
				continue
			}
			p, d, err := parseRecycleInfo(b)
			if err != nil {
				continue
			}
			entries = append(entries, recycleEntry{ID: full, Path: p, Deleted: d})
		}
	}
	return pickRecycleEntry(entries, orig, notBefore)
}

// restoreRecycle moves the item of ent back to dst. MoveFileW fails when dst
// exists, so a file there is never replaced, even by a race.
func restoreRecycle(ent recycleEntry, dst string) error {
	if _, err := os.Lstat(dst); err == nil {
		return ErrExists
	}
	dir, base := filepath.Split(ent.ID)
	item := dir + "$R" + strings.TrimPrefix(base, "$I")
	if _, err := os.Lstat(item); err != nil {
		return ErrNotInTrash
	}
	from, err := syscall.UTF16PtrFromString(item)
	if err != nil {
		return ErrNotInTrash
	}
	to, err := syscall.UTF16PtrFromString(dst)
	if err != nil {
		return ErrNotInTrash
	}
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("MoveFileW")
	r, _, e := proc.Call(uintptr(unsafe.Pointer(from)), uintptr(unsafe.Pointer(to)))
	if r == 0 {
		var errno syscall.Errno
		if errors.As(e, &errno) && (errno == 80 || errno == 183) { // file exists, already exists
			return ErrExists
		}
		return e
	}
	_ = os.Remove(ent.ID)
	return nil
}

// trash sends path to the Recycle Bin.
func trash(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return ErrNoTrash
	}
	from, err := syscall.UTF16FromString(abs)
	if err != nil {
		return ErrNoTrash
	}
	from = append(from, 0) // the list ends with a second NUL
	op := shFileOp{
		Func:  foDelete,
		From:  &from[0],
		Flags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI,
	}
	proc := syscall.NewLazyDLL("shell32.dll").NewProc("SHFileOperationW")
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(&op)))
	if r != 0 || op.Aborted != 0 {
		return ErrNoTrash
	}
	return nil
}
