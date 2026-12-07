package basicvars

import (
	"errors"
	"strconv"
	"strings"
)

// Ref names one BASIC variable: a simple variable ("A", "N%", "NAME$") or one
// element of an array ("A(3)", "B%(1,2)"). BASIC tells variables apart by
// their first two characters and their type, so "COUNT" and "CO" are the same.
type Ref struct {
	Name  string // the two significant characters and the type suffix: "CO%"
	Kind  Kind
	Index []int // subscripts; nil for a simple variable
	Array bool
}

// String renders the reference as BASIC would write it.
func (r Ref) String() string {
	if !r.Array {
		return r.Name
	}
	parts := make([]string, len(r.Index))
	for i, n := range r.Index {
		parts[i] = strconv.Itoa(n)
	}
	return r.Name + "(" + strings.Join(parts, ",") + ")"
}

// Errors of ParseRef and Locate.
var (
	ErrRef       = errors.New("basicvars: not a variable name")
	ErrNotFound  = errors.New("basicvars: the variable does not exist (yet)")
	ErrSubscript = errors.New("basicvars: subscript out of range")
)

const maxSubscripts = 11

// ParseRef reads the text of a variable reference.
func ParseRef(text string) (Ref, error) {
	s := strings.ToUpper(strings.TrimSpace(strings.ReplaceAll(text, " ", "")))
	i := 0
	for i < len(s) && (s[i] >= 'A' && s[i] <= 'Z' || i > 0 && s[i] >= '0' && s[i] <= '9') {
		i++
	}
	if i == 0 || i > 40 {
		return Ref{}, ErrRef
	}
	name := s[:i]
	if len(name) > 2 {
		name = name[:2]
	}
	kind := Float
	if i < len(s) {
		switch s[i] {
		case '%':
			kind = Int
			i++
		case '$':
			kind = String
			i++
		}
	}
	r := Ref{Name: name + kind.Suffix(), Kind: kind}
	if i == len(s) {
		return r, nil
	}
	if s[i] != '(' || s[len(s)-1] != ')' {
		return Ref{}, ErrRef
	}
	r.Array = true
	for _, f := range strings.Split(s[i+1:len(s)-1], ",") {
		n, err := strconv.Atoi(f)
		if err != nil || n < 0 || n > 0xFFFF || len(r.Index) >= maxSubscripts {
			return Ref{}, ErrRef
		}
		r.Index = append(r.Index, n)
	}
	if len(r.Index) == 0 {
		return Ref{}, ErrRef
	}
	return r, nil
}

// Place is where the storage of a variable is.
type Place struct {
	Addr uint16 // the first byte of the value (a string: of its descriptor)
	Size int    // 5 for a float, 2 for an integer, 3 for a string descriptor
}

// Locate finds the storage of the variable in mem, a 64 KiB snapshot (index =
// address), through the BASIC variable table. It returns ErrNotFound when the
// variable has not been created, and ErrSubscript when the array exists but
// the subscripts do not fit it. A variable moves when BASIC creates another
// one before it, so a watch must locate again after the pointers change.
func Locate(mem []byte, ref Ref) (Place, error) {
	res, err := Read(mem, &Options{MaxVars: 1 << 15, MaxElements: 1, MaxString: 1})
	if err != nil {
		return Place{}, err
	}
	width := map[Kind]int{Float: 5, Int: 2, String: 3}[ref.Kind]
	if width == 0 {
		return Place{}, ErrRef
	}
	for i := range res.Vars {
		v := &res.Vars[i]
		if v.Name != ref.Name || v.Kind == Func || v.IsArray() != ref.Array || v.Note != "" {
			continue
		}
		if !ref.Array {
			return Place{Addr: v.Addr + 2, Size: width}, nil
		}
		if len(ref.Index) != len(v.Dims) {
			return Place{}, ErrSubscript
		}
		off, stride := 0, 1
		for d, ix := range ref.Index { // the first subscript varies fastest
			if ix >= v.Dims[d] {
				return Place{}, ErrSubscript
			}
			off += ix * stride
			stride *= v.Dims[d]
		}
		at := int(v.Addr) + 5 + 2*len(v.Dims) + off*width
		if at+width > 0x10000 {
			return Place{}, ErrSubscript
		}
		return Place{Addr: uint16(at), Size: width}, nil
	}
	return Place{}, ErrNotFound
}
