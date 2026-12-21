package ui

import (
	"errors"

	"pagezero/internal/ide"
)

// dbgErrSentence is the debugger's last problem as a sentence in the UI's
// language that says what to do (audit 47, A47-P1). The raw text of the
// debugger is in the tooltip of the message (dbgErrTip). Each ID is written
// out so the locale check can see it is used.
func (s *state) dbgErrSentence(ds ide.DebugStatus) string {
	switch ds.ErrKey {
	case "dbgerr_busy":
		return s.tr.T("dbgerr_busy")
	case "dbgerr_line_step":
		return s.tr.T("dbgerr_line_step")
	case "dbgerr_write_count":
		return s.tr.T("dbgerr_write_count")
	case "dbgerr_exited":
		return s.tr.T("dbgerr_exited")
	case "dbgerr_no_halt":
		return s.tr.T("dbgerr_no_halt")
	case "dbgerr_no_answer":
		return s.tr.T("dbgerr_no_answer")
	case "dbgerr_measuring":
		return s.tr.T("dbgerr_measuring")
	case "dbgerr_unsupported":
		return s.tr.T("dbgerr_unsupported")
	case "dbgerr_other":
		return s.tr.TF("dbgerr_other", map[string]any{"Detail": ds.Err})
	}
	var me *ide.MsgError
	if ds.ErrCause != nil && errors.As(ds.ErrCause, &me) {
		return s.errText(ds.ErrCause)
	}
	return ds.Err
}

// dbgErrTip is the tooltip of the dock's message: the debugger's own text
// when the message is a sentence made from it, else "".
func (s *state) dbgErrTip(msg string) string {
	ds := s.dbgStatus
	if ds.Err == "" || ds.ErrKey == "" || ds.ErrKey == "dbgerr_other" || msg != s.dbgErrSentence(ds) {
		return ""
	}
	return s.tr.TF("dbgerr_detail", map[string]any{"Detail": ds.Err})
}
