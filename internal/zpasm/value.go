package zpasm

import (
	"math"
	"strconv"
)

type vkind uint8

const (
	vInt vkind = iota
	vFloat
	vStr
)

// Value is a value of an expression: an integer, a float or a string.
type Value struct {
	k vkind
	i int64 // the integer; for a float the bits of the float64, see fl
	s string
	// wide marks an integer written so that it must be treated as a 16-bit
	// address (ACME: leading zeros in a hex literal, or a symbol defined from
	// one).
	wide bool
	// fwd marks a value that depends on a symbol not yet defined in this pass
	// (its value is the one of the previous pass).
	fwd bool
	// unk marks a value that depends on a symbol that has no value at all yet.
	unk bool
}

func intVal(i int64) Value     { return Value{k: vInt, i: i} }
func floatVal(f float64) Value { return Value{k: vFloat, i: int64(math.Float64bits(f))} }

// fl returns the float of a vFloat value.
func (v Value) fl() float64 { return math.Float64frombits(uint64(v.i)) }
func strVal(s string) Value { return Value{k: vStr, s: s} }

// withFlags merges the propagating flags of two operands into v.
func (v Value) withFlags(a, b Value) Value {
	v.wide = a.wide || b.wide
	v.fwd = a.fwd || b.fwd
	v.unk = a.unk || b.unk
	return v
}

func (v Value) withFlag1(a Value) Value {
	v.wide = a.wide
	v.fwd = a.fwd
	v.unk = a.unk
	return v
}

// isNum reports whether v is an integer or a float.
func (v Value) isNum() bool { return v.k == vInt || v.k == vFloat }

// float returns the numeric value as float64.
func (v Value) float() float64 {
	if v.k == vFloat {
		return v.fl()
	}
	return float64(v.i)
}

// toInt converts a number to an integer, truncating floats toward zero.
func (v Value) toInt() (int64, bool) {
	switch v.k {
	case vInt:
		return v.i, true
	case vFloat:
		if math.IsNaN(v.fl()) || math.IsInf(v.fl(), 0) || v.fl() > 9e18 || v.fl() < -9e18 {
			return 0, false
		}
		return int64(v.fl()), true
	}
	return 0, false
}

func (v Value) truth() bool {
	switch v.k {
	case vInt:
		return v.i != 0
	case vFloat:
		return v.fl() != 0
	}
	return v.s != ""
}

func (v Value) String() string {
	switch v.k {
	case vInt:
		return strconv.FormatInt(v.i, 10)
	case vFloat:
		return strconv.FormatFloat(v.fl(), 'g', -1, 64)
	}
	return strconv.Quote(v.s)
}

func equalValues(a, b Value) bool {
	if a.k != b.k {
		return false
	}
	switch a.k {
	case vInt:
		return a.i == b.i
	case vFloat:
		return a.fl() == b.fl()
	}
	return a.s == b.s
}
