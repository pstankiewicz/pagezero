// Package io decodes the C64's I/O registers into named bit fields with
// descriptions, for the debugger's register panel and for hover help: the
// VIC-II ($D000-$D02E), SID ($D400-$D41C), CIA 1 and 2 ($DC00 and $DD00) and
// the 6510's processor port ($00/$01).
//
// Everything is table driven: a Chip lists its Registers, a Register lists
// its Fields (a bit range, a name, a description and optionally the names of
// the values). The tables are the data; the code below only walks them. The
// SID registers $D400-$D418 are write-only, so a value read back from memory
// means nothing: Decode marks such fields as unknown.
//
// The package has no dependency on VICE or the UI. The register names follow
// the Commodore 64 Programmer's Reference Guide.
package io

import "strconv"

// Access says what a read of a register gives.
type Access uint8

// The access modes.
const (
	ReadWrite Access = iota
	ReadOnly
	// WriteOnly registers read back as unknown (the SID's voice and filter
	// registers): the value the CPU wrote is not stored anywhere readable.
	WriteOnly
)

func (a Access) String() string {
	switch a {
	case ReadOnly:
		return "read-only"
	case WriteOnly:
		return "write-only"
	}
	return "read/write"
}

// Field is a run of bits in a register.
type Field struct {
	Name  string
	Shift uint8 // lowest bit
	Width uint8 // number of bits
	Desc  string
	// Values names the field's values, indexed by value; nil for the
	// default text. When set it has 1<<Width entries.
	Values []string
	// Text, when set, formats the value instead of Values.
	Text func(v uint8) string
}

// Mask is the field's bits in place.
func (f *Field) Mask() byte { return byte(1<<f.Width-1) << f.Shift }

// Extract returns the field's value in register value v.
func (f *Field) Extract(v byte) uint8 { return v >> f.Shift & (1<<f.Width - 1) }

// Bits names the bit range: "3" or "7-4".
func (f *Field) Bits() string {
	if f.Width == 1 {
		return strconv.Itoa(int(f.Shift))
	}
	return strconv.Itoa(int(f.Shift+f.Width-1)) + "-" + strconv.Itoa(int(f.Shift))
}

// Format is the text for the field's value x.
func (f *Field) Format(x uint8) string {
	switch {
	case f.Text != nil:
		return f.Text(x)
	case int(x) < len(f.Values):
		return f.Values[x]
	case f.Width == 1:
		if x != 0 {
			return "on"
		}
		return "off"
	}
	return strconv.Itoa(int(x))
}

// Register is one I/O register.
type Register struct {
	Addr   uint16 // the canonical (first) address
	Name   string
	Desc   string
	Access Access
	Fields []Field
}

// FieldValue is one decoded field.
type FieldValue struct {
	Field *Field
	Value uint8
	Text  string
	// Known is false when the register is write-only and the value is
	// therefore meaningless.
	Known bool
}

// Decode splits value v of the register into its fields. For a write-only
// register every field comes back with Known == false and the text "unknown".
func (r *Register) Decode(v byte) []FieldValue { return r.decode(v, r.Access != WriteOnly) }

// DecodeKnown decodes v even for a write-only register: use it when the
// caller knows the value, for example from its own record of the writes.
func (r *Register) DecodeKnown(v byte) []FieldValue { return r.decode(v, true) }

func (r *Register) decode(v byte, known bool) []FieldValue {
	out := make([]FieldValue, len(r.Fields))
	for i := range r.Fields {
		f := &r.Fields[i]
		x := f.Extract(v)
		out[i] = FieldValue{Field: f, Value: x, Known: known}
		if known {
			out[i].Text = f.Format(x)
		} else {
			out[i].Text = "unknown"
		}
	}
	return out
}

// Chip is a block of registers, possibly mirrored over a larger address
// range.
type Chip struct {
	Name string
	Base uint16 // first address
	Last uint16 // last address of the whole range, mirrors included
	// Period is the size of the block that repeats over the range; 0 means
	// the range does not repeat.
	Period uint16
	Regs   []Register // Regs[i] is at Base+i
}

// Contains reports whether addr lies in the chip's address range.
func (c *Chip) Contains(addr uint16) bool { return addr >= c.Base && addr <= c.Last }

// Register finds the register at addr, folding mirrors. It returns nil for
// addresses in the range that no register answers (unused slots).
func (c *Chip) Register(addr uint16) *Register {
	if !c.Contains(addr) {
		return nil
	}
	off := addr - c.Base
	if c.Period != 0 {
		off %= c.Period
	}
	if int(off) < len(c.Regs) {
		return &c.Regs[off]
	}
	return nil
}

// RegisterView is a register together with its value and decoded fields.
type RegisterView struct {
	Reg    *Register
	Value  byte
	Fields []FieldValue
}

// Decode decodes a whole block: regs[i] is the value of Regs[i]. Missing
// values read as zero.
func (c *Chip) Decode(regs []byte) []RegisterView {
	out := make([]RegisterView, len(c.Regs))
	for i := range c.Regs {
		var v byte
		if i < len(regs) {
			v = regs[i]
		}
		out[i] = RegisterView{Reg: &c.Regs[i], Value: v, Fields: c.Regs[i].Decode(v)}
	}
	return out
}

// Chips returns the chips in address order: the processor port, VIC-II, SID,
// CIA 1, CIA 2.
func Chips() []*Chip { return []*Chip{Port, VIC, SID, CIA1, CIA2} }

// Find returns the chip whose address range holds addr and the register
// there. The chip is nil when addr is not an I/O address; the register is nil
// when addr is in a chip's range but no register answers.
func Find(addr uint16) (*Chip, *Register) {
	for _, c := range Chips() {
		if c.Contains(addr) {
			return c, c.Register(addr)
		}
	}
	return nil, nil
}

// --- table helpers -------------------------------------------------------

func flag(shift uint8, name, desc string) Field {
	return Field{Name: name, Shift: shift, Width: 1, Desc: desc}
}

func flagV(shift uint8, name, desc, off, on string) Field {
	return Field{Name: name, Shift: shift, Width: 1, Desc: desc, Values: []string{off, on}}
}

func num(shift, width uint8, name, desc string) Field {
	return Field{Name: name, Shift: shift, Width: width, Desc: desc}
}

func whole(name, desc string) []Field { return []Field{num(0, 8, name, desc)} }

// perBit is eight flags named prefix0..prefix7.
func perBit(prefix, desc string) []Field {
	out := make([]Field, 8)
	for i := range out {
		n := strconv.Itoa(i)
		out[i] = flag(uint8(i), prefix+n, desc+" "+n)
	}
	return out
}

// ColorNames are the C64's colours in register order.
var ColorNames = [16]string{
	"black", "white", "red", "cyan", "purple", "green", "blue", "yellow",
	"orange", "brown", "light red", "dark grey", "grey", "light green",
	"light blue", "light grey",
}

func colorText(v uint8) string { return strconv.Itoa(int(v&15)) + " " + ColorNames[v&15] }

func colorField(name, desc string) []Field {
	return []Field{{Name: name, Shift: 0, Width: 4, Desc: desc, Text: colorText}}
}

// hex formats v as prefix and four hex digits.
func hex(prefix string, v int) string {
	const digits = "0123456789ABCDEF"
	b := make([]byte, 0, len(prefix)+4)
	b = append(b, prefix...)
	for s := 12; s >= 0; s -= 4 {
		b = append(b, digits[v>>uint(s)&15])
	}
	return string(b)
}
