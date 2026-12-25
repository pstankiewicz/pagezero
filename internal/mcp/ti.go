package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"time"

	"pagezero/internal/cli"
	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

// run's ti option: the jiffy clock TI is the three bytes $A0 (high) to $A2
// (low), counted up 60 times a second by the KERNAL's IRQ; rnd(-ti) seeds
// BASIC's random numbers with it.

const (
	zpTI  = 0xA0
	maxTI = 24*60*60*60 - 1 // 5183999: a day of jiffies
	// hookRun is the BASIC RUN statement ($A871: PHP / LDA #0 / JSR $FF90).
	// The condition keeps it to a RUN typed in direct mode, which is what the
	// emulator's autostart does.
	hookRun = 0xA871
	condRun = "@cpu:$3a == $ff"
)

// runHookWait is how long run waits for the autostart to reach RUN.
var runHookWait = 8 * time.Second

// parseTI reads the ti argument: nothing, a number or "random".
func parseTI(raw json.RawMessage) (v uint32, use bool, msg string) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return 0, false, ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if s != "random" {
			return 0, false, "ti is a number from 0 to 5183999 or \"random\"."
		}
		return uint32(rand.IntN(maxTI + 1)), true, ""
	}
	var n float64
	if json.Unmarshal(raw, &n) != nil || n != float64(int64(n)) || n < 0 || n > maxTI {
		return 0, false, "ti is a number from 0 to 5183999 or \"random\"."
	}
	return uint32(n), true, ""
}

// armRunHook puts a conditional breakpoint at BASIC's RUN statement; the
// returned function takes it out. A breakpoint of the agent's own there is
// refused.
func armRunHook(ctl *ide.Controller, ws *cli.Workspace) (func(), *toolResult) {
	ctl.Breakpoints.SetProject(ws.Project())
	if _, ok := ctl.Breakpoints.GetAddr(hookRun); ok {
		return nil, errResult(fmt.Sprintf("There is a breakpoint at $%04X already (ti needs that address). Clear it with clear_breakpoint first.", hookRun))
	}
	if ctl.Breakpoints.Len() >= maxBreakpoints {
		return nil, errResult(fmt.Sprintf("Too many breakpoints (the limit is %d).", maxBreakpoints))
	}
	ctl.Breakpoints.ToggleAddr(hookRun)
	if b, ok := ctl.Breakpoints.GetAddr(hookRun); ok {
		ctl.Breakpoints.UpdateID(b.ID, func(x *ide.Breakpoint) { x.Condition = condRun })
	}
	ctl.BreakpointsChanged()
	done := false
	return func() {
		if done {
			return
		}
		done = true
		if _, ok := ctl.Breakpoints.GetAddr(hookRun); ok {
			ctl.Breakpoints.ToggleAddr(hookRun)
			ctl.BreakpointsChanged()
		}
	}, nil
}

// applyTI writes TI. Under the debugger it first waits (up to runHookWait)
// for the autostart to stop at RUN and lets the program go on after the
// write; if that does not come, TI is written at once ("late").
//
// The third result is the Seq of the RUN hook stop that applyTI continued (0
// when it did not): settleRun must not act on that stop again.
func (s *Server) applyTI(ctx context.Context, ctl *ide.Controller, ws *cli.Workspace, v uint32, debug bool) (any, string, uint64) {
	write := func() error {
		return ctl.WithHalted(func(h debugger.Halted) error {
			return h.Write(debugger.BankRAM, zpTI, []byte{byte(v >> 16), byte(v >> 8), byte(v)})
		})
	}
	applied := "after the start"
	if d := ctl.Debug(); debug && d != nil {
		var last uint64
		atStart := false
		if st := d.Status(); st.Stop != nil {
			last = st.Stop.Seq
			atStart = st.Stopped() && st.Stop.PC == hookRun
		}
		hit := false
		var hitSeq uint64
		seen := s.intr.Load()
		s.wait(ctx, runHookWait, func() bool {
			st := d.Status()
			if s.intr.Load() != seen || !st.Active {
				return true
			}
			// A stop at RUN that came before this wait began counts too (with
			// warp the boot is over in a moment).
			if st.Stopped() && st.Stop != nil && (st.Stop.Seq != last || atStart) && st.Stop.PC == hookRun {
				hit = true
				hitSeq = st.Stop.Seq
				return true
			}
			return false
		})
		if hit {
			err := write()
			d.Continue()
			if err != nil {
				return v, "failed: " + cli.OneLine(err.Error(), 200), hitSeq
			}
			return v, "before RUN", hitSeq
		}
		applied = "late (RUN was not seen)"
	}
	if err := write(); err != nil {
		return v, "failed: " + cli.OneLine(err.Error(), 200), 0
	}
	return v, applied, 0
}

// settleRun leaves the program running after run's own business (the RUN
// hook, warp). It lets go of two kinds of stop only: one at run's own RUN hook
// (hook is true when run armed it, and armRunHook refuses a breakpoint of the
// user's at that address) and one nobody asked for (ReasonOther: the emulator
// halted by a command or at reset). A breakpoint of the user, a BASIC error
// and the stop at READY stay. continued is the Seq of the hook stop that
// applyTI has continued already: settleRun first waits until the debugger
// publishes that this stop is over, so it never continues the same stop twice
// (the second Continue would let go of a user breakpoint hit right after).
func (s *Server) settleRun(ctx context.Context, d *ide.Debug, hook bool, continued uint64) {
	if d == nil {
		return
	}
	if continued != 0 {
		s.wait(ctx, 3*time.Second, func() bool {
			n := d.Status()
			return !n.Active || !n.Stopped() || n.Stop == nil || n.Stop.Seq != continued
		})
	}
	st := d.Status()
	if !st.Active || !st.Stopped() || st.Stop == nil || st.Stop.Seq == continued {
		return
	}
	if (hook && st.Stop.PC == hookRun) || st.Stop.Reason == debugger.ReasonOther {
		seq := st.Stop.Seq
		d.Continue()
		s.wait(ctx, 3*time.Second, func() bool {
			n := d.Status()
			return !n.Active || !n.Stopped() || n.Stop == nil || n.Stop.Seq != seq
		})
	}
}
