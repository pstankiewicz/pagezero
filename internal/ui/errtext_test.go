package ui

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestOsErrTextHasNoSystemText(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := newUXBarRig(t, lang)
		s := h.s
		cases := map[string]error{
			"err_edit_denied":       &fs.PathError{Op: "open", Path: "/x", Err: fs.ErrPermission},
			"err_edit_missing":      &fs.PathError{Op: "open", Path: "/x", Err: syscall.ENOENT},
			"err_file_exists":       fmt.Errorf("w: %w", fs.ErrExist),
			"err_file_full":         &os.PathError{Op: "write", Path: "/x", Err: syscall.ENOSPC},
			"err_file_readonly":     &os.PathError{Op: "open", Path: "/x", Err: syscall.EROFS},
			"err_file_other":        &os.LinkError{Op: "rename", Old: "/a", New: "/b", Err: syscall.EIO},
			"err_file_empty_path":   errEmptyPath,
			"err_file_no_free_name": fmt.Errorf("x: %w", errNoFreeName),
		}
		for key, err := range cases {
			got := s.osErrText(err)
			if got != s.tr.T(key) {
				t.Errorf("%s: %q, want %q", lang, got, s.tr.T(key))
			}
			if strings.Contains(got, "/x") || strings.Contains(got, "permission denied") {
				t.Errorf("%s: system text in %q", lang, got)
			}
		}
		if got := s.osErrText(errors.New("not a tile/map project")); got != "not a tile/map project" {
			t.Errorf("own error text %q", got)
		}
	}
}

// No status of a failed file write passes the raw error text on.
func TestFileErrorsAreNeverPassedRaw(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, l := range strings.Split(string(b), "\n") {
			for _, k := range []string{`"error_save"`, `"music_add_failed"`, `"gfx_tiles_failed"`, `"music_chips_write_failed"`} {
				if strings.Contains(l, k) && strings.Contains(l, `"Err": err}`) {
					t.Errorf("%s:%d passes the raw error: %s", f, i+1, strings.TrimSpace(l))
				}
			}
		}
	}
}

// Branch, tag and stash delete buttons each have their own label.
func TestGitDeleteButtonsHaveOwnLabels(t *testing.T) {
	h := newUXBarRig(t, "en")
	tr := h.s.tr
	a, b, c := tr.T("git_btn_delete_branch"), tr.T("git_btn_delete_tag"), tr.T("git_btn_drop_stash")
	if a == b || b == c || a == c {
		t.Fatalf("shared labels: %q %q %q", a, b, c)
	}
}
