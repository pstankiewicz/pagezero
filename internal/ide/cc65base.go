package ide

import (
	"context"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
)

// cc65State is the frame of a cc65 function, found once per stop.
type cc65State struct {
	base     uint16
	ok, done bool
}

// cc65Base finds where the frame of the cc65 function f is at the stop (see
// cc65frame.go) by reading memory and running the function's prologue.
func (d *Debug) cc65Base(ctx context.Context, f debuginfo.Function, pc uint16, locals []debuginfo.Local) (uint16, bool) {
	regParam := false
	for _, l := range locals {
		if l.Class == "auto" && !l.HasOffset && !l.HasAddr && l.Loc == nil {
			regParam = true
		}
	}
	mem := make([]byte, 0, 0x10000)
	for _, base := range []uint16{0, 0x8000} {
		mv, err := d.sess.ReadMemory(ctx, debugger.BankCPU, base, 0x8000)
		if err != nil {
			return 0, false
		}
		mem = append(mem, mv.Data...)
	}
	return cc65FrameBase(mem, f, pc, regParam)
}

// FormatLocal renders the value of a variable row the way the panels do.
func FormatLocal(v CVarRow) string { return debugger.FormatValue(v.Data) }
