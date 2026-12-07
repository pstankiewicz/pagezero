package debugger

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"pagezero/internal/vice/binmon"
)

// Execution history: the last instructions the CPU ran before the stop.
//
// This history is read from the text monitor (chis), up to MaxHistory lines with
// parsing. VICE 3.10's binary monitor also has a history command (0x86, see
// binmon.CPUHistory and profile.go) that the raster timeline uses; this one
// stays for the History tab, which shows the mnemonics.
// What VICE 3.10 does when both monitors are on, measured:
//
//   - A text monitor client that connects and sends commands (r, chis,
//     stopwatch) while the binary monitor holds the CPU does not release the
//     stop: registers, the stopwatch and the binary monitor's state stay as
//     they were, also after 300 ms and after many commands.
//   - Closing that connection does release it: the CPU runs on at once (the
//     binary monitor reports a resume), so the connection is kept open for
//     the life of the session and nothing is sent while the program runs.
//   - While a client is connected VICE writes the stop banner of every stop
//     (a "#1 (Stop on exec ...)" line, a ".C:xxxx ... - A:.." line and a
//     prompt) to it unasked. The reader therefore syncs with a stopwatch
//     command first: everything before its answer is dropped.
//   - After the profiler ("prof", through the text monitor) was used, a hold
//     of the CPU in which nobody read that banner makes VICE ignore the binary
//     monitor's quit later (it runs on until it is killed). Every hold
//     therefore reads the banner of an open connection first
//     (Session.syncText, TextMonitor.Sync). Found by bisecting: a profile
//     followed by any quiet hold (a memory read, a history capture) failed,
//     a profile that ended in its own text exchange, or a hold with a
//     stopwatch read, did not.
//   - chis N prints the last N instructions, oldest first, one per line, the
//     instruction at PC not included:
//
//	.C:080f  20 1A 08    JSR $081A      A:00 X:00 Y:00 SP:f6 ..-...Z.      5064174
//
//     The registers are the ones before the instruction runs and the number
//     at the end is the stopwatch (cycles) at its start. An interrupt entry
//     is no line of its own; it shows as a jump and a gap in the cycles.
//
// So the history is read only while the program is stopped, and a read is
// trusted only after checking that the CPU did not move during it: the
// stopwatch is the same before and after and the registers from the binary
// monitor equal those of the stop. Otherwise the history is reported as
// unavailable, never shown.

// MaxHistory is the most instructions one read asks for.
const MaxHistory = 1024

const (
	maxHistoryText = 256 << 10 // bytes of text accepted for one read
	maxHistoryLine = 200       // bytes of one line
)

// HistoryEntry is one executed instruction.
type HistoryEntry struct {
	PC    uint16
	Bytes []byte // 1 to 3 bytes
	// Text is the mnemonic and operand as VICE prints them ("LDA ($FB),Y").
	Text string
	// The registers before the instruction ran. P has the layout of
	// [Registers.P] (bit 5 set).
	A, X, Y, SP, P uint8
	// Cycle is the stopwatch at the start of the instruction.
	Cycle    uint64
	HasCycle bool
}

// History is what one read returned: the instructions before the stop, oldest
// first.
type History struct {
	Seq     uint64 // the stop it was read at
	Entries []HistoryEntry
	// Cycle is the stopwatch at the stop, when the monitor gave it.
	Cycle uint64
}

// HistoryText is the raw answer of a monitor to a history request.
type HistoryText struct {
	Text []byte
	// Before and After are the stopwatch read before and after the history
	// command; the CPU did not run when they are equal.
	Before, After uint64
}

// HistorySource reads the CPU history of a machine whose CPU is stopped
// (see [Options.History]). [TextMonitor] is the one for VICE.
type HistorySource interface {
	ReadHistory(ctx context.Context, n int) (HistoryText, error)
}

// Errors of the history.
var (
	// ErrHistoryMoved: the CPU ran while the history was read, so the answer
	// cannot be tied to the stop and is not shown.
	ErrHistoryMoved = errors.New("debugger: the CPU moved while the history was read")
	// ErrHistoryBad: the monitor's answer was not a CPU history.
	ErrHistoryBad = errors.New("debugger: malformed CPU history")
)

// History reads the last n instructions (1 to [MaxHistory]) before the
// current stop. It needs [Options.History] and a stopped program; it talks
// to VICE only then.
func (s *Session) History(ctx context.Context, n int) (History, error) {
	src := s.opt.History
	if src == nil {
		return History{}, ErrUnsupported
	}
	if n < 1 || n > MaxHistory {
		return History{}, fmt.Errorf("debugger: history length %d is not between 1 and %d", n, MaxHistory)
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	st, err := s.stoppedStop()
	if err != nil {
		return History{}, err
	}
	s.mu.Lock()
	b := s.b
	s.mu.Unlock()
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	raw, err := src.ReadHistory(cctx, n)
	if err != nil {
		return History{}, err
	}
	// Did the CPU stay where it was? The stopwatch says so, and so do the
	// registers, read back through the binary monitor.
	if raw.Before != raw.After {
		return History{}, ErrHistoryMoved
	}
	vals, err := b.c.Registers(cctx, binmon.MemMain)
	if err != nil {
		return History{}, err
	}
	regs, err := b.regs.convert(vals)
	if err != nil {
		return History{}, err
	}
	if regs != st.Registers {
		return History{}, ErrHistoryMoved
	}
	if cur, err := s.stoppedStop(); err != nil || cur != st {
		return History{}, ErrHistoryMoved
	}
	entries, err := ParseHistory(raw.Text, n)
	if err != nil {
		return History{}, err
	}
	s.mu.Lock()
	reset := s.clockReset
	s.mu.Unlock()
	// After a stopwatch reset the entries keep counting from the old origin.
	if k := len(entries); !reset && k > 0 && entries[k-1].HasCycle && entries[k-1].Cycle > raw.Before {
		return History{}, fmt.Errorf("%w: it ends after the stopwatch", ErrHistoryBad)
	}
	return History{Seq: st.Seq, Entries: entries, Cycle: raw.Before}, nil
}

// ParseHistory parses the answer to "chis": one instruction per line, oldest
// first, at most max of them. Prompts of the monitor around the lines are
// skipped; anything else that is not a valid line is an error wrapping
// [ErrHistoryBad], so a monitor that answers with something else (an ERROR
// line, a stop banner, garbage) yields no history rather than a wrong one.
// Every field is checked: the address, one to three bytes whose count matches
// the opcode, the mnemonic and operand, the registers, the flags, and the
// cycle count when present, which must not go backwards.
func ParseHistory(text []byte, max int) ([]HistoryEntry, error) {
	if len(text) > maxHistoryText {
		return nil, fmt.Errorf("%w: %d bytes of text", ErrHistoryBad, len(text))
	}
	var out []HistoryEntry
	for len(text) > 0 {
		var line []byte
		if i := bytes.IndexByte(text, '\n'); i >= 0 {
			line, text = text[:i], text[i+1:]
		} else {
			line, text = text, nil
		}
		if len(line) > maxHistoryLine {
			return nil, fmt.Errorf("%w: a line of %d bytes", ErrHistoryBad, len(line))
		}
		s := stripPrompts(strings.TrimRight(string(line), " \t\r"))
		if s == "" {
			continue
		}
		e, err := parseHistoryLine(s)
		if err != nil {
			return nil, fmt.Errorf("%w: %v (line %q)", ErrHistoryBad, err, clipString(s, 60))
		}
		if len(out) >= max {
			return nil, fmt.Errorf("%w: more than the %d lines asked for", ErrHistoryBad, max)
		}
		if k := len(out); k > 0 && e.HasCycle && out[k-1].HasCycle && e.Cycle < out[k-1].Cycle {
			return nil, fmt.Errorf("%w: the cycle count goes backwards at line %d", ErrHistoryBad, k+1)
		}
		out = append(out, e)
	}
	return out, nil
}

// stripPrompts removes monitor prompts "(C:$xxxx) " at the start of s; VICE
// does not end a prompt with a newline, so the next answer follows on its line.
func stripPrompts(s string) string {
	for {
		s = strings.TrimLeft(s, " \t")
		if !strings.HasPrefix(s, "(C:$") {
			return s
		}
		i := strings.IndexByte(s, ')')
		if i < 0 || i > 12 {
			return s
		}
		s = s[i+1:]
	}
}

func clipString(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// parseHistoryLine parses
//
//	.C:080f  20 1A 08    JSR $081A      A:00 X:00 Y:00 SP:f6 ..-...Z.      5064174
func parseHistoryLine(s string) (HistoryEntry, error) {
	var e HistoryEntry
	f := strings.Fields(s)
	if len(f) < 8 {
		return e, errors.New("too few fields")
	}
	first := f[0]
	if len(first) != 3+4 || first[:3] != ".C:" {
		return e, errors.New("no address")
	}
	pc, ok := hexValue(first[3:], 4)
	if !ok {
		return e, errors.New("bad address")
	}
	e.PC = uint16(pc)
	i := 1
	for i < len(f) && len(f[i]) == 2 {
		v, ok := hexValue(f[i], 2)
		if !ok {
			break
		}
		if len(e.Bytes) == 3 {
			return e, errors.New("more than three bytes")
		}
		e.Bytes = append(e.Bytes, byte(v))
		i++
	}
	if len(e.Bytes) == 0 {
		return e, errors.New("no instruction bytes")
	}
	if want := (DefaultDecoder{}).Len(e.Bytes[0]); want != len(e.Bytes) {
		return e, fmt.Errorf("opcode %02X is %d bytes long, the line has %d", e.Bytes[0], want, len(e.Bytes))
	}
	if i >= len(f) {
		return e, errors.New("no mnemonic")
	}
	mn := f[i]
	if !validMnemonic(mn) {
		return e, errors.New("bad mnemonic")
	}
	i++
	e.Text = mn
	if i < len(f) && !strings.HasPrefix(f[i], "A:") {
		op := f[i]
		if !validOperand(op) {
			return e, errors.New("bad operand")
		}
		e.Text += " " + op
		i++
	}
	// An operand is there exactly when the instruction has bytes after the
	// opcode (or is the accumulator form "ASL A").
	hasOperand := e.Text != mn
	if (len(e.Bytes) > 1) != hasOperand && !(len(e.Bytes) == 1 && e.Text == mn+" A") {
		return e, errors.New("operand does not fit the byte count")
	}
	if len(f)-i < 5 {
		return e, errors.New("no registers")
	}
	for _, r := range [4]struct {
		prefix string
		dst    *uint8
	}{{"A:", &e.A}, {"X:", &e.X}, {"Y:", &e.Y}, {"SP:", &e.SP}} {
		tok := f[i]
		if !strings.HasPrefix(tok, r.prefix) {
			return e, fmt.Errorf("expected %s", r.prefix)
		}
		v, ok := hexValue(tok[len(r.prefix):], 2)
		if !ok {
			return e, fmt.Errorf("bad %s", r.prefix)
		}
		*r.dst = uint8(v)
		i++
	}
	p, ok := parseFlags(f[i])
	if !ok {
		return e, errors.New("bad flags")
	}
	e.P = p
	i++
	if i < len(f) {
		tok := f[i]
		if len(tok) > 20 || tok[0] < '0' || tok[0] > '9' {
			return e, errors.New("bad cycle count")
		}
		v, err := strconv.ParseUint(tok, 10, 64)
		if err != nil {
			return e, errors.New("bad cycle count")
		}
		e.Cycle, e.HasCycle = v, true
		i++
	}
	if i != len(f) {
		return e, errors.New("extra text after the cycle count")
	}
	return e, nil
}

// hexValue parses exactly n hex digits.
func hexValue(s string, n int) (uint32, bool) {
	if len(s) != n {
		return 0, false
	}
	var v uint32
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			c -= '0'
		case c >= 'a' && c <= 'f':
			c = c - 'a' + 10
		case c >= 'A' && c <= 'F':
			c = c - 'A' + 10
		default:
			return 0, false
		}
		v = v<<4 | uint32(c)
	}
	return v, true
}

// validMnemonic accepts 3 to 5 characters: letters, digits and the "*" some
// monitors put before an undocumented instruction.
func validMnemonic(s string) bool {
	if len(s) < 3 || len(s) > 5 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '*' || c == '?') {
			return false
		}
	}
	return true
}

// validOperand accepts what 6502 operands are made of: "#$01", "$1234,X",
// "($FB),Y", "($FB,X)", "A".
func validOperand(s string) bool {
	if len(s) == 0 || len(s) > 12 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' ||
			c == '#' || c == '$' || c == '(' || c == ')' || c == ',' || c == 'x' || c == 'X' || c == 'y' || c == 'Y') {
			return false
		}
	}
	return true
}

// parseFlags reads VICE's "NV-BDIZC" with a dot for every clear flag.
func parseFlags(s string) (uint8, bool) {
	const names = "NV-BDIZC"
	if len(s) != 8 {
		return 0, false
	}
	var p uint8
	for i := 0; i < 8; i++ {
		bit := uint8(0x80) >> uint(i)
		switch {
		case s[i] == '.':
			if i == 2 {
				return 0, false // the unused bit is always printed as "-"
			}
		case s[i] == names[i]:
			p |= bit
		default:
			return 0, false
		}
	}
	return p | FlagU, true
}

// closeSource closes a history source that holds a connection.
func closeSource(src HistorySource) {
	if c, ok := src.(io.Closer); ok {
		_ = c.Close()
	}
}
