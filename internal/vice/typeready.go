package vice

import (
	"context"
	"strings"
	"time"

	"pagezero/internal/vice/binmon"
)

// The text screen of the C64 (and the default KERNAL screen of the other
// machines is elsewhere: this is the C64's only).
const (
	screenStart = 0x0400
	screenSize  = 1000
)

// ReadyPoll is how often TypeWhenReady reads the screen.
var ReadyPoll = 200 * time.Millisecond

// ScreenText turns the screen RAM of a C64 (screen codes) into lower case
// text, 40 characters to a line: letters of both character sets become
// lower case letters, other codes below 64 are the ASCII character they
// stand for, the rest is a space.
func ScreenText(mem []byte) string {
	var sb strings.Builder
	for i, c := range mem {
		if i > 0 && i%40 == 0 {
			sb.WriteByte('\n')
		}
		switch {
		case c >= 1 && c <= 26:
			sb.WriteByte('a' + c - 1)
		case c >= 65 && c <= 90:
			sb.WriteByte('a' + c - 65)
		case c >= 32 && c < 64:
			sb.WriteByte(c)
		default:
			sb.WriteByte(' ')
		}
	}
	return sb.String()
}

// TypeWhenReady waits until the screen shows ready (lower case text, for
// example the banner of an interpreter that runs inside the emulator), then
// types keys into the keyboard buffer. After timeout it types anyway. It
// reports whether the text was seen. A language that runs inside the emulator
// uses it to start its program: the interpreter has no other way to be told.
func (s *Session) TypeWhenReady(ctx context.Context, ready, keys string, timeout time.Duration) (bool, error) {
	return s.typeReady(ctx, ready, keys, timeout, true)
}

// TypeIfReady is TypeWhenReady that types nothing when the text did not show
// within timeout. It reports whether the text was seen.
func (s *Session) TypeIfReady(ctx context.Context, ready, keys string, timeout time.Duration) (bool, error) {
	return s.typeReady(ctx, ready, keys, timeout, false)
}

func (s *Session) typeReady(ctx context.Context, ready, keys string, timeout time.Duration, anyway bool) (bool, error) {
	seen := false
	// A read through the monitor stops the CPU until it is resumed; the
	// machine also waits for the first resume after the start.
	_ = s.client.Resume(ctx)
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) && ctx.Err() == nil {
		mem, err := s.client.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: screenStart, End: screenStart + screenSize - 1})
		_ = s.client.Resume(ctx)
		if err == nil && strings.Contains(ScreenText(mem), ready) {
			seen = true
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(ReadyPoll):
		}
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if !seen && !anyway {
		return false, nil
	}
	// The cursor blinks after the banner; a short pause lets the prompt settle.
	select {
	case <-ctx.Done():
		return seen, ctx.Err()
	case <-time.After(300 * time.Millisecond):
	}
	// A line feed byte is not the Return key in PETSCII; a carriage return
	// is (measured with VICE 3.10: the monitor does not interpret "\n").
	keys = strings.ReplaceAll(keys, "\n", "\r")
	for len(keys) > 0 {
		n := min(len(keys), binmon.MaxKeyboardFeed)
		if err := s.client.KeyboardFeed(ctx, keys[:n]); err != nil {
			return seen, err
		}
		_ = s.client.Resume(ctx)
		keys = keys[n:]
	}
	return seen, nil
}

// WaitSettled waits until the text screen has not changed for a second (the
// reverse video of a blinking cursor is ignored), or for at most max. A guest
// language uses it to know that the interpreter has finished reading the
// program before the emulator leaves warp mode.
func (s *Session) WaitSettled(ctx context.Context, max time.Duration) error {
	_ = s.client.Resume(ctx)
	deadline := time.Now().Add(max)
	var last []byte
	same := 0
	for time.Now().Before(deadline) && ctx.Err() == nil {
		mem, err := s.client.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: screenStart, End: screenStart + screenSize - 1})
		_ = s.client.Resume(ctx)
		if err == nil {
			cur := make([]byte, len(mem))
			for i, c := range mem {
				cur[i] = c &^ 0x80
			}
			if string(cur) == string(last) {
				same++
			} else {
				same = 0
			}
			last = cur
			if same >= 5 {
				return nil
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(ReadyPoll):
		}
	}
	return ctx.Err()
}
