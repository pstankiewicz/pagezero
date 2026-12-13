package ui

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"
)

// The reason a file edit failed is translated text, never the text of the
// operating system.
func TestFileEditErrIsTranslated(t *testing.T) {
	h := newHarness(t, "", nil)
	raw := &fs.PathError{Op: "open", Path: "/x/pagezero.toml", Err: errors.New("no such file or directory")}
	for _, err := range []error{raw, os.ErrPermission, errors.New("toml: line 3: boom"), os.ErrNotExist} {
		got := h.s.fileEditErr(err)
		if got == "" || strings.Contains(got, "pagezero.toml") || strings.Contains(got, "boom") || strings.Contains(got, "no such file") {
			t.Errorf("%v shows %q", err, got)
		}
	}
	if a, b := h.s.fileEditErr(os.ErrNotExist), h.s.fileEditErr(os.ErrPermission); a == b {
		t.Errorf("not told apart: %q", a)
	}
}
