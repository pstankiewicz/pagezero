package gametest

import (
	"bytes"
	"context"
	"fmt"
	"strings"
)

// Regs are the CPU registers at a frame boundary.
type Regs struct {
	A, X, Y, SP byte
	PC          uint16
}

// Machine is what the player drives: a program stopped at a frame boundary.
// Frame 0 is the entry point of the program; NextFrame runs to the first
// instruction on the next raster line 0.
type Machine interface {
	NextFrame(ctx context.Context) error
	Read(ctx context.Context, addr uint16, n int) ([]byte, error)
	Regs(ctx context.Context) (Regs, error)
	// SetJoy sets the joystick state of port 1 or 2 (bits Up..Fire); the
	// machine applies it again at every frame until it is changed.
	SetJoy(ctx context.Context, port int, state byte) error
	// Type puts text in the keyboard buffer.
	Type(ctx context.Context, text string) error
}

// Failure is one failed assertion.
type Failure struct {
	Frame     int
	What      string // what was checked, e.g. "mem $0400"
	Got, Want string
}

// Result is the outcome of a replay.
type Result struct {
	Frames   int // frames played
	Asserts  int // assertions evaluated
	Failures []Failure
	// Err is set when the replay could not finish (the emulator died, the
	// context was canceled); the failures found before are kept.
	Err error
}

// OK reports a finished replay without failures.
func (r Result) OK() bool { return r.Err == nil && len(r.Failures) == 0 }

// MaxFailures bounds the failures one replay collects.
const MaxFailures = 16

// Play replays t on m. At each frame, in this order: the assertions of the
// frame look at the state of the boundary, the input events of the frame are
// applied, the joysticks are set, and the machine runs to the next
// boundary. limit (when above zero) lowers the test's frame limit.
func Play(ctx context.Context, m Machine, t *Test, limit int) Result {
	var res Result
	last := t.LastFrame()
	max := t.frameLimit()
	if limit > 0 && limit < max {
		max = limit
	}
	if last > max {
		res.Err = fmt.Errorf("frame %d is beyond the limit %d", last, max)
		return res
	}
	var joy [3]byte
	ii, ai := 0, 0
	for f := 0; f <= last; f++ {
		if err := ctx.Err(); err != nil {
			res.Err = err
			return res
		}
		for ; ai < len(t.Asserts) && t.Asserts[ai].Frame == f; ai++ {
			res.Asserts++
			fl, err := t.Asserts[ai].eval(ctx, m, f)
			if err != nil {
				res.Err = err
				return res
			}
			if fl != nil && len(res.Failures) < MaxFailures {
				res.Failures = append(res.Failures, *fl)
			}
		}
		for ; ii < len(t.Inputs) && t.Inputs[ii].Frame == f; ii++ {
			in := t.Inputs[ii]
			if in.Joy1 != nil {
				joy[1], _ = ParseJoy(*in.Joy1)
			}
			if in.Joy2 != nil {
				joy[2], _ = ParseJoy(*in.Joy2)
			}
			if in.Type != "" {
				if err := m.Type(ctx, strings.ReplaceAll(in.Type, "\n", "\r")); err != nil {
					res.Err = err
					return res
				}
			}
		}
		if f == last {
			break
		}
		for port := 1; port <= 2; port++ {
			if err := m.SetJoy(ctx, port, joy[port]); err != nil {
				res.Err = err
				return res
			}
		}
		if err := m.NextFrame(ctx); err != nil {
			res.Err = err
			return res
		}
		res.Frames = f + 1
	}
	return res
}

func hexBytes(b []byte) string {
	var sb strings.Builder
	for i, c := range b {
		if i > 0 {
			sb.WriteByte(' ')
		}
		fmt.Fprintf(&sb, "$%02x", c)
	}
	return sb.String()
}

// ScreenText is the text screen (screen codes at $0400) as lower case text,
// 40 characters to a line, as the screen assertion sees it.
func ScreenText(mem []byte) string {
	var sb strings.Builder
	for i, c := range mem {
		if i > 0 && i%40 == 0 {
			sb.WriteByte('\n')
		}
		c &= 0x7F
		switch {
		case c >= 1 && c <= 26:
			sb.WriteByte('a' + c - 1)
		case c >= 32 && c < 64:
			sb.WriteByte(c)
		default:
			sb.WriteByte(' ')
		}
	}
	return sb.String()
}

func (a Assert) eval(ctx context.Context, m Machine, f int) (*Failure, error) {
	fail := func(what, got, want string) (*Failure, error) {
		return &Failure{Frame: f, What: what, Got: got, Want: want}, nil
	}
	switch {
	case a.Mem != "":
		addr, _ := ParseNumber(a.Mem, 0xFFFF)
		want, _ := ParseBytes(a.Eq)
		if addr+len(want) > 0x10000 {
			return fail("mem "+a.Mem, "out of the address space", hexBytes(want))
		}
		got, err := m.Read(ctx, uint16(addr), len(want))
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(got, want) {
			return fail(fmt.Sprintf("mem $%04x", addr), hexBytes(got), hexBytes(want))
		}
	case a.Screen != "":
		mem, err := m.Read(ctx, 0x0400, 1000)
		if err != nil {
			return nil, err
		}
		if !strings.Contains(ScreenText(mem), strings.ToLower(a.Screen)) {
			return fail("screen", "text not on screen", fmt.Sprintf("%q", a.Screen))
		}
	case a.Reg != "":
		r, err := m.Regs(ctx)
		if err != nil {
			return nil, err
		}
		want, _ := ParseNumber(a.Eq, 0xFFFF)
		var got int
		switch strings.ToUpper(a.Reg) {
		case "A":
			got = int(r.A)
		case "X":
			got = int(r.X)
		case "Y":
			got = int(r.Y)
		case "SP":
			got = int(r.SP)
		default:
			got = int(r.PC)
		}
		if got != want {
			return fail(strings.ToUpper(a.Reg), fmt.Sprintf("$%02x", got), fmt.Sprintf("$%02x", want))
		}
	case a.PC != "":
		r, err := m.Regs(ctx)
		if err != nil {
			return nil, err
		}
		lo, hi, _ := ParseRange(a.PC)
		if int(r.PC) < lo || int(r.PC) > hi {
			return fail("PC", fmt.Sprintf("$%04x", r.PC), a.PC)
		}
	}
	return nil, nil
}
