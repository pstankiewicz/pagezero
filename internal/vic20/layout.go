package vic20

// Expansion is a RAM expansion of the VIC-20, by its ID in project files.
// The KERNAL looks at the RAM it finds at power-on and moves the BASIC text,
// the screen and the colour RAM accordingly; Layout says where they end up.
type Expansion string

// The expansions PageZero runs. "32k" is the three 8 KiB blocks BASIC uses
// plus block 5 at $A000, which BASIC does not use.
const (
	Unexpanded Expansion = "none"
	Exp3K      Expansion = "3k"
	Exp8K      Expansion = "8k"
	Exp16K     Expansion = "16k"
	Exp24K     Expansion = "24k"
	Exp32K     Expansion = "32k"
)

// Expansions lists every expansion, smallest first.
func Expansions() []Expansion {
	return []Expansion{Unexpanded, Exp3K, Exp8K, Exp16K, Exp24K, Exp32K}
}

// Range is a part of the address space, [Start, End).
type Range struct{ Start, End uint32 }

// Layout is the memory of a VIC-20 with one expansion, as the KERNAL sets
// it up after a reset. The values were read from a real VICE (xvic 3.10):
// TestRealVIC20Layout.
type Layout struct {
	Expansion Expansion
	// ViceMemory is the value of xvic's -memory option.
	ViceMemory string
	// BasicStart is the load address of a BASIC program (TXTTAB), BasicEnd
	// the top of BASIC memory (MEMSIZ).
	BasicStart, BasicEnd uint16
	// Screen is the screen memory (HIBASE * 256), Color the colour RAM.
	Screen, Color uint16
	// RAM are the RAM blocks of the expansion (besides the built-in RAM at
	// $0000-$03FF and $1000-$1FFF), in address order.
	RAM []Range
}

// Block numbers of the expansion RAM: block 0 is the 3 KiB at $0400, blocks
// 1-3 and 5 are 8 KiB each.
var (
	block0 = Range{0x0400, 0x1000}
	block1 = Range{0x2000, 0x4000}
	block2 = Range{0x4000, 0x6000}
	block3 = Range{0x6000, 0x8000}
	block5 = Range{0xA000, 0xC000}
)

// LayoutOf returns the layout of an expansion; false for an unknown one.
func LayoutOf(e Expansion) (Layout, bool) {
	low := Layout{Expansion: e, BasicStart: 0x1001, BasicEnd: 0x1E00, Screen: 0x1E00, Color: 0x9600}
	high := Layout{Expansion: e, BasicStart: 0x1201, Screen: 0x1000, Color: 0x9400}
	switch e {
	case Unexpanded:
		low.ViceMemory = "none"
		return low, true
	case Exp3K:
		low.ViceMemory, low.BasicStart = "3k", 0x0401
		low.RAM = []Range{block0}
		return low, true
	case Exp8K:
		high.ViceMemory, high.BasicEnd = "8k", 0x4000
		high.RAM = []Range{block1}
		return high, true
	case Exp16K:
		high.ViceMemory, high.BasicEnd = "16k", 0x6000
		high.RAM = []Range{block1, block2}
		return high, true
	case Exp24K:
		high.ViceMemory, high.BasicEnd = "24k", 0x8000
		high.RAM = []Range{block1, block2, block3}
		return high, true
	case Exp32K:
		high.ViceMemory, high.BasicEnd = "1,2,3,5", 0x8000
		high.RAM = []Range{block1, block2, block3, block5}
		return high, true
	}
	return Layout{}, false
}

// ScreenSize is the bytes of the default text screen (22 columns, 23 rows).
const ScreenSize = 22 * 23

// HasRAM reports whether addr is RAM with this layout: the built-in 5 KiB
// or a block of the expansion. The colour RAM (4 bits per byte) is not
// counted.
func (l Layout) HasRAM(addr uint32) bool {
	if addr < 0x0400 || addr >= 0x1000 && addr < 0x2000 {
		return true
	}
	for _, r := range l.RAM {
		if addr >= r.Start && addr < r.End {
			return true
		}
	}
	return false
}

// Empty returns the parts of $0000-$9FFF and $A000-$BFFF that hold no memory
// with this layout: what the CPU reads there is not RAM. In address order.
func (l Layout) Empty() []Range {
	var out []Range
	for _, blk := range []Range{block0, block1, block2, block3, block5} {
		if l.HasRAM(blk.Start) {
			continue
		}
		if n := len(out); n > 0 && out[n-1].End == blk.Start {
			out[n-1].End = blk.End
			continue
		}
		out = append(out, blk)
	}
	return out
}
