package ui

import (
	"errors"
	"io/fs"
	"os"
	"syscall"

	"pagezero/internal/editor/document"
)

// errEmptyPath and errNoFreeName are the errors of the file helpers that are
// the UI's own, so that osErrText can say them in the UI's language.
var (
	errEmptyPath  = errors.New("empty path")
	errNoFreeName = errors.New("no free file name")
	// errOutsideProject is a typed path outside the project folder.
	errOutsideProject = errors.New("outside the project")
)

// osErrText is the reason a file operation failed, in the UI's language and
// without the English text of the operating system ("open /x: permission
// denied"). Every status that shows the failure of a read or a write uses it.
// An error that is not about files (a validation text of an exporter) keeps
// its own text.
func (s *state) osErrText(err error) string {
	var en syscall.Errno
	switch {
	case err == nil:
		return ""
	case errors.Is(err, document.ErrBrokenLink):
		return s.tr.T("err_link_missing")
	case errors.Is(err, document.ErrTooLarge):
		return s.tr.T("err_file_too_large")
	case errors.Is(err, errEmptyPath):
		return s.tr.T("err_file_empty_path")
	case errors.Is(err, errOutsideProject):
		return s.tr.T("err_file_outside_project")
	case errors.Is(err, errNoFreeName):
		return s.tr.T("err_file_no_free_name")
	case errors.Is(err, fs.ErrNotExist):
		return s.tr.T("err_edit_missing")
	case errors.Is(err, fs.ErrPermission):
		return s.tr.T("err_edit_denied")
	case errors.Is(err, fs.ErrExist):
		return s.tr.T("err_file_exists")
	case errors.As(err, &en) && errnoDiskFull(en):
		return s.tr.T("err_file_full")
	case errors.As(err, &en) && errnoReadOnly(en):
		return s.tr.T("err_file_readonly")
	case errors.As(err, &en) && errnoNameTooLong(en):
		return s.tr.T("err_file_name_long")
	}
	var pe *fs.PathError
	var le *os.LinkError
	if errors.As(err, &pe) || errors.As(err, &le) || errors.As(err, &en) {
		return s.tr.T("err_file_other")
	}
	return err.Error()
}
