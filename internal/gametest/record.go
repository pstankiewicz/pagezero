package gametest

import (
	"bytes"
	"context"
	"fmt"
	"time"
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
	// FrameTime, when set, paces the recording to real time: a frame takes
	// at least this long on the wall clock. The emulator stops at every
	// frame boundary, and VICE does not regulate its speed after a monitor
	// stop, so without pacing the game ran about three times too fast
	// (measured with VICE 3.10). Zero: as fast as the emulator goes.
	FrameTime time.Duration
}

// The length of a frame of the C64: 312 lines of 63 cycles at 985248 Hz
// (PAL), 263 lines of 65 cycles at 1022727 Hz (NTSC).
const (
	PALFrame  = time.Duration(312*63) * time.Second / 985248
	NTSCFrame = time.Duration(263*65) * time.Second / 1022727
)

// maxLag is how far a paced recording may fall behind the wall clock (a
// slow monitor round trip, a busy host) before it stops trying to catch up:
// catching up would run the game too fast for that long.
const maxLag = 250 * time.Millisecond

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
	start := time.Now()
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
		if o.FrameTime > 0 {
			start = pace(ctx, start, frame, o.FrameTime, o.Stop)
		}
	}
}

// pace waits until frame is due (frames of ft from start) and returns the
// start to go on from: moved forward when the recording fell behind by more
// than maxLag. A closed stop or a done ctx ends the wait at once.
func pace(ctx context.Context, start time.Time, frame int, ft time.Duration, stop <-chan struct{}) time.Time {
	due := start.Add(time.Duration(frame) * ft)
	d := time.Until(due)
	if d <= 0 {
		if -d > maxLag {
			return time.Now().Add(-time.Duration(frame) * ft)
		}
		return start
	}
	tm := time.NewTimer(d)
	defer tm.Stop()
	select {
	case <-tm.C:
	case <-stop:
	case <-ctx.Done():
	}
	return start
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
