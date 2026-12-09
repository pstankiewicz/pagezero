// Package prginfo inspects a .prg file: its load address, size and end, the
// BASIC stub and its SYS target, the BASIC listing (in every dialect that
// reads it differently), the machine code from the entry point and a hex
// dump. It only reads the bytes it is given and every loop is bounded, so a
// damaged or hostile file costs little.
package prginfo

import (
	"fmt"
	"strings"

	"pagezero/internal/lang/basic"
	"pagezero/internal/m6502"
)

// MaxSize is the largest PRG file inspected: a load address and 64 KB.
const MaxSize = 2 + 0x10000

// ErrShort is returned for a file of fewer than two bytes.
var ErrShort = fmt.Errorf("prginfo: the file is shorter than a load address")

// Listing is the BASIC text of the program as one dialect reads it.
type Listing struct {
	Dialect string // basic.Dialect.ID
	Name    string // display name
	Text    string
	// Truncated is set when the program ends inside a line.
	Truncated bool
}

// Info describes a PRG file.
type Info struct {
	Size int    // bytes of the file
	Load uint16 // load address
	// Len is the number of data bytes after the load address.
	Len int
	// End is the address of the last byte, as loaded. Wrapped is set when
	// the data does not fit below $10000 and the rest is cut off.
	End     uint16
	Wrapped bool

	// Basic says the file looks like a BASIC program (it loads at a BASIC
	// start address and its first line is well formed).
	Basic bool
	// Sys is the target of the SYS in the first BASIC line; HasSys says there
	// is one.
	Sys    uint16
	HasSys bool
	// Entry is where the machine code starts (the SYS target, or the load
	// address of a program that is not BASIC); HasEntry says it is known and
	// inside the data. EntryOutside is set when a SYS points elsewhere.
	Entry        uint16
	HasEntry     bool
	EntryOutside bool

	// Listings are the BASIC text: BASIC V2 first, then each other dialect
	// whose reading differs. Empty when the file is not BASIC.
	Listings []Listing

	data []byte // the bytes after the load address, cut at $10000
}

// basicStarts are the load addresses BASIC programs of the C64, VIC-20
// (unexpanded and expanded), PET, C128 and Plus/4 start at.
var basicStarts = map[uint16]bool{0x0801: true, 0x1001: true, 0x1201: true, 0x0401: true, 0x1C01: true, 0x4001: true}

// Analyze reads a PRG file. It returns ErrShort for fewer than two bytes.
func Analyze(prg []byte) (*Info, error) {
	if len(prg) < 2 {
		return nil, ErrShort
	}
	if len(prg) > MaxSize {
		prg = prg[:MaxSize]
	}
	in := &Info{Size: len(prg), Load: uint16(prg[0]) | uint16(prg[1])<<8}
	in.Len = len(prg) - 2
	room := 0x10000 - int(in.Load)
	data := prg[2:]
	if len(data) > room {
		data, in.Wrapped = data[:room], true
	}
	in.data = data
	if len(data) > 0 {
		in.End = uint16(int(in.Load) + len(data) - 1)
	} else {
		in.End = in.Load
	}

	in.Basic = looksBasic(prg, in.Load)
	if in.Basic {
		if a, ok := basic.SysAddress(prg); ok {
			in.Sys, in.HasSys = a, true
		}
		in.Listings = listings(prg)
		if in.HasSys {
			in.setEntry(in.Sys)
			in.EntryOutside = !in.HasEntry
		}
	} else if len(data) > 0 {
		in.setEntry(in.Load)
	}
	return in, nil
}

func (in *Info) setEntry(a uint16) {
	if a >= in.Load && int(a)-int(in.Load) < len(in.data) {
		in.Entry, in.HasEntry = a, true
	}
}

// looksBasic reports whether prg starts like a BASIC program: a BASIC load
// address, a link pointer into the file and a zero ending the first line.
func looksBasic(prg []byte, load uint16) bool {
	if !basicStarts[load] || len(prg) < 7 {
		return false
	}
	link := int(prg[2]) | int(prg[3])<<8
	if link == 0 { // a program that is just the end marker
		return len(prg) >= 4
	}
	off := link - int(load) + 2 // position of the next line in prg
	if off < 7 || off > len(prg) {
		return false
	}
	// The first line's text (after link and number) must end with a zero
	// before the next line starts.
	for i := 6; i < off && i < len(prg); i++ {
		if prg[i] == 0 {
			return true
		}
	}
	return false
}

// listings lists prg in BASIC V2 and in each other dialect that reads it
// differently.
func listings(prg []byte) []Listing {
	var out []Listing
	var v2 string
	for _, d := range basic.Dialects() {
		text, err := basic.DetokenizeDialect(prg, d)
		l := Listing{Dialect: d.ID, Name: d.Name, Text: string(text), Truncated: err != nil}
		if d.IsV2() {
			v2 = l.Text
			out = append(out, l)
			continue
		}
		if l.Text != v2 {
			out = append(out, l)
		}
	}
	return out
}

// Disassemble lists the machine code from the entry point to the end of the
// data, at most maxInstr lines (0 means no more than 4096). It returns nil
// when the entry is not known.
func (in *Info) Disassemble(maxInstr int) []m6502.Instr {
	return in.DisassembleCPU(m6502.NMOS6502, maxInstr)
}

// DisassembleCPU is Disassemble for a CPU variant (the 65C02 of the X16).
func (in *Info) DisassembleCPU(cpu m6502.Variant, maxInstr int) []m6502.Instr {
	if !in.HasEntry {
		return nil
	}
	if maxInstr <= 0 || maxInstr > 4096 {
		maxInstr = 4096
	}
	off := int(in.Entry) - int(in.Load)
	return m6502.DisassembleCPU(cpu, in.data[off:], in.Entry, maxInstr, nil, nil)
}

// DisasmText formats instructions as assembler source: an "* = $addr" line
// first, then one line per instruction with the address and bytes in a
// comment. Source with the comments left out can be assembled again.
func DisasmText(ins []m6502.Instr, withComments bool) string {
	if len(ins) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "* = $%04X\n", ins[0].Addr)
	for _, i := range ins {
		b.WriteString("        ")
		b.WriteString(i.Text)
		if withComments {
			pad := 18 - len(i.Text)
			if pad < 1 {
				pad = 1
			}
			b.WriteString(strings.Repeat(" ", pad))
			fmt.Fprintf(&b, "; %04X ", i.Addr)
			for k := 0; k < i.Size; k++ {
				fmt.Fprintf(&b, " %02X", i.Bytes[k])
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// Hex returns a hex dump of the data: 16 bytes a line with the address of the
// first one and the bytes as ASCII (anything else as '.').
func (in *Info) Hex() string {
	var b strings.Builder
	for off := 0; off < len(in.data); off += 16 {
		end := min(off+16, len(in.data))
		fmt.Fprintf(&b, "%04X ", int(in.Load)+off)
		for i := off; i < off+16; i++ {
			if i < end {
				fmt.Fprintf(&b, " %02X", in.data[i])
			} else {
				b.WriteString("   ")
			}
		}
		b.WriteString("  ")
		for i := off; i < end; i++ {
			c := in.data[i]
			if c < 0x20 || c > 0x7e {
				c = '.'
			}
			b.WriteByte(c)
		}
		b.WriteByte('\n')
	}
	return b.String()
}
