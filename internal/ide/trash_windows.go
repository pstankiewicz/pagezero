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

	"golang.org/x/sys/windows"
)

// shFileOp is SHFILEOPSTRUCTW in its 64-bit layout (Go alignment equals it).
// A 32-bit build would need the packed layout, so it is refused at compile time.
const _ = uint(unsafe.Sizeof(uintptr(0)) - 8)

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
	// fofWantNukeWarning makes the shell ask before it deletes for good an
	// item that does not fit the Recycle Bin or lies on a drive without one.
	// Without it fofNoConfirmation deletes such an item silently.
	fofWantNukeWarning = 0x4000
)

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
		// The shell records the resolved path when the project was reached
		// through a junction, a subst drive or a short 8.3 name.
		if r, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
			if alt := filepath.Join(r, filepath.Base(abs)); !strings.EqualFold(alt, abs) {
				ent, ok = findRecycle(filepath.VolumeName(alt), alt, start)
			}
		}
	}
	if !ok {
		ent, ok = findRecycleAnyDrive(abs, start) // subst drives
	}
	if !ok {
		return nil, nil // moved, but not found: no Undo button that cannot work
	}
	return func() error { return restoreRecycle(ent, abs) }, nil
}

// ownRecycleDir is <vol>\$Recycle.Bin\<SID of this user>. Listing the root
// of the bin is refused to a standard user, the own folder is not.
func ownRecycleDir(vol string) (string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return vol + `\$Recycle.Bin\` + u.User.Sid.String(), nil
}

// findRecycle searches the own Recycle Bin folder of a volume for the newest
// entry of orig deleted at or after notBefore. Only $I files written since
// notBefore are read, so the cost does not grow with the size of the bin.
func findRecycle(vol, orig string, notBefore time.Time) (recycleEntry, bool) {
	return pickRecycleEntry(recentRecycleEntries(vol, notBefore), orig, notBefore)
}

// recentRecycleEntries reads the $I files of the own bin folder of vol that
// were written at or after notBefore (at most maxRecycleCandidates).
func recentRecycleEntries(vol string, notBefore time.Time) []recycleEntry {
	dir, err := ownRecycleDir(vol)
	if err != nil {
		return nil
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var entries []recycleEntry
	for _, name := range recentRecycleFiles(files, notBefore, maxRecycleCandidates) {
		full := filepath.Join(dir, name)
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
	return entries
}

// findRecycleAnyDrive is the last resort for a path on a drive that has no
// bin of its own (a subst drive): the shell recorded the real path on the
// real drive, so the recent entries of every drive are searched for the one
// that has the same file name in a folder of the same name. It answers only
// when exactly one entry fits (see pickRecycleByName). Only fixed drives are
// read: a disconnected network drive or a sleeping card reader could block
// the UI thread for seconds.
func findRecycleAnyDrive(orig string, notBefore time.Time) (recycleEntry, bool) {
	var all []recycleEntry
	for _, vol := range fixedDrives() {
		all = append(all, recentRecycleEntries(vol, notBefore)...)
	}
	return pickRecycleByName(all, orig, notBefore)
}

// driveFixed is DRIVE_FIXED of GetDriveTypeW.
const driveFixed = 3

// fixedDrives lists the fixed local drives ("C:", ...) from the logical drive
// mask; the type of a drive is asked without touching its media.
func fixedDrives() []string {
	k := syscall.NewLazyDLL("kernel32.dll")
	mask, _, _ := k.NewProc("GetLogicalDrives").Call()
	typ := k.NewProc("GetDriveTypeW")
	var out []string
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		vol := string(rune('A'+i)) + ":"
		root, err := syscall.UTF16PtrFromString(vol + `\`)
		if err != nil {
			continue
		}
		if r, _, _ := typ.Call(uintptr(unsafe.Pointer(root))); r == driveFixed {
			out = append(out, vol)
		}
	}
	return out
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
		Flags: fofAllowUndo | fofNoConfirmation | fofWantNukeWarning | fofSilent | fofNoErrorUI,
	}
	proc := syscall.NewLazyDLL("shell32.dll").NewProc("SHFileOperationW")
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(&op)))
	return shellTrashError(uint32(r), op.Aborted != 0)
}
