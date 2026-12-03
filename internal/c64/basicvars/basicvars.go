// Package basicvars reads the variables of a BASIC V2 program from a 64 KiB
// memory snapshot, for the debugger's variables panel.
//
// BASIC keeps its variables between three zero page pointers: the simple
// variables from VARTAB ($2D/$2E) to ARYTAB ($2F/$30), seven bytes each (two
// name bytes, five value bytes), and the arrays from ARYTAB to STREND
// ($31/$32). The top bits of the two name bytes give the type: neither a
// float (five bytes, Microsoft's MFLPT format), both an integer (two bytes,
// high byte first), only the second a string (length and address of the
// characters), only the first a DEF FN function.
//
// The memory may be hostile (a crashed program, a snapshot taken mid-update):
// every pointer and length is checked, every loop is bounded, and nothing
// here can hang or panic on any input.
//
// The decoder is derived from c64_asm/basicvars.py of the C64 Studio plugin,
// used under the MIT License, Copyright (c) 2026 Marcin Staniszczak and
// contributors. See THIRD_PARTY_NOTICES.md at the repository root.
package basicvars

import (
	"errors"
	"math"
	"strconv"
	"strings"

	"pagezero/internal/c64/petscii"
)

// The zero page pointers BASIC keeps its memory layout in.
const (
	TXTTAB = 0x2B
	VARTAB = 0x2D
	ARYTAB = 0x2F
	STREND = 0x31
	FRETOP = 0x33
	MEMSIZ = 0x37
	CURLIN = 0x39
)

// maxCount is the most elements an array can hold: 64 KiB of 2-byte integers.
const maxCount = 1 << 15

// Defaults of Options.
const (
	DefaultMaxVars     = 2048
	DefaultMaxElements = 256
	DefaultMaxString   = 255
)

// Options bound the work and the output. A nil *Options or a zero field
// selects the default.
type Options struct {
	MaxVars     int // variables and arrays returned
	MaxElements int // elements returned per array
	MaxString   int // bytes of a string returned
}

func (o *Options) vars() int {
	return pick(o, func(o *Options) int { return o.MaxVars }, DefaultMaxVars)
}
func (o *Options) elements() int {
	return pick(o, func(o *Options) int { return o.MaxElements }, DefaultMaxElements)
}
func (o *Options) strLen() int {
	return pick(o, func(o *Options) int { return o.MaxString }, DefaultMaxString)
}

func pick(o *Options, get func(*Options) int, def int) int {
	if o != nil {
		if v := get(o); v > 0 {
			return v
		}
	}
	return def
}

// Kind is the type of a variable.
type Kind uint8

// The BASIC V2 variable types.
const (
	Float Kind = iota
	Int
	String
	Func
)

func (k Kind) String() string {
	switch k {
	case Int:
		return "integer"
	case String:
		return "string"
	case Func:
		return "function"
	}
	return "float"
}

// Suffix is the type character in a variable name: "%", "$" or "".
func (k Kind) Suffix() string {
	switch k {
	case Int:
		return "%"
	case String:
		return "$"
	}
	return ""
}

// Value is a decoded value. Which fields count depends on Kind.
type Value struct {
	Kind  Kind
	Float float64 // Float
	Int   int     // Int
	// String: the length in the descriptor, the address of the characters
	// and the characters themselves (at most Options.MaxString of them).
	// Data is nil when the characters lie outside the snapshot; it aliases
	// the snapshot's memory, do not modify it.
	Len  int
	Addr uint16 // String: address of the characters; Func: address of the definition
	Data []byte
}

// Var is a simple variable, a function or an array.
type Var struct {
	// Name is the name as BASIC lists it: "A", "B%", "C$", "D" for an
	// array (see Label).
	Name string
	Kind Kind
	// Addr is the address of the entry in memory and Size its size.
	Addr uint16
	Size int
	// Value is the value of a simple variable or function.
	Value Value
	// Dims is empty for a simple variable. For an array it holds the
	// number of elements in each dimension in declared order (DIM A(2,3)
	// gives 3, 4); the first subscript varies fastest in memory.
	Dims []int
	// Count is the number of elements of an array. Elems holds the first
	// elements, in memory order, as many as Options.MaxElements allows.
	Count int
	Elems []Value
	// Note is empty for a sound entry; otherwise it says what is wrong
	// with it (a size that does not fit, a string outside memory, ...).
	Note string
}

// IsArray reports whether v is an array.
func (v *Var) IsArray() bool { return len(v.Dims) > 0 }

// Label is the name with its subscripts: "A", "FN F", "E%(1,2)" (the highest
// subscript of each dimension, as in the DIM statement).
func (v *Var) Label() string {
	if v.Kind == Func && !v.IsArray() {
		return "FN " + v.Name
	}
	if !v.IsArray() {
		return v.Name
	}
	var sb strings.Builder
	sb.WriteString(v.Name)
	sb.WriteByte('(')
	for i, d := range v.Dims {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(strconv.Itoa(d - 1))
	}
	sb.WriteByte(')')
	return sb.String()
}

// Result is what Read found.
type Result struct {
	VARTAB, ARYTAB, STREND uint16
	Vars                   []Var
	// Truncated is set when MaxVars stopped the scan.
	Truncated bool
	// Note is set when the scan stopped on something that is not a
	// variable (a bad array header).
	Note string
}

// ErrPointers means the pointers are not in order (VARTAB <= ARYTAB <=
// STREND) or lie outside the snapshot, so nothing can be read.
var ErrPointers = errors.New("basicvars: the variable pointers are out of order or outside memory")

// Read finds the variables in mem, a 64 KiB snapshot (index = address),
// through the zero page pointers.
func Read(mem []byte, o *Options) (*Result, error) {
	if len(mem) <= STREND+1 {
		return nil, ErrPointers
	}
	w := func(a int) int { return int(mem[a]) | int(mem[a+1])<<8 }
	return ReadArea(mem, w(VARTAB), w(ARYTAB), w(STREND), o)
}

// ReadArea reads the variables between the given pointers.
func ReadArea(mem []byte, vartab, arytab, strend int, o *Options) (*Result, error) {
	if vartab < 0 || vartab > arytab || arytab > strend || strend > 0xFFFF {
		return nil, ErrPointers
	}
	res := &Result{VARTAB: uint16(vartab), ARYTAB: uint16(arytab), STREND: uint16(strend)}
	maxVars := o.vars()
	str := &reader{mem: mem, max: o.strLen()}

	addr := vartab
	for addr+7 <= arytab && addr+7 <= len(mem) {
		if len(res.Vars) >= maxVars {
			res.Truncated = true
			return res, nil
		}
		kind, name := decodeName(mem[addr], mem[addr+1])
		v := Var{Name: name, Kind: kind, Addr: uint16(addr), Size: 7}
		raw := mem[addr+2 : addr+7]
		switch kind {
		case Func:
			v.Value = Value{Kind: Func, Addr: uint16(raw[0]) | uint16(raw[1])<<8}
		default:
			v.Value = str.value(kind, raw)
			if kind == String && v.Value.Len > 0 && v.Value.Data == nil {
				v.Note = "string data lies outside memory"
			}
		}
		res.Vars = append(res.Vars, v)
		addr += 7
	}

	addr = arytab
	for addr+5 <= strend && addr+5 <= len(mem) {
		if len(res.Vars) >= maxVars {
			res.Truncated = true
			return res, nil
		}
		kind, name := decodeName(mem[addr], mem[addr+1])
		total := int(mem[addr+2]) | int(mem[addr+3])<<8
		ndims := int(mem[addr+4])
		if ndims == 0 || total < 5+2*ndims {
			res.Note = "bad array header at $" + hex4(addr)
			return res, nil
		}
		v := Var{Name: name, Kind: kind, Addr: uint16(addr), Size: total}
		if addr+5+2*ndims > len(mem) {
			res.Note = "array header at $" + hex4(addr) + " runs past memory"
			return res, nil
		}
		v.Dims = make([]int, ndims)
		count := 1
		for d := 0; d < ndims; d++ {
			at := addr + 5 + 2*d
			size := int(mem[at])<<8 | int(mem[at+1])
			v.Dims[ndims-1-d] = size // stored last dimension first
			if count <= maxCount {
				count *= size
				if count > maxCount {
					count = maxCount + 1 // saturate: no array has that many elements
				}
			}
		}
		v.Count = count
		width := 0
		switch kind {
		case Float:
			width = 5
		case Int:
			width = 2
		case String:
			width = 3
		}
		first := addr + 5 + 2*ndims
		end := addr + total
		switch {
		case width == 0:
			v.Note = "invalid array type"
		case count > maxCount || first+count*width != end:
			v.Note = "array size does not match its dimensions"
		}
		if end > strend {
			v.Note = "array extends past the end of the array area"
		}
		if width != 0 && count <= maxCount {
			limit := count
			if m := o.elements(); limit > m {
				limit = m
			}
			v.Elems = make([]Value, 0, limit)
			for e := 0; e < limit; e++ {
				at := first + e*width
				if at+width > len(mem) || at+width > end {
					break
				}
				v.Elems = append(v.Elems, str.value(kind, mem[at:at+width]))
			}
		}
		res.Vars = append(res.Vars, v)
		if end > strend || end > len(mem) {
			res.Note = "array at $" + hex4(addr) + " extends past the array area"
			return res, nil
		}
		addr = end // total >= 7, so this always advances
	}
	return res, nil
}

// decodeName splits the two name bytes into the type and the name.
func decodeName(b1, b2 byte) (Kind, string) {
	var kind Kind
	switch {
	case b1&0x80 != 0 && b2&0x80 != 0:
		kind = Int
	case b2&0x80 != 0:
		kind = String
	case b1&0x80 != 0:
		kind = Func
	}
	name := make([]byte, 0, 3)
	name = append(name, nameChar(b1&0x7F))
	if c := b2 & 0x7F; c != 0 {
		name = append(name, nameChar(c))
	}
	return kind, string(name) + kind.Suffix()
}

func nameChar(c byte) byte {
	if c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
		return c
	}
	return '?'
}

func hex4(v int) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{digits[v>>12&15], digits[v>>8&15], digits[v>>4&15], digits[v&15]})
}

// reader reads values out of the snapshot.
type reader struct {
	mem []byte
	max int
}

// value decodes the raw bytes of a variable or array element of kind.
func (s *reader) value(kind Kind, raw []byte) Value {
	switch kind {
	case Int:
		return Value{Kind: Int, Int: int(int16(uint16(raw[0])<<8 | uint16(raw[1])))}
	case String:
		n := int(raw[0])
		addr := int(raw[1]) | int(raw[2])<<8
		v := Value{Kind: String, Len: n, Addr: uint16(addr)}
		if n > 0 && addr+n <= len(s.mem) {
			m := n
			if m > s.max {
				m = s.max
			}
			v.Data = s.mem[addr : addr+m : addr+m]
		}
		return v
	}
	return Value{Kind: Float, Float: MFLPT(raw)}
}

// MFLPT decodes a five-byte Microsoft floating point number: an exponent
// biased by 128 (0 means zero), then a 32-bit mantissa whose top bit holds
// the sign and is implicitly 1 as a digit. The result is exact: the mantissa
// has 32 bits and a float64 holds them all.
func MFLPT(b []byte) float64 {
	if len(b) < 5 || b[0] == 0 {
		return 0
	}
	m := uint64(b[1]|0x80)<<24 | uint64(b[2])<<16 | uint64(b[3])<<8 | uint64(b[4])
	f := math.Ldexp(float64(m), int(b[0])-160) // m / 2^32 * 2^(e-128)
	if b[1]&0x80 != 0 {
		return -f
	}
	return f
}

// ErrRange means a number does not fit the MFLPT range (about 1.7e38).
var ErrRange = errors.New("basicvars: number out of range for the C64 floating point format")

// EncodeMFLPT encodes f as a five-byte MFLPT number, rounding the mantissa to
// 32 bits. NaN and values beyond about 1.7e38 give ErrRange; values too small
// become zero.
func EncodeMFLPT(f float64) ([5]byte, error) {
	var out [5]byte
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return out, ErrRange
	}
	if f == 0 {
		return out, nil
	}
	m, e := math.Frexp(math.Abs(f)) // 0.5 <= m < 1
	mant := uint64(math.Floor(m*(1<<32) + 0.5))
	if mant == 1<<32 { // rounded up to the next power of two
		mant >>= 1
		e++
	}
	exp := e + 128
	if exp > 255 {
		return out, ErrRange
	}
	if exp < 1 {
		return out, nil
	}
	out[0] = byte(exp)
	out[1] = byte(mant>>24) & 0x7F
	if f < 0 {
		out[1] |= 0x80
	}
	out[2], out[3], out[4] = byte(mant>>16), byte(mant>>8), byte(mant)
	return out, nil
}

// FormatFloat formats v the way the C64 prints a number: up to nine
// significant digits, no leading zero before the decimal point, and
// "1E+10" style beyond 1E9. The leading space BASIC prints for positive
// numbers is not included.
func FormatFloat(v float64) string {
	switch {
	case v == 0:
		return "0"
	case math.IsNaN(v):
		return "NaN"
	case v == math.Trunc(v) && math.Abs(v) < 1e9:
		return strconv.FormatInt(int64(v), 10)
	}
	text := strconv.FormatFloat(v, 'g', 9, 64)
	if i := strings.IndexByte(text, 'e'); i >= 0 {
		text = text[:i] + "E" + text[i+1:]
	}
	switch {
	case strings.HasPrefix(text, "0."):
		text = text[1:]
	case strings.HasPrefix(text, "-0."):
		text = "-" + text[2:]
	}
	return text
}

// Text formats the value for display: a number as BASIC prints it, a string
// in quotes (lower selects the lower case character set for the PETSCII
// conversion; a string cut at MaxString ends in an ellipsis), a function as
// "(function at $xxxx)".
func (v Value) Text(lower bool) string {
	switch v.Kind {
	case Int:
		return strconv.Itoa(v.Int)
	case String:
		switch {
		case v.Len == 0:
			return `""`
		case v.Data == nil:
			return "(" + strconv.Itoa(v.Len) + " characters at $" + hex4(int(v.Addr)) + ")"
		}
		t := `"` + petscii.String(v.Data, lower) + `"`
		if len(v.Data) < v.Len {
			t += "…"
		}
		return t
	case Func:
		return "(function at $" + hex4(int(v.Addr)) + ")"
	}
	return FormatFloat(v.Float)
}

// Text formats the whole variable: the value, or the elements of an array
// separated by commas (cut with an ellipsis when Elems holds fewer than
// Count).
func (v *Var) Text(lower bool) string {
	if !v.IsArray() {
		return v.Value.Text(lower)
	}
	var sb strings.Builder
	for i, e := range v.Elems {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(e.Text(lower))
	}
	if len(v.Elems) < v.Count {
		sb.WriteString(" …")
	}
	return sb.String()
}

// CurrentLine decodes CURLIN ($39 low, $3A high): the BASIC line being run,
// ok false in direct mode (high byte $FF).
func CurrentLine(lo, hi byte) (line int, ok bool) {
	if hi == 0xFF {
		return 0, false
	}
	return int(lo) | int(hi)<<8, true
}
