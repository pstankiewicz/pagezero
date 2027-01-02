package gametest

import (
	"bytes"
	"context"
	"errors"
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
	// Write puts bytes into memory as the CPU sees it (a poke).
	Write(ctx context.Context, addr uint16, data []byte) error
	// SetDrive8 switches drive 8 off (off) or back on.
	SetDrive8(ctx context.Context, off bool) error
}

// Failure is one failed assertion.
type Failure struct {
	Frame     int
	What      string // what was checked, e.g. "mem $0400"
	Got, Want string
}

// ReadResult is what a read step found.
type ReadResult struct {
	Frame int
	Mem   string // as written in the test
	Addr  int
	Hex   string // "$01 $02"
	// Word is the little-endian value of a 2-byte read; -1 for another length.
	Word int
}

// Result is the outcome of a replay.
type Result struct {
	Frames  int // frames played
	Asserts int // assertions evaluated
	// Failures are the first failed assertions, at most MaxFailures.
	Failures []Failure
	// Failed counts all failed assertions, also those past MaxFailures.
	Failed int
	// Reads are the values of the read steps, in order.
	Reads []ReadResult
	// Shots are the screenshots the replay saved, in order.
	Shots []ShotResult
	// Err is set when the replay could not finish (the emulator died, the
	// context was canceled); the failures found before are kept.
	Err error
}

// OK reports a finished replay without failures.
func (r Result) OK() bool { return r.Err == nil && r.Failed == 0 && len(r.Failures) == 0 }

// Truncated reports failures that were counted but not listed.
func (r Result) Truncated() bool { return r.Failed > len(r.Failures) }

// MaxFailures bounds the failures one replay lists; Result.Failed still
// counts all of them (a test has at most MaxEvents assertions).
const MaxFailures = 256

// Play replays t on m. At each frame, in this order: the pokes of the frame
// are written, the reads of the frame are taken, the assertions of the frame look at the state of the boundary, the screenshots of the frame are saved, the input events of the frame are
// applied, the joysticks are set, and the machine runs to the next
// boundary. limit is the frame cap of the settings, used for a test without
// its own max_frames.
func Play(ctx context.Context, m Machine, t *Test, limit int) Result {
	var res Result
	last := t.LastFrame()
	// limit is the cap of the settings. A test that sets max_frames keeps
	// it as given (up to HardMaxFrames); without it the limit is the cap
	// (zero: DefaultMaxFrames), at most HardMaxFrames.
	max := t.limitFor(limit)
	if last > max {
		if t.MaxFrames == 0 && limit > 0 && limit < HardMaxFrames {
			res.Err = fmt.Errorf("frame %d is beyond the limit %d of the settings (game tests, max_frames); set max_frames = %d at the top of the file to run it, or raise the setting",
				last, max, min(last, HardMaxFrames))
		} else {
			res.Err = errors.New(t.limitMessage(limit))
		}
		return res
	}
	if err := t.checkShots(); err != nil {
		res.Err = err
		return res
	}
	var joy [3]byte
	ii, ai, pi, ri, si := 0, 0, 0, 0, 0
	for f := 0; f <= last; f++ {
		if err := ctx.Err(); err != nil {
			res.Err = err
			return res
		}
		for ; pi < len(t.Pokes) && t.Pokes[pi].Frame == f; pi++ {
			if err := t.Pokes[pi].apply(ctx, m); err != nil {
				res.Err = err
				return res
			}
		}
		for ; ri < len(t.Reads) && t.Reads[ri].Frame == f; ri++ {
			rr, err := t.Reads[ri].run(ctx, m)
			if err != nil {
				res.Err = err
				return res
			}
			res.Reads = append(res.Reads, rr)
		}
		for ; ai < len(t.Asserts) && t.Asserts[ai].Frame == f; ai++ {
			res.Asserts++
			fl, err := t.Asserts[ai].eval(ctx, m, f)
			if err != nil {
				res.Err = err
				return res
			}
			if fl != nil {
				res.Failed++
				if len(res.Failures) < MaxFailures {
					res.Failures = append(res.Failures, *fl)
				}
			}
		}
		for ; si < len(t.Shots) && t.Shots[si].Frame == f; si++ {
			sr, err := t.take(ctx, m, t.Shots[si])
			if err != nil {
				res.Err = err
				return res
			}
			res.Shots = append(res.Shots, sr)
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
				if err := m.Type(ctx, TypeText(in.Type)); err != nil {
					res.Err = err
					return res
				}
			}
			if in.Drive8 != "" {
				if err := m.SetDrive8(ctx, in.Drive8 == "off"); err != nil {
					res.Err = fmt.Errorf("frame %d: drive8 %s: %w", f, in.Drive8, err)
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

// ScreenText is the text screen (screen codes, 1000 bytes) as lower case text,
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

func (r Read) run(ctx context.Context, m Machine) (ReadResult, error) {
	addr, err := memAddr(r.Mem, r.addr, r.resolved)
	if err != nil {
		return ReadResult{}, err
	}
	if addr+r.n() > 0x10000 {
		return ReadResult{}, fmt.Errorf("read of %d bytes at $%04x goes past $FFFF", r.n(), addr)
	}
	b, err := m.Read(ctx, uint16(addr), r.n())
	if err != nil {
		return ReadResult{}, err
	}
	out := ReadResult{Frame: r.Frame, Mem: r.Mem, Addr: addr, Hex: hexBytes(b), Word: -1}
	if len(b) == 2 {
		out.Word = int(b[0]) | int(b[1])<<8
	}
	return out, nil
}

func (p Poke) apply(ctx context.Context, m Machine) error {
	addr, err := memAddr(p.Mem, p.addr, p.resolved)
	if err != nil {
		return err
	}
	b := make([]byte, len(p.Bytes))
	for i, v := range p.Bytes {
		b[i] = byte(v)
	}
	if addr+len(b) > 0x10000 {
		return fmt.Errorf("poke at $%04x with %d bytes goes past $FFFF", addr, len(b))
	}
	return m.Write(ctx, uint16(addr), b)
}

// TypeText converts the text of a `type` input for the keyboard feed the way
// the MCP type tool reads it: a new line is RETURN, and letters of either
// case are the plain letter keys (PETSCII $41-$5A on the default screen),
// so "s" and "S" both give $53. Other characters go through as they are.
func TypeText(s string) string {
	b := []byte(s)
	for i, c := range b {
		switch {
		case c == '\n':
			b[i] = '\r'
		case c >= 'a' && c <= 'z':
			b[i] = c - 'a' + 'A'
		}
	}
	return string(b)
}

// number formats a compared value: decimal and hex of the width.
func number(v, width int) string { return fmt.Sprintf("%d ($%0*x)", v, 2*width, v) }

// compare checks got against the comparison of the assertion; ok false gives want.
func (a Assert) compare(got int) (ok bool, want string) {
	w := a.width()
	switch {
	case a.Eq != "":
		v, _ := ParseNumber(a.Eq, 1<<62)
		return got == v, "eq " + number(v, w)
	case a.Ne != nil:
		return got != *a.Ne, "ne " + number(*a.Ne, w)
	case a.Ge != nil:
		return got >= *a.Ge, "ge " + number(*a.Ge, w)
	case a.Le != nil:
		return got <= *a.Le, "le " + number(*a.Le, w)
	default:
		lo, hi := a.Between[0], a.Between[1]
		return got >= lo && got <= hi, fmt.Sprintf("between %d and %d", lo, hi)
	}
}

type memReader interface {
	Read(ctx context.Context, addr uint16, n int) ([]byte, error)
}

// bankReader is a memReader that can also read a named bank of the machine
// ("io", "ram"), whatever the processor port ($01) says.
type bankReader interface {
	ReadBank(ctx context.Context, bank string, addr uint16, n int) ([]byte, error)
}

// screenBase is where the C64's text screen is: the VIC bank from $DD00
// (bits 0-1, inverted) and the screen offset from $D018 (bits 4-7). The
// registers are read from the I/O bank when the machine has one, so a
// program with I/O switched off ($01 = $34) still gets the right screen.
func screenBase(ctx context.Context, m memReader) (uint16, error) {
	rd := m.Read
	if b, ok := m.(bankReader); ok {
		rd = func(ctx context.Context, addr uint16, n int) ([]byte, error) {
			return b.ReadBank(ctx, "io", addr, n)
		}
	}
	cia, err := rd(ctx, 0xDD00, 1)
	if err != nil {
		return 0, err
	}
	vic, err := rd(ctx, 0xD018, 1)
	if err != nil {
		return 0, err
	}
	return uint16(3-int(cia[0]&3))*0x4000 + uint16(vic[0]>>4)*0x400, nil
}

// readScreen reads the 1000 bytes of the text screen where the program put
// it. The VIC reads the screen matrix from RAM, so the RAM bank is used (a
// screen under the KERNAL ROM is not the ROM).
func readScreen(ctx context.Context, m memReader) ([]byte, error) {
	base, err := screenBase(ctx, m)
	if err != nil {
		return nil, err
	}
	if int(base)+1000 > 0x10000 {
		return nil, fmt.Errorf("the screen at $%04x does not fit in memory", base)
	}
	if b, ok := m.(bankReader); ok {
		return b.ReadBank(ctx, "ram", base, 1000)
	}
	return m.Read(ctx, base, 1000)
}

func (a Assert) eval(ctx context.Context, m Machine, f int) (*Failure, error) {
	fail := func(what, got, want string) (*Failure, error) {
		return &Failure{Frame: f, What: what, Got: got, Want: want}, nil
	}
	switch {
	case a.Mem != "":
		addr, err := memAddr(a.Mem, a.addr, a.resolved)
		if err != nil {
			return nil, err
		}
		what := fmt.Sprintf("mem $%04x", addr)
		if isLabel(a.Mem) {
			what = fmt.Sprintf("mem %s ($%04x)", a.Mem, addr)
		}
		if a.valueMode() {
			w := a.width()
			if addr+w > 0x10000 {
				return fail(what, "out of the address space", "")
			}
			raw, err := m.Read(ctx, uint16(addr), w)
			if err != nil {
				return nil, err
			}
			got := 0
			for i := w - 1; i >= 0; i-- {
				got = got<<8 | int(raw[i])
			}
			if ok, want := a.compare(got); !ok {
				if w > 1 {
					what += fmt.Sprintf(" (%d bytes)", w)
				}
				return fail(what, number(got, w), want)
			}
			break
		}
		want, _ := ParseBytes(a.Eq)
		if addr+len(want) > 0x10000 {
			return fail(what, "out of the address space", hexBytes(want))
		}
		got, err := m.Read(ctx, uint16(addr), len(want))
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(got, want) {
			return fail(what, hexBytes(got), hexBytes(want))
		}
	case a.Screen != "":
		mem, err := readScreen(ctx, m)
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
		if a.Eq != "" {
			if want, _ := ParseNumber(a.Eq, 0xFFFF); got != want {
				return fail(strings.ToUpper(a.Reg), fmt.Sprintf("$%02x", got), fmt.Sprintf("$%02x", want))
			}
		} else if ok, want := a.compare(got); !ok {
			w := 1
			if strings.EqualFold(a.Reg, "PC") {
				w = 2
			}
			return fail(strings.ToUpper(a.Reg), number(got, w), want)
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
