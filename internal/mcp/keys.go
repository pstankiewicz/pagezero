package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"pagezero/internal/cli"
	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/lang/basic"
)

// The type tool: keys go into the KERNAL keyboard buffer of the running
// program, at most as many as the buffer has room for at a time.

// Limits of the type tool.
const (
	maxTypeText  = 1024 // bytes of the text argument
	maxTypeKeys  = 512  // PETSCII codes after the names are read
	kernalBufMax = 10   // the KERNAL's buffer size when $0289 says nonsense
)

// The KERNAL keyboard buffer of the C64 and the VIC-20: the keys at $0277,
// their count at $C6 and the buffer size at $0289.
const (
	keyBuf    = 0x0277
	keyCount  = 0xC6
	keyBufLen = 0x0289
)

// keyAliases are names the tool takes besides petcat's.
var keyAliases = map[string]byte{
	"right": 0x1d, "enter": 0x0d, "space": 0x20, "delete": 0x14, "backspace": 0x14,
	"insert": 0x94, "clear": 0x93, "f1": 0x85, "f2": 0x89, "f3": 0x86, "f4": 0x8a,
	"f5": 0x87, "f6": 0x8b, "f7": 0x88, "f8": 0x8c,
}

// petsciiKeys turns the text of the type tool into PETSCII key codes.
// Letters of either case are the unshifted letter keys; "\n" is RETURN;
// {name} is a key or control code by its petcat name ({return}, {up},
// {down}, {left}, {rght} or {right}, {home}, {clr}, {del}, {inst}, {f1} to
// {f8}, {rvon}, colours...), {$xx} or {n} a code by number, and {3 down}
// repeats one. A character the C64 keyboard has no key for is refused.
func petsciiKeys(text string) ([]byte, error) {
	var out []byte
	for i := 0; i < len(text); {
		c := text[i]
		switch {
		case c == '{':
			end := strings.IndexByte(text[i:], '}')
			if end < 0 {
				return nil, fmt.Errorf("a { at character %d has no closing }", i+1)
			}
			inner := text[i+1 : i+end]
			low := strings.ToLower(strings.TrimSpace(inner))
			if b, ok := keyAliases[low]; ok {
				out = append(out, b)
			} else {
				bs, reason := basic.ParseControlCode([]byte(low))
				if reason != "" {
					return nil, fmt.Errorf("{%s}: %s", cli.OneLine(inner, 40), reason)
				}
				out = append(out, bs...)
			}
			i += end + 1
		case c == '\n' || c == '\r':
			out = append(out, 0x0d)
			if c == '\r' && i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
			i++
		case c >= 'a' && c <= 'z':
			out = append(out, c-'a'+'A')
			i++
		case c >= ' ' && c <= ']' && c != '\\':
			out = append(out, c)
			i++
		case c == '^':
			out = append(out, 0x5e) // up arrow
			i++
		case c == '_':
			out = append(out, 0x5f) // left arrow
			i++
		default:
			return nil, fmt.Errorf("the character %q at %d has no C64 key; write it as {$xx}", rune(c), i+1)
		}
		if len(out) > maxTypeKeys {
			return nil, fmt.Errorf("more than %d keys", maxTypeKeys)
		}
	}
	return out, nil
}

// feedKeys puts as many keys as the KERNAL buffer has room for (one halt)
// and returns how many it took.
func feedKeys(h debugger.Halted, keys []byte) (int, error) {
	st, err := h.Read(debugger.BankRAM, keyCount, 1)
	if err != nil {
		return 0, err
	}
	size, err := h.Read(debugger.BankRAM, keyBufLen, 1)
	if err != nil {
		return 0, err
	}
	max := int(size[0])
	if max < 1 || max > kernalBufMax {
		max = kernalBufMax
	}
	n := int(st[0])
	if n >= max {
		return 0, nil
	}
	k := min(max-n, len(keys))
	if err := h.Write(debugger.BankRAM, keyBuf+uint16(n), keys[:k]); err != nil {
		return 0, err
	}
	if err := h.Write(debugger.BankRAM, keyCount, []byte{byte(n + k)}); err != nil {
		return 0, err
	}
	return k, nil
}

var toolType = &tool{
	name: "type", title: "Type keys into the program",
	description: "Type keys into the running program through the KERNAL keyboard buffer (C64 and VIC-20), as if typed on the " +
		"keyboard: what BASIC, INPUT and GET read. Letters of either case are the plain letter keys (capitals on the default " +
		"screen); a new line is RETURN; {name} is a key by its petcat name: {return}, {up}, {down}, {left}, {right}, {home}, " +
		"{clr}, {del}, {inst}, {f1} to {f8}, {rvon}, colours; {$xx} is any PETSCII code and {3 down} repeats. The buffer takes " +
		"ten keys at a time: longer texts are fed as the program reads them (up to timeout_seconds). A program that reads " +
		"the keyboard matrix itself (most games) does not see these keys. Returns the keys typed and the keys left. With wait \"read\" " +
		"(C64, under the debugger) it returns only when the program has taken the keys and waits for input again (see answer_keys), " +
		"within timeout_seconds; waiting true says it did. On a stopped program the keys go into the buffer (up to ten) and the rest waits for resume. Right after run, type waits (within timeout_seconds) until the " +
		"program has started, and refuses if it has not, so the autostart is never spoiled.",
	schema: obj(map[string]any{
		"text":            strProp("The keys to type, up to 1024 characters (512 keys).", maxTypeText),
		"timeout_seconds": intProp("How long to wait for the program to read a long text, 1 to 30. Default 5. With wait: how long in all.", 1, 30),
		"wait":            enumProp("\"read\": return after the keys are taken and the program waits for a key again (C64, needs the debugger).", "read"),
	}, "text"),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Text    string `json:"text"`
			Timeout int    `json:"timeout_seconds"`
			Wait    string `json:"wait"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		if a.Wait != "" && a.Wait != "read" {
			return errResult("wait is \"read\".")
		}
		if a.Text == "" || len(a.Text) > maxTypeText {
			return errResult(fmt.Sprintf("text is 1 to %d characters.", maxTypeText))
		}
		if a.Timeout < 0 || a.Timeout > 30 {
			return errResult("timeout_seconds is 1 to 30.")
		}
		if a.Timeout == 0 {
			a.Timeout = 5
		}
		keys, err := petsciiKeys(a.Text)
		if err != nil {
			return errResult("Cannot type the text: " + err.Error() + ".")
		}
		mach, ws, r := s.liveMachine()
		if r != nil {
			return r
		}
		if mach != "c64" && mach != "vic20" {
			return errResult("The type tool feeds the KERNAL keyboard buffer of the C64 and the VIC-20 only.")
		}
		ctl := s.controller()
		if _, stops := splitStop(a.Text); stops > 0 {
			// Up to 1.10.2 {stop} put a PETSCII 3 into the buffer, which a
			// program does not read as RUN/STOP; {$03} still does that.
			if mach != "c64" {
				return errResult("{stop} presses RUN/STOP on the C64 only: VICE gives no key matrix input, so on other machines " +
					"it cannot be pressed. To put a PETSCII 3 into the keyboard buffer (what {stop} typed before 1.10.3), type {$03}.")
			}
			if ctl.Debug() == nil {
				return errResult("{stop} presses RUN/STOP through the debugger: call run with debug true, then type {stop} again. " +
					"To put a PETSCII 3 into the keyboard buffer (what {stop} typed before 1.10.3), type {$03}.")
			}
			if r := s.stoppedRefusal(); r != nil {
				return r
			}
		}
		if a.Wait == "read" {
			if mach != "c64" {
				return errResult("wait \"read\" works on the C64 only (it uses the C64 KERNAL's addresses).")
			}
			if ctl.Debug() == nil {
				return errResult("wait \"read\" needs the debugger: run with debug true.")
			}
		}
		// A stopped program: keys go into the buffer (up to what it holds) as
		// before; only wait "read" cannot work, and there is nothing to wait
		// for on a program that has not started.
		wait := time.Duration(a.Timeout) * time.Second
		if r := s.stoppedRefusal(); r != nil {
			if a.Wait == "read" {
				return r
			}
			wait = 50 * time.Millisecond
		}
		began := time.Now()
		// Keys typed before the autostart has typed RUN reach the boot screen
		// and spoil it: wait for the program (the start gate of
		// wait_for_screen), or refuse.
		ok, serr := s.waitStarted(ctx, wait)
		if serr != nil {
			return screenError(serr)
		}
		if !ok {
			// The program was seen in RAM and RUN has left the buffer: the
			// gate may only have missed the start, so typing is allowed.
			s.cmu.Lock()
			ok = s.gateLoaded && s.gateKey == 0
			s.cmu.Unlock()
		}
		if !ok {
			return errResult("The program has not started yet (the autostart has not run it), so typing now would spoil the autostart. " +
				"Wait with wait_for_screen, or call stop and run again if the program never starts.")
		}
		parts, stops := splitStop(a.Text)
		if stops == 0 {
			parts = []string{a.Text}
		}
		seen := s.intr.Load()
		total, typed, stopsDone := 0, 0, 0
		var feedErr error
		var stopMsg string
		for pi, part := range parts {
			pk, err := petsciiKeys(part)
			if err != nil {
				return errResult("Cannot type the text: " + err.Error() + ".")
			}
			if stops == 0 {
				pk = keys
			}
			total += len(pk)
			got := 0
			next := time.Time{}
			s.wait(ctx, time.Duration(a.Timeout)*time.Second, func() bool {
				if got == len(pk) || s.intr.Load() != seen || feedErr != nil {
					return true
				}
				if time.Now().Before(next) {
					return false
				}
				next = time.Now().Add(40 * time.Millisecond)
				feedErr = ctl.WithHalted(func(h debugger.Halted) error {
					k, err := feedKeys(h, pk[got:])
					got += k
					return err
				})
				if got < len(pk) {
					if d := ctl.Debug(); d != nil && d.Status().Stopped() {
						return true // a stopped program does not empty the buffer
					}
				}
				return got == len(pk) || feedErr != nil
			})
			typed += got
			if feedErr != nil || got < len(pk) || s.intr.Load() != seen {
				for _, rest := range parts[pi+1:] {
					if rk, err := petsciiKeys(rest); err == nil {
						total += len(rk)
					}
				}
				break
			}
			if pi < stops {
				ok, msg := s.pressStop(ctx, ctl, ctl.Debug(), seen)
				if !ok {
					stopMsg = msg
					for _, rest := range parts[pi+1:] {
						if rk, err := petsciiKeys(rest); err == nil {
							total += len(rk)
						}
					}
					break
				}
				stopsDone++
			}
		}
		if feedErr != nil {
			if errors.Is(feedErr, ide.ErrNoSession) {
				return errResult(s.withGone("No program is running. Call run first."))
			}
			return screenError(feedErr)
		}
		out := map[string]any{"typed": typed, "left": total - typed}
		if a.Wait == "read" && typed == total {
			ok, werr := s.waitForKeyWait(ctx, ctl, ws, time.Duration(a.Timeout)*time.Second-time.Since(began), seen)
			if werr != nil {
				return werr
			}
			out["waiting"] = ok
			if !ok {
				out["message"] = "The program did not wait for a key again in time (it may read the keyboard matrix, or run on)."
				if n := s.goneNote(ctl); n != "" {
					out["message"] = n
					out["emulator_ended"] = true
				}
			}
		}
		if stops > 0 {
			out["stop_pressed"] = stopsDone
			if stopMsg != "" {
				out["message"] = stopMsg
			}
		}
		if typed < total && stopMsg == "" {
			why := "The program did not read the keyboard buffer in time"
			if d := ctl.Debug(); d != nil && d.Status().Stopped() {
				why = "The program is stopped, so the buffer does not empty: call resume and type the rest"
			}
			out["message"] = why + "."
		}
		return okResult(out)
	},
}
