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
	// HardMaxFrames is the limit no setting can exceed: one hour of NTSC
	// play (215,400 frames) rounded up. A replay runs in warp and keeps only
	// the events of the file, so the limit bounds the run time (the
	// callers scale their deadlines with it), not memory.
	HardMaxFrames = 216000
	// MaxShots bounds the [[screenshot]] steps of a file.
	MaxShots = 100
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
	// Drive8 is "off" or "on": drive 8 is switched off or back on at the
	// frame (a load that breaks off). VICE only.
	Drive8 string `toml:"drive8,omitempty"`
}

// Assert is one check at a frame. Exactly one of Mem, Screen, Reg and PC.
type Assert struct {
	Frame int `toml:"frame"`
	// Mem is an address or a label of the build ("rendered_frames"); Eq the
	// expected bytes ("$02" or "01 02 $ff"). With Size or one of Ne, Ge, Le
	// and Between the memory is read as a little-endian number of Size bytes
	// (default 1) and compared with Eq (one number) or by that comparison.
	Mem string `toml:"mem,omitempty"`
	Eq  string `toml:"eq,omitempty"`
	// Ne, Ge, Le and Between compare a number (Mem with Size, or Reg).
	// Exactly one of Eq, Ne, Ge, Le and Between for a Mem or a Reg.
	Ne      *int  `toml:"ne,omitempty"`
	Ge      *int  `toml:"ge,omitempty"`
	Le      *int  `toml:"le,omitempty"`
	Between []int `toml:"between,omitempty"`
	// Size is the width of the number read at Mem: 1, 2 or 4 bytes.
	Size int `toml:"size,omitempty"`
	// Screen is text the screen must contain (case does not matter).
	Screen string `toml:"screen,omitempty"`
	// Reg is A, X, Y, SP or PC; Eq the expected value.
	Reg string `toml:"reg,omitempty"`
	// PC is a range "$0900-$09ff" the program counter must be in.
	PC string `toml:"pc,omitempty"`

	// addr is Mem resolved from a label by [Test.Resolve].
	addr     int
	resolved bool
}

// Read returns bytes of memory at a frame in the result, whatever they are
// (nothing is compared).
type Read struct {
	Frame int `toml:"frame"`
	// Mem is an address or a label of the build.
	Mem string `toml:"mem"`
	// Length is the number of bytes read (default 1).
	Length int `toml:"length,omitempty"`

	addr     int
	resolved bool
}

func (r Read) n() int {
	if r.Length == 0 {
		return 1
	}
	return r.Length
}

func (r Read) check() error {
	if err := checkMem(r.Mem); err != nil {
		return err
	}
	if r.Length < 0 || r.Length > MaxBytes {
		return keyed("length", "%d is out of range 1..%d", r.Length, MaxBytes)
	}
	if !isLabel(r.Mem) {
		addr, _ := ParseNumber(r.Mem, 0xFFFF)
		if addr+r.n() > 0x10000 {
			return keyed("length", "%d bytes at $%04X go past $FFFF", r.n(), addr)
		}
	}
	return nil
}

// Poke writes bytes into memory at a frame, before the assertions of that
// frame look at it (a way to prepare a scene).
type Poke struct {
	Frame int `toml:"frame"`
	// Mem is an address or a label of the build.
	Mem string `toml:"mem"`
	// Bytes are the values written (0 to 255 each).
	Bytes []int `toml:"bytes"`

	addr     int
	resolved bool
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
	// MaxFrames is the frame limit of the test, at most HardMaxFrames; the
	// settings do not change it. Zero: the cap of the settings, by default
	// DefaultMaxFrames. A longer test, such as a soak run, sets it at the
	// top of the file: max_frames = 120000.
	MaxFrames int      `toml:"max_frames,omitempty"`
	Inputs    []Input  `toml:"input,omitempty"`
	Pokes     []Poke   `toml:"poke,omitempty"`
	Reads     []Read   `toml:"read,omitempty"`
	Asserts   []Assert `toml:"assert,omitempty"`
	Shots     []Shot   `toml:"screenshot,omitempty"`

	// ShotRoot is the project folder the screenshots are written under and
	// ShotName the name that the default file names start with; the caller
	// sets them before the replay. They are not part of the file.
	ShotRoot string `toml:"-"`
	ShotName string `toml:"-"`

	// pos has the line of each table and key of the parsed file ("assert.2",
	// "assert.2.ge"), for the error messages.
	pos map[string]int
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
	t.pos = scanLines(data)
	if err := t.Validate(); err != nil {
		return nil, err
	}
	return &t, nil
}

// Validate checks the values of a test.
func (t *Test) Validate() error {
	bad := func(f string, a ...any) error { return fmt.Errorf("%w: %s", ErrFormat, fmt.Sprintf(f, a...)) }
	// frameText words a bad frame number: negative, or before the one above.
	frameText := func(f int) string {
		if f < 0 {
			return fmt.Sprintf("frame %d is not a valid frame number", f)
		}
		return fmt.Sprintf("frame %d is out of order", f)
	}
	if len(t.Inputs) > MaxEvents || len(t.Asserts) > MaxEvents || len(t.Pokes) > MaxEvents || len(t.Reads) > MaxEvents {
		return bad("more than %d events", MaxEvents)
	}
	if t.MaxFrames < 0 || t.MaxFrames > HardMaxFrames {
		return bad("max_frames %d must be between 1 and %d (leave the key out for the default, %d)", t.MaxFrames, HardMaxFrames, DefaultMaxFrames)
	}
	if t.Frames < 0 {
		return bad("frames %d is out of range", t.Frames)
	}
	if len(t.Shots) > MaxShots {
		return bad("more than %d screenshot steps", MaxShots)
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
			return bad("input %d: %s", i+1, frameText(in.Frame))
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
		if in.Drive8 != "" {
			n++
			if in.Drive8 != "off" && in.Drive8 != "on" {
				return bad("input %d: drive8 is \"off\" or \"on\"", i+1)
			}
		}
		if n != 1 {
			return bad("input %d: set exactly one of joy1, joy2, type, drive8", i+1)
		}
	}
	last = 0
	for i, p := range t.Pokes {
		if p.Frame < 0 || p.Frame < last {
			return bad("poke %d%s: %s", i+1, t.where("poke", i, "frame"), frameText(p.Frame))
		}
		last = p.Frame
		if err := p.check(); err != nil {
			return bad("poke %d%s: %v", i+1, t.where("poke", i, keyOf(err)), err)
		}
	}
	last = 0
	for i, r := range t.Reads {
		if r.Frame < 0 || r.Frame < last {
			return bad("read %d%s: %s", i+1, t.where("read", i, "frame"), frameText(r.Frame))
		}
		last = r.Frame
		if err := r.check(); err != nil {
			return bad("read %d%s: %v", i+1, t.where("read", i, keyOf(err)), err)
		}
	}
	last = 0
	for i, a := range t.Asserts {
		if a.Frame < 0 || a.Frame < last {
			return bad("assert %d%s: %s", i+1, t.where("assert", i, "frame"), frameText(a.Frame))
		}
		last = a.Frame
		if err := a.check(); err != nil {
			return bad("assert %d%s: %v", i+1, t.where("assert", i, keyOf(err)), err)
		}
	}
	last = 0
	for i, sh := range t.Shots {
		if sh.Frame < 0 || sh.Frame < last {
			return bad("screenshot %d%s: %s", i+1, t.where("screenshot", i, "frame"), frameText(sh.Frame))
		}
		last = sh.Frame
		if err := sh.check(); err != nil {
			return bad("screenshot %d%s: %v", i+1, t.where("screenshot", i, keyOf(err)), err)
		}
	}
	// The default file names depend on the test file's name, which is only
	// known at play time (see checkShots); here a default step is compared by
	// its frame and an explicit path as written.
	if i, p := t.dupShot(""); i > 0 {
		return bad("screenshot %d%s: the file %s is written twice", i, t.where("screenshot", i-1, "path"), p)
	}
	if t.LastFrame() > t.fileLimit() {
		return bad("%s", t.limitMessage(0))
	}
	return nil
}

// fileLimit is the limit the file itself allows (at parse time the settings
// are not known): its max_frames, else the most any test may run.
func (t *Test) fileLimit() int {
	if t.MaxFrames > 0 {
		return t.MaxFrames
	}
	return HardMaxFrames
}

// limitFor is the frame limit of a replay: the max_frames of the file as
// given; without it the cap of the settings (zero: DefaultMaxFrames), at most
// HardMaxFrames.
func (t *Test) limitFor(setting int) int {
	switch {
	case t.MaxFrames > 0:
		return t.MaxFrames
	case setting > 0:
		return min(setting, HardMaxFrames)
	}
	return DefaultMaxFrames
}

// limitMessage words the error of a test that runs beyond its frame limit
// (limitFor of the setting); without a max_frames key it says how to raise
// the limit.
func (t *Test) limitMessage(setting int) string {
	lim := t.limitFor(setting)
	if t.MaxFrames > 0 {
		return fmt.Sprintf("frame %d is beyond the limit %d (max_frames); the most it can be is %d", t.LastFrame(), lim, HardMaxFrames)
	}
	if t.LastFrame() > HardMaxFrames {
		return fmt.Sprintf("frame %d is beyond the most a test may run, %d", t.LastFrame(), HardMaxFrames)
	}
	return fmt.Sprintf("frame %d is beyond the limit %d; a longer test sets max_frames = %d (at most %d) at the top of the file",
		t.LastFrame(), lim, min(t.LastFrame(), HardMaxFrames), HardMaxFrames)
}

// keyErr is an error about one key of an event.
type keyErr struct {
	key string
	err error
}

func (e *keyErr) Error() string { return e.err.Error() }
func (e *keyErr) Unwrap() error { return e.err }

func keyed(key, f string, a ...any) error { return &keyErr{key, fmt.Errorf(f, a...)} }

func keyOf(err error) string {
	var k *keyErr
	if errors.As(err, &k) {
		return k.key
	}
	return ""
}

// where words the place of an event for an error: " (line 41, ge)", " (ge)"
// without line numbers, "" when nothing is known.
func (t *Test) where(table string, i int, key string) string {
	line := 0
	if t.pos != nil {
		if key != "" {
			line = t.pos[fmt.Sprintf("%s.%d.%s", table, i+1, key)]
		}
		if line == 0 {
			line = t.pos[fmt.Sprintf("%s.%d", table, i+1)]
		}
	}
	switch {
	case line > 0 && key != "":
		return fmt.Sprintf(" (line %d, %s)", line, key)
	case line > 0:
		return fmt.Sprintf(" (line %d)", line)
	case key != "":
		return " (" + key + ")"
	}
	return ""
}

// scanLines finds the line of each [[table]] and key of a test file, linear
// in the size: "assert.2" is the second [[assert]], "assert.2.ge" its key.
func scanLines(data []byte) map[string]int {
	pos := map[string]int{}
	count := map[string]int{}
	cur := ""
	for n, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "" || line[0] == '#':
		case strings.HasPrefix(line, "[["):
			name, _, _ := strings.Cut(strings.TrimPrefix(line, "[["), "]]")
			name = strings.TrimSpace(name)
			count[name]++
			cur = fmt.Sprintf("%s.%d", name, count[name])
			pos[cur] = n + 1
		case line[0] == '[':
			cur = ""
		case cur != "":
			if k, _, ok := strings.Cut(line, "="); ok {
				pos[cur+"."+strings.TrimSpace(k)] = n + 1
			}
		}
	}
	return pos
}

// isLabel says whether s is written as a label name (and not as a number).
func isLabel(s string) bool {
	if s == "" || len(s) > 100 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_', c == '.':
		case c >= '0' && c <= '9' && i > 0:
		default:
			return false
		}
	}
	if _, err := ParseNumber(s, 0xFFFF); err == nil {
		return false
	}
	return true
}

// memAddr reads the Mem of an assertion or a poke: a number, or a label
// (which [Test.Resolve] must have resolved into addr).
func memAddr(mem string, addr int, resolved bool) (int, error) {
	if resolved {
		return addr, nil
	}
	if isLabel(mem) {
		return 0, fmt.Errorf("label %q is not resolved (the test needs the labels of a build)", mem)
	}
	return ParseNumber(mem, 0xFFFF)
}

func checkMem(mem string) error {
	if mem == "" {
		return keyed("mem", "needs an address or a label")
	}
	if isLabel(mem) {
		return nil
	}
	if _, err := ParseNumber(mem, 0xFFFF); err != nil {
		return &keyErr{"mem", err}
	}
	return nil
}

func (p Poke) check() error {
	if err := checkMem(p.Mem); err != nil {
		return err
	}
	if len(p.Bytes) == 0 {
		return keyed("bytes", "needs at least one byte")
	}
	if len(p.Bytes) > MaxBytes {
		return keyed("bytes", "more than %d bytes", MaxBytes)
	}
	for _, b := range p.Bytes {
		if b < 0 || b > 255 {
			return keyed("bytes", "value %d is out of range 0..255", b)
		}
	}
	if !isLabel(p.Mem) {
		addr, _ := ParseNumber(p.Mem, 0xFFFF)
		if addr+len(p.Bytes) > 0x10000 {
			return keyed("bytes", "%d bytes at $%04X go past $FFFF", len(p.Bytes), addr)
		}
	}
	return nil
}

// compares counts the comparisons written (eq, ne, ge, le, between).
func (a Assert) compares() []string {
	var c []string
	if a.Eq != "" {
		c = append(c, "eq")
	}
	if a.Ne != nil {
		c = append(c, "ne")
	}
	if a.Ge != nil {
		c = append(c, "ge")
	}
	if a.Le != nil {
		c = append(c, "le")
	}
	if a.Between != nil {
		c = append(c, "between")
	}
	return c
}

// valueMode says that a memory assertion compares a number, not bytes.
func (a Assert) valueMode() bool {
	return a.Size != 0 || a.Ne != nil || a.Ge != nil || a.Le != nil || a.Between != nil
}

// width is the bytes of the number a memory assertion reads.
func (a Assert) width() int {
	if a.Size == 0 {
		return 1
	}
	return a.Size
}

func (a Assert) check() error {
	n := 0
	cmp := a.compares()
	if a.Mem != "" {
		n++
		if err := checkMem(a.Mem); err != nil {
			return err
		}
		if a.Size != 0 && a.Size != 1 && a.Size != 2 && a.Size != 4 {
			return keyed("size", "%d is not 1, 2 or 4", a.Size)
		}
		if len(cmp) == 0 {
			return keyed("eq", "mem needs one comparison: eq, ne, ge, le or between")
		}
		if len(cmp) > 1 {
			return keyed(cmp[1], "only one comparison is allowed, found %s", strings.Join(cmp, " and "))
		}
		width := a.width()
		if a.valueMode() {
			if err := a.checkNumbers(int64(1)<<(8*uint(width)) - 1); err != nil {
				return err
			}
		} else {
			b, err := ParseBytes(a.Eq)
			if err != nil {
				return &keyErr{"eq", err}
			}
			width = len(b)
			if width == 0 {
				return keyed("eq", "mem needs eq")
			}
		}
		if !isLabel(a.Mem) {
			addr, _ := ParseNumber(a.Mem, 0xFFFF)
			if addr+width > 0x10000 {
				return keyed("mem", "$%04X with %d bytes goes past $FFFF", addr, width)
			}
		}
	} else if a.Size != 0 {
		return keyed("size", "is only for mem")
	}
	if a.Screen != "" {
		n++
		if len(a.Screen) > MaxText {
			return keyed("screen", "text too long")
		}
	}
	if a.Reg != "" {
		n++
		max := 0xFF
		switch strings.ToUpper(a.Reg) {
		case "A", "X", "Y", "SP":
		case "PC":
			max = 0xFFFF
		default:
			return keyed("reg", "register %q", a.Reg)
		}
		if len(cmp) == 0 {
			return keyed("eq", "reg needs one comparison: eq, ne, ge, le or between")
		}
		if len(cmp) > 1 {
			return keyed(cmp[1], "only one comparison is allowed, found %s", strings.Join(cmp, " and "))
		}
		if a.Eq != "" {
			if _, err := ParseNumber(a.Eq, 0xFFFF); err != nil {
				return &keyErr{"eq", err}
			}
		}
		if err := a.checkNumbers(int64(max)); err != nil {
			return err
		}
	}
	if a.PC != "" {
		n++
		if _, _, err := ParseRange(a.PC); err != nil {
			return &keyErr{"pc", err}
		}
	}
	if n != 1 {
		return errors.New("set exactly one of mem, screen, reg, pc")
	}
	if a.Mem == "" && a.Reg == "" && len(cmp) > 0 {
		return keyed(cmp[0], "a comparison is only for mem and reg")
	}
	return nil
}

// checkNumbers checks the values of the comparison against 0..max (for a
// register, or for a memory assertion in value mode).
func (a Assert) checkNumbers(max int64) error {
	inRange := func(key string, v int) error {
		if v < 0 || int64(v) > max {
			return keyed(key, "value %d is out of range 0..%d", v, max)
		}
		return nil
	}
	if a.Mem != "" && a.Eq != "" {
		if _, err := ParseNumber(a.Eq, max); err != nil {
			return &keyErr{"eq", err}
		}
	}
	for _, c := range []struct {
		key string
		v   *int
	}{{"ne", a.Ne}, {"ge", a.Ge}, {"le", a.Le}} {
		if c.v != nil {
			if err := inRange(c.key, *c.v); err != nil {
				return err
			}
		}
	}
	if a.Between != nil {
		if len(a.Between) != 2 {
			return keyed("between", "needs two numbers, [low, high]")
		}
		for _, v := range a.Between {
			if err := inRange("between", v); err != nil {
				return err
			}
		}
		if a.Between[0] > a.Between[1] {
			return keyed("between", "low %d is above high %d", a.Between[0], a.Between[1])
		}
	}
	return nil
}

// ParseNumber reads "$1f", "0x1f" or decimal, at most max.
func ParseNumber(s string, max int64) (int, error) {
	s = strings.TrimSpace(s)
	base := 10
	switch {
	case strings.HasPrefix(s, "$"):
		s, base = s[1:], 16
	case strings.HasPrefix(s, "0x"), strings.HasPrefix(s, "0X"):
		s, base = s[2:], 16
	}
	v, err := strconv.ParseInt(s, base, 64)
	if err != nil || v < 0 || v > max {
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
	if k := len(t.Pokes); k > 0 && t.Pokes[k-1].Frame > n {
		n = t.Pokes[k-1].Frame
	}
	if k := len(t.Reads); k > 0 && t.Reads[k-1].Frame > n {
		n = t.Reads[k-1].Frame
	}
	if k := len(t.Asserts); k > 0 && t.Asserts[k-1].Frame > n {
		n = t.Asserts[k-1].Frame
	}
	if k := len(t.Shots); k > 0 && t.Shots[k-1].Frame > n {
		n = t.Shots[k-1].Frame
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
	c.Pokes = append([]Poke(nil), t.Pokes...)
	c.Reads = append([]Read(nil), t.Reads...)
	c.Shots = append([]Shot(nil), t.Shots...)
	sort.SliceStable(c.Shots, func(i, j int) bool { return c.Shots[i].Frame < c.Shots[j].Frame })
	sort.SliceStable(c.Reads, func(i, j int) bool { return c.Reads[i].Frame < c.Reads[j].Frame })
	sort.SliceStable(c.Pokes, func(i, j int) bool { return c.Pokes[i].Frame < c.Pokes[j].Frame })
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
