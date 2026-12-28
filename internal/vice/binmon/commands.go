package binmon

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// Every typed command below validates its arguments before anything is sent
// and every field of the response before it is returned. A response that does
// not fit its layout is an error wrapping [ErrMalformed]; nothing from the
// peer is trusted for an index or a length. Trailing bytes after the fields
// this package knows are tolerated for fixed-layout bodies (newer VICE
// versions append fields) but not for counted lists.

// ErrMalformed is wrapped by every error about a response (or event) whose
// layout or field values are wrong.
var ErrMalformed = errors.New("binmon: malformed response")

func malformed(what string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrMalformed, fmt.Sprintf(what, args...))
}

// MemSpace is a memory space of the monitor: the main CPU or a drive.
type MemSpace uint8

// Memory spaces.
const (
	MemMain    MemSpace = 0
	MemDrive8  MemSpace = 1
	MemDrive9  MemSpace = 2
	MemDrive10 MemSpace = 3
	MemDrive11 MemSpace = 4
)

func (m MemSpace) valid() bool { return m <= MemDrive11 }

// CPUOp is the mask of CPU operations a checkpoint triggers on.
type CPUOp uint8

// Checkpoint operations. VICE stops after the instruction that loaded from or
// stored to a watched address, and before an executed one.
const (
	OpLoad  CPUOp = 1
	OpStore CPUOp = 2
	OpExec  CPUOp = 4
)

const maxMemory = 0x10000

// ---- memory ----

// MemoryRange selects bytes in a memory space. Bank is a bank id from
// [Client.BanksAvailable] (0 is the default bank of the space). With
// SideEffects false a read does not trigger I/O side effects or load
// checkpoints.
type MemoryRange struct {
	Space       MemSpace
	Bank        uint16
	Start, End  uint16
	SideEffects bool
}

func (r MemoryRange) check() error {
	if !r.Space.valid() {
		return fmt.Errorf("binmon: invalid memory space %d", r.Space)
	}
	if r.End < r.Start {
		return fmt.Errorf("binmon: memory range %#04x-%#04x is backwards", r.Start, r.End)
	}
	return nil
}

func (r MemoryRange) encode(extra int) []byte {
	b := make([]byte, 8, 8+extra)
	if r.SideEffects {
		b[0] = 1
	}
	binary.LittleEndian.PutUint16(b[1:], r.Start)
	binary.LittleEndian.PutUint16(b[3:], r.End)
	b[5] = byte(r.Space)
	binary.LittleEndian.PutUint16(b[6:], r.Bank)
	return b
}

// MemoryGet reads r.Start..r.End inclusive. The answer must hold exactly that
// many bytes.
func (c *Client) MemoryGet(ctx context.Context, r MemoryRange) ([]byte, error) {
	if err := r.check(); err != nil {
		return nil, err
	}
	m, err := c.Call(ctx, CmdMemoryGet, r.encode(0))
	if err != nil {
		return nil, err
	}
	return ParseMemory(m.Body, int(r.End)-int(r.Start)+1)
}

// ParseMemory decodes a memory-get response body and checks that it carries
// exactly want bytes.
func ParseMemory(body []byte, want int) ([]byte, error) {
	if len(body) < 2 {
		return nil, malformed("memory body is %d bytes", len(body))
	}
	n := int(binary.LittleEndian.Uint16(body))
	if n != want || len(body) != 2+n {
		return nil, malformed("memory answer holds %d bytes (declared %d), asked for %d", len(body)-2, n, want)
	}
	return body[2:], nil
}

// MemorySet writes data starting at start. At most 64 KiB, within the
// address space.
func (c *Client) MemorySet(ctx context.Context, space MemSpace, bank, start uint16, data []byte, sideEffects bool) error {
	if len(data) == 0 || len(data) > maxMemory || int(start)+len(data) > maxMemory {
		return fmt.Errorf("binmon: memory write of %d bytes at %#04x does not fit", len(data), start)
	}
	r := MemoryRange{Space: space, Bank: bank, Start: start, End: uint16(int(start) + len(data) - 1), SideEffects: sideEffects}
	if err := r.check(); err != nil {
		return err
	}
	_, err := c.Call(ctx, CmdMemorySet, append(r.encode(len(data)), data...))
	return err
}

// ---- checkpoints ----

// Checkpoint is VICE's description of a checkpoint: the answer to a set, get
// or list, and the body of a checkpoint event (then Hit is true).
type Checkpoint struct {
	Number       uint32
	Hit          bool // the CPU just stopped at this checkpoint
	Start, End   uint16
	Stop         bool // stop the CPU when hit
	Enabled      bool
	Op           CPUOp
	Temporary    bool
	HitCount     uint32
	IgnoreCount  uint32
	HasCondition bool
	MemSpace     MemSpace
}

const checkpointInfoLen = 22

// ParseCheckpoint decodes a checkpoint-info body: 22 bytes, plus an optional
// memory space byte that newer VICE versions append. Booleans must be 0 or 1,
// the operation mask 1..7 and the range ascending.
func ParseCheckpoint(b []byte) (Checkpoint, error) {
	if len(b) < checkpointInfoLen {
		return Checkpoint{}, malformed("checkpoint info is %d bytes, want at least %d", len(b), checkpointInfoLen)
	}
	cp := Checkpoint{
		Number:      binary.LittleEndian.Uint32(b[0:]),
		Start:       binary.LittleEndian.Uint16(b[5:]),
		End:         binary.LittleEndian.Uint16(b[7:]),
		Op:          CPUOp(b[11]),
		HitCount:    binary.LittleEndian.Uint32(b[13:]),
		IgnoreCount: binary.LittleEndian.Uint32(b[17:]),
	}
	var ok [5]bool
	cp.Hit, ok[0] = flag(b[4])
	cp.Stop, ok[1] = flag(b[9])
	cp.Enabled, ok[2] = flag(b[10])
	cp.Temporary, ok[3] = flag(b[12])
	cp.HasCondition, ok[4] = flag(b[21])
	for _, v := range ok {
		if !v {
			return Checkpoint{}, malformed("checkpoint info has a flag byte other than 0 or 1")
		}
	}
	if cp.Op < 1 || cp.Op > 7 {
		return Checkpoint{}, malformed("checkpoint operation mask %#02x", uint8(cp.Op))
	}
	if cp.End < cp.Start {
		return Checkpoint{}, malformed("checkpoint range %#04x-%#04x is backwards", cp.Start, cp.End)
	}
	if len(b) > checkpointInfoLen {
		cp.MemSpace = MemSpace(b[22])
		if !cp.MemSpace.valid() {
			return Checkpoint{}, malformed("checkpoint memory space %d", b[22])
		}
	}
	return cp, nil
}

func flag(b byte) (bool, bool) { return b == 1, b <= 1 }

func boolByte(v bool) byte {
	if v {
		return 1
	}
	return 0
}

// CheckpointSpec describes a checkpoint to set.
type CheckpointSpec struct {
	Start, End uint16
	Op         CPUOp
	Stop       bool // stop the CPU when hit
	Enabled    bool
	// Temporary asks VICE to delete the checkpoint after its first hit. The
	// debugger does not use it: on VICE 3.10 the program ran on after such a
	// stop, so it deletes its own one-shot checkpoints.
	Temporary bool
	// Space is the memory space the checkpoint watches: the computer (the
	// zero value) or a drive's CPU. VICE takes it as an optional ninth byte
	// of the request; it is sent only for a drive, so a request for the
	// computer is the eight bytes every VICE version knows.
	Space MemSpace
}

// CheckpointSet creates a checkpoint and returns VICE's description of it.
func (c *Client) CheckpointSet(ctx context.Context, s CheckpointSpec) (Checkpoint, error) {
	if s.End < s.Start {
		return Checkpoint{}, fmt.Errorf("binmon: checkpoint range %#04x-%#04x is backwards", s.Start, s.End)
	}
	if s.Op < 1 || s.Op > 7 {
		return Checkpoint{}, fmt.Errorf("binmon: invalid checkpoint operation %d", s.Op)
	}
	if !s.Space.valid() {
		return Checkpoint{}, fmt.Errorf("binmon: invalid memory space %d", s.Space)
	}
	b := make([]byte, 8, 9)
	binary.LittleEndian.PutUint16(b[0:], s.Start)
	binary.LittleEndian.PutUint16(b[2:], s.End)
	b[4] = boolByte(s.Stop)
	b[5] = boolByte(s.Enabled)
	b[6] = byte(s.Op)
	b[7] = boolByte(s.Temporary)
	if s.Space != MemMain {
		b = append(b, byte(s.Space))
	}
	m, err := c.Call(ctx, CmdCheckpointSet, b)
	if err != nil {
		return Checkpoint{}, err
	}
	cp, err := ParseCheckpoint(m.Body)
	if err != nil {
		return Checkpoint{}, err
	}
	if cp.Start != s.Start || cp.End != s.End || cp.Op != s.Op {
		return Checkpoint{}, malformed("checkpoint %d does not match the request", cp.Number)
	}
	// A VICE that reports the memory space must report the one asked for; one
	// that does not (an answer of 22 bytes) is older than drive checkpoints,
	// so a drive checkpoint it accepted would watch the computer.
	if len(m.Body) > checkpointInfoLen && cp.MemSpace != s.Space ||
		len(m.Body) <= checkpointInfoLen && s.Space != MemMain {
		return Checkpoint{}, malformed("checkpoint %d is in memory space %d, asked for %d", cp.Number, cp.MemSpace, s.Space)
	}
	return cp, nil
}

func number(n uint32) []byte {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, n)
	return b
}

// CheckpointGet describes one checkpoint.
func (c *Client) CheckpointGet(ctx context.Context, n uint32) (Checkpoint, error) {
	m, err := c.Call(ctx, CmdCheckpointGet, number(n))
	if err != nil {
		return Checkpoint{}, err
	}
	cp, err := ParseCheckpoint(m.Body)
	if err != nil {
		return Checkpoint{}, err
	}
	if cp.Number != n {
		return Checkpoint{}, malformed("asked for checkpoint %d, got %d", n, cp.Number)
	}
	return cp, nil
}

// CheckpointList returns every checkpoint. VICE sends one info message per
// checkpoint and ends with a message holding the total, which must agree.
func (c *Client) CheckpointList(ctx context.Context) ([]Checkpoint, error) {
	msgs, err := c.CallMulti(ctx, CmdCheckpointList, nil, func(m Message) bool { return m.Type == uint8(CmdCheckpointList) })
	if err != nil {
		return nil, err
	}
	return ParseCheckpointList(msgs)
}

// ParseCheckpointList decodes the messages of a checkpoint-list answer.
func ParseCheckpointList(msgs []Message) ([]Checkpoint, error) {
	if len(msgs) == 0 {
		return nil, malformed("empty checkpoint list answer")
	}
	last := msgs[len(msgs)-1]
	if last.Type != uint8(CmdCheckpointList) || len(last.Body) < 4 {
		return nil, malformed("checkpoint list does not end with a total")
	}
	total := binary.LittleEndian.Uint32(last.Body)
	if int64(total) != int64(len(msgs)-1) {
		return nil, malformed("checkpoint list announces %d, carries %d", total, len(msgs)-1)
	}
	out := make([]Checkpoint, 0, len(msgs)-1)
	for _, m := range msgs[:len(msgs)-1] {
		if m.Type != uint8(CmdCheckpointGet) {
			return nil, malformed("checkpoint list holds a message of type %#02x", m.Type)
		}
		cp, err := ParseCheckpoint(m.Body)
		if err != nil {
			return nil, err
		}
		out = append(out, cp)
	}
	return out, nil
}

// CheckpointDelete removes a checkpoint.
func (c *Client) CheckpointDelete(ctx context.Context, n uint32) error {
	_, err := c.Call(ctx, CmdCheckpointDelete, number(n))
	return err
}

// CheckpointToggle enables or disables a checkpoint.
func (c *Client) CheckpointToggle(ctx context.Context, n uint32, enabled bool) error {
	b := append(number(n), boolByte(enabled))
	_, err := c.Call(ctx, CmdCheckpointToggle, b)
	return err
}

// ConditionSet puts a condition on a checkpoint; an empty text is refused
// (VICE has no "clear": delete and set the checkpoint again). The text is
// checked by [ValidateCondition].
func (c *Client) ConditionSet(ctx context.Context, n uint32, text string) error {
	text, err := ValidateCondition(text)
	if err != nil {
		return err
	}
	if text == "" {
		return fmt.Errorf("%w: empty", ErrCondition)
	}
	b := append(number(n), byte(len(text)))
	_, err = c.Call(ctx, CmdConditionSet, append(b, text...))
	return err
}

// There is no command for an ignore count in the binary monitor API (version
// 2, VICE 3.10): the info of a checkpoint reports one (IgnoreCount), but
// nothing sets it. The debugger package counts ignored hits itself.

// ---- registers ----

// RegisterMeta describes one register of a memory space.
type RegisterMeta struct {
	ID   uint8
	Bits uint8
	Name string
}

// RegisterValue is one register and its value.
type RegisterValue struct {
	ID    uint8
	Value uint16
}

// RegistersAvailable lists the registers (their ids differ per machine).
func (c *Client) RegistersAvailable(ctx context.Context, space MemSpace) ([]RegisterMeta, error) {
	if !space.valid() {
		return nil, fmt.Errorf("binmon: invalid memory space %d", space)
	}
	m, err := c.Call(ctx, CmdRegistersAvailable, []byte{byte(space)})
	if err != nil {
		return nil, err
	}
	return ParseRegistersAvailable(m.Body)
}

// maxItems bounds list answers (registers, banks): a list longer than this
// is a hostile peer.
const maxItems = 1024

// items walks a counted list of length-prefixed items: a u16 count, then for
// each item a size byte followed by size bytes. fn gets the item's bytes.
func items(what string, body []byte, minSize int, fn func(item []byte) error) error {
	if len(body) < 2 {
		return malformed("%s answer is %d bytes", what, len(body))
	}
	n := int(binary.LittleEndian.Uint16(body))
	if n > maxItems {
		return malformed("%s answer announces %d items", what, n)
	}
	i := 2
	for k := 0; k < n; k++ {
		if i >= len(body) {
			return malformed("%s answer is cut short at item %d", what, k)
		}
		size := int(body[i])
		if size < minSize || i+1+size > len(body) {
			return malformed("%s item %d has size %d", what, k, size)
		}
		if err := fn(body[i+1 : i+1+size]); err != nil {
			return err
		}
		i += 1 + size
	}
	if i != len(body) {
		return malformed("%s answer has %d trailing bytes", what, len(body)-i)
	}
	return nil
}

// ParseRegistersAvailable decodes a registers-available body.
func ParseRegistersAvailable(body []byte) ([]RegisterMeta, error) {
	var out []RegisterMeta
	err := items("registers available", body, 3, func(it []byte) error {
		nameLen := int(it[2])
		if 3+nameLen > len(it) {
			return malformed("register name of %d bytes does not fit its item", nameLen)
		}
		name := it[3 : 3+nameLen]
		if !printable(name) {
			return malformed("register name is not printable ASCII")
		}
		out = append(out, RegisterMeta{ID: it[0], Bits: it[1], Name: string(name)})
		return nil
	})
	return out, err
}

func printable(b []byte) bool {
	for _, c := range b {
		if c < 0x20 || c > 0x7E {
			return false
		}
	}
	return true
}

// ParseRegisters decodes a registers body (the answer to a get or set, and
// the body of the registers event). Each item holds an id and a 16-bit
// value; ids must not repeat.
func ParseRegisters(body []byte) ([]RegisterValue, error) {
	var out []RegisterValue
	seen := map[uint8]bool{}
	err := items("registers", body, 3, func(it []byte) error {
		id := it[0]
		if seen[id] {
			return malformed("register %d appears twice", id)
		}
		seen[id] = true
		out = append(out, RegisterValue{ID: id, Value: binary.LittleEndian.Uint16(it[1:])})
		return nil
	})
	return out, err
}

// Registers reads every register of a memory space.
func (c *Client) Registers(ctx context.Context, space MemSpace) ([]RegisterValue, error) {
	if !space.valid() {
		return nil, fmt.Errorf("binmon: invalid memory space %d", space)
	}
	m, err := c.Call(ctx, CmdRegistersGet, []byte{byte(space)})
	if err != nil {
		return nil, err
	}
	return ParseRegisters(m.Body)
}

// RegistersSet writes registers and returns all of them as VICE reports them
// afterwards.
func (c *Client) RegistersSet(ctx context.Context, space MemSpace, vals []RegisterValue) ([]RegisterValue, error) {
	if !space.valid() {
		return nil, fmt.Errorf("binmon: invalid memory space %d", space)
	}
	if len(vals) == 0 || len(vals) > 255 {
		return nil, fmt.Errorf("binmon: %d registers to set, want 1..255", len(vals))
	}
	b := make([]byte, 3, 3+4*len(vals))
	b[0] = byte(space)
	binary.LittleEndian.PutUint16(b[1:], uint16(len(vals)))
	for _, v := range vals {
		b = append(b, 3, v.ID, byte(v.Value), byte(v.Value>>8))
	}
	m, err := c.Call(ctx, CmdRegistersSet, b)
	if err != nil {
		return nil, err
	}
	return ParseRegisters(m.Body)
}

// ---- banks ----

// Bank is a memory bank of the machine (cpu, ram, rom, io, cart ...).
type Bank struct {
	ID   uint16
	Name string
}

// BanksAvailable lists the banks.
func (c *Client) BanksAvailable(ctx context.Context) ([]Bank, error) {
	m, err := c.Call(ctx, CmdBanksAvailable, nil)
	if err != nil {
		return nil, err
	}
	return ParseBanks(m.Body)
}

// ParseBanks decodes a banks-available body.
func ParseBanks(body []byte) ([]Bank, error) {
	var out []Bank
	err := items("banks", body, 3, func(it []byte) error {
		nameLen := int(it[2])
		if 3+nameLen > len(it) {
			return malformed("bank name of %d bytes does not fit its item", nameLen)
		}
		name := it[3 : 3+nameLen]
		if !printable(name) {
			return malformed("bank name is not printable ASCII")
		}
		out = append(out, Bank{ID: binary.LittleEndian.Uint16(it), Name: string(name)})
		return nil
	})
	return out, err
}

// ---- running ----

// Advance executes count instructions and stops again; with stepOver a JSR
// counts as one instruction. The answer is only an acknowledgement: a
// resumed and then a stopped event follow.
func (c *Client) Advance(ctx context.Context, stepOver bool, count uint16) error {
	if count == 0 {
		return errors.New("binmon: advance of zero instructions")
	}
	b := []byte{boolByte(stepOver), 0, 0}
	binary.LittleEndian.PutUint16(b[1:], count)
	_, err := c.Call(ctx, CmdAdvanceInstructions, b)
	return err
}

// ExecuteUntilReturn runs until the current subroutine returns (RTS/RTI).
func (c *Client) ExecuteUntilReturn(ctx context.Context) error {
	_, err := c.Call(ctx, CmdExecuteUntilReturn, nil)
	return err
}

// MaxKeyboardFeed is the longest text of one [Client.KeyboardFeed].
const MaxKeyboardFeed = 255

// KeyboardFeed types text into the keyboard buffer. VICE interprets escapes
// such as \n. Control characters other than newline and carriage return are
// refused.
func (c *Client) KeyboardFeed(ctx context.Context, text string) error {
	if text == "" || len(text) > MaxKeyboardFeed {
		return fmt.Errorf("binmon: keyboard feed of %d bytes, want 1..%d", len(text), MaxKeyboardFeed)
	}
	for i := 0; i < len(text); i++ {
		if ch := text[i]; ch == 0 || (ch < 0x20 && ch != '\n' && ch != '\r') {
			return fmt.Errorf("binmon: control character %#02x in keyboard feed", ch)
		}
	}
	_, err := c.Call(ctx, CmdKeyboardFeed, append([]byte{byte(len(text))}, text...))
	return err
}

// ResetKind selects what [Client.Reset] resets.
type ResetKind uint8

// Reset kinds.
const (
	ResetSoft    ResetKind = 0
	ResetHard    ResetKind = 1
	ResetDrive8  ResetKind = 8
	ResetDrive9  ResetKind = 9
	ResetDrive10 ResetKind = 10
	ResetDrive11 ResetKind = 11
)

// Reset resets the machine or a drive.
func (c *Client) Reset(ctx context.Context, kind ResetKind) error {
	if kind > ResetHard && (kind < ResetDrive8 || kind > ResetDrive11) {
		return fmt.Errorf("binmon: invalid reset kind %d", kind)
	}
	_, err := c.Call(ctx, CmdReset, []byte{byte(kind)})
	return err
}

// ---- snapshots ----

// MaxFileName is the longest snapshot file name (in bytes) the protocol can
// carry: its length is sent in one byte.
const MaxFileName = 255

// ErrFileName is returned for a snapshot file name the protocol cannot carry:
// empty, longer than [MaxFileName] bytes or with a NUL in it.
var ErrFileName = errors.New("binmon: snapshot file name is empty, too long or has a NUL")

func fileName(name string) error {
	if name == "" || len(name) > MaxFileName || strings.ContainsRune(name, 0) {
		return fmt.Errorf("%w (%d bytes, want 1..%d without NUL)", ErrFileName, len(name), MaxFileName)
	}
	return nil
}

// Dump saves a snapshot to a file on VICE's side of the file system.
func (c *Client) Dump(ctx context.Context, path string, withROMs, withDisks bool) error {
	if err := fileName(path); err != nil {
		return err
	}
	b := append([]byte{boolByte(withROMs), boolByte(withDisks), byte(len(path))}, path...)
	_, err := c.Call(ctx, CmdDump, b)
	return err
}

// Undump restores a snapshot written by [Client.Dump].
func (c *Client) Undump(ctx context.Context, path string) error {
	if err := fileName(path); err != nil {
		return err
	}
	_, err := c.Call(ctx, CmdUndump, append([]byte{byte(len(path))}, path...))
	return err
}

// ---- version, display ----

// Version is the VICE version from [Client.ViceInfo].
type Version struct {
	Major, Minor, Build, Patch uint8
	SVN                        uint32
}

// ViceInfo asks for the version of the emulator.
func (c *Client) ViceInfo(ctx context.Context) (Version, error) {
	m, err := c.Call(ctx, CmdViceInfo, nil)
	if err != nil {
		return Version{}, err
	}
	return ParseVersion(m.Body)
}

// ParseVersion decodes a vice-info body: a length-prefixed version (4 bytes)
// and a length-prefixed SVN revision (4 bytes).
func ParseVersion(b []byte) (Version, error) {
	if len(b) < 1 || int(b[0]) < 4 || len(b) < 1+int(b[0]) {
		return Version{}, malformed("vice info version field")
	}
	v := Version{Major: b[1], Minor: b[2], Build: b[3], Patch: b[4]}
	rest := b[1+int(b[0]):]
	if len(rest) >= 1 && int(rest[0]) >= 4 && len(rest) >= 1+int(rest[0]) {
		v.SVN = binary.LittleEndian.Uint32(rest[1:])
	}
	return v, nil
}

// Display is a screen grab (the VIC's output including borders). Info length
// is 13 on VICE 3.10: six u16 fields and the depth.
type Display struct {
	DebugWidth, DebugHeight uint16 // the full frame the buffer holds
	InnerX, InnerY          uint16 // offset of the visible area
	InnerWidth, InnerHeight uint16
	BitsPerPixel            uint8
	Pixels                  []byte // DebugWidth*DebugHeight*BitsPerPixel/8 bytes
}

// palFrameHeight is the height of the frame VICE 3.10 grabs on PAL (and
// PAL-N); NTSC frames are 263 lines high.
const palFrameHeight = 312

// DisplayTop is the first row of the 200-line display window in Pixels.
// VICE 3.10 reports InnerY one line too late for a PAL frame (the window
// starts on raster line 51, row InnerY-1 of the grab), while an NTSC frame
// has it right. Use this instead of InnerY to cut out the picture.
func (d Display) DisplayTop() int {
	if d.DebugHeight == palFrameHeight && d.InnerHeight == 200 && d.InnerY >= 1 {
		return int(d.InnerY) - 1
	}
	return int(d.InnerY)
}

// VisibleBorder is the area VICE's own window shows: the 200-line display
// window and the border around it, 384 pixels wide and 272 lines (PAL) or
// 247 lines (NTSC) high, as x, y, width and height in Pixels. The grab
// itself is larger (504x312 on PAL, with the blanking). ok is false for a
// frame of another size (then the caller keeps the whole grab). Measured on
// VICE 3.10 x64sc: PAL 35 lines above the display window and 37 below, NTSC
// (and the 6567R56A) 23 above and 24 below, 32 pixels at each side.
func (d Display) VisibleBorder() (x, y, w, h int, ok bool) {
	if d.InnerWidth != 320 || d.InnerHeight != 200 {
		return 0, 0, 0, 0, false
	}
	above, below := 0, 0
	switch d.DebugHeight {
	case palFrameHeight:
		above, below = 35, 37
	case 263, 262: // NTSC; 262 is the 6567R56A
		above, below = 23, 24
	default:
		return 0, 0, 0, 0, false
	}
	x, y = int(d.InnerX)-32, d.DisplayTop()-above
	w, h = 320+64, 200+above+below
	if x < 0 || y < 0 || x+w > int(d.DebugWidth) || y+h > int(d.DebugHeight) {
		return 0, 0, 0, 0, false
	}
	return x, y, w, h, true
}

// MaxDisplayBytes bounds a screen grab.
const MaxDisplayBytes = MaxBody - 64

// DisplayGet grabs the screen as 8-bit palette indices, the only format
// VICE 3.10 accepts (formats 1 to 5 are refused). useVICPalette selects the
// VIC-II colours over the monitor's own palette.
func (c *Client) DisplayGet(ctx context.Context, useVICPalette bool) (Display, error) {
	m, err := c.Call(ctx, CmdDisplayGet, []byte{boolByte(useVICPalette), 0})
	if err != nil {
		return Display{}, err
	}
	return ParseDisplay(m.Body)
}

// ParseDisplay decodes a display-get body.
func ParseDisplay(b []byte) (Display, error) {
	if len(b) < 21 {
		return Display{}, malformed("display body is %d bytes", len(b))
	}
	info := int(binary.LittleEndian.Uint32(b))
	if info < 13 || 4+info+4 > len(b) {
		return Display{}, malformed("display info length %d", info)
	}
	d := Display{
		DebugWidth:   binary.LittleEndian.Uint16(b[4:]),
		DebugHeight:  binary.LittleEndian.Uint16(b[6:]),
		InnerX:       binary.LittleEndian.Uint16(b[8:]),
		InnerY:       binary.LittleEndian.Uint16(b[10:]),
		InnerWidth:   binary.LittleEndian.Uint16(b[12:]),
		InnerHeight:  binary.LittleEndian.Uint16(b[14:]),
		BitsPerPixel: b[16],
	}
	n := int(binary.LittleEndian.Uint32(b[4+info:]))
	data := b[4+info+4:]
	// VICE 3.10 sends 4 bytes fewer than it declares (its response length
	// leaves out the info length field); the missing pixels are the last
	// ones, in the border. They are padded with zeros.
	short := 0
	if n-len(data) == 4 {
		short = 4
	}
	if n != len(data)+short || n > MaxDisplayBytes {
		return Display{}, malformed("display image holds %d bytes, declared %d", len(data), n)
	}
	if d.BitsPerPixel == 0 || d.BitsPerPixel%8 != 0 || d.BitsPerPixel > 32 {
		return Display{}, malformed("display depth %d", d.BitsPerPixel)
	}
	if want := int(d.DebugWidth) * int(d.DebugHeight) * int(d.BitsPerPixel) / 8; n != want {
		return Display{}, malformed("display image is %d bytes, %dx%d at %d bit needs %d", n, d.DebugWidth, d.DebugHeight, d.BitsPerPixel, want)
	}
	if int(d.InnerX)+int(d.InnerWidth) > int(d.DebugWidth) || int(d.InnerY)+int(d.InnerHeight) > int(d.DebugHeight) {
		return Display{}, malformed("display visible area lies outside the frame")
	}
	d.Pixels = data
	if short > 0 {
		d.Pixels = append(append(make([]byte, 0, n), data...), make([]byte, short)...)
	}
	return d, nil
}
