package mcp

import (
	"context"
	"errors"
	"fmt"
	"time"

	"pagezero/internal/cli"
	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

// The stop at READY: run's stop_at_ready and wait_stop's until_ready stop a
// BASIC program when it ends and let BASIC go on to READY.

// errNoReadyMachine is the refusal of the READY stop for a machine whose
// BASIC ROM the server does not know.
var errNoReadyMachine = errors.New("the stop at READY works on the C64 only: BASIC programs are debugged on the C64 only")

// readyHooks are the BASIC V2 ROM addresses of the stop at READY: the common
// end of END and STOP (entered also when the program runs off its last
// line), and the direct mode loop BASIC goes on to after READY. printed.
// The controller debugs BASIC programs on the C64 only, so only the C64's
// ROM addresses are here.
type readyHooks struct{ end, loop uint16 }

func readyHooksFor(machineID string) (readyHooks, error) {
	switch machineID {
	case "c64":
		return readyHooks{end: 0xA84B, loop: 0xA480}, nil
	}
	return readyHooks{}, errNoReadyMachine
}

// readyCondition holds while a program runs: CURLIN's high byte is $FF in
// direct mode, so the end hook never stops for a command typed at READY.
const readyCondition = "@cpu:$3a != $ff"

// armReady puts the stop at READY in: a breakpoint with the condition on
// the end hook. It works before run too (the breakpoint is applied when the
// program starts).
func (s *Server) armReady(ws *cli.Workspace) *toolResult {
	m, ok := ws.Project().MachineProfile()
	if !ok {
		return errResult("The project names no machine PageZero knows.")
	}
	h, err := readyHooksFor(m.ID)
	if err != nil {
		return errResult("Cannot stop at READY: " + err.Error() + ".")
	}
	ctl := s.controller()
	ctl.Breakpoints.SetProject(ws.Project())
	s.cmu.Lock()
	ours := s.readyAdded
	s.cmu.Unlock()
	b, exists := ctl.Breakpoints.GetAddr(h.end)
	added := false
	switch {
	case exists && !ours && b.Condition != readyCondition:
		// the agent's own breakpoint: never change its condition
		return errResult(fmt.Sprintf("There is a breakpoint at $%04X already (the stop at READY needs that address). Clear it with clear_breakpoint first.", h.end))
	case !exists:
		if ctl.Breakpoints.Len() >= maxBreakpoints {
			return errResult(fmt.Sprintf("Too many breakpoints (the limit is %d). Clear some with clear_breakpoint first.", maxBreakpoints))
		}
		ctl.Breakpoints.ToggleAddr(h.end)
		b, _ = ctl.Breakpoints.GetAddr(h.end)
		added = true
	}
	if b.Condition != readyCondition {
		ctl.Breakpoints.UpdateID(b.ID, func(x *ide.Breakpoint) { x.Condition = readyCondition })
	}
	ctl.BreakpointsChanged()
	s.cmu.Lock()
	s.readyAt = h
	s.readyAdded = s.readyAdded && exists || added
	s.cmu.Unlock()
	return nil
}

// disarmReady ends the stop at READY, which is per run: it removes the
// breakpoint armReady added (one the agent set itself stays) and forgets the
// hooks. It runs at stop and at a run that does not ask for the stop.
func (s *Server) disarmReady() {
	s.cmu.Lock()
	h, added := s.readyAt, s.readyAdded
	s.readyAt, s.readyAdded, s.readyByRun = readyHooks{}, false, false
	ctl := s.ctl
	s.cmu.Unlock()
	if h.end == 0 || ctl == nil {
		return
	}
	if added {
		if b, ok := ctl.Breakpoints.GetAddr(h.end); ok && b.Condition == readyCondition {
			ctl.Breakpoints.ToggleAddr(h.end)
			ctl.BreakpointsChanged()
		}
	}
}

// settleReady is called when the program stopped while the stop at READY is
// armed. At the end hook, or at a BASIC run time error, it lets BASIC go on
// to its direct mode loop (READY. and the error message are printed) and
// says how the program ended. ok is false for any other stop.
func (s *Server) settleReady(ctx context.Context, d *ide.Debug) (map[string]any, bool) {
	s.cmu.Lock()
	h := s.readyAt
	s.cmu.Unlock()
	st := d.Status()
	if h.end == 0 || !st.Stopped() || st.Stop == nil {
		return nil, false
	}
	sp := st.Stop
	info := map[string]any{}
	switch {
	case sp.PC == h.end:
		info["ended"] = "END"
		if sp.Registers.P&debugger.FlagC != 0 {
			info["ended"] = "BREAK"
		}
		if b, err := d.ReadMemory(0x39, 2); err == nil {
			info["basic_line"] = int(b[0]) | int(b[1])<<8
		}
	case sp.Reason == debugger.ReasonBasicError:
		info["ended"] = "error"
		info["error"] = sp.BasicText
		info["basic_line"] = sp.BasicLine
	default:
		return nil, false
	}
	prev := sp.Seq
	d.RunToAddr(h.loop)
	s.wait(ctx, 10*time.Second, func() bool { st := d.Status(); return st.Stopped() && stopSeq(d) != prev || !st.Active })
	info["ready"] = d.Status().Stopped() && d.Status().Stop != nil && d.Status().Stop.PC == h.loop
	return info, true
}

// atReadyNow reports whether BASIC is already at READY: the program of this
// run is loaded, RUN has been taken from the keyboard buffer and BASIC is in
// direct mode (CURLIN's high byte is $FF), so a program that ended before the
// stop at READY was armed is seen. The read pauses a running program for a
// moment.
func (s *Server) atReadyNow() bool {
	at := false
	_ = s.controller().WithHalted(func(h debugger.Halted) error {
		zp, err := h.Read(debugger.BankRAM, zpVarTab, zpCurLin+2-zpVarTab)
		if err != nil {
			return err
		}
		key, err := h.Read(debugger.BankRAM, zpKeyLen, 1)
		if err != nil {
			return err
		}
		end := int(zp[0]) | int(zp[1])<<8
		at = end > emptyProg && key[0] == 0 && zp[zpCurLin-zpVarTab+1] == 0xFF
		return nil
	})
	return at
}
