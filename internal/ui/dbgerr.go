package ui

import (
	"errors"
	"image"
	"image/color"
	"time"

	"pagezero/internal/ide"
	"pagezero/internal/vice"
)

// dbgErrSentence is the debugger's last problem as a sentence in the UI's
// language that says what to do (audit 47, A47-P1). The raw text of the
// debugger is in the tooltip of the message (dbgErrTip). Each ID is written
// out so the locale check can see it is used.
func (s *state) dbgErrSentence(ds ide.DebugStatus) string {
	if ds.ErrKey == "dbgerr_other" {
		return s.tr.TF("dbgerr_other", map[string]any{"Detail": ds.Err})
	}
	if m, ok := s.errKeySentence(ds.ErrKey); ok {
		return m
	}
	var me *ide.MsgError
	if ds.ErrCause != nil && errors.As(ds.ErrCause, &me) {
		return s.errText(ds.ErrCause)
	}
	return ds.Err
}

// errKeySentence is the sentence of an error key (ide.ErrKey) that needs no
// detail; false for a key without one.
func (s *state) errKeySentence(key string) (string, bool) {
	switch key {
	case "dbgerr_busy":
		return s.tr.T("dbgerr_busy"), true
	case "dbgerr_line_step":
		return s.tr.T("dbgerr_line_step"), true
	case "dbgerr_write_count":
		return s.tr.T("dbgerr_write_count"), true
	case "dbgerr_exited":
		return s.tr.T("dbgerr_exited"), true
	case "dbgerr_no_halt":
		return s.tr.T("dbgerr_no_halt"), true
	case "dbgerr_no_answer":
		return s.tr.T("dbgerr_no_answer"), true
	case "dbgerr_measuring":
		return s.tr.T("dbgerr_measuring"), true
	case "dbgerr_unsupported":
		return s.tr.T("dbgerr_unsupported"), true
	case "dbgerr_builtin":
		return s.tr.T("dbgerr_builtin"), true
	case "toolerr_coverage_running":
		return s.tr.T("toolerr_coverage_running"), true
	case "toolerr_no_text_monitor":
		return s.tr.T("toolerr_no_text_monitor"), true
	case "toolerr_no_profiler":
		return s.tr.T("toolerr_no_profiler"), true
	case "toolerr_no_raster":
		return s.tr.T("toolerr_no_raster"), true
	case "toolerr_path_long":
		return s.tr.T("toolerr_path_long"), true
	}
	return "", false
}

// toolErrSentence is the error of a tool of the debug session (snapshots,
// rewind, the profiler, coverage, the timeline, the VIC capture, the panel
// reads) as a sentence in the UI's language with the next step (audit 48,
// A48-P1, A48-P2, A48-R2). An error without a sentence of its own quotes
// the tool's text. key is ide.ErrKey of the error, raw its text.
func (s *state) toolErrSentence(key, raw string) string {
	if m, ok := s.errKeySentence(key); ok {
		return m
	}
	if key == "" {
		return raw
	}
	return s.tr.TF("toolerr_other", map[string]any{"Detail": raw})
}

// toolErrTip is the tooltip of a tool's error line: the tool's own text when
// the line shows a sentence made from it, else "".
func (s *state) toolErrTip(key, raw string) string {
	if raw == "" {
		return ""
	}
	if _, ok := s.errKeySentence(key); !ok {
		return ""
	}
	return s.tr.TF("dbgerr_detail", map[string]any{"Detail": raw})
}

// viceErrText is toolErrSentence of an error value.
func (s *state) viceErrText(err error) string {
	return s.toolErrSentence(ide.ErrKey(err), firstLine(err))
}

// errTip shows tip over the area r of the dock painter's rows (an error line
// that shows a sentence) and gives the area the line and the tip as its
// screen reader name.
func (s *state) errTip(pp *dockPainter, r image.Rectangle, label, tip string) {
	if tip == "" {
		return
	}
	r = r.Add(pp.org)
	s.dockTip(pp, r, s.dbg.mouse.In(r), tip)
	semOnly(pp.gtx, r, sem{label: label, desc: tip})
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

// errCols is pp.cols of an error line with errTip over it.
func (s *state) errCols(pp *dockPainter, x0, row, col int, text string, c color.NRGBA, tip string) {
	pp.cols(x0, row, col, text, c)
	d := s.dbg
	x := x0 + col*d.cw
	s.errTip(pp, image.Rect(x, row*d.rowH, x+(len([]rune(text))+2)*d.cw, (row+1)*d.rowH), text, tip)
}

// viceStartText is the status line, in the UI's language, of a start of VICE
// that failed in a known way (audit 52, A52-P2): no answer in time, VICE
// quit while starting, the program could not be run, no free monitor port,
// the previous emulator still closing, or another start error (its first line
// is quoted inside the sentence). ok is false for an error that is not a start
// error, which is quoted raw. The full technical text stays in Problems.
func (s *state) viceStartText(err error) (txt string, ok bool) {
	if errors.Is(err, vice.ErrAlreadyRunning) {
		return s.tr.T("status_vice_start_busy"), true
	}
	var se *vice.StartError
	if !errors.As(err, &se) {
		return "", false
	}
	switch se.Kind {
	case vice.StartTimeout:
		secs := int((se.Timeout + time.Second - 1) / time.Second)
		return s.tr.TF("status_vice_start_timeout", map[string]any{"Seconds": secs}), true
	case vice.StartExited:
		if se.Detail == "" {
			return s.tr.T("status_vice_exited"), true
		}
		return s.tr.TF("status_vice_start_exited", map[string]any{"Detail": se.Detail}), true
	case vice.StartNotRun:
		return s.tr.TF("status_vice_start_not_run", map[string]any{"Detail": s.osErrText(se.Err)}), true
	case vice.StartPortTaken:
		return s.tr.T("status_vice_start_port"), true
	case vice.StartOther:
		return s.tr.TF("status_vice_start_other", map[string]any{"Detail": firstLine(se.Err)}), true
	}
	return "", false
}
