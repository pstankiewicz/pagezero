package ide

import (
	"context"
	"errors"

	"pagezero/internal/debugger"
	"pagezero/internal/vice/binmon"
)

// debugErrKey maps a debugger error to the id of a translated sentence that
// says what happened and what to do (the dbgerr_* locale keys). The raw text
// stays in DebugStatus.Err for the tooltip and the MCP tools. An address or
// watch error (MsgError) gives "": it has its own translation.
func debugErrKey(err error) string {
	var me *MsgError
	switch {
	case err == nil, errors.As(err, &me):
		return ""
	case errors.Is(err, ErrWritesBusy):
		return "dbgerr_busy"
	case errors.Is(err, debugger.ErrLineStepHalted):
		return "dbgerr_line_step"
	case errors.Is(err, debugger.ErrWriteCountDropped):
		return "dbgerr_write_count"
	case errors.Is(err, debugger.ErrExited), errors.Is(err, binmon.ErrClosed), errors.Is(err, ErrNoSession):
		return "dbgerr_exited"
	case errors.Is(err, debugger.ErrNoHalt):
		return "dbgerr_no_halt"
	case errors.Is(err, context.DeadlineExceeded):
		return "dbgerr_no_answer"
	case errors.Is(err, debugger.ErrMeasuring):
		return "dbgerr_measuring"
	case errors.Is(err, debugger.ErrUnsupported):
		return "dbgerr_unsupported"
	}
	return "dbgerr_other"
}

// ErrCoverageRunning is returned when the profiler would be restarted or
// stopped while a coverage run counts with it: both share VICE's one profiler
// run, so a restart would drop what the coverage run has counted so far
// (audit 48, A48-P3).
var ErrCoverageRunning = errors.New("a coverage run is using the profiler")

// ErrKey maps an error of a tool of the debug session (snapshots, rewind,
// the profiler, coverage, the timeline, the VIC capture, panel reads) to the
// id of a translated sentence that says what happened and what to do. The
// keys are the dbgerr_* ones and a few toolerr_* ones; "toolerr_other" means
// there is no sentence and the raw text must be quoted. The raw text is for
// the tooltip (audit 48, A48-P1, A48-P2, A48-R2).
func ErrKey(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrCoverageRunning):
		return "toolerr_coverage_running"
	case errors.Is(err, debugger.ErrNoTextMonitor):
		return "toolerr_no_text_monitor"
	case errors.Is(err, binmon.ErrFileName):
		return "toolerr_path_long"
	}
	if k := debugErrKey(err); k != "" && k != "dbgerr_other" {
		return k
	}
	return "toolerr_other"
}

// toolErr gives the key and the raw (clipped) text of a tool's error. A
// command VICE does not have (ErrUnsupported) gets the tool's own sentence,
// unsupported, when it has one.
func toolErr(err error, unsupported string) (key, raw string) {
	if err == nil {
		return "", ""
	}
	key = ErrKey(err)
	if unsupported != "" && errors.Is(err, debugger.ErrUnsupported) {
		key = unsupported
	}
	return key, clip(err.Error())
}
