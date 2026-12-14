//go:build windows

package ide

import (
	"path/filepath"
	"syscall"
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

// trashUndo sends path to the Recycle Bin; the Recycle Bin has no restore
// call here, so the undo function is always nil.
func trashUndo(path string) (func() error, error) { return nil, trash(path) }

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
