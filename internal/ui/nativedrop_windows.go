//go:build windows

package ui

import (
	"sync/atomic"
	"syscall"
	"unsafe"

	"gioui.org/app"
	"gioui.org/io/event"
)

// Drop target for Windows: the window accepts files (DragAcceptFiles) and its
// window procedure is replaced by one that answers WM_DROPFILES and passes
// everything else to Gio's procedure. SetWindowLongPtr may be called from a
// thread other than the window's when the window is in the same process.
//
// A program that runs elevated does not get drops from Explorer started
// without elevation (UIPI); the three messages of the drag-and-drop data
// transfer are allowed through with ChangeWindowMessageFilterEx.

const (
	wmDropFiles       = 0x0233
	wmCopyGlobalData  = 0x0049
	wmCopyData        = 0x004A
	wmNCDestroy       = 0x0082
	gwlpWndProc       = ^uintptr(3) // -4
	msgfltAllow       = 1
	maxDropPathUnits  = 32768
	dragQueryCountAll = 0xFFFFFFFF
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	procCall = user32.NewProc("CallWindowProcW")
	procDef  = user32.NewProc("DefWindowProcW")
	procGet  = user32.NewProc("GetWindowLongPtrW")
	procSet  = user32.NewProc("SetWindowLongPtrW")
	procFlt  = user32.NewProc("ChangeWindowMessageFilterEx")
	procAcc  = shell32.NewProc("DragAcceptFiles")
	procQry  = shell32.NewProc("DragQueryFileW")
	procFin  = shell32.NewProc("DragFinish")
)

var (
	dropHWND  atomic.Uintptr                 // the subclassed window
	dropOld   atomic.Uintptr                 // its window procedure before
	dropSink  atomic.Pointer[func([]string)] // where the paths go
	dropProcF = syscall.NewCallback(dropWndProc)
)

// nativeDropListen subclasses the window when its native view event arrives.
func nativeDropListen(ev event.Event, deliver func([]string)) {
	v, ok := ev.(app.Win32ViewEvent)
	if !ok {
		return
	}
	if v.HWND == 0 {
		dropHWND.Store(0) // the window is gone; its procedure goes with it
		return
	}
	dropSink.Store(&deliver)
	if dropHWND.Load() == v.HWND {
		return
	}
	if procGet.Find() != nil || procSet.Find() != nil {
		return // 32-bit Windows without the Ptr entry points: no drops
	}
	old, _, _ := procGet.Call(v.HWND, gwlpWndProc)
	if old == 0 {
		return
	}
	dropOld.Store(old)
	if prev, _, _ := procSet.Call(v.HWND, gwlpWndProc, dropProcF); prev == 0 {
		return
	}
	dropHWND.Store(v.HWND)
	if procFlt.Find() == nil {
		for _, m := range []uintptr{wmDropFiles, wmCopyData, wmCopyGlobalData} {
			procFlt.Call(v.HWND, m, msgfltAllow, 0)
		}
	}
	procAcc.Call(v.HWND, 1)
}

// dropWndProc answers WM_DROPFILES and forwards every other message.
func dropWndProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	if msg == wmDropFiles {
		if f := dropSink.Load(); f != nil {
			(*f)(droppedFiles(wparam))
		}
		procFin.Call(wparam)
		return 0
	}
	if old := dropOld.Load(); old != 0 {
		r, _, _ := procCall.Call(old, hwnd, msg, wparam, lparam)
		return r
	}
	r, _, _ := procDef.Call(hwnd, msg, wparam, lparam)
	return r
}

// droppedFiles reads the file names of an HDROP: at most maxDropFiles, each
// of a bounded length.
func droppedFiles(hdrop uintptr) []string {
	n, _, _ := procQry.Call(hdrop, dragQueryCountAll, 0, 0)
	n = min(n, maxDropFiles)
	var out []string
	for i := range n {
		l, _, _ := procQry.Call(hdrop, i, 0, 0) // length without the NUL
		if l == 0 || l >= maxDropPathUnits {
			continue
		}
		buf := make([]uint16, l+1)
		got, _, _ := procQry.Call(hdrop, i, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if got == 0 {
			continue
		}
		out = append(out, syscall.UTF16ToString(buf[:got]))
	}
	return out
}
