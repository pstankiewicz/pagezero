// Package preload holds the memory blocks a run puts into RAM after the
// machine's reset and before the program starts (the machine code part of a
// program that BASIC loads later, a data table, a font).
package preload

import (
	"fmt"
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
		return Block{}, fmt.Errorf("%s has no data (a PRG file is a load address and at least one byte)", name)
	}
	b := Block{Name: name, Addr: uint16(prg[0]) | uint16(prg[1])<<8, Data: prg[2:]}
	if b.End() > 0x10000 {
		return Block{}, fmt.Errorf("%s runs past $FFFF (loads at $%04X, %d bytes)", name, b.Addr, len(b.Data))
	}
	if int(b.Addr) <= IOEnd && b.End() > IOStart {
		return Block{}, fmt.Errorf("%s ($%04X to $%04X) touches the I/O area $D000 to $DFFF", name, b.Addr, b.End()-1)
	}
	return b, nil
}

// Check validates blocks that go together: the count, the total size, and no
// two overlapping. mainStart and mainEnd (the first address after the
// program) are the range of the main program; mainEnd <= mainStart means its
// range is not known (a disk), and nothing is compared with it.
func Check(blocks []Block, mainStart, mainEnd int, mainName string) error {
	if len(blocks) > MaxBlocks {
		return fmt.Errorf("too many preload blocks (%d, the limit is %d)", len(blocks), MaxBlocks)
	}
	total := 0
	for i, b := range blocks {
		total += len(b.Data)
		if total > MaxBytes {
			return fmt.Errorf("the preload blocks are over %d bytes together", MaxBytes)
		}
		if mainEnd > mainStart && int(b.Addr) < mainEnd && mainStart < b.End() {
			return fmt.Errorf("preload %s ($%04X to $%04X) overlaps the program %s ($%04X to $%04X); move one of them", b.Name, b.Addr, b.End()-1, mainName, mainStart, mainEnd-1)
		}
		for _, o := range blocks[:i] {
			if int(b.Addr) < o.End() && int(o.Addr) < b.End() {
				return fmt.Errorf("preload %s ($%04X to $%04X) overlaps preload %s ($%04X to $%04X)", b.Name, b.Addr, b.End()-1, o.Name, o.Addr, o.End()-1)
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
