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
