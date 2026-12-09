package binmon

import (
	"context"
	"encoding/binary"
	"fmt"
	"unicode/utf8"
)

// The CPU history of the binary monitor. VICE 3.10 answers command 0x86 with
// the last N executed instructions, oldest first: no text to parse, and the
// cycle counter ("clock") at the start of every instruction. Measured with
// x64sc 3.10, and not in the manual of the version before:
//
//	request:  memspace u8, count u32
//	response (type 0x86): count u32, then count items, each
//	    size u8                       bytes that follow in this item
//	    register count u16, then per register: size u8 (3), id u8, value u16
//	                                  (the PC, A, X, Y, SP and flags; the
//	                                  raster line and cycle read 0xFFFF)
//	    clock u64                     the CPU cycle counter at the start
//	    length u8, then that many instruction bytes (opcode first; bytes
//	                                  after the instruction are not defined)
//
// The count is limited by the history size of the emulator (the resource
// MonitorChisLines, 8192 by default); asking for more returns what the
// history holds, or zeros that [ParseCPUHistory] rejects. Right after the
// resource was changed the history is empty.

// CmdCPUHistoryGet is the command that reads the CPU history.
const CmdCPUHistoryGet Command = 0x86

// MaxHistoryItems is the most items one request may ask for. An item is at
// most about 60 bytes, so the answer stays below [MaxBody].
const MaxHistoryItems = 16384

const maxHistoryRegisters = 32

// HistoryItem is one executed instruction.
type HistoryItem struct {
	// Registers are the registers before the instruction ran.
	Registers []RegisterValue
	// Clock is the CPU cycle counter when the instruction started.
	Clock uint64
	// Bytes is the instruction as the monitor recorded it, opcode first. Only
	// the opcode is reliable; the operand bytes are read from memory, which
	// may have changed since.
	Bytes []byte
	// Blank marks an empty item of a loose read ([Client.CPUHistoryLoose]).
	Blank bool
}

// Register returns the value of the register with that id.
func (h HistoryItem) Register(id uint8) (uint16, bool) {
	for _, r := range h.Registers {
		if r.ID == id {
			return r.Value, true
		}
	}
	return 0, false
}

// CPUHistory reads the last count instructions executed before the CPU
// stopped (1 to [MaxHistoryItems]), oldest first. The CPU must be stopped,
// which the monitor does for any command. A VICE without the command answers
// with an error code ([CommandError]).
func (c *Client) CPUHistory(ctx context.Context, space MemSpace, count int) ([]HistoryItem, error) {
	if !space.valid() {
		return nil, fmt.Errorf("binmon: invalid memory space %d", space)
	}
	if count < 1 || count > MaxHistoryItems {
		return nil, fmt.Errorf("binmon: history of %d instructions, want 1..%d", count, MaxHistoryItems)
	}
	body := make([]byte, 5)
	body[0] = byte(space)
	binary.LittleEndian.PutUint32(body[1:], uint32(count))
	m, err := c.Call(ctx, CmdCPUHistoryGet, body)
	if err != nil {
		return nil, err
	}
	return ParseCPUHistory(m.Body, count)
}

// ParseCPUHistory decodes the body of a CPU history answer holding at most
// max items. Every length is checked against the body, the clocks must not go
// backwards (an all-zero item, which VICE sends when its history is shorter
// than asked, is an error), and nothing may follow the last item.
func ParseCPUHistory(body []byte, max int) ([]HistoryItem, error) {
	if len(body) < 4 {
		return nil, malformed("history answer is %d bytes", len(body))
	}
	n := int(binary.LittleEndian.Uint32(body))
	if n > max || n > MaxHistoryItems {
		return nil, malformed("history answer announces %d items, asked for %d", n, max)
	}
	out := make([]HistoryItem, 0, n)
	regs := make([]RegisterValue, 0, 8*n) // one backing array for every item
	i := 4
	var prev uint64
	for k := 0; k < n; k++ {
		if i >= len(body) {
			return nil, malformed("history answer is cut short at item %d", k)
		}
		size := int(body[i])
		if size < 2+8+1+1 || i+1+size > len(body) {
			return nil, malformed("history item %d has size %d", k, size)
		}
		it := body[i+1 : i+1+size]
		i += 1 + size
		rc := int(binary.LittleEndian.Uint16(it))
		if rc > maxHistoryRegisters {
			return nil, malformed("history item %d lists %d registers", k, rc)
		}
		q := 2
		first := len(regs)
		for r := 0; r < rc; r++ {
			if q >= len(it) {
				return nil, malformed("history item %d is cut short in its registers", k)
			}
			rs := int(it[q])
			if rs < 3 || q+1+rs > len(it) {
				return nil, malformed("history item %d register %d has size %d", k, r, rs)
			}
			regs = append(regs, RegisterValue{ID: it[q+1], Value: binary.LittleEndian.Uint16(it[q+2:])})
			q += 1 + rs
		}
		if q+8+1 > len(it) {
			return nil, malformed("history item %d has no clock", k)
		}
		clock := binary.LittleEndian.Uint64(it[q:])
		q += 8
		bl := int(it[q])
		q++
		if bl < 1 || bl > 8 || q+bl != len(it) {
			return nil, malformed("history item %d has %d instruction bytes in %d", k, bl, len(it)-q)
		}
		if clock == 0 || clock < prev {
			return nil, malformed("history item %d has clock %d after %d", k, clock, prev)
		}
		prev = clock
		out = append(out, HistoryItem{Registers: regs[first:len(regs):len(regs)], Clock: clock, Bytes: it[q:]})
	}
	if i != len(body) {
		return nil, malformed("history answer has %d trailing bytes", len(body)-i)
	}
	return out, nil
}

// CPUHistoryLoose is [Client.CPUHistory] without the order checks: VICE keeps
// its history over a snapshot restore, so the items of an abandoned future
// stay in it and the clock goes backwards where the new ones start, and a
// history that was just resized can hold empty or shuffled items. The caller
// decides which part to trust (the debugger cuts at the last backward step,
// empty item or restore marker). Empty items (clock 0, or no opcode) are
// returned with Blank set.
func (c *Client) CPUHistoryLoose(ctx context.Context, space MemSpace, count int) ([]HistoryItem, error) {
	if !space.valid() {
		return nil, fmt.Errorf("binmon: invalid memory space %d", space)
	}
	if count < 1 || count > MaxHistoryItems {
		return nil, fmt.Errorf("binmon: history of %d instructions, want 1..%d", count, MaxHistoryItems)
	}
	body := make([]byte, 5)
	body[0] = byte(space)
	binary.LittleEndian.PutUint32(body[1:], uint32(count))
	m, err := c.Call(ctx, CmdCPUHistoryGet, body)
	if err != nil {
		return nil, err
	}
	return ParseCPUHistoryLoose(m.Body, count)
}

// ParseCPUHistoryLoose decodes a history answer like [ParseCPUHistory] but
// accepts clocks that go backwards and marks an item Blank, instead of
// failing, when its clock is 0 or its instruction bytes are missing. The
// structure (sizes, register lists, nothing after the last item) is checked
// as strictly.
func ParseCPUHistoryLoose(body []byte, max int) ([]HistoryItem, error) {
	if len(body) < 4 {
		return nil, malformed("history answer is %d bytes", len(body))
	}
	n := int(binary.LittleEndian.Uint32(body))
	if n > max || n > MaxHistoryItems {
		return nil, malformed("history answer announces %d items, asked for %d", n, max)
	}
	out := make([]HistoryItem, 0, n)
	regs := make([]RegisterValue, 0, 8*n)
	i := 4
	for k := 0; k < n; k++ {
		if i >= len(body) {
			return nil, malformed("history answer is cut short at item %d", k)
		}
		size := int(body[i])
		if size < 2 || i+1+size > len(body) {
			return nil, malformed("history item %d has size %d", k, size)
		}
		it := body[i+1 : i+1+size]
		i += 1 + size
		rc := int(binary.LittleEndian.Uint16(it))
		if rc > maxHistoryRegisters {
			return nil, malformed("history item %d lists %d registers", k, rc)
		}
		q := 2
		first := len(regs)
		for r := 0; r < rc; r++ {
			if q >= len(it) {
				return nil, malformed("history item %d is cut short in its registers", k)
			}
			rs := int(it[q])
			if rs < 3 || q+1+rs > len(it) {
				return nil, malformed("history item %d register %d has size %d", k, r, rs)
			}
			regs = append(regs, RegisterValue{ID: it[q+1], Value: binary.LittleEndian.Uint16(it[q+2:])})
			q += 1 + rs
		}
		item := HistoryItem{Registers: regs[first:len(regs):len(regs)]}
		if q+8+1 <= len(it) {
			item.Clock = binary.LittleEndian.Uint64(it[q:])
			bl := int(it[q+8])
			if rest := it[q+9:]; bl >= 1 && bl <= 8 && bl == len(rest) {
				item.Bytes = rest
			}
		}
		item.Blank = item.Clock == 0 || len(item.Bytes) == 0
		out = append(out, item)
	}
	if i != len(body) {
		return nil, malformed("history answer has %d trailing bytes", len(body)-i)
	}
	return out, nil
}

// ---- resources ----

// MaxResourceName bounds the name of a resource.
const MaxResourceName = 64

func resourceName(name string) error {
	if name == "" || len(name) > MaxResourceName || !utf8.ValidString(name) {
		return fmt.Errorf("binmon: bad resource name %q", name)
	}
	for i := 0; i < len(name); i++ {
		if name[i] < 0x21 || name[i] > 0x7E {
			return fmt.Errorf("binmon: bad resource name %q", name)
		}
	}
	return nil
}

// ResourceInt reads an integer resource of VICE (an option, such as
// MonitorChisLines).
func (c *Client) ResourceInt(ctx context.Context, name string) (int, error) {
	if err := resourceName(name); err != nil {
		return 0, err
	}
	m, err := c.Call(ctx, CmdResourceGet, append([]byte{byte(len(name))}, name...))
	if err != nil {
		return 0, err
	}
	return ParseResourceInt(m.Body)
}

// ParseResourceInt decodes a resource-get body holding an integer: type 1,
// the length of the value (4) and the value.
func ParseResourceInt(b []byte) (int, error) {
	if len(b) < 2 || b[0] != 1 || b[1] != 4 || len(b) != 2+4 {
		return 0, malformed("resource is not a 4 byte integer (%d bytes)", len(b))
	}
	return int(int32(binary.LittleEndian.Uint32(b[2:]))), nil
}

// SetResourceInt sets an integer resource of VICE.
func (c *Client) SetResourceInt(ctx context.Context, name string, v int) error {
	if err := resourceName(name); err != nil {
		return err
	}
	if v < -1<<31 || v >= 1<<31 {
		return fmt.Errorf("binmon: resource value %d does not fit 32 bits", v)
	}
	b := []byte{1, byte(len(name))}
	b = append(b, name...)
	b = append(b, 4, 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(b[len(b)-4:], uint32(int32(v)))
	_, err := c.Call(ctx, CmdResourceSet, b)
	return err
}

// ResourceString reads a string resource of VICE. The answer is type 0, the
// length of the value (one byte) and the value.
func (c *Client) ResourceString(ctx context.Context, name string) (string, error) {
	if err := resourceName(name); err != nil {
		return "", err
	}
	m, err := c.Call(ctx, CmdResourceGet, append([]byte{byte(len(name))}, name...))
	if err != nil {
		return "", err
	}
	return ParseResourceString(m.Body)
}

// ParseResourceString decodes a resource-get body holding a string.
func ParseResourceString(b []byte) (string, error) {
	if len(b) < 2 || b[0] != 0 || int(b[1]) != len(b)-2 {
		return "", malformed("resource is not a string (%d bytes)", len(b))
	}
	return string(b[2:]), nil
}
