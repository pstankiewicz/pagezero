// Package gametest records and replays play sessions of a program in VICE
// and checks assertions at given frames (see docs/game-tests.md).
//
// A test is a text file, tests/NAME.gametest.toml: the input of the player
// (joystick states and typed text) by frame number, and assertions on
// memory, the screen and the registers at frames. The replay starts at the
// program's entry point (frame 0) and advances frame by frame; a frame
// boundary is the first instruction on raster line 0.
package gametest

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// Suffix is the file name suffix of a game test.
const Suffix = ".gametest.toml"

// Default and absolute limits.
const (
	// MaxFileSize bounds the bytes read from a test file.
	MaxFileSize = 512 << 10
	// MaxEvents bounds the input events and the assertions of a file each.
	MaxEvents = 20000
	// DefaultMaxFrames is the frame limit of a test that sets none; it is
	// 20 minutes of PAL play.
	DefaultMaxFrames = 60000
	// HardMaxFrames is the limit no setting can exceed.
	HardMaxFrames = 1000000
	// MaxText bounds one typed text and one screen assertion.
	MaxText = 255
	// MaxBytes bounds the bytes of one memory assertion.
	MaxBytes = 4096
)

// Joystick bits (set means pressed).
const (
	Up    byte = 1 << iota // bit 0
	Down                   // bit 1
	Left                   // bit 2
	Right                  // bit 3
	Fire                   // bit 4
)

var joyNames = []struct {
	name string
	bit  byte
}{{"up", Up}, {"down", Down}, {"left", Left}, {"right", Right}, {"fire", Fire}}

// JoyString writes a joystick state as a list of directions: "left+fire",
// "" for none.
func JoyString(m byte) string {
	var p []string
	for _, j := range joyNames {
		if m&j.bit != 0 {
			p = append(p, j.name)
		}
	}
	return strings.Join(p, "+")
}

// ParseJoy reads a joystick state written by [JoyString]; "none" and "" are
// the idle state.
func ParseJoy(s string) (byte, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || s == "none" {
		return 0, nil
	}
	var m byte
	for _, w := range strings.Split(s, "+") {
		w = strings.TrimSpace(w)
		ok := false
		for _, j := range joyNames {
			if w == j.name {
				m |= j.bit
				ok = true
			}
		}
		if !ok {
			return 0, fmt.Errorf("unknown joystick direction %q", w)
		}
	}
	return m, nil
}

// Input is one input event: at Frame the joystick of a port takes a new
// state (and keeps it until the next event) or text is typed into the
// keyboard buffer.
type Input struct {
	Frame int `toml:"frame"`
	// Joy1 and Joy2 are set for a joystick change ("left+fire", "none").
	Joy1 *string `toml:"joy1,omitempty"`
	Joy2 *string `toml:"joy2,omitempty"`
	// Type is typed text; \r is Return.
	Type string `toml:"type,omitempty"`
}

// Assert is one check at a frame. Exactly one of Mem, Screen, Reg and PC.
type Assert struct {
	Frame int `toml:"frame"`
	// Mem is an address; Eq the expected bytes ("$02" or "01 02 $ff").
	Mem string `toml:"mem,omitempty"`
	Eq  string `toml:"eq,omitempty"`
	// Screen is text the screen must contain (case does not matter).
	Screen string `toml:"screen,omitempty"`
	// Reg is A, X, Y, SP or PC; Eq the expected value.
	Reg string `toml:"reg,omitempty"`
	// PC is a range "$0900-$09ff" the program counter must be in.
	PC string `toml:"pc,omitempty"`
}

// Test is a parsed game test.
type Test struct {
	// Name is the name shown in the results (the file name by default).
	Name string `toml:"name,omitempty"`
	// Target is the build target; empty is the current one.
	Target string `toml:"target,omitempty"`
	// Entry overrides the program's entry point ("$080d"); "basic" loads the
	// program as LOAD does and types RUN; empty reads the BASIC SYS of the
	// program (a BASIC program without a SYS line starts with RUN).
	Entry string `toml:"entry,omitempty"`
	// Snapshot is a VICE snapshot (relative to the project) to start from
	// instead of the program entry. Optional; binary, so not diff friendly.
	Snapshot string `toml:"snapshot,omitempty"`
	// Video is "pal" or "ntsc"; empty is the project's.
	Video string `toml:"video,omitempty"`
	// Frames is the last frame played; zero means the last event or
	// assertion.
	Frames int `toml:"frames,omitempty"`
	// MaxFrames is a hard limit for the test (zero: the default).
	MaxFrames int      `toml:"max_frames,omitempty"`
	Inputs    []Input  `toml:"input,omitempty"`
	Asserts   []Assert `toml:"assert,omitempty"`
}

// Errors of the format.
var (
	ErrTooBig = errors.New("game test file is too big")
	ErrFormat = errors.New("bad game test")
)

// Parse reads a test file. Unknown keys, frames out of order or beyond the
// limit, and unreadable values are errors. CRLF is accepted.
func Parse(data []byte) (*Test, error) { return ParseMax(data, MaxFileSize) }

// ParseMax is [Parse] with a lower or higher cap on the file size.
func ParseMax(data []byte, max int) (*Test, error) {
	if len(data) > max {
		return nil, ErrTooBig
	}
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	var t Test
	md, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&t)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFormat, err)
	}
	if u := md.Undecoded(); len(u) > 0 {
		return nil, fmt.Errorf("%w: unknown key %s", ErrFormat, u[0])
	}
	if err := t.Validate(); err != nil {
		return nil, err
	}
	return &t, nil
}

// Validate checks the values of a test.
func (t *Test) Validate() error {
	bad := func(f string, a ...any) error { return fmt.Errorf("%w: %s", ErrFormat, fmt.Sprintf(f, a...)) }
	if len(t.Inputs) > MaxEvents || len(t.Asserts) > MaxEvents {
		return bad("more than %d events", MaxEvents)
	}
	if t.MaxFrames < 0 || t.MaxFrames > HardMaxFrames || t.Frames < 0 {
		return bad("frame limit out of range")
	}
	switch strings.ToLower(t.Video) {
	case "", "pal", "ntsc":
	default:
		return bad("video %q", t.Video)
	}
	if t.Entry != "" && !strings.EqualFold(t.Entry, EntryBasic) {
		if _, err := ParseNumber(t.Entry, 0xFFFF); err != nil {
			return bad("entry: %v", err)
		}
	}
	last := 0
	for i, in := range t.Inputs {
		if in.Frame < 0 || in.Frame < last {
			return bad("input %d: frame %d is out of order", i+1, in.Frame)
		}
		last = in.Frame
		n := 0
		for _, p := range []*string{in.Joy1, in.Joy2} {
			if p != nil {
				n++
				if _, err := ParseJoy(*p); err != nil {
					return bad("input %d: %v", i+1, err)
				}
			}
		}
		if in.Type != "" {
			n++
			if len(in.Type) > MaxText {
				return bad("input %d: text longer than %d", i+1, MaxText)
			}
		}
		if n != 1 {
			return bad("input %d: set exactly one of joy1, joy2, type", i+1)
		}
	}
	last = 0
	for i, a := range t.Asserts {
		if a.Frame < 0 || a.Frame < last {
			return bad("assert %d: frame %d is out of order", i+1, a.Frame)
		}
		last = a.Frame
		if err := a.check(); err != nil {
			return bad("assert %d: %v", i+1, err)
		}
	}
	if t.LastFrame() > t.frameLimit() {
		return bad("frame %d is beyond the limit %d", t.LastFrame(), t.frameLimit())
	}
	return nil
}

func (a Assert) check() error {
	n := 0
	if a.Mem != "" {
		n++
		addr, err := ParseNumber(a.Mem, 0xFFFF)
		if err != nil {
			return err
		}
		b, err := ParseBytes(a.Eq)
		if err != nil {
			return err
		}
		if len(b) == 0 {
			return errors.New("mem needs eq")
		}
		if int(addr)+len(b) > 0x10000 {
			return fmt.Errorf("mem $%04X with %d bytes goes past $FFFF", addr, len(b))
		}
	}
	if a.Screen != "" {
		n++
		if len(a.Screen) > MaxText {
			return errors.New("screen text too long")
		}
	}
	if a.Reg != "" {
		n++
		switch strings.ToUpper(a.Reg) {
		case "A", "X", "Y", "SP", "PC":
		default:
			return fmt.Errorf("register %q", a.Reg)
		}
		if _, err := ParseNumber(a.Eq, 0xFFFF); err != nil {
			return err
		}
	}
	if a.PC != "" {
		n++
		if _, _, err := ParseRange(a.PC); err != nil {
			return err
		}
	}
	if n != 1 {
		return errors.New("set exactly one of mem, screen, reg, pc")
	}
	return nil
}

// ParseNumber reads "$1f", "0x1f" or decimal, at most max.
func ParseNumber(s string, max int) (int, error) {
	s = strings.TrimSpace(s)
	base := 10
	switch {
	case strings.HasPrefix(s, "$"):
		s, base = s[1:], 16
	case strings.HasPrefix(s, "0x"), strings.HasPrefix(s, "0X"):
		s, base = s[2:], 16
	}
	v, err := strconv.ParseInt(s, base, 32)
	if err != nil || v < 0 || int(v) > max {
		return 0, fmt.Errorf("number %q out of range 0..%d", s, max)
	}
	return int(v), nil
}

// ParseBytes reads blank separated byte values ("$02 17 0xff").
func ParseBytes(s string) ([]byte, error) {
	var out []byte
	for _, w := range strings.Fields(s) {
		v, err := ParseNumber(w, 255)
		if err != nil {
			return nil, err
		}
		if len(out) >= MaxBytes {
			return nil, errors.New("too many bytes")
		}
		out = append(out, byte(v))
	}
	return out, nil
}

// ParseRange reads "$0900-$09ff" (a single address is a range of one).
func ParseRange(s string) (lo, hi int, err error) {
	a, b, two := strings.Cut(s, "-")
	if lo, err = ParseNumber(a, 0xFFFF); err != nil {
		return
	}
	hi = lo
	if two {
		if hi, err = ParseNumber(b, 0xFFFF); err != nil {
			return
		}
	}
	if hi < lo {
		err = errors.New("range is backwards")
	}
	return
}

// LastFrame is the last frame the test plays.
func (t *Test) LastFrame() int {
	n := t.Frames
	if k := len(t.Inputs); k > 0 && t.Inputs[k-1].Frame > n {
		n = t.Inputs[k-1].Frame
	}
	if k := len(t.Asserts); k > 0 && t.Asserts[k-1].Frame > n {
		n = t.Asserts[k-1].Frame
	}
	return n
}

func (t *Test) frameLimit() int {
	if t.MaxFrames > 0 {
		return t.MaxFrames
	}
	return DefaultMaxFrames
}

// Write makes the file text (LF line ends, one table per event, in frame
// order), the same for the same test.
func (t *Test) Write() ([]byte, error) {
	c := *t
	c.Inputs = append([]Input(nil), t.Inputs...)
	c.Asserts = append([]Assert(nil), t.Asserts...)
	sort.SliceStable(c.Inputs, func(i, j int) bool { return c.Inputs[i].Frame < c.Inputs[j].Frame })
	sort.SliceStable(c.Asserts, func(i, j int) bool { return c.Asserts[i].Frame < c.Asserts[j].Frame })
	if err := c.Validate(); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := toml.NewEncoder(&b).Encode(&c); err != nil {
		return nil, err
	}
	if b.Len() > MaxFileSize {
		return nil, ErrTooBig
	}
	return b.Bytes(), nil
}
