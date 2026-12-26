package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"pagezero/internal/cli"
	"strings"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

// The answer_keys tool: every time the BASIC program (or any KERNAL user)
// waits for a key, a key from a list goes into the keyboard buffer, until the
// screen shows a text, a number of answers were given, or the time is up.
//
// The program is known to wait when the CPU is at one of two places of the
// C64 KERNAL with the keyboard buffer empty ($C6 is 0):
//   - $F142 in GETIN ($F13E, reached through $FFE4 and the vector at $032A),
//     after "LDA $99 / BNE": the keyboard is the input device and the next
//     instruction "LDA $C6 / BEQ" would find nothing. BASIC GET, GET#0 and a
//     machine code program that calls GETIN come through here, also when they
//     poll without waiting.
//   - $E5D4 in the wait loop of the keyboard input line ($E5CD: "LDA $C6 /
//     STA $CC / STA $0292 / BEQ"), which INPUT and a direct-mode READY prompt
//     wait in. The condition keeps it to a running program: the READY prompt
//     is never answered. $3A != $FF alone is not enough (CURLIN is 0 after a
//     cold start and after END), so $9D < $80 is also required: BASIC sets
//     the direct-mode flag $9D = $80 for the READY prompt and a running
//     program has $9D = 0.
//
// A program that reads the keyboard matrix itself ($DC00, most games) never
// comes here; neither does one that changed the GETIN vector at $032A.
const (
	hookGetin = 0xF142
	hookInput = 0xE5D4
	condGetin = "@cpu:$c6 == $00"
	condInput = "(@cpu:$c6 == $00) && (@cpu:$3a != $ff) && (@cpu:$9d < $80)"
)

// After the last answer the program needs time to handle the key. The tool
// waits until the program waits for input again (a hook stops it), or the
// screen has not changed for answerQuiet, but not longer than answerSettle.
// Variables so that tests can shorten them.
var (
	answerSettle = 3 * time.Second
	answerQuiet  = 400 * time.Millisecond
)

// Limits of the tool.
const (
	maxAnswerItems = 32
	maxAnswerItem  = 64 // bytes of one item of the keys list
	maxAnswers     = 100000
)

var toolAnswerKeys = &tool{
	name: "answer_keys", title: "Answer every key wait of the program",
	description: "Answer every BASIC GET or INPUT (any read of the KERNAL keyboard buffer) of the running program with keys from a " +
		"list, one item for each wait, cycled, until the screen shows until_text (checked before each key is fed: the program is then left waiting, that key not given), max_answers waits were answered, or the timeout " +
		"passes (at most 120 s). C64, under the debugger (run with debug true): it stops the program at the KERNAL's GETIN and " +
		"input wait with the buffer empty, feeds the next item and lets the program go on, so the program is slowed by a stop for " +
		"each wait (combine with run warp). A key reading loop that polls GET answers on every poll. A program that reads the " +
		"keyboard matrix itself (most games) never waits here. Items use the type tool's notation ({return}, {up}, ...); an INPUT " +
		"needs {return} at the end. Returns why it ended (until_text, max_answers, timeout, stopped for another stop, interrupted), " +
		"the answers given, and the screen (rows with text, at most 25 lines). After the last answer it waits (up to 3 s) until the " +
		"program waits for input again or the screen is quiet; if not, message says the screen may be from before the last key ran.",
	schema: obj(map[string]any{
		"keys": map[string]any{
			"type": "array", "minItems": 1, "maxItems": maxAnswerItems,
			"items":       map[string]any{"type": "string", "maxLength": maxAnswerItem},
			"description": "The answers, in type notation, one for each wait, used in turn and cycled. One item answers every wait the same.",
		},
		"until_text":      strProp("Stop when the screen shows this text (any letter case), 1 to 200 characters.", 200),
		"max_answers":     intProp("Stop after this many answers. Default 100.", 1, maxAnswers),
		"timeout_seconds": intProp("How long to go on, 1 to 120. Default 30.", 1, 120),
		"graphics":        graphicsProp,
	}, "keys"),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Keys      []string `json:"keys"`
			UntilText string   `json:"until_text"`
			Max       int      `json:"max_answers"`
			Timeout   int      `json:"timeout_seconds"`
			Graphics  string   `json:"graphics"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		unicode, msg := parseGraphics(a.Graphics)
		if msg != "" {
			return errResult(msg)
		}
		if len(a.Keys) == 0 || len(a.Keys) > maxAnswerItems {
			return errResult(fmt.Sprintf("keys has 1 to %d items.", maxAnswerItems))
		}
		items := make([][]byte, len(a.Keys))
		for i, k := range a.Keys {
			if k == "" || len(k) > maxAnswerItem {
				return errResult(fmt.Sprintf("Each item of keys is 1 to %d characters.", maxAnswerItem))
			}
			b, err := petsciiKeys(k)
			if err != nil {
				return errResult(fmt.Sprintf("keys[%d]: %s.", i, err))
			}
			items[i] = b
		}
		if len(a.UntilText) > 200 || strings.ContainsAny(a.UntilText, "\r\n") {
			return errResult("until_text is up to 200 characters on one line.")
		}
		if a.Max < 0 || a.Max > maxAnswers {
			return errResult(fmt.Sprintf("max_answers is 1 to %d.", maxAnswers))
		}
		if a.Max == 0 {
			a.Max = 100
		}
		if a.Timeout < 0 || a.Timeout > 120 {
			return errResult("timeout_seconds is 1 to 120.")
		}
		if a.Timeout == 0 {
			a.Timeout = 30
		}
		mach, ws, r := s.liveMachine()
		if r != nil {
			return r
		}
		if mach != "c64" {
			return errResult("answer_keys works on the C64 only (it uses the C64 KERNAL's addresses).")
		}
		ctl := s.controller()
		d := ctl.Debug()
		if d == nil {
			return errResult("answer_keys needs the debugger: run with debug true.")
		}
		cleanup, r := armInputHooks(ctl, ws)
		if r != nil {
			return r
		}
		defer cleanup()

		var (
			answers, getin, input int
			item                  int
			pending               []byte
			reason                string
			lastSeq               uint64
			feedErr               error
			lines                 []string
			next                  time.Time
		)
		if sp := d.Status().Stop; sp != nil {
			lastSeq = sp.Seq
		}
		if d.Status().Stopped() {
			d.Continue()
		}
		seen := s.intr.Load()
		start := time.Now()
		done := s.wait(ctx, time.Duration(a.Timeout)*time.Second, func() bool {
			if s.intr.Load() != seen {
				reason = "interrupted"
				return true
			}
			st := d.Status()
			if !st.Active || st.State == debugger.Exited {
				reason = "program ended"
				return true
			}
			if st.Stopped() && st.Stop != nil && st.Stop.Seq != lastSeq {
				lastSeq = st.Stop.Seq
				pc := st.Stop.PC
				if pc != hookGetin && pc != hookInput {
					reason = "stopped"
					return true
				}
				if len(pending) == 0 {
					if answers >= a.Max {
						reason = "max_answers"
						return true
					}
					// the program waits for the next answer: if until_text is
					// already on the screen, this key is not given
					if a.UntilText != "" {
						sh, err := s.readScreen(mach, false, unicode)
						if err != nil {
							feedErr = err
							return true
						}
						lines = sh.lines()
						if sh.started && screenHas(lines, a.UntilText) {
							reason = "until_text"
							return true
						}
					}
					pending = items[item%len(items)]
					item++
					answers++
				}
				feedErr = ctl.WithHalted(func(h debugger.Halted) error {
					k, err := feedKeys(h, pending)
					pending = pending[k:]
					return err
				})
				if feedErr != nil {
					return true
				}
				if pc == hookGetin {
					getin++
				} else {
					input++
				}
				d.Continue()
				if answers >= a.Max && len(pending) == 0 {
					reason = "max_answers"
					return true
				}
			}
			if a.UntilText != "" && !time.Now().Before(next) {
				next = time.Now().Add(250 * time.Millisecond)
				sh, err := s.readScreen(mach, false, unicode)
				if err != nil {
					feedErr = err
					return true
				}
				lines = sh.lines()
				if sh.started && screenHas(lines, a.UntilText) {
					reason = "until_text"
					return true
				}
			}
			return false
		})
		if feedErr != nil {
			return screenError(feedErr)
		}
		if ctx.Err() != nil {
			return errResult("Cancelled.")
		}
		if !done || reason == "" {
			reason = "timeout"
		}
		settleNote := ""
		if reason == "max_answers" && answers > 0 && len(pending) == 0 {
			switch s.settleAfterAnswer(ctx, d, mach, unicode, lastSeq, seen) {
			case settleStopped:
				reason = "stopped"
			case settleInterrupted:
				reason = "interrupted"
			case settleTimeout:
				settleNote = "The screen may be from before the last key ran: the program did not wait for input again " +
					"and the screen kept changing for " + answerSettle.String() + ". Use wait_for_screen to see the result."
			}
			if ctx.Err() != nil {
				return errResult("Cancelled.")
			}
		}
		// leave the program running unless something else stopped it
		if st := d.Status(); reason != "stopped" && st.Stopped() && st.Stop != nil && (st.Stop.PC == hookGetin || st.Stop.PC == hookInput) {
			d.Continue()
		}
		if sh, err := s.readScreen(mach, false, unicode); err == nil {
			lines = sh.lines()
		}
		out := map[string]any{
			"reason": reason, "answers": answers, "getin_waits": getin, "input_waits": input,
			"seconds": time.Since(start).Round(10 * time.Millisecond).Seconds(),
			"screen":  compactLines(lines),
		}
		if reason == "stopped" {
			out["state"] = s.stateJSON(ctx, d)
		}
		if len(pending) > 0 {
			out["unfed_keys"] = len(pending)
		}
		if settleNote != "" {
			out["message"] = settleNote
		}
		return okResult(out)
	},
}

// settleAfterAnswer waits, after the last key was given and the program let
// go, until the program waits for a key again (a stop at one of the hooks
// newer than lastSeq) or the screen is quiet for answerQuiet. It says why it
// ended: only settleTimeout means the screen kept changing.
func (s *Server) settleAfterAnswer(ctx context.Context, d *ide.Debug, mach string, unicode bool, lastSeq, seen uint64) settleResult {
	var (
		prev    string
		changed = time.Now()
		next    time.Time
		res     = settleTimeout
	)
	s.wait(ctx, answerSettle, func() bool {
		if s.intr.Load() != seen {
			res = settleInterrupted
			return true
		}
		st := d.Status()
		if !st.Active || st.State == debugger.Exited {
			res = settleDone // the program ended: its screen is final
			return true
		}
		if st.Stopped() && st.Stop != nil && st.Stop.Seq != lastSeq {
			if st.Stop.PC == hookGetin || st.Stop.PC == hookInput {
				res = settleDone
			} else {
				res = settleStopped
			}
			return true
		}
		if time.Now().Before(next) {
			return false
		}
		next = time.Now().Add(50 * time.Millisecond)
		sh, err := s.readScreen(mach, false, unicode)
		if err != nil {
			res = settleDone // the caller reads the screen again
			return true
		}
		cur := strings.Join(sh.lines(), "\n")
		if cur != prev {
			prev, changed = cur, time.Now()
			return false
		}
		if time.Since(changed) >= answerQuiet {
			res = settleDone
			return true
		}
		return false
	})
	return res
}

// settleResult is why settleAfterAnswer ended.
type settleResult int

const (
	settleDone        settleResult = iota // waits for input again, quiet, program ended or read failed
	settleTimeout                         // the screen kept changing for answerSettle
	settleStopped                         // the program stopped elsewhere (breakpoint, READY, error)
	settleInterrupted                     // stop or pause came from the agent
)

// compactLines drops the trailing blanks of every row and the empty rows at
// the end, so the screen of the answer is short.
func compactLines(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.TrimRight(l, " ")
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

// armInputHooks puts the two conditional breakpoints of the key waits in (see
// the constants) and returns the function that takes them out. A breakpoint
// of the agent's own at either address is refused.
func armInputHooks(ctl *ide.Controller, ws *cli.Workspace) (func(), *toolResult) {
	ctl.Breakpoints.SetProject(ws.Project())
	var added []uint16
	cleanup := func() {
		for _, ad := range added {
			if _, ok := ctl.Breakpoints.GetAddr(ad); ok {
				ctl.Breakpoints.ToggleAddr(ad)
			}
		}
		if len(added) > 0 {
			ctl.BreakpointsChanged()
		}
	}
	for _, h := range []struct {
		addr uint16
		cond string
	}{{hookGetin, condGetin}, {hookInput, condInput}} {
		if _, ok := ctl.Breakpoints.GetAddr(h.addr); ok {
			cleanup()
			return nil, errResult(fmt.Sprintf("There is a breakpoint at $%04X already (the key wait detection needs that address). Clear it with clear_breakpoint first.", h.addr))
		}
		if ctl.Breakpoints.Len() >= maxBreakpoints {
			cleanup()
			return nil, errResult(fmt.Sprintf("Too many breakpoints (the limit is %d).", maxBreakpoints))
		}
		ctl.Breakpoints.ToggleAddr(h.addr)
		added = append(added, h.addr)
		if b, ok := ctl.Breakpoints.GetAddr(h.addr); ok {
			ctl.Breakpoints.UpdateID(b.ID, func(x *ide.Breakpoint) { x.Condition = h.cond })
		}
	}
	ctl.BreakpointsChanged()
	return cleanup, nil
}

// waitForKeyWait returns true when the program, running, comes to a wait for
// a key (the hooks of answer_keys) within d: the keys it was given are taken
// by then, because the hooks need an empty buffer. The program goes on at once.
// seen is the interrupt count of the call.
func (s *Server) waitForKeyWait(ctx context.Context, ctl *ide.Controller, ws *cli.Workspace, d time.Duration, seen uint64) (bool, *toolResult) {
	dbg := ctl.Debug()
	if dbg == nil || d <= 0 {
		return false, nil
	}
	cleanup, r := armInputHooks(ctl, ws)
	if r != nil {
		return false, r
	}
	var lastSeq uint64
	if sp := dbg.Status().Stop; sp != nil {
		lastSeq = sp.Seq
	}
	if st := dbg.Status(); st.Stopped() {
		if st.Stop == nil || st.Stop.PC != hookGetin && st.Stop.PC != hookInput {
			cleanup()
			return false, nil // stopped for another reason: it does not read keys
		}
		dbg.Continue()
	}
	hit := false
	s.wait(ctx, d, func() bool {
		if s.intr.Load() != seen {
			return true
		}
		st := dbg.Status()
		if !st.Active || st.State == debugger.Exited {
			return true
		}
		if st.Stopped() && st.Stop != nil && st.Stop.Seq != lastSeq {
			lastSeq = st.Stop.Seq
			if st.Stop.PC == hookGetin || st.Stop.PC == hookInput {
				hit = true
			}
			return true
		}
		return false
	})
	cleanup()
	if st := dbg.Status(); hit && st.Stopped() {
		dbg.Continue()
	}
	return hit, nil
}
