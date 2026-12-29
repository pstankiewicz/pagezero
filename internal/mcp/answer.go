package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"pagezero/internal/cli"
	"strings"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/lang/basic"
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
// waits until the program waits for input again (a hook stops it), stops
// elsewhere or ends, but not longer than answerSettle. A quiet screen is no
// sign that the key was handled: a BASIC program can compute for seconds
// without printing (feedback 56). A variable so that tests can shorten it.
var answerSettle = 3 * time.Second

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
		"the answers given (only answers the program read in full), and the screen (rows with text, at most 25 lines). After the last " +
		"answer it waits (up to 3 s) until the program waits for input again; if not, message says the screen may be from before the " +
		"last key ran. No fed key is left unread at return: keys of the last answer the program has not read are taken out of the " +
		"keyboard buffer again (unfed_keys counts them with the keys never fed), and buffer_left is what is still in the buffer, in type notation.",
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
		// The status can be older than the session (the events and a pending
		// Continue travel on goroutines): let it catch up, else a stop that
		// was already there looks new, or a stop is not seen to be one. The
		// baseline comes before the hooks are armed: after that the program
		// can stop at one at any moment, and that stop must not be the baseline.
		s.wait(ctx, controlWait, d.Current)
		var lastSeq uint64
		if sp := d.Status().Stop; sp != nil {
			lastSeq = sp.Seq
		}
		hooksOut, r := armInputHooks(ctl, ws)
		if r != nil {
			return r
		}
		cleaned := false
		cleanup := func() {
			if !cleaned {
				cleaned = true
				hooksOut()
			}
		}
		defer cleanup()

		var (
			answers, getin, input int
			item                  int
			pending               []byte
			lastFed               []byte // the keys of the last feed (the buffer was empty before it)
			reason                string
			feedErr               error
			lines                 []string
			next                  time.Time
		)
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
					if k > 0 {
						lastFed = pending[:k]
					}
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
		// No key the tool fed stays unread when it returns: what the program
		// has not taken of the last feed goes out of the buffer again. Not
		// while the KERNAL is in the middle of taking a key (see
		// kernalBufBusy): a running program is let go a moment and halted
		// again, a few times; after that, or on a stopped program, the
		// buffer stays as it is and buffer_left shows it.
		takeBack := func() (int, []byte, bool) {
			for try := 0; ; try++ {
				if st := d.Status(); !st.Active || st.State == debugger.Exited {
					return 0, nil, false
				}
				var (
					back int
					left []byte
					busy bool
				)
				err := ctl.WithHalted(func(h debugger.Halted) error {
					var err error
					back, left, busy, err = takeBackKeys(h, lastFed)
					return err
				})
				if err != nil {
					return 0, nil, false
				}
				if !busy || try+1 >= takeBackTries || d.Status().Stopped() {
					return back, left, true
				}
				time.Sleep(takeBackRetry)
			}
		}
		// Before every return: the hooks go out and must have reached the
		// emulator, then a stop at one is let go (unless something else
		// stopped the program); else the program could stay stopped at a
		// breakpoint that is gone.
		finish := func() {
			cleanup()
			hooks := []uint16{hookGetin, hookInput}
			if reason == "stopped" {
				hooks = nil // the program stays at the stop that ended the call
			}
			s.afterHooks(ctx, d, hooks...)
		}
		if feedErr != nil {
			takeBack()
			finish()
			return screenError(feedErr)
		}
		if ctx.Err() != nil {
			takeBack()
			finish()
			return errResult("Cancelled.")
		}
		if !done || reason == "" {
			reason = "timeout"
		}
		settleNote := ""
		if reason == "max_answers" && answers > 0 && len(pending) == 0 {
			switch s.settleAfterAnswer(ctx, d, lastSeq, seen) {
			case settleStopped:
				reason = "stopped"
			case settleInterrupted:
				reason = "interrupted"
			case settleTimeout:
				settleNote = "The screen may be from before the last key ran: the program did not wait for input again " +
					"within " + answerSettle.String() + " (it may still be handling the key). Use wait_for_screen to see the result."
			}
			if ctx.Err() != nil {
				takeBack()
				finish()
				return errResult("Cancelled.")
			}
		}
		back, left, readBuf := takeBack()
		// an answer counts when the program read all of its keys
		unfed := len(pending) + back
		if unfed > 0 && answers > 0 {
			answers--
		}
		// Leave the program running unless something else stopped it.
		finish()
		if sh, err := s.readScreen(mach, false, unicode); err == nil {
			lines = sh.lines()
		}
		out := map[string]any{
			"reason": reason, "answers": answers, "getin_waits": getin, "input_waits": input,
			"seconds": time.Since(start).Round(10 * time.Millisecond).Seconds(),
			"screen":  compactLines(lines),
		}
		if readBuf {
			out["buffer_left"] = keysText(left)
		}
		if reason == "stopped" {
			out["state"] = s.stateJSON(ctx, d)
		}
		if unfed > 0 {
			out["unfed_keys"] = unfed
		}
		if settleNote != "" {
			out["message"] = settleNote
		}
		return okResult(out)
	},
}

// takeBackKeys takes out of the KERNAL keyboard buffer the keys of the last
// feed that the program has not read, and returns how many it took and the
// keys that are left. Every feed starts with an empty buffer (the hooks need
// $C6 = 0) and the KERNAL reads from the front, so the unread keys of the
// feed are its tail at the front of the buffer; keys behind them are not the
// tool's and stay. When the CPU is in the KERNAL's buffer code (busy, see
// kernalBufBusy) nothing is changed and left is the whole buffer.
func takeBackKeys(h debugger.Halted, fed []byte) (back int, left []byte, busy bool, err error) {
	cnt, err := h.Read(debugger.BankRAM, keyCount, 1)
	if err != nil {
		return 0, nil, false, err
	}
	n := int(cnt[0])
	if n == 0 {
		return 0, nil, false, nil
	}
	if n > kernalBufMax {
		return 0, nil, false, fmt.Errorf("the keyboard buffer count $C6 is %d", n)
	}
	buf, err := h.Read(debugger.BankRAM, keyBuf, n)
	if err != nil {
		return 0, nil, false, err
	}
	j := unreadFed(buf, fed)
	if j == 0 {
		return 0, buf, false, nil
	}
	pc, err := h.PC()
	if err != nil {
		return 0, buf, false, err
	}
	if kernalBufBusy(pc) {
		return 0, buf, true, nil
	}
	rest := append([]byte(nil), buf[j:]...)
	if len(rest) > 0 {
		if err := h.Write(debugger.BankRAM, keyBuf, rest); err != nil {
			return 0, buf, false, err
		}
	}
	if err := h.Write(debugger.BankRAM, keyCount, []byte{byte(len(rest))}); err != nil {
		return 0, buf, false, err
	}
	return j, rest, false, nil
}

// How often the take-back halts a running program that is in the KERNAL's
// buffer code, and how long it lets it run in between.
const (
	takeBackTries = 5
	takeBackRetry = 10 * time.Millisecond
)

// kernalBufBusy says whether pc is in C64 KERNAL code that has read the
// keyboard buffer count $C6 and acts on it, so that a change of $C6 and of
// the buffer now corrupts memory or the buffer (audit 73, R73-P2). The
// addresses are those of KERNAL 901227-03:
//   - $E5B4-$E5C5, the buffer read (LP2: "LDY $0277 / LDX #0 / LDA $0278,X /
//     STA $0277,X / INX / CPX $C6 / BNE / DEC $C6"): with $C6 lowered under X
//     the loop runs until X wraps and copies 255 bytes over $0278-$0376
//     (the vectors at $0314) and $C6 ends as $FF;
//   - $F144-$F149 in GETIN, after "LDA $C6" found keys: "BEQ / SEI / JMP
//     $E5B4";
//   - $E5CF-$E5E9 in the input line wait, after "LDA $C6" found keys:
//     "STA $CC / STA $0292 / BEQ / SEI / ... / JSR $EA13 / JSR $E5B4", with
//     the cursor routine it calls on the way, $EA13-$EA30;
//   - $EB37-$EB41 in the keyboard scan, between "LDX $C6" and "STX $C6",
//     which would undo the take-back with stale keys.
//
// A halt in an interrupt handler that interrupted one of these before its
// SEI is not seen (only the PC is known).
func kernalBufBusy(pc uint16) bool {
	switch {
	case pc >= 0xE5B4 && pc <= 0xE5C5,
		pc >= 0xF144 && pc <= 0xF149,
		pc >= 0xE5CF && pc <= 0xE5E9,
		pc >= 0xEA13 && pc <= 0xEA30,
		pc >= 0xEB37 && pc <= 0xEB41:
		return true
	}
	return false
}

// unreadFed returns how many keys at the front of buf are the unread tail of
// fed: the longest tail that matches.
func unreadFed(buf, fed []byte) int {
	for j := min(len(buf), len(fed)); j > 0; j-- {
		if bytes.Equal(buf[:j], fed[len(fed)-j:]) {
			return j
		}
	}
	return 0
}

// keysText writes PETSCII keys in the notation of the type tool: the plain
// characters as they are, other codes as {name} or {$xx}.
func keysText(keys []byte) string {
	var b strings.Builder
	for _, k := range keys {
		switch {
		case k == 0x0d:
			b.WriteString("{return}")
		case k >= ' ' && k <= ']' && k != '\\':
			b.WriteByte(k)
		default:
			if name, ok := basic.ControlName(k); ok {
				if got, err := petsciiKeys("{" + name + "}"); err == nil && len(got) == 1 && got[0] == k {
					b.WriteString("{" + name + "}")
					continue
				}
			}
			fmt.Fprintf(&b, "{$%02x}", k)
		}
	}
	return b.String()
}

// settleAfterAnswer waits, after the last key was given and the program let
// go, until the program waits for a key again (a stop at one of the hooks
// newer than lastSeq): only then has it surely handled the key. It says why
// it ended: settleTimeout means it did not wait again within answerSettle.
func (s *Server) settleAfterAnswer(ctx context.Context, d *ide.Debug, lastSeq, seen uint64) settleResult {
	res := settleTimeout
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
		return false
	})
	return res
}

// settleResult is why settleAfterAnswer ended.
type settleResult int

const (
	settleDone        settleResult = iota // waits for input again, or the program ended
	settleTimeout                         // no wait for input within answerSettle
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
	// The status must be the session's own, and the baseline stop is read
	// before the hooks go in (a stop at one of them must not be the baseline).
	s.wait(ctx, controlWait, dbg.Current)
	var lastSeq uint64
	if sp := dbg.Status().Stop; sp != nil {
		lastSeq = sp.Seq
	}
	cleanup, r := armInputHooks(ctl, ws)
	if r != nil {
		return false, r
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
	// The hooks must be gone from the emulator before the program goes on,
	// else it could stop at one again and stay stopped; then any stop at
	// one is let go, also one the wait above did not see.
	s.afterHooks(ctx, dbg, hookGetin, hookInput)
	return hit, nil
}
