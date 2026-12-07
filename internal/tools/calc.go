package tools

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

// The clocks of the C64 in Hz.
const (
	ClockPAL  = 985248.0
	ClockNTSC = 1022727.0
)

// CalcOpts are the settings of the calculator.
type CalcOpts struct {
	// Bits is the width of the result: 8 or 16 (anything else is 16).
	Bits int
	// NTSC picks the NTSC clock for cia() and sid().
	NTSC bool
}

// CalcResult is one answer of the calculator.
type CalcResult struct {
	Bits int
	// Value is the answer wrapped to Bits, as an unsigned number; Signed is
	// the same bits as a two's complement number.
	Value  uint32
	Signed int32
	// Wrapped tells that the exact answer did not fit Bits; Exact is that
	// answer rounded toward zero. Fraction is true when it had a fractional
	// part, which is dropped.
	Wrapped  bool
	Exact    int64
	Fraction bool
	// Float is the answer before it was made a whole number.
	Float float64

	// The VIC-II view of the value: as a 16-bit address it is in Bank (0 to
	// 3) at Offset; the bits of $DD00 that select that bank are BankBits.
	Bank, Offset, BankBits int
	// SpritePointer is the value a sprite pointer needs for the address
	// (offset / 64) and PointerOK says the address is a multiple of 64.
	SpritePointer int
	PointerOK     bool
	// As a $D018 value: the screen and character memory it selects inside
	// the VIC bank. Only meaningful for 8-bit results.
	Screen, Charset int
	// ASCII is the character for a value from 32 to 126, else 0.
	ASCII rune
}

// Errors of the calculator.
var ErrCalcRange = errors.New("the value is too large")

// Calc evaluates an expression the way a programmer's calculator does. Besides
// the language of Compile it knows:
//
//	cia(hz)   the timer latch for an interrupt rate in Hz (clock / hz - 1)
//	sid(hz)   the SID frequency register value of a pitch in Hz
//	a4, c#3, eb2 ...  a note name: its pitch in Hz (a4 = 440)
//
// so sid(a4) is the register value of the concert pitch.
func Calc(expr string, o CalcOpts) (*CalcResult, error) {
	clock := ClockPAL
	if o.NTSC {
		clock = ClockNTSC
	}
	extra := map[string]Func{
		"cia": func(a []float64) (float64, error) {
			if len(a) != 1 || a[0] <= 0 {
				return 0, errors.New("needs a rate above 0 Hz")
			}
			return math.Round(clock/a[0]) - 1, nil
		},
		"sid": func(a []float64) (float64, error) {
			if len(a) != 1 || a[0] < 0 {
				return 0, errors.New("needs a pitch in Hz")
			}
			return math.Round(a[0] * 16777216 / clock), nil
		},
	}
	v, err := EvalString(expr, extra)
	if err != nil {
		return nil, err
	}
	if math.IsNaN(v) || math.Abs(v) > 1<<53 {
		return nil, ErrCalcRange
	}
	bits := 16
	if o.Bits == 8 {
		bits = 8
	}
	r := &CalcResult{Bits: bits, Float: v}
	whole := math.Trunc(v)
	r.Fraction = whole != v
	r.Exact = int64(whole)
	mask := int64(1)<<uint(bits) - 1
	r.Value = uint32(r.Exact & mask)
	r.Wrapped = r.Exact < 0 && r.Exact < -(mask+1)/2 || r.Exact > mask
	if bits == 8 {
		r.Signed = int32(int8(r.Value))
	} else {
		r.Signed = int32(int16(r.Value))
	}
	val := int(r.Value)
	r.Bank = val >> 14 & 3
	r.Offset = val & 0x3FFF
	r.BankBits = 3 - r.Bank
	r.SpritePointer = r.Offset / 64
	r.PointerOK = r.Offset%64 == 0
	r.Screen = (val >> 4 & 15) * 0x400
	r.Charset = (val >> 1 & 7) * 0x800
	if val >= 32 && val <= 126 {
		r.ASCII = rune(val)
	}
	return r, nil
}

// Hex is the value as $hhhh (or $hh for 8 bits).
func (r *CalcResult) Hex() string {
	if r.Bits == 8 {
		return hexDigits(int(r.Value), 2, "$")
	}
	return hexDigits(int(r.Value), 4, "$")
}

// Dec is the value as an unsigned decimal number.
func (r *CalcResult) Dec() string { return strconv.Itoa(int(r.Value)) }

// SignedDec is the value as a signed decimal number.
func (r *CalcResult) SignedDec() string { return strconv.Itoa(int(r.Signed)) }

// Bin is the value in binary, grouped by four bits: %0001 1101.
func (r *CalcResult) Bin() string {
	var b strings.Builder
	b.WriteByte('%')
	for i := r.Bits - 1; i >= 0; i-- {
		b.WriteByte('0' + byte(r.Value>>uint(i)&1))
		if i%4 == 0 && i > 0 {
			b.WriteByte(' ')
		}
	}
	return b.String()
}

// noteFreq reads a note name (c4, a#3, eb2, f-1) and gives its pitch in Hz,
// with a4 = 440. ok is false for any other name.
func noteFreq(name string) (float64, bool) {
	if len(name) < 2 || len(name) > 4 {
		return 0, false
	}
	semis := map[byte]int{'c': 0, 'd': 2, 'e': 4, 'f': 5, 'g': 7, 'a': 9, 'b': 11}
	st, ok := semis[name[0]]
	if !ok {
		return 0, false
	}
	i := 1
	switch name[i] {
	case '#':
		st++
		i++
	case 'b':
		if len(name) > 2 { // "b" alone is not a flat sign: b4 is a note
			st--
			i++
		}
	}
	if i < len(name) && name[i] == '-' {
		i++
	}
	if i != len(name)-1 || !isDigit(name[i]) {
		return 0, false
	}
	oct := int(name[i] - '0')
	midi := 12*(oct+1) + st
	return 440 * math.Pow(2, float64(midi-69)/12), true
}
