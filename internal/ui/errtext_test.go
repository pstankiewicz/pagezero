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

	"pagezero/internal/disk"
	"pagezero/internal/ide"
	"pagezero/internal/project"
	"pagezero/internal/ui/gfxed"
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

// A settings file that cannot be written says why in the UI's language, not
// with the English text of the operating system.
func TestSettingsNotSavedIsLocalised(t *testing.T) {
	h := newUXBarRig(t, "pl")
	s := h.s
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.cfg = &ide.UserConfig{Dir: filepath.Join(blocker, "cfg")}
	s.setUILanguage("pl", true)
	s.pumpBg(func() bool { return s.status != "" })
	if s.status == "" || strings.Contains(s.status, blocker) || strings.Contains(s.status, "not a directory") {
		t.Errorf("status %q shows the system text", s.status)
	}
}

// A mistake in pagezero.toml keeps its position in Problems.
func TestProjectProblemsKeepLineAndColumn(t *testing.T) {
	err := &project.ValidationError{Issues: []project.Issue{{Message: "bad", Line: 3, Col: 7}}}
	ps := projectProblems(err)
	if len(ps) != 1 || ps[0].Line != 3 || ps[0].Col != 7 {
		t.Errorf("problems %+v", ps)
	}
}

// Errors of the graphics readers are said in the UI's language, without the
// internal package prefix (A50-P2).
func TestOsErrTextGraphicsReaders(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := newUXBarRig(t, lang)
		s := h.s
		_, err := gfxed.FromBytes(s.tr, "odd.bin", make([]byte, 77), nil)
		_, err2 := gfxed.FromBytes(s.tr, "x.ctm", []byte{1, 2}, nil)
		_, err3 := gfxed.FromBytes(s.tr, "x.zzz", nil, nil)
		for _, e := range []error{err, err2, err3, &gfxed.NotFLIError{Name: "a.fli"}} {
			if e == nil {
				t.Fatal("no error")
			}
			got := s.osErrText(e)
			if strings.Contains(got, "gfxfile:") || got == e.Error() {
				t.Errorf("%s: raw text %q", lang, got)
			}
		}
		if got := s.osErrText(err); !strings.Contains(got, "odd.bin") || !strings.Contains(got, "77") {
			t.Errorf("%s: %q", lang, got)
		}
	}
}

func TestOsErrTextTranslatesDiskNameErrors(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := memProject(t, lang, map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
		for _, err := range []error{disk.ErrEmptyName, disk.ErrNameLength, disk.ErrNameChar, fmt.Errorf("x: %w", disk.ErrNameLength)} {
			if got := h.s.osErrText(err); got == "" || got == err.Error() || strings.Contains(got, "{{") {
				t.Errorf("%s: %v gives %q", lang, err, got)
			}
		}
	}
}
