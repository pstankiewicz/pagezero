package ui

import (
	"io/fs"
	"syscall"
	"testing"

	"pagezero/internal/editor/document"
)

// A save whose temporary name is refused as too long says so, not "folder".
func TestOsErrTextNameTooLong(t *testing.T) {
	h := newHarness(t, "", nil)
	err := &document.TempError{Dir: "/d", Err: &fs.PathError{Op: "open", Path: "/d/x", Err: syscall.ENAMETOOLONG}}
	if got, want := h.s.osErrText(err), h.s.tr.T("err_file_name_long"); got != want || got == "" {
		t.Fatalf("got %q, want %q", got, want)
	}
}
