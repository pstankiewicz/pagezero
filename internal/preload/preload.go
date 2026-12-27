// Package preload holds the memory blocks a run puts into RAM after the
// machine's reset and before the program starts (the machine code part of a
// program that BASIC loads later, a data table, a font).
package preload

import (
	"fmt"
	"strconv"

	"pagezero/internal/toolchain"
)

// Limits of one run.
const (
	MaxBlocks = 8       // blocks in one run
	MaxBytes  = 1 << 17 // bytes of all blocks together
	// IOStart and IOEnd bound the I/O area; a block never touches it (a
	// write there would hit the chips, not memory).
	IOStart = 0xD000
	IOEnd   = 0xDFFF
)

// Err makes an error that PageZero words itself: key is the ID of its
// localized message and args are its values ({{.Arg1}}, {{.Arg2}} and so on);
// format is the English text, which Error returns (every arg is a string).
func Err(key, format string, args ...string) error {
	a := make([]any, len(args))
	for i, s := range args {
		a[i] = s
	}
	return &toolchain.Keyed{Key: key, Arg: toolchain.PackArgs(args), Msg: fmt.Sprintf(format, a...)}
}

func hex(v int) string { return fmt.Sprintf("$%04X", v) }

// Block is bytes at an address of the C64's 64 KiB.
type Block struct {
	// Name says where the block comes from (a target or a file), for messages.
	Name string
	Addr uint16
	Data []byte
}

// End is the first address after the block.
func (b Block) End() int { return int(b.Addr) + len(b.Data) }

// FromPRG makes a block of the bytes of a PRG file: two load address bytes
// and the data.
func FromPRG(name string, prg []byte) (Block, error) {
	if len(prg) < 3 {
		return Block{}, Err("preload_no_data", "preload %s has no data (a PRG file is a load address and at least one byte)", name)
	}
	b := Block{Name: name, Addr: uint16(prg[0]) | uint16(prg[1])<<8, Data: prg[2:]}
	if b.End() > 0x10000 {
		return Block{}, Err("preload_past", "preload %s runs past $FFFF (loads at %s, %s bytes)", name, hex(int(b.Addr)), strconv.Itoa(len(b.Data)))
	}
	if int(b.Addr) <= IOEnd && b.End() > IOStart {
		return Block{}, Err("preload_io", "preload %s (%s to %s) touches the I/O area $D000 to $DFFF", name, hex(int(b.Addr)), hex(b.End()-1))
	}
	return b, nil
}

// Check validates blocks that go together: the count, the total size, and no
// two overlapping. mainStart and mainEnd (the first address after the
// program) are the range of the main program; mainEnd <= mainStart means its
// range is not known (a disk), and nothing is compared with it.
func Check(blocks []Block, mainStart, mainEnd int, mainName string) error {
	if len(blocks) > MaxBlocks {
		return Err("preload_too_many", "too many preload blocks (%s, the limit is %s)", strconv.Itoa(len(blocks)), strconv.Itoa(MaxBlocks))
	}
	total := 0
	for i, b := range blocks {
		total += len(b.Data)
		if total > MaxBytes {
			return Err("preload_too_big", "the preload blocks are over %s bytes together", strconv.Itoa(MaxBytes))
		}
		if mainEnd > mainStart && int(b.Addr) < mainEnd && mainStart < b.End() {
			return Err("preload_overlap_main", "preload %s (%s to %s) overlaps the program %s (%s to %s); move one of them", b.Name, hex(int(b.Addr)), hex(b.End()-1), mainName, hex(mainStart), hex(mainEnd-1))
		}
		for _, o := range blocks[:i] {
			if int(b.Addr) < o.End() && int(o.Addr) < b.End() {
				return Err("preload_overlap", "preload %s (%s to %s) overlaps preload %s (%s to %s)", b.Name, hex(int(b.Addr)), hex(b.End()-1), o.Name, hex(int(o.Addr)), hex(o.End()-1))
			}
		}
	}
	return nil
}

// PRGRange is the memory a PRG file covers: its load address and the first
// address after its data. ok is false for a file that is not a PRG.
func PRGRange(prg []byte) (start, end int, ok bool) {
	if len(prg) < 3 {
		return 0, 0, false
	}
	start = int(prg[0]) | int(prg[1])<<8
	return start, start + len(prg) - 2, true
}

// MaxDataBytes is the most bytes one data item (an address and bytes) holds.
const MaxDataBytes = 4096

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }

// ParseBytes reads bytes written as two hex digits each, in groups separated
// by whitespace ("46 32" or "4632", as the MCP write_memory tool takes them). at is the address text for messages.
func ParseBytes(at, text string) ([]byte, error) {
	var out []byte
	i := 0
	for i < len(text) {
		if isSpace(text[i]) {
			i++
			continue
		}
		j := i
		for j < len(text) && !isSpace(text[j]) {
			j++
		}
		tok := text[i:j]
		if len(out)+len(tok)/2 > MaxDataBytes {
			return nil, Err("preload_data_big", "preload bytes at %s: more than %s bytes (the limit per item)", at, strconv.Itoa(MaxDataBytes))
		}
		ok := len(tok)%2 == 0
		for k := 0; ok && k < len(tok); k += 2 {
			hi, lo := hexDigit(tok[k]), hexDigit(tok[k+1])
			if hi < 0 || lo < 0 {
				ok = false
				break
			}
			out = append(out, byte(hi<<4|lo))
		}
		if !ok {
			if len(tok) > 16 {
				tok = tok[:16] + "..."
			}
			return nil, Err("preload_bad_bytes", "preload bytes at %s: %q is not whole bytes (two hex digits each; spaces between groups are optional)", at, tok)
		}
		i = j
	}
	if len(out) == 0 {
		return nil, Err("preload_no_bytes", "preload bytes at %s: no bytes", at)
	}
	return out, nil
}

func hexDigit(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// reservedRanges are the inclusive address ranges a data item must not write:
// the processor port, the BASIC start and end pointers the load check reads,
// and the keyboard buffer (with its count at $C6) that types RUN.
var reservedRanges = [][2]int{{0x0000, 0x0001}, {0x002B, 0x002E}, {0x00C6, 0x00C6}, {0x0277, 0x0280}}

// FromData makes a block of a data item: an address (0 to $FFFF) and bytes
// as ParseBytes reads them. The block follows the rules of any other block:
// it does not run past $FFFF or touch the I/O area.
func FromData(addr int, text string) (Block, error) {
	if addr < 0 || addr > 0xFFFF {
		return Block{}, Err("preload_bad_address", "preload address %s is outside 0 to 65535", strconv.Itoa(addr))
	}
	at := hex(addr)
	data, err := ParseBytes(at, text)
	if err != nil {
		return Block{}, err
	}
	b := Block{Name: at, Addr: uint16(addr), Data: data}
	if b.End() > 0x10000 {
		return Block{}, Err("preload_past", "preload %s runs past $FFFF (loads at %s, %s bytes)", b.Name, at, strconv.Itoa(len(data)))
	}
	if addr <= IOEnd && b.End() > IOStart {
		return Block{}, Err("preload_io", "preload %s (%s to %s) touches the I/O area $D000 to $DFFF", b.Name, at, hex(b.End()-1))
	}
	for _, r := range reservedRanges {
		if addr <= r[1] && b.End() > r[0] {
			return Block{}, Err("preload_reserved", "preload %s (%s to %s) overwrites memory the C64 needs to start the program: the processor port ($0000-$0001), the BASIC pointers ($2B-$2E) or the keyboard buffer ($C6, $0277-$0280)", b.Name, at, hex(b.End()-1))
		}
	}
	return b, nil
}
