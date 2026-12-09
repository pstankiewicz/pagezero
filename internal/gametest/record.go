package gametest

import (
	"bytes"
	"context"
	"fmt"
)

// Sampler is what the recorder reads at a frame boundary.
type Sampler interface {
	NextFrame(ctx context.Context) error
	// Pins returns the joystick states of both ports (bit set: pressed).
	Pins(ctx context.Context) (joy1, joy2 byte, err error)
	Read(ctx context.Context, addr uint16, n int) ([]byte, error)
}

var _ Sampler = (*Driver)(nil)

// RecordOptions tune a recording.
type RecordOptions struct {
	// MaxFrames ends the recording after this many frames (zero: the
	// default limit).
	MaxFrames int
	// Stop ends the recording at the next frame boundary when it is closed.
	Stop <-chan struct{}
	// Capture, when it receives, adds an assertion on the screen as it is at
	// the next frame boundary (the "add assertion" helper of the IDE).
	Capture <-chan struct{}
	// Progress, when set, is called with the frame number every 50 frames.
	Progress func(frame int)
}

// keyboard buffer: the count at $C6 and the queue at $0277..$0280.
const (
	kbdCount = 0x00C6
	kbdQueue = 0x0277
	kbdSpan  = kbdQueue + 10 - kbdCount
)

// Record samples the input at every frame boundary and returns the events:
// a joystick change becomes an event at the frame where it was first seen,
// and characters that appeared in the KERNAL keyboard buffer become typed
// text. Characters the keyboard feed refuses (cursor keys, function keys)
// and keys a program reads from the matrix itself are not recorded. When
// the recording ends the test holds an assertion on the final screen text,
// if there is one.
func Record(ctx context.Context, s Sampler, o RecordOptions) (*Test, error) {
	max := o.MaxFrames
	if max <= 0 || max > DefaultMaxFrames {
		max = DefaultMaxFrames
	}
	t := &Test{}
	var last [3]byte
	var prevQ []byte
	frame := 0
	for {
		j1, j2, err := s.Pins(ctx)
		if err != nil {
			return t, err
		}
		for port, j := range []byte{j1, j2} {
			if j == last[port+1] {
				continue
			}
			last[port+1] = j
			str := JoyString(j)
			if str == "" {
				str = "none"
			}
			in := Input{Frame: frame}
			if port == 0 {
				in.Joy1 = &str
			} else {
				in.Joy2 = &str
			}
			t.Inputs = append(t.Inputs, in)
		}
		span, err := s.Read(ctx, kbdCount, kbdSpan)
		if err != nil {
			return t, err
		}
		n := int(span[0])
		if n > 10 {
			n = 0
		}
		q := span[kbdQueue-kbdCount : kbdQueue-kbdCount+10][:n]
		var typed []byte
		switch {
		case n > len(prevQ):
			typed = q[len(prevQ):]
		case n > 0 && n <= len(prevQ) && !bytes.Equal(q, prevQ[:n]):
			typed = q
		}
		prevQ = append(prevQ[:0], q...)
		if txt := feedable(typed); txt != "" && len(t.Inputs) < MaxEvents {
			t.Inputs = append(t.Inputs, Input{Frame: frame, Type: txt})
		}
		if o.Progress != nil && frame%50 == 0 {
			o.Progress(frame)
		}
		select {
		case <-o.Capture:
			if a := screenAssert(ctx, s, frame); a != nil && len(t.Asserts) < MaxEvents {
				t.Asserts = append(t.Asserts, *a)
			}
		default:
		}
		select {
		case <-o.Stop:
			return finish(ctx, s, t, frame), nil
		default:
		}
		if frame >= max || len(t.Inputs) >= MaxEvents {
			return finish(ctx, s, t, frame), nil
		}
		if err := s.NextFrame(ctx); err != nil {
			return t, err
		}
		frame++
	}
}

// feedable keeps the characters the keyboard feed takes (PETSCII that is
// plain ASCII, and Return).
func feedable(b []byte) string {
	var out []byte
	for _, c := range b {
		if c >= 0x20 && c < 0x7F || c == '\r' {
			out = append(out, c)
		}
	}
	if len(out) > MaxText {
		out = out[:MaxText]
	}
	return string(out)
}

// finish sets the final frame and adds a screen assertion from the screen
// as it is then.
func finish(ctx context.Context, s Sampler, t *Test, frame int) *Test {
	t.Frames = frame
	if a := screenAssert(ctx, s, frame); a != nil {
		t.Asserts = append(t.Asserts, *a)
	}
	return t
}

// screenAssert makes an assertion of the longest line of text on the screen.
func screenAssert(ctx context.Context, s Sampler, frame int) *Assert {
	mem, err := s.Read(ctx, 0x0400, 1000)
	if err != nil {
		return nil
	}
	best := ""
	for _, l := range bytes.Split([]byte(ScreenText(mem)), []byte("\n")) {
		if l := string(bytes.TrimSpace(l)); len(l) > len(best) {
			best = l
		}
	}
	if len(best) < 3 {
		return nil
	}
	return &Assert{Frame: frame, Screen: best}
}

// AddAssertion appends an assertion made from the machine's current state
// to a test: the bytes at addr (n of them) at the given frame.
func AddAssertion(ctx context.Context, m Machine, t *Test, frame int, addr uint16, n int) error {
	b, err := m.Read(ctx, addr, n)
	if err != nil {
		return err
	}
	t.Asserts = append(t.Asserts, Assert{Frame: frame, Mem: fmt.Sprintf("$%04x", addr), Eq: hexBytes(b)})
	return t.Validate()
}
