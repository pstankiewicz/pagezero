package ui

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"pagezero/internal/project"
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

// A TOML mistake names its line and column, from the project parser and from
// a bare decode error alike.
func TestFileEditErrNamesTomlPosition(t *testing.T) {
	h := newHarness(t, "", nil)
	_, perr := project.Parse([]byte("name = \"x\"\n\n[[targets]\nname = = 1\n"), t.TempDir())
	if perr == nil {
		t.Fatal("no parse error")
	}
	var raw struct{}
	_, derr := toml.Decode("a = 1\nb = = 2\n", &raw)
	for _, err := range []error{perr, derr} {
		got := h.s.fileEditErr(err)
		if !strings.Contains(got, "2") && !strings.Contains(got, "4") {
			t.Errorf("%v shows %q, no position", err, got)
		}
		if got == h.s.tr.T("err_edit_other") || strings.Contains(got, "toml") {
			t.Errorf("%v shows %q", err, got)
		}
	}
	if got := h.s.fileEditErr(perr); !strings.Contains(got, "4") {
		t.Errorf("project error shows %q, want line 4", got)
	}
}
