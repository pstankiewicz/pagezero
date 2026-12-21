package ide

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/vice/binmon"
)

// Debugger errors map to sentences with a next step; the raw text stays in
// the status (audit 47, A47-P1).
func TestDebugErrKey(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{fmt.Errorf("write $C000: binmon: command 0x02: %w", context.DeadlineExceeded), "dbgerr_no_answer"},
		{debugger.ErrNoHalt, "dbgerr_no_halt"},
		{debugger.ErrExited, "dbgerr_exited"},
		{fmt.Errorf("%w: eof", binmon.ErrClosed), "dbgerr_exited"},
		{fmt.Errorf("%w: %w", debugger.ErrLineStepHalted, context.DeadlineExceeded), "dbgerr_line_step"},
		{fmt.Errorf("%w: x", debugger.ErrWriteCountDropped), "dbgerr_write_count"},
		{debugger.ErrMeasuring, "dbgerr_measuring"},
		{debugger.ErrUnsupported, "dbgerr_unsupported"},
		{ErrWritesBusy, "dbgerr_busy"},
		{errors.New("debugger: cycle counter: the CPU moved while it was read"), "dbgerr_other"},
		{msgErr("addr_empty", "empty address"), ""},
	}
	for _, c := range cases {
		if got := debugErrKey(c.err); got != c.want {
			t.Errorf("%v: %q, want %q", c.err, got, c.want)
		}
	}
	d := &Debug{notify: func() {}}
	raw := fmt.Errorf("write $C000: binmon: command 0x02: %w", context.DeadlineExceeded)
	d.fail(raw)
	st := d.Status()
	if st.ErrKey != "dbgerr_no_answer" || st.Err != raw.Error() || !errors.Is(st.ErrCause, context.DeadlineExceeded) {
		t.Fatalf("%+v", st)
	}
}
