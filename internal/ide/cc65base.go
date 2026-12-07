package ide

import (
	"context"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
)

// cc65State is the frame of a cc65 function, found once per stop.
type cc65State struct {
	frame    cc65Frame
	ok, done bool
}

// cc65Base finds where the frame of the cc65 function f is at the stop (see
// cc65frame.go) by reading memory and running the function's prologue.
func (d *Debug) cc65Base(ctx context.Context, f debuginfo.Function, pc uint16, locals []debuginfo.Local) (cc65Frame, bool) {
	regParam := false
	for _, l := range locals {
		if l.CC65RegArg {
			regParam = true
		}
	}
	mem := make([]byte, 0, 0x10000)
	for _, base := range []uint16{0, 0x8000} {
		mv, err := d.sess.ReadMemory(ctx, debugger.BankCPU, base, 0x8000)
		if err != nil {
			return cc65Frame{}, false
		}
		mem = append(mem, mv.Data...)
	}
	spa := uint16(cc65SP)
	if sym, ok := d.dinfo().Lookup("sp"); ok && sym.Addr > 0 && sym.Addr < 0xFE {
		spa = sym.Addr // the label file of the link says where sp is
	}
	return cc65FrameBase(mem, f, pc, regParam, spa)
}

// regBank is the zero-page address of cc65's register bank, from the label
// file of the link.
func (d *Debug) regBank() (uint16, bool) {
	if sym, ok := d.dinfo().Lookup("regbank"); ok && sym.Addr > 0 && sym.Addr < 0xFA {
		return sym.Addr, true
	}
	return 0, false
}

// FormatLocal renders the value of a variable row the way the panels do.
func FormatLocal(v CVarRow) string { return debugger.FormatValue(v.Data) }
