package m6502

import "sort"

// maxDisasm bounds one Disassemble call: no more instructions than the
// address space has bytes.
const maxDisasm = 0x10000

// dataLineBytes is how many bytes one data line groups.
const dataLineBytes = 8

// Instr is one disassembled line: an instruction, or a run of data bytes.
type Instr struct {
	Addr  uint16
	Size  int     // bytes, 1 to 3 for an instruction, 1 to 8 for data
	Bytes [8]byte // the first Size bytes are valid
	Op    Opcode  // zero for data
	Data  bool    // a data line (".byte"), not an instruction
	Label string  // the label at Addr, if the labels function knows one
	Text  string  // "LDA #$01", "BNE loop", ".byte $01,$02"
	// Operand is the raw operand of an instruction with one: the 8-bit value
	// of a 2-byte instruction or the 16-bit value of a 3-byte one.
	Operand uint16
	// Target is the address an operand refers to: the branch destination of
	// a relative instruction, the address of a zero page or absolute operand.
	// It is valid when HasTarget is set (never for immediate and implied).
	Target    uint16
	HasTarget bool
}

// DataMarker tells the disassembler which bytes are data. The caller fills
// it from whatever it knows (segments of a debug info, a memory map, the
// user's marks).
type DataMarker interface {
	// DataEnd reports whether addr is inside a data range, and if so the
	// first address after that range (at most $10000).
	DataEnd(addr uint16) (end uint32, ok bool)
}

// DataRanges is a DataMarker made of address ranges. The zero value is
// empty and ready to use.
type DataRanges struct {
	r      []dataRange
	sorted bool
}

type dataRange struct{ start, end uint32 } // [start, end), end <= 0x10000

// Add marks [start, end) as data; end is exclusive and may be 0x10000. An
// empty or inverted range is ignored.
func (d *DataRanges) Add(start uint16, end uint32) {
	if end > 0x10000 {
		end = 0x10000
	}
	if end <= uint32(start) {
		return
	}
	d.r = append(d.r, dataRange{uint32(start), end})
	d.sorted = false
}

// DataEnd implements DataMarker.
func (d *DataRanges) DataEnd(addr uint16) (uint32, bool) {
	if !d.sorted {
		sort.Slice(d.r, func(i, j int) bool { return d.r[i].start < d.r[j].start })
		// Merge overlapping and touching ranges so one binary search is enough.
		out := d.r[:0]
		for _, x := range d.r {
			if n := len(out); n > 0 && x.start <= out[n-1].end {
				if x.end > out[n-1].end {
					out[n-1].end = x.end
				}
				continue
			}
			out = append(out, x)
		}
		d.r = out
		d.sorted = true
	}
	a := uint32(addr)
	i := sort.Search(len(d.r), func(i int) bool { return d.r[i].start > a })
	if i > 0 && a < d.r[i-1].end {
		return d.r[i-1].end, true
	}
	return 0, false
}

// Disassemble decodes up to n instructions from mem, whose first byte lives
// at addr. Addresses wrap at $FFFF. labels may be nil; when it knows a name
// for an address, the name replaces the number in the operand and is set on
// the line at that address. An instruction cut short by the end of mem
// becomes a data line.
func Disassemble(mem []byte, addr uint16, n int, labels func(uint16) (string, bool)) []Instr {
	return DisassembleWith(mem, addr, n, labels, nil)
}

// DisassembleWith is Disassemble with data ranges: bytes inside a range are
// shown as ".byte" lines of up to 8 bytes (never across the range's end),
// not decoded.
func DisassembleWith(mem []byte, addr uint16, n int, labels func(uint16) (string, bool), data DataMarker) []Instr {
	if n > maxDisasm {
		n = maxDisasm
	}
	if len(mem) > maxDisasm {
		mem = mem[:maxDisasm]
	}
	if n <= 0 || len(mem) == 0 {
		return nil
	}
	out := make([]Instr, 0, min(n, len(mem)))
	name := func(a uint16) (string, bool) {
		if labels == nil {
			return "", false
		}
		return labels(a)
	}
	for off := 0; off < len(mem) && len(out) < n; {
		pc := addr + uint16(off) // wraps at $FFFF
		in := Instr{Addr: pc}
		in.Label, _ = name(pc)
		if end, ok := dataEndAt(data, pc); ok {
			room := max(1, min(dataLineBytes, len(mem)-off, int(end)-int(pc)))
			decodeData(&in, mem[off:off+room])
			out = append(out, in)
			off += room
			continue
		}
		op := Opcodes[mem[off]]
		size := int(op.Size)
		if off+size > len(mem) { // cut short
			decodeData(&in, mem[off:])
			out = append(out, in)
			off = len(mem)
			continue
		}
		in.Op, in.Size = op, size
		copy(in.Bytes[:], mem[off:off+size])
		var lo, word uint16
		if size > 1 {
			lo = uint16(mem[off+1])
			word = lo
		}
		if size == 3 {
			word = lo | uint16(mem[off+2])<<8
		}
		in.Operand = word
		in.Text = formatInstr(&in, pc, lo, word, name)
		out = append(out, in)
		off += size
	}
	return out
}

// dataEndAt asks d, which may be nil.
func dataEndAt(d DataMarker, pc uint16) (uint32, bool) {
	if d == nil {
		return 0, false
	}
	return d.DataEnd(pc)
}

func decodeData(in *Instr, b []byte) {
	if len(b) > dataLineBytes {
		b = b[:dataLineBytes]
	}
	in.Data = true
	in.Size = len(b)
	copy(in.Bytes[:], b)
	buf := make([]byte, 0, 6+4*len(b))
	buf = append(buf, ".byte "...)
	for i, c := range b {
		if i > 0 {
			buf = append(buf, ',')
		}
		buf = append(buf, '$', hexDigit[c>>4], hexDigit[c&15])
	}
	in.Text = string(buf)
}

const hexDigit = "0123456789abcdef"

func hex2(v uint16) string { return string([]byte{'$', hexDigit[v>>4&15], hexDigit[v&15]}) }

func hex4(v uint16) string {
	return string([]byte{'$', hexDigit[v>>12&15], hexDigit[v>>8&15], hexDigit[v>>4&15], hexDigit[v&15]})
}

func formatInstr(in *Instr, pc, lo, word uint16, name func(uint16) (string, bool)) string {
	op := in.Op
	// addr renders an address operand: a label when there is one, else the number.
	addr := func(v uint16, zp bool) string {
		in.Target, in.HasTarget = v, true
		if s, ok := name(v); ok && s != "" {
			return s
		}
		if zp {
			return hex2(v)
		}
		return hex4(v)
	}
	var operand string
	switch op.Mode {
	case Implied:
	case Accumulator:
		operand = "A"
	case Immediate:
		operand = "#" + hex2(lo)
	case ZeroPage:
		operand = addr(lo, true)
	case ZeroPageX:
		operand = addr(lo, true) + ",X"
	case ZeroPageY:
		operand = addr(lo, true) + ",Y"
	case Absolute:
		operand = addr(word, false)
	case AbsoluteX:
		operand = addr(word, false) + ",X"
	case AbsoluteY:
		operand = addr(word, false) + ",Y"
	case Indirect:
		operand = "(" + addr(word, false) + ")"
	case IndirectX:
		operand = "(" + addr(lo, true) + ",X)"
	case IndirectY:
		operand = "(" + addr(lo, true) + "),Y"
	case Relative:
		operand = addr(pc+2+uint16(int16(int8(lo))), false)
	}
	if operand == "" {
		return op.Mnemonic
	}
	return op.Mnemonic + " " + operand
}
