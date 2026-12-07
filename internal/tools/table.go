package tools

import (
	"errors"
	"fmt"
	"math"
)

// TableKind picks the formula of a table.
type TableKind uint8

// The kinds of table.
const (
	// TableSine: offset + amplitude * sin(2*pi*periods*x/size + phase).
	TableSine TableKind = iota
	// TableCosine is the same with cos.
	TableCosine
	// TableExpr is the value of a user expression of x.
	TableExpr
	// TableLinear: offset + amplitude * x. With the stride as amplitude and
	// the base as offset it is a multiplication table or the addresses of
	// the screen lines (base $0400, stride 40, 16-bit values).
	TableLinear
)

// TableSpec is what to generate.
type TableSpec struct {
	Kind TableKind
	// Expr is the expression of TableExpr. It may use x (the index, 0 to
	// size-1), n (the size) and t (x/n, 0 up to but not including 1), the
	// constants pi and tau and the functions of Compile.
	Expr string
	// Size is the number of entries, 1 to MaxValues.
	Size      int
	Amplitude float64
	Offset    float64
	// Periods is how many periods of the wave fit in the table (default 1).
	Periods float64
	// Phase is the start angle in degrees.
	Phase float64
	// Signed gives values from -128 to 127 (-32768 to 32767 for Word);
	// unsigned ones go from 0 to 255 (65535).
	Signed bool
	// Word makes 16-bit entries.
	Word bool
}

// Table is a generated table.
type Table struct {
	Values []int
	// Clipped counts the entries that did not fit the range and were
	// limited to it.
	Clipped int
}

// Errors of Generate.
var (
	ErrTableSize = errors.New("table size must be from 1 to 8192")
	ErrNotFinite = errors.New("the formula gives no number")
)

// Range returns the smallest and the largest value an entry can have.
func (s TableSpec) Range() (lo, hi int) {
	switch {
	case s.Word && s.Signed:
		return -32768, 32767
	case s.Word:
		return 0, 65535
	case s.Signed:
		return -128, 127
	}
	return 0, 255
}

// Generate computes the table. The values are rounded to the nearest whole
// number and limited to the range of the type; Clipped says how many were.
func Generate(s TableSpec) (*Table, error) {
	if s.Size < 1 || s.Size > MaxValues {
		return nil, ErrTableSize
	}
	var ex *Expr
	if s.Kind == TableExpr {
		var err error
		if ex, err = Compile(s.Expr, []string{"x", "n", "t"}, nil); err != nil {
			return nil, err
		}
	}
	periods := s.Periods
	if periods == 0 {
		periods = 1
	}
	lo, hi := s.Range()
	t := &Table{Values: make([]int, s.Size)}
	for i := range t.Values {
		var v float64
		frac := float64(i) / float64(s.Size)
		switch s.Kind {
		case TableSine:
			v = s.Offset + s.Amplitude*math.Sin(2*math.Pi*periods*frac+s.Phase*math.Pi/180)
		case TableCosine:
			v = s.Offset + s.Amplitude*math.Cos(2*math.Pi*periods*frac+s.Phase*math.Pi/180)
		case TableLinear:
			v = s.Offset + s.Amplitude*float64(i)
		case TableExpr:
			var err error
			if v, err = ex.Eval(float64(i), float64(s.Size), frac); err != nil {
				return nil, fmt.Errorf("x=%d: %w", i, err)
			}
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("x=%d: %w", i, ErrNotFinite)
		}
		r := math.Round(v)
		n := 0
		switch {
		case r < float64(lo):
			n, t.Clipped = lo, t.Clipped+1
		case r > float64(hi):
			n, t.Clipped = hi, t.Clipped+1
		default:
			n = int(r)
		}
		t.Values[i] = n
	}
	return t, nil
}

// Chart renders the table as rows of text for a preview: height lines of
// width columns, one column per group of entries, with * where the curve is.
// It is deterministic text so a test can look at it.
func (t *Table) Chart(lo, hi, width, height int) []string {
	if width < 1 || height < 1 || len(t.Values) == 0 || hi <= lo {
		return nil
	}
	rows := make([][]byte, height)
	for r := range rows {
		rows[r] = make([]byte, width)
		for c := range rows[r] {
			rows[r][c] = ' '
		}
	}
	for c := 0; c < width; c++ {
		a := c * len(t.Values) / width
		b := max((c+1)*len(t.Values)/width, a+1)
		for k := a; k < b && k < len(t.Values); k++ {
			f := float64(t.Values[k]-lo) / float64(hi-lo)
			r := height - 1 - int(math.Round(f*float64(height-1)))
			rows[min(max(r, 0), height-1)][c] = '*'
		}
	}
	out := make([]string, height)
	for r := range rows {
		out[r] = string(rows[r])
	}
	return out
}
