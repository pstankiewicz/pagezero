package ui

import "pagezero/internal/xmega65"

// pointErrText is the text of a breakpoint's error, translated when it is
// one of the MEGA65 debugger's refusals (a breakpoint keeps the session's
// error as text, so they are told apart by it).
func (s *state) pointErrText(msg string) string {
	switch msg {
	case xmega65.ErrOneBreakpoint.Error():
		return s.tr.T("dbg_m65_one_breakpoint")
	case xmega65.ErrManyAddrs.Error():
		return s.tr.T("dbg_m65_many_addrs")
	case xmega65.ErrNoConditions.Error():
		return s.tr.T("dbg_m65_no_conditions")
	case xmega65.ErrNoLogpoints.Error():
		return s.tr.T("dbg_m65_no_logpoints")
	}
	return msg
}
