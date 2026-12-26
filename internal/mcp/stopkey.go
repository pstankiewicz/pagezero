package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"pagezero/internal/cli"
	"pagezero/internal/ide"
)

// {stop} in the type tool presses RUN/STOP for the program, not a PETSCII 3
// in the keyboard buffer (a program does not read 3 as a break).
//
// VICE's binary monitor can only put characters in the keyboard buffer; it
// has no key matrix input, and the keyboard scan of the KERNAL's IRQ rewrites
// $DC00 at once. What BASIC (and every program that calls the KERNAL's STOP
// at $FFE1) sees as RUN/STOP is the flag $91, which the scan sets to $7F while
// the key is down. So the tool makes that flag: it stops the program at the
// KERNAL's STOP routine ($F6ED, the target of the vector at $0328, "LDA $91 /
// CMP #$7F"), writes $7F into $91 and lets the program go on. The program then
// sees the key down at its next STOP check, exactly once. A program that
// reads the matrix itself ($DC01 bit 7) does not see this key; nor does one
// that does not call STOP or whose vector at $0328 was changed: then
// stop_pressed is false and the message says so.
const (
	hookStop     = 0xF6ED // the KERNAL's STOP routine, "LDA $91"
	stkeyAddr    = 0x91   // STKEY: $7F while RUN/STOP is down
	stkeyDown    = 0x7F
	stopKeyToken = "stop"
)

// stopKeyWait is how long the program may take to reach a STOP check (a
// variable so that tests can shorten it).
var stopKeyWait = 3 * time.Second

// splitStop cuts the text of the type tool at its {stop} keys. It returns the
// parts between them (one more than stops).
func splitStop(text string) (parts []string, stops int) {
	start := 0
	for i := 0; i < len(text); {
		if text[i] != '{' {
			i++
			continue
		}
		end := strings.IndexByte(text[i:], '}')
		if end < 0 {
			break // petsciiKeys reports it
		}
		if strings.EqualFold(strings.TrimSpace(text[i+1:i+end]), stopKeyToken) {
			parts = append(parts, text[start:i])
			start = i + end + 1
			stops++
		}
		i += end + 1
	}
	return append(parts, text[start:]), stops
}

// pressStop presses RUN/STOP once (see the constants). It returns whether the
// program came to a STOP check and took the key, and a message when not.
func (s *Server) pressStop(ctx context.Context, ctl *ide.Controller, d *ide.Debug, seen uint64) (bool, string) {
	if _, ok := ctl.Breakpoints.GetAddr(hookStop); ok {
		return false, fmt.Sprintf("There is a breakpoint at $%04X already (the RUN/STOP key needs that address). Clear it with clear_breakpoint first.", hookStop)
	}
	if ctl.Breakpoints.Len() >= maxBreakpoints {
		return false, fmt.Sprintf("Too many breakpoints (the limit is %d).", maxBreakpoints)
	}
	ctl.Breakpoints.ToggleAddr(hookStop)
	ctl.BreakpointsChanged()
	var lastSeq uint64
	if sp := d.Status().Stop; sp != nil {
		lastSeq = sp.Seq
	}
	hit := false
	s.wait(ctx, stopKeyWait, func() bool {
		if s.intr.Load() != seen {
			return true
		}
		st := d.Status()
		if !st.Active {
			return true
		}
		if st.Stopped() && st.Stop != nil && st.Stop.Seq != lastSeq {
			lastSeq = st.Stop.Seq
			hit = st.Stop.PC == hookStop
			return true
		}
		return false
	})
	var perr error
	if hit {
		_, perr = d.PokeMemory(stkeyAddr, []byte{stkeyDown})
	}
	if _, ok := ctl.Breakpoints.GetAddr(hookStop); ok {
		ctl.Breakpoints.ToggleAddr(hookStop)
		ctl.BreakpointsChanged()
	}
	syncCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	d.WaitBreakpointsSynced(syncCtx)
	cancel()
	if st := d.Status(); st.Stopped() && st.Stop != nil && st.Stop.PC == hookStop {
		d.Continue()
		s.wait(ctx, 2*time.Second, func() bool { return !d.Status().Stopped() }) // the next call must find it running
	}
	switch {
	case perr != nil:
		return false, "Cannot press RUN/STOP: " + cli.OneLine(perr.Error(), 200) + "."
	case !hit:
		return false, "The program did not call the KERNAL's STOP check within " + stopKeyWait.String() +
			" (it may read the keyboard matrix itself, have its own STOP vector, or be stopped elsewhere), so RUN/STOP was not pressed."
	}
	return true, ""
}
