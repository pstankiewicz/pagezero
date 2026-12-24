package ui

import (
	"errors"
	"io/fs"
	"os"
	"syscall"

	"pagezero/internal/disk"
	"pagezero/internal/editor/document"
	"pagezero/internal/gfx/gfxfile"
	"pagezero/internal/settings"
	"pagezero/internal/ui/gfxed"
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
	case isSettingsEditErr(err):
		return s.settingsEditErrText(err)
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
	case errors.Is(err, disk.ErrEmptyName):
		return s.tr.TF("disk_name_empty", map[string]any{"Value": ""})
	case errors.Is(err, disk.ErrNameLength):
		return s.tr.TF("disk_name_long", map[string]any{"Value": ""})
	case errors.Is(err, disk.ErrNameChar):
		return s.tr.T("disk_err_name_char")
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
	var fe *gfxfile.FormatError
	var ng *gfxed.NotGraphicsError
	var nf *gfxed.NotFLIError
	var bs *gfxed.BinSizeError
	switch {
	case errors.As(err, &fe):
		return s.tr.TF("err_gfx_format", map[string]any{"Format": fe.Format, "Detail": fe.Detail()})
	case errors.As(err, &ng):
		return s.tr.TF("err_gfx_not_graphics", map[string]any{"Name": ng.Name})
	case errors.As(err, &nf):
		return s.tr.TF("err_gfx_not_fli", map[string]any{"Name": nf.Name})
	case errors.As(err, &bs):
		return s.tr.TF("err_gfx_bin_size", map[string]any{"Name": bs.Name, "Size": bs.Size})
	}
	var pe *fs.PathError
	var le *os.LinkError
	if errors.As(err, &pe) || errors.As(err, &le) || errors.As(err, &en) {
		return s.tr.T("err_file_other")
	}
	return err.Error()
}

func isSettingsEditErr(err error) bool {
	var ee *settings.EditError
	return errors.As(err, &ee)
}

// settingsEditErrText says why an edit of the settings file was refused
// (R65E-B1): the file has an error, the edit would break it, or the key is
// written in a form that cannot be changed in place. Nothing was written.
func (s *state) settingsEditErrText(err error) string {
	var ee *settings.EditError
	if !errors.As(err, &ee) {
		return ""
	}
	data := map[string]any{"Line": ee.Line, "Key": ee.Key}
	switch ee.Kind {
	case settings.EditBroken:
		return s.tr.TF("err_settings_broken", data)
	case settings.EditWouldBreak:
		return s.tr.TF("err_settings_would_break", data)
	}
	return s.tr.TF("err_settings_not_simple", data)
}
